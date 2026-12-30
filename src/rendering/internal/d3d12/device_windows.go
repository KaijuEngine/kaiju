//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

// Package d3d12 owns the native rendering objects for a single Windows HWND.
// Its caller serializes creation, uploads, drawing and teardown.
package d3d12

import (
	"errors"
	"fmt"
	"math"
	"os"
	"syscall"
	"time"
	"unsafe"

	"kaijuengine.com/rendering/coordinates"

	"golang.org/x/sys/windows"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/rendering/internal/gpuid"
)

const (
	bufferCount         = 2
	formatDepth         = 40 // DXGI_FORMAT_D32_FLOAT
	depthWrite          = 0x10
	present             = 0
	swapAllowTearing    = 0x800 // DXGI_SWAP_CHAIN_FLAG_ALLOW_TEARING
	presentAllowTearing = 0x200 // DXGI_PRESENT_ALLOW_TEARING
)

// A single ordered direct queue owns the render targets. Each in-flight
// frame has its own allocator and shader-visible descriptor and upload pages.
type Device struct {
	reversedZ bool
	// Only sampled during a profiled frame. The caller owns all recording.
	measureWaits            bool
	waitClock               chrono.HighResolutionTimer
	fenceTime, presentTime  time.Duration
	visibility              *visibilityPage
	visibilityMemory        visibilityBudget
	paged                   visibilityBatch
	placementSources        map[*uint32]*placementSource
	dxr                     dxrDevice
	distortion              screenPass
	adapterName             string
	adapterID               gpuid.ID
	videoMemory             uint64
	dxgi, d3d12             dynlib.Library
	device, queue, list     uintptr
	slots                   [2]frameSlot
	current, next           int
	preparing               bool
	uploadBytes             int
	fence, serial           uintptr
	fenceEvent              windows.Handle
	swap, dsv               uintptr
	swapFlags, presentFlags uintptr
	syncInterval            uintptr
	back                    [bufferCount]uintptr
	depth                   uintptr
	frameColor              *Target
	gameColor, gameDepth    *Target
	presented               bool
	width, height, index    int
	recording               bool
	resources
	pipeline
	graphics                  graphicsCache
	colorRTV, depthDSV        uintptr
	targetWidth, targetHeight int
	mipmap                    screenPass
	mipRTV                    uintptr
	oit, world, velocity      screenPass
	reveal, rigid             *Texture
	particleVelocity          screenPass
	particleMotion            *Texture
}

// MeasureWaits starts a new CPU timing interval before queued uploads can
// reclaim the next frame slot. Leave the normal recording path clock-free.
func (d *Device) MeasureWaits(enabled bool) {
	d.measureWaits = enabled
	d.fenceTime, d.presentTime = 0, 0
}

func (d *Device) FenceTime() time.Duration   { return d.fenceTime }
func (d *Device) PresentTime() time.Duration { return d.presentTime }

func (d *Device) AdapterName() string { return d.adapterName }

func (d *Device) AdapterID() (uint32, uint32) { return d.adapterID.Vendor, d.adapterID.Device }

func (d *Device) VideoMemory() uint64 { return d.videoMemory }

// New creates a hardware device by default. Request WARP explicitly for
// software rendering on test machines without a supported GPU.
func New(hwnd uintptr, width, height int, warp bool) (*Device, error) {
	return NewWithDepth(hwnd, width, height, warp, false)
}

func (d *Device) cameraClearBits() uint32 {
	if d.reversedZ {
		return 0
	}
	return math.Float32bits(1)
}

// NewWithDepth selects the camera convention before allocating the swapchain.
func NewWithDepth(hwnd uintptr, width, height int, warp, reversedZ bool) (*Device, error) {
	if hwnd == 0 || !validSize(width, height) {
		return nil, errors.New("d3d12: invalid window or drawable size")
	}
	d := &Device{reversedZ: reversedZ}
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

func (d *Device) initializeDesktop(hwnd uintptr, width, height int, warp bool) error {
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
	var factory uintptr
	hr, _, _ := syscall.SyscallN(createFactory, 0, uintptr(unsafe.Pointer(iidFactory4)), uintptr(unsafe.Pointer(&factory)))
	if err := check(hr, "CreateDXGIFactory2"); err != nil {
		return err
	}
	defer release(factory)
	adapter, desc, err := selectAdapter(factory, warp)
	if err != nil {
		return err
	}
	defer release(adapter)
	d.adapterName = windows.UTF16ToString(desc.description[:])
	d.adapterID = desc.id
	d.videoMemory = uint64(desc.video)
	const featureLevel11 = 0xb000
	hr, _, _ = syscall.SyscallN(createDevice, adapter, featureLevel11, uintptr(unsafe.Pointer(iidDevice)), uintptr(unsafe.Pointer(&d.device)))
	if err := check(hr, "D3D12CreateDevice"); err != nil {
		return err
	}
	if err := d.createCommands(); err != nil {
		return err
	}
	// Windowless compute jobs use the same hardware adapter and queue,
	// without creating swap-chain or depth resources.
	if hwnd == 0 {
		return nil
	}
	if err := d.createSwapChain(factory, hwnd, width, height); err != nil {
		return err
	}
	if d.dsv, err = d.descriptorHeap(3, 1, 0); err != nil {
		return err
	}
	return d.createTargets(width, height)
}

// DXGI_ADAPTER_DESC1 extends DXGI_ADAPTER_DESC with flags after the LUID.
type adapterDesc struct {
	description           [128]uint16
	id                    gpuid.ID
	subsystem, revision   uint32
	video, system, shared uintptr
	luid                  uint64
	flags                 uint32
}

// selectAdapter transfers one COM reference to the caller on success.
func selectAdapter(factory uintptr, warp bool) (uintptr, adapterDesc, error) {
	requested, err := gpuid.Requested()
	if err != nil {
		return 0, adapterDesc{}, err
	}
	if warp && requested != nil {
		return 0, adapterDesc{}, errors.New("KAIJU_GPU_ID conflicts with KAIJU_D3D12_WARP=1")
	}
	for i := uintptr(0); ; i++ {
		var adapter uintptr
		var desc adapterDesc
		getDesc := 8 // IDXGIAdapter.GetDesc
		switch {
		case warp:
			hr := call(factory, 27, uintptr(unsafe.Pointer(iidAdapter)), uintptr(unsafe.Pointer(&adapter)))
			err = check(hr, "EnumWarpAdapter")
		case requested == nil:
			err = check(call(factory, 7, 0, uintptr(unsafe.Pointer(&adapter))), "EnumAdapters")
		default:
			hr := call(factory, 12, i, uintptr(unsafe.Pointer(&adapter)))
			if uint32(hr) == uint32(windows.DXGI_ERROR_NOT_FOUND) {
				return 0, desc, fmt.Errorf("no hardware adapter for KAIJU_GPU_ID=%s", requested)
			}
			err = check(hr, "EnumAdapters1")
			getDesc = 10 // IDXGIAdapter1.GetDesc1
		}
		if err != nil {
			return 0, desc, err
		}
		if err := check(call(adapter, getDesc, uintptr(unsafe.Pointer(&desc))), "GetDesc"); err != nil {
			release(adapter)
			return 0, desc, err
		}
		const software = 2 // DXGI_ADAPTER_FLAG_SOFTWARE
		if requested == nil || (desc.flags&software == 0 && desc.id == *requested) {
			return adapter, desc, nil
		}
		release(adapter)
	}
}

func (d *Device) createCommands() error {
	var desc [4]uint32 // DIRECT queue, normal priority, no flags, single GPU
	hr := call(d.device, 8, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iidQueue)), uintptr(unsafe.Pointer(&d.queue)))
	if err := check(hr, "CreateCommandQueue"); err != nil {
		return err
	}
	for i := range d.slots {
		hr = call(d.device, 9, 0, uintptr(unsafe.Pointer(iidAllocator)), uintptr(unsafe.Pointer(&d.slots[i].allocator)))
		if err := check(hr, "CreateCommandAllocator"); err != nil {
			return err
		}
	}
	hr = call(d.device, 12, 0, 0, d.slots[d.current].allocator, 0, uintptr(unsafe.Pointer(iidGraphicsCommandList)), uintptr(unsafe.Pointer(&d.list)))
	if err := check(hr, "CreateCommandList"); err != nil {
		return err
	}
	// A new list starts open. All users start work by calling reset.
	if err := check(scalarCall(d.list, 9), "CommandList.Close"); err != nil {
		return err
	}
	event, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return fmt.Errorf("create fence event: %w", err)
	}
	d.fenceEvent = event
	hr = call(d.device, 36, 0, 0, uintptr(unsafe.Pointer(iidFence)), uintptr(unsafe.Pointer(&d.fence)))
	return check(hr, "CreateFence")
}

// The swap chain stays windowed, including borderless fullscreen. On
// supported systems this lets Present(0) run independently of the display.
// Disable with KAIJU_D3D12_TEARING=0 to keep tear-free presentation.
func supportsTearing(factory uintptr) bool {
	if os.Getenv("KAIJU_D3D12_TEARING") == "0" {
		return false
	}
	iid := guid("7632e1f5-ee65-4dca-87fd-84cd75f8838d") // IDXGIFactory5
	var factory5 uintptr
	if int32(call(factory, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&factory5)))) < 0 {
		return false
	}
	defer release(factory5)
	var supported uint32
	// CheckFeatureSupport(DXGI_FEATURE_PRESENT_ALLOW_TEARING, BOOL*, sizeof(BOOL))
	hr := call(factory5, 28, 0, uintptr(unsafe.Pointer(&supported)), unsafe.Sizeof(supported))
	return int32(hr) >= 0 && supported != 0
}

func (d *Device) createSwapChain(factory, hwnd uintptr, width, height int) error {
	if supportsTearing(factory) {
		d.swapFlags = swapAllowTearing
	}
	// DXGI_SWAP_CHAIN_DESC1. Single-sample flip discard, no fullscreen switch.
	desc := struct {
		width, height, format, stereo            uint32
		sampleCount, sampleQuality, usage, count uint32
		scaling, swapEffect, alpha, flags        uint32
	}{
		width: uint32(width), height: uint32(height), format: formatRGBA8UNorm,
		sampleCount: 1, usage: 0x20, count: bufferCount, swapEffect: 4, flags: uint32(d.swapFlags),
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

func (d *Device) createTargets(width, height int) error {
	for i := range d.back {
		hr := call(d.swap, 9, uintptr(i), uintptr(unsafe.Pointer(iidResource)), uintptr(unsafe.Pointer(&d.back[i])))
		if err := check(hr, "SwapChain.GetBuffer"); err != nil {
			return err
		}
	}
	// A flip-discard buffer belongs to DXGI after Present. Keep a GPU-local
	// final target so screenshots requested between frames can read it.
	var err error
	d.frameColor, err = d.NewTarget(width, height, false)
	if err != nil {
		return err
	}
	desc := resourceDesc{
		dimension: 3, width: uint64(width), height: uint32(height),
		depthOrArraySize: 1, mipLevels: 1, format: formatDepth,
		sampleCount: 1, flags: 2, // ALLOW_DEPTH_STENCIL
	}
	clearValue := [5]uint32{formatDepth, d.cameraClearBits()}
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
	d.frameColor.Close()
	d.frameColor = nil
	d.gameColor.Close()
	d.gameDepth.Close()
	d.gameColor, d.gameDepth = nil, nil
	d.presented = false
	release(d.depth)
	d.depth, d.width, d.height = 0, 0, 0
}

func (d *Device) resize(width, height int) error {
	if err := d.wait(); err != nil {
		return err
	}
	d.releaseTargets()
	d.destroyResources()
	hr := scalarCall(d.swap, 13, bufferCount, uintptr(width), uintptr(height), formatRGBA8UNorm, d.swapFlags)
	if err := check(hr, "ResizeBuffers"); err != nil {
		return err
	}
	return d.createTargets(width, height)
}

func (d *Device) reset() error {
	if d.recording || d.device == 0 {
		return errors.New("d3d12: command list is unavailable")
	}
	// Append an explicit readback or standalone dispatch to any uploads
	// instead of draining the queue twice.
	if d.preparing {
		d.preparing = false
		return nil
	}
	slot := &d.slots[d.current]
	if err := d.reclaim(slot); err != nil {
		return err
	}
	if err := check(scalarCall(slot.allocator, 8), "CommandAllocator.Reset"); err != nil {
		return err
	}
	return check(scalarCall(d.list, 10, slot.allocator, 0), "CommandList.Reset")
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

// Begin binds the final color and depth targets after reclaiming this slot.
func (d *Device) Begin(width, height int, clear [4]float32) error {
	if d.device == 0 || d.recording || !validSize(width, height) {
		return errors.New("d3d12: invalid frame state or drawable size")
	}
	if width != d.width || height != d.height {
		if err := d.resize(width, height); err != nil {
			return err
		}
	}
	if err := d.prepareFrame(); err != nil {
		return err
	}
	d.preparing = false
	d.recording = true
	d.resolveDXRSizes()
	d.next = (d.current + 1) % len(d.slots)
	d.oit.reset()
	d.distortion.reset()
	d.world.reset()
	d.velocity.reset()
	d.particleVelocity.reset()
	d.resetScenes()
	d.index = int(scalarCall(d.swap, 36)) // GetCurrentBackBufferIndex
	d.transition(d.frameColor.image, targetRead, resourceRenderTarget)
	viewport := coordinates.Direct3DViewport(float32(width), float32(height))
	scissor := [4]int32{0, 0, int32(width), int32(height)}
	syscall.SyscallN(method(d.list, 21), d.list, 1, uintptr(unsafe.Pointer(&viewport))) // RSSetViewports
	syscall.SyscallN(method(d.list, 22), d.list, 1, uintptr(unsafe.Pointer(&scissor)))  // RSSetScissorRects
	rtv, dsv := cpuStart(d.frameColor.views), cpuStart(d.dsv)
	d.colorRTV, d.depthDSV, d.targetWidth, d.targetHeight = rtv, dsv, width, height
	syscall.SyscallN(method(d.list, 46), d.list, 1, uintptr(unsafe.Pointer(&rtv)), 0, uintptr(unsafe.Pointer(&dsv))) // OMSetRenderTargets
	scalarCall(d.list, 47, dsv, 1, uintptr(d.cameraClearBits()), 0, 0, 0)                                            // ClearDepthStencilView
	syscall.SyscallN(method(d.list, 48), d.list, rtv, uintptr(unsafe.Pointer(&clear)), 0, 0)                         // ClearRenderTargetView
	return nil
}

// ConfigurePresentation selects the arguments to Present. Keep the swapchain
// capability independent of the current preference, including across resizes.
func (d *Device) ConfigurePresentation(mode display.PresentMode) display.PresentationPolicy {
	d.syncInterval, d.presentFlags = 0, 0
	switch mode {
	case display.PresentModeVSync:
		d.syncInterval = 1
		return display.PresentationDXGIVSync
	case display.PresentModeNoVSync:
		if d.swapFlags&swapAllowTearing != 0 {
			d.presentFlags = presentAllowTearing
			return display.PresentationDXGITearing
		}
	}
	// Flip discard at interval zero may drop stale frames. Neither Auto
	// nor the Mailbox approximation opts in to tearing.
	return display.PresentationDXGIFlip
}

// End submits the frame using the current presentation policy.
// Queue order protects the retained output while the next frame records.
func (d *Device) End() error {
	if !d.recording {
		return errors.New("d3d12: no frame in progress")
	}
	d.presented = false
	d.copyDXRSizes()
	if err := d.ResolveOIT(); err != nil {
		// The list may also contain successful asset uploads. Finish those
		// commands without presenting a partially resolved frame.
		d.recording = false
		d.transition(d.frameColor.image, resourceRenderTarget, targetRead)
		return errors.Join(err, d.submit())
	}
	d.recording = false
	back := d.back[d.index]
	d.transition(d.frameColor.image, resourceRenderTarget, resourceCopySource)
	d.transition(back, present, resourceCopyDest)
	scalarCall(d.list, 17, back, d.frameColor.image) // CopyResource
	d.transition(back, resourceCopyDest, present)
	d.transition(d.frameColor.image, resourceCopySource, targetRead)
	if err := d.execute(); err != nil {
		return err
	}
	if err := d.signal(); err != nil {
		return err
	}
	d.slots[d.current].serial = d.serial
	if d.measureWaits {
		d.waitClock.Start()
	}
	result := scalarCall(d.swap, 8, d.syncInterval, d.presentFlags)
	if d.measureWaits {
		d.presentTime = d.waitClock.Elapsed()
	}
	if err := check(result, "SwapChain.Present"); err != nil {
		return err
	}
	d.presented = true
	return nil
}

// Close also handles partial initialization and repeated teardown.
func (d *Device) Close() {
	d.detachDisplay()
	d.recording = false
	if d.fence != 0 {
		_ = d.wait()
	}
	d.FreeRayScratch()
	d.dxr.close()
	release(d.list)
	for i := range d.slots {
		slot := &d.slots[i]
		release(slot.allocator)
		slot.release()
		slot.framePages.close()
	}
	d.pipeline.close()
	d.graphics.close()
	d.oit.close()
	d.distortion.close()
	d.world.close()
	d.mipmap.close()
	release(d.mipRTV)
	d.velocity.close()
	d.particleVelocity.close()
	d.destroyResources()
	d.releaseTargets()
	release(d.dsv)
	release(d.swap)
	release(d.fence)
	if d.fenceEvent != 0 {
		windows.CloseHandle(d.fenceEvent)
	}
	release(d.queue)
	release(d.device)
	if d.d3d12 != 0 {
		d.d3d12.Close()
	}
	if d.dxgi != 0 {
		d.dxgi.Close()
	}
	d.releaseDisplay()
	*d = Device{}
}
