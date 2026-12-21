//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

// Package d3d12 owns the native rendering objects for a single Windows HWND.
// Its caller serializes creation, uploads, drawing and teardown.
package d3d12

import (
	"errors"
	"fmt"
	"math"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"kaijuengine.com/platform/dynlib"
)

const (
	bufferCount = 2
	formatDepth = 40 // DXGI_FORMAT_D32_FLOAT
	depthWrite  = 0x10
	present     = 0
)

// Device uses one direct command list and one frame in flight. Waiting on
// submission lets uploads, rendering and readback safely share the allocator.
type Device struct {
	distortion                     screenPass
	adapterName                    string
	dxgi, d3d12                    dynlib.Library
	device, queue, allocator, list uintptr
	fence, serial                  uintptr
	swap, rtv, dsv                 uintptr
	back                           [bufferCount]uintptr
	depth                          uintptr
	width, height, index           int
	recording                      bool
	resources
	pipeline
	graphics                  graphicsCache
	colorRTV, depthDSV        uintptr
	targetWidth, targetHeight int
	mipmap                    screenPass
	oit, world, velocity      screenPass
	reveal, rigid             *Texture
	particleVelocity          screenPass
	particleMotion            *Texture
}

func (d *Device) AdapterName() string { return d.adapterName }

// New creates a hardware device by default. Request WARP explicitly for
// software rendering on test machines without a supported GPU.
func New(hwnd uintptr, width, height int, warp bool) (*Device, error) {
	if hwnd == 0 || !validSize(width, height) {
		return nil, errors.New("d3d12: invalid window or drawable size")
	}
	d := &Device{}
	if err := d.initialize(hwnd, width, height, warp); err != nil {
		d.Close()
		return nil, fmt.Errorf("d3d12: %w", err)
	}
	return d, nil
}

func validSize(width, height int) bool {
	// D3D12_REQ_TEXTURE2D_U_OR_V_DIMENSION
	return width > 0 && height > 0 && width <= 16384 && height <= 16384
}

func (d *Device) initialize(hwnd uintptr, width, height int, warp bool) error {
	var err error
	if d.dxgi, err = dynlib.OpenSystem("dxgi.dll"); err != nil {
		return err
	}
	if d.d3d12, err = dynlib.OpenSystem("d3d12.dll"); err != nil {
		return err
	}
	createFactory, err := d.dxgi.Lookup("CreateDXGIFactory2")
	if err != nil {
		return err
	}
	createDevice, err := d.d3d12.Lookup("D3D12CreateDevice")
	if err != nil {
		return err
	}
	var factory, adapter uintptr
	hr, _, _ := syscall.SyscallN(createFactory, 0, uintptr(unsafe.Pointer(iidFactory4)), uintptr(unsafe.Pointer(&factory)))
	if err := check(hr, "CreateDXGIFactory2"); err != nil {
		return err
	}
	defer release(factory)
	if warp {
		hr = call(factory, 27, uintptr(unsafe.Pointer(iidAdapter)), uintptr(unsafe.Pointer(&adapter)))
		if err := check(hr, "EnumWarpAdapter"); err != nil {
			return err
		}
	} else {
		// Select the default hardware adapter explicitly so diagnostics can
		// identify the same adapter passed to D3D12CreateDevice.
		hr = call(factory, 7, 0, uintptr(unsafe.Pointer(&adapter)))
		if err := check(hr, "EnumAdapters"); err != nil {
			return err
		}
	}
	defer release(adapter)
	// DXGI_ADAPTER_DESC in dxgi.h, including the adapter LUID.
	var desc struct {
		description                         [128]uint16
		vendor, device, subsystem, revision uint32
		video, system, shared               uintptr
		luid                                uint64
	}
	if err := check(call(adapter, 8, uintptr(unsafe.Pointer(&desc))), "GetDesc"); err != nil {
		return err
	}
	d.adapterName = windows.UTF16ToString(desc.description[:])
	const featureLevel11 = 0xb000
	hr, _, _ = syscall.SyscallN(createDevice, adapter, featureLevel11, uintptr(unsafe.Pointer(iidDevice)), uintptr(unsafe.Pointer(&d.device)))
	if err := check(hr, "D3D12CreateDevice"); err != nil {
		return err
	}
	if err := d.createCommands(); err != nil {
		return err
	}
	if err := d.createSwapChain(factory, hwnd, width, height); err != nil {
		return err
	}
	if d.rtv, err = d.descriptorHeap(2, bufferCount, 0); err != nil {
		return err
	}
	if d.dsv, err = d.descriptorHeap(3, 1, 0); err != nil {
		return err
	}
	return d.createTargets(width, height)
}

func (d *Device) createCommands() error {
	var desc [4]uint32 // DIRECT queue, normal priority, no flags, single GPU
	hr := call(d.device, 8, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iidQueue)), uintptr(unsafe.Pointer(&d.queue)))
	if err := check(hr, "CreateCommandQueue"); err != nil {
		return err
	}
	hr = call(d.device, 9, 0, uintptr(unsafe.Pointer(iidAllocator)), uintptr(unsafe.Pointer(&d.allocator)))
	if err := check(hr, "CreateCommandAllocator"); err != nil {
		return err
	}
	hr = call(d.device, 12, 0, 0, d.allocator, 0, uintptr(unsafe.Pointer(iidGraphicsCommandList)), uintptr(unsafe.Pointer(&d.list)))
	if err := check(hr, "CreateCommandList"); err != nil {
		return err
	}
	// A new list starts open. All users start work by calling reset.
	if err := check(scalarCall(d.list, 9), "CommandList.Close"); err != nil {
		return err
	}
	hr = call(d.device, 36, 0, 0, uintptr(unsafe.Pointer(iidFence)), uintptr(unsafe.Pointer(&d.fence)))
	return check(hr, "CreateFence")
}

func (d *Device) createSwapChain(factory, hwnd uintptr, width, height int) error {
	// DXGI_SWAP_CHAIN_DESC1. Single-sample flip discard, no fullscreen switch.
	desc := struct {
		width, height, format, stereo            uint32
		sampleCount, sampleQuality, usage, count uint32
		scaling, swapEffect, alpha, flags        uint32
	}{
		width: uint32(width), height: uint32(height), format: formatRGBA8UNorm,
		sampleCount: 1, usage: 0x20, count: bufferCount, swapEffect: 4,
	}
	var swap1 uintptr
	hr := call(factory, 15, d.queue, hwnd, uintptr(unsafe.Pointer(&desc)), 0, 0, uintptr(unsafe.Pointer(&swap1)))
	if err := check(hr, "CreateSwapChainForHwnd"); err != nil {
		return err
	}
	defer release(swap1)
	if err := check(scalarCall(factory, 8, hwnd, 2), "MakeWindowAssociation"); err != nil {
		return err
	}
	hr = call(swap1, 0, uintptr(unsafe.Pointer(iidSwapChain3)), uintptr(unsafe.Pointer(&d.swap)))
	return check(hr, "QueryInterface(IDXGISwapChain3)")
}

func (d *Device) renderTarget(index int) uintptr {
	increment := scalarCall(d.device, 15, 2) // GetDescriptorHandleIncrementSize(RTV)
	return cpuStart(d.rtv) + uintptr(index)*increment
}

func (d *Device) createTargets(width, height int) error {
	for i := range d.back {
		hr := call(d.swap, 9, uintptr(i), uintptr(unsafe.Pointer(iidResource)), uintptr(unsafe.Pointer(&d.back[i])))
		if err := check(hr, "SwapChain.GetBuffer"); err != nil {
			return err
		}
		scalarCall(d.device, 20, d.back[i], 0, d.renderTarget(i)) // CreateRenderTargetView
	}
	desc := resourceDesc{
		dimension: 3, width: uint64(width), height: uint32(height),
		depthOrArraySize: 1, mipLevels: 1, format: formatDepth,
		sampleCount: 1, flags: 2, // ALLOW_DEPTH_STENCIL
	}
	clearValue := [5]uint32{formatDepth, math.Float32bits(1)}
	depth, err := d.newResource(heapDefault, desc, depthWrite, uintptr(unsafe.Pointer(&clearValue)))
	if err != nil {
		return fmt.Errorf("depth buffer: %w", err)
	}
	d.depth = depth
	scalarCall(d.device, 21, depth, 0, cpuStart(d.dsv)) // CreateDepthStencilView
	d.width, d.height = width, height
	return nil
}

func (d *Device) releaseTargets() {
	for i := range d.back {
		release(d.back[i])
		d.back[i] = 0
	}
	release(d.depth)
	d.depth, d.width, d.height = 0, 0, 0
}

func (d *Device) resize(width, height int) error {
	if err := d.wait(); err != nil {
		return err
	}
	d.releaseTargets()
	d.destroyResources()
	hr := scalarCall(d.swap, 13, bufferCount, uintptr(width), uintptr(height), formatRGBA8UNorm, 0)
	if err := check(hr, "ResizeBuffers"); err != nil {
		return err
	}
	return d.createTargets(width, height)
}

func (d *Device) reset() error {
	if d.recording || d.device == 0 {
		return errors.New("d3d12: command list is unavailable")
	}
	if err := check(scalarCall(d.allocator, 8), "CommandAllocator.Reset"); err != nil {
		return err
	}
	return check(scalarCall(d.list, 10, d.allocator, 0), "CommandList.Reset")
}

func (d *Device) wait() error {
	d.serial++
	if err := check(scalarCall(d.queue, 14, d.fence, d.serial), "Queue.Signal"); err != nil {
		return err
	}
	// A null event waits synchronously for the fence on this thread.
	if err := check(scalarCall(d.fence, 9, d.serial, 0), "Fence.SetEventOnCompletion"); err != nil {
		return err
	}
	if scalarCall(d.fence, 8) == ^uintptr(0) {
		return check(scalarCall(d.device, 37), "GetDeviceRemovedReason")
	}
	return nil
}

func (d *Device) submit() error {
	if err := check(scalarCall(d.list, 9), "CommandList.Close"); err != nil {
		return err
	}
	syscall.SyscallN(method(d.queue, 10), d.queue, 1, uintptr(unsafe.Pointer(&d.list))) // ExecuteCommandLists
	return d.wait()
}

func (d *Device) transition(resource uintptr, before, after uint32) {
	d.transitionLevel(resource, ^uint32(0), before, after)
}

func (d *Device) transitionLevel(resource uintptr, level, before, after uint32) {
	barrier := struct {
		kind, flags                uint32
		resource                   uintptr
		subresource, before, after uint32
	}{resource: resource, subresource: level, before: before, after: after}
	syscall.SyscallN(method(d.list, 26), d.list, 1, uintptr(unsafe.Pointer(&barrier))) // ResourceBarrier
}

// Begin binds the current back buffer and its matching depth target.
func (d *Device) Begin(width, height int, clear [4]float32) error {
	if d.device == 0 || d.recording || !validSize(width, height) {
		return errors.New("d3d12: invalid frame state or drawable size")
	}
	if width != d.width || height != d.height {
		if err := d.resize(width, height); err != nil {
			return err
		}
	}
	if err := d.reset(); err != nil {
		return err
	}
	d.recording = true
	d.graphics.reset()
	d.oit.reset()
	d.distortion.reset()
	d.world.reset()
	d.velocity.reset()
	d.particleVelocity.reset()
	d.resetScenes()
	d.index = int(scalarCall(d.swap, 36)) // GetCurrentBackBufferIndex
	d.transition(d.back[d.index], present, resourceRenderTarget)
	viewport := [6]float32{0, 0, float32(width), float32(height), 0, 1}
	scissor := [4]int32{0, 0, int32(width), int32(height)}
	syscall.SyscallN(method(d.list, 21), d.list, 1, uintptr(unsafe.Pointer(&viewport))) // RSSetViewports
	syscall.SyscallN(method(d.list, 22), d.list, 1, uintptr(unsafe.Pointer(&scissor)))  // RSSetScissorRects
	rtv, dsv := d.renderTarget(d.index), cpuStart(d.dsv)
	d.colorRTV, d.depthDSV, d.targetWidth, d.targetHeight = rtv, dsv, width, height
	syscall.SyscallN(method(d.list, 46), d.list, 1, uintptr(unsafe.Pointer(&rtv)), 0, uintptr(unsafe.Pointer(&dsv))) // OMSetRenderTargets
	scalarCall(d.list, 47, dsv, 1, uintptr(math.Float32bits(1)), 0, 0, 0)                                            // ClearDepthStencilView
	syscall.SyscallN(method(d.list, 48), d.list, rtv, uintptr(unsafe.Pointer(&clear)), 0, 0)                         // ClearRenderTargetView
	return nil
}

// End completes the frame before DXGI assumes ownership of the back buffer.
func (d *Device) End() error {
	if !d.recording {
		return errors.New("d3d12: no frame in progress")
	}
	if err := d.ResolveOIT(); err != nil {
		d.recording = false
		scalarCall(d.list, 9)
		return err
	}
	d.recording = false
	back := d.back[d.index]
	if err := d.copyFrame(back); err != nil {
		scalarCall(d.list, 9)
		return err
	}
	d.transition(back, resourceCopySource, present)
	if err := d.submit(); err != nil {
		return err
	}
	return check(scalarCall(d.swap, 8, 1, 0), "SwapChain.Present")
}

// Close also handles partial initialization and repeated teardown.
func (d *Device) Close() {
	if d.fence != 0 {
		_ = d.wait()
	}
	release(d.list)
	release(d.allocator)
	d.pipeline.close()
	d.graphics.close()
	d.oit.close()
	d.distortion.close()
	d.world.close()
	d.mipmap.close()
	d.velocity.close()
	d.particleVelocity.close()
	d.destroyResources()
	d.releaseTargets()
	release(d.rtv)
	release(d.dsv)
	release(d.swap)
	release(d.fence)
	release(d.queue)
	release(d.device)
	if d.d3d12 != 0 {
		d.d3d12.Close()
	}
	if d.dxgi != 0 {
		d.dxgi.Close()
	}
	*d = Device{}
}
