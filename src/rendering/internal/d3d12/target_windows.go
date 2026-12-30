//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"math"
	"syscall"
	"unsafe"

	"kaijuengine.com/rendering/coordinates"
)

// A target is shader-readable between passes. Use a typeless resource so
// shadow maps can be written as D32_FLOAT and sampled as R32_FLOAT.
type Target struct {
	Texture
	views  uintptr
	active bool
}

func (t *Target) Close() {
	if t != nil {
		t.owner.retire(t.views)
		t.Texture.Close()
		*t = Target{}
	}
}

const targetRead = resourcePixelShader | 0x40

func (d *Device) SurfaceExtent() (uint32, uint32) {
	return uint32(d.targetWidth), uint32(d.targetHeight)
}

func (d *Device) Scissor(x, y int32, w, h uint32) {
	rect := [4]int32{x, y, x + int32(w), y + int32(h)}
	syscall.SyscallN(method(d.list, 22), d.list, 1, uintptr(unsafe.Pointer(&rect)))
}

func (d *Device) NewTarget(w, h int, depth bool) (*Target, error) {
	return d.newTarget(w, h, depth, formatRGBA8UNorm)
}

func (d *Device) newTarget(w, h int, depth bool, format uint32) (*Target, error) {
	if !validSize(w, h) {
		return nil, errors.New("invalid D3D12 target size")
	}
	desc := resourceDesc{dimension: 3, width: uint64(w), height: uint32(h), depthOrArraySize: 1, mipLevels: 1, format: format, sampleCount: 1, flags: 1}
	kind := uint32(2)
	if depth {
		desc.format = 39
		desc.flags = 2
		kind = 3
	}
	image, err := d.newResource(heapDefault, desc, targetRead, 0)
	if err != nil {
		return nil, err
	}
	t := &Target{Texture: Texture{owner: d, image: image, depthSRV: depth, linear: !depth, width: w, height: h, format: desc.format}}
	if t.views, err = d.descriptorHeap(kind, 1, 0); err != nil {
		t.Close()
		return nil, err
	}
	if depth {
		view := [6]uint32{formatDepth, 3} // D3D12_DSV_DIMENSION_TEXTURE2D
		syscall.SyscallN(method(d.device, 21), d.device, image, uintptr(unsafe.Pointer(&view)), cpuStart(t.views))
	} else {
		scalarCall(d.device, 20, image, 0, cpuStart(t.views))
	}
	return t, nil
}

func (d *Device) bindSurface(w, h int, rtv, dsv uintptr) {
	d.targetWidth, d.targetHeight, d.colorRTV, d.depthDSV = w, h, rtv, dsv
	viewport := coordinates.Direct3DViewport(float32(w), float32(h))
	rect := [4]int32{0, 0, int32(w), int32(h)}
	syscall.SyscallN(method(d.list, 21), d.list, 1, uintptr(unsafe.Pointer(&viewport)))
	syscall.SyscallN(method(d.list, 22), d.list, 1, uintptr(unsafe.Pointer(&rect)))
	var n uintptr
	if rtv != 0 {
		n = 1
	}
	syscall.SyscallN(method(d.list, 46), d.list, n, uintptr(unsafe.Pointer(&rtv)), 0, uintptr(unsafe.Pointer(&dsv)))
}

// BeginTarget also supports a depth-only pass. EndTarget returns to the
// swapchain without clearing it. Targets may not be sampled while bound.
func (d *Device) BeginTarget(color, depth *Target, clear [4]float32) error {
	return d.beginTarget(color, depth, clear, nil)
}

// BeginShadow preserves depth outside the dirty page rectangle. Scissor
// all draws to the same footprint as the clear, including overlapping casters.
func (d *Device) BeginShadow(depth *Target, rect *[4]int32) error {
	if rect != nil && (depth == nil || rect[0] < 0 || rect[1] < 0 || rect[2] <= rect[0] || rect[3] <= rect[1] || int(rect[2]) > depth.width || int(rect[3]) > depth.height) {
		return errors.New("invalid D3D12 shadow bounds")
	}
	return d.beginTarget(nil, depth, [4]float32{}, rect)
}

// ShadowTile keeps the atlas in DEPTH_WRITE across consecutive updates.
// BeginShadow already cleared the first tile. Later tiles clear only their
// own rectangle, leaving unchanged faces available for reuse.
func (d *Device) ShadowTile(rect [4]int32, clearDepth bool) error {
	depth := d.activeDepth
	if depth == nil || d.activeColor != nil || rect[0] < 0 || rect[1] < 0 ||
		rect[2] <= rect[0] || rect[3] <= rect[1] || int(rect[2]) > depth.width || int(rect[3]) > depth.height {
		return errors.New("invalid D3D12 shadow tile")
	}
	if clearDepth {
		syscall.SyscallN(method(d.list, 47), d.list, d.depthDSV, 1, uintptr(math.Float32bits(1)), 0, 1, uintptr(unsafe.Pointer(&rect)))
	}
	viewport := coordinates.Direct3DViewport(float32(rect[2]-rect[0]), float32(rect[3]-rect[1]))
	viewport[0], viewport[1] = float32(rect[0]), float32(rect[1])
	syscall.SyscallN(method(d.list, 21), d.list, 1, uintptr(unsafe.Pointer(&viewport)))
	syscall.SyscallN(method(d.list, 22), d.list, 1, uintptr(unsafe.Pointer(&rect)))
	return nil
}

func (d *Device) beginTarget(color, depth *Target, clear [4]float32, rect *[4]int32) error {
	if !d.recording || depth == nil || !depth.depthSRV || depth.active || depth.views == 0 ||
		(color != nil && (color.depthSRV || color.active || color.views == 0 || color.width != depth.width || color.height != depth.height)) {
		return errors.New("invalid D3D12 target pair")
	}
	if err := d.ResolveOIT(); err != nil {
		return err
	}
	var rtv uintptr
	if color != nil {
		color.active = true
		d.transition(color.image, targetRead, resourceRenderTarget)
		rtv = cpuStart(color.views)
		syscall.SyscallN(method(d.list, 48), d.list, rtv, uintptr(unsafe.Pointer(&clear)), 0, 0)
	}
	depth.active = true
	d.transition(depth.image, targetRead, depthWrite)
	dsv := cpuStart(depth.views)
	d.bindSurface(depth.width, depth.height, rtv, dsv)
	var count uintptr
	if rect != nil {
		count = 1
		syscall.SyscallN(method(d.list, 22), d.list, 1, uintptr(unsafe.Pointer(rect)))
	}
	clearBits := d.cameraClearBits()
	if color == nil {
		clearBits = math.Float32bits(1) // Shadow depth is always forward.
	}
	syscall.SyscallN(method(d.list, 47), d.list, dsv, 1, uintptr(clearBits), 0, count, uintptr(unsafe.Pointer(rect)))
	d.activeColor, d.activeDepth = color, depth
	return nil
}

func (d *Device) EndTarget(color, depth *Target) error {
	err := d.ResolveOIT()
	d.bindSurface(d.width, d.height, cpuStart(d.frameColor.views), cpuStart(d.dsv))
	d.activeColor, d.activeDepth = nil, nil
	if color != nil {
		color.active = false
		d.transition(color.image, resourceRenderTarget, targetRead)
	}
	depth.active = false
	d.transition(depth.image, depthWrite, targetRead)
	return err
}

func (t *Target) Sample() *Texture {
	if t == nil || t.active {
		return nil
	}
	return &t.Texture
}

// A fitted target keeps camera effects and UI in local pixel coordinates.
// Copy the finished game into the retained screenshot surface before Present.
func (d *Device) BeginGameArea(w, h int, background [4]float32) error {
	if d.gameColor == nil || d.gameDepth == nil || d.gameColor.width != w || d.gameColor.height != h {
		d.gameColor.Close()
		d.gameDepth.Close()
		d.gameColor, d.gameDepth = nil, nil
		var err error
		if d.gameColor, err = d.NewTarget(w, h, false); err != nil {
			return err
		}
		if d.gameDepth, err = d.NewTarget(w, h, true); err != nil {
			return err
		}
	}
	return d.BeginTarget(d.gameColor, d.gameDepth, background)
}

func (d *Device) EndGameArea(x, y int) error {
	if err := d.EndTarget(d.gameColor, d.gameDepth); err != nil {
		return err
	}
	black := [4]float32{0, 0, 0, 1}
	syscall.SyscallN(method(d.list, 48), d.list, d.colorRTV, uintptr(unsafe.Pointer(&black)), 0, 0)
	src, dst := copyLocation{resource: d.gameColor.image}, copyLocation{resource: d.frameColor.image}
	d.transition(dst.resource, resourceRenderTarget, resourceCopyDest)
	d.transition(src.resource, targetRead, resourceCopySource)
	syscall.SyscallN(method(d.list, 16), d.list, uintptr(unsafe.Pointer(&dst)), uintptr(x), uintptr(y), 0, uintptr(unsafe.Pointer(&src)), 0)
	d.transition(src.resource, resourceCopySource, targetRead)
	d.transition(dst.resource, resourceCopyDest, resourceRenderTarget)
	return nil
}
