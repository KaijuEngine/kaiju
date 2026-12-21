//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"syscall"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
)

// Per-view history contains tightly packed FP16 RGBA followed by tagged depth.
// Keep the same layout and jitter contract as temporal.comp on Vulkan.
type History struct {
	owner         *Device
	kernel        pipeline
	slots         [2]cameraBuffer
	padded        uintptr
	width, height int
}

func (h *History) Close() {
	h.owner.retirePipeline(h.kernel)
	for _, slot := range h.slots {
		h.owner.retire(slot.resource)
	}
	h.owner.retire(h.padded)
	*h = History{}
}

func (d *Device) initHistory(h *History, w, height int) error {
	h.Close()
	h.owner = d
	p, err := d.cameraKernel(dxil.LookupName("temporal.comp.spv"), 0, 5)
	if err != nil {
		return err
	}
	h.kernel = p
	for i := range h.slots {
		if err := d.cameraStorage(&h.slots[i], w*height*12); err != nil {
			h.Close()
			return err
		}
	}
	pitch := (w*8 + 255) &^ 255
	if pitch != w*8 {
		h.padded, err = d.buffer(pitch*height, heapDefault, resourceCopyDest)
		if err != nil {
			h.Close()
			return err
		}
	}
	h.width, h.height = w, height
	return nil
}

// Temporal resolves the world color in place before the camera stack.
// The caller owns history until the last submission using it completes.
func (d *Device) Temporal(h *History, slot int, push []byte, historyOnly bool) error {
	t := d.world.active
	if !d.recording || t == nil || slot < 0 || slot > 1 || len(push) != 104 {
		return errors.New("D3D12 invalid temporal pass")
	}
	if err := d.ResolveOIT(); err != nil {
		return err
	}
	w, height := d.WorldSize()
	if h.width != w || h.height != height {
		if err := d.initHistory(h, w, height); err != nil {
			return err
		}
	}
	page, err := d.tablesFor(5)
	if err != nil {
		return err
	}
	offset := uintptr(page.used)
	page.used += 5
	constants, err := d.stage(push)
	if err != nil {
		return err
	}
	prev, out := h.slots[slot^1].resource, h.slots[slot].resource
	color, pos := t.images[0].image, t.images[1].image
	scalarCall(d.list, 46, 0, 0, 0, 0)
	d.transition(color, resourceRenderTarget, targetRead)
	d.transition(pos, resourceRenderTarget, targetRead)
	d.transition(out, targetRead, 8)
	srvStep, smpStep := page.step[0], page.step[1]
	for i := range uintptr(5) {
		tex := &t.images[min(i, 1)]
		if i == 2 && d.particleMotion != nil {
			tex = d.particleMotion
		}
		if i == 3 && d.rigid != nil {
			tex = d.rigid
		}
		if i == 4 && d.reveal != nil {
			tex = d.reveal
		}
		desc := shaderView{format: tex.format, dimension: view2D, mapping: 5768, data: [6]uint32{0, 1}}
		sampler := samplerDescription{u: 3, v: 3, w: 3, anisotropy: 1, compare: 8}
		syscall.SyscallN(method(d.device, 18), d.device, tex.image, uintptr(unsafe.Pointer(&desc)), page.cpu[0]+(offset+i)*srvStep)
		syscall.SyscallN(method(d.device, 22), d.device, uintptr(unsafe.Pointer(&sampler)), page.cpu[1]+(offset+i)*smpStep)
	}
	d.graphics.unbind()
	syscall.SyscallN(method(d.list, 28), d.list, 2, uintptr(unsafe.Pointer(&page.heaps[0])))
	scalarCall(d.list, 25, h.kernel.state)
	scalarCall(d.list, 29, h.kernel.signature)
	scalarCall(d.list, 37, 1, constants)
	scalarCall(d.list, 39, 2, scalarCall(prev, 11))
	scalarCall(d.list, 41, 3, scalarCall(out, 11))
	scalarCall(d.list, 31, 4, page.gpu[0]+offset*srvStep)
	scalarCall(d.list, 31, 5, page.gpu[1]+offset*smpStep)
	scalarCall(d.list, 14, uintptr((w+7)/8), uintptr((height+7)/8), 1)
	if historyOnly {
		// The stationary camera pass integrates the current sample at its
		// own depth. Keep HDR history ready without filtering color twice.
		d.transition(out, 8, targetRead)
		d.transition(color, targetRead, resourceRenderTarget)
		d.transition(pos, targetRead, resourceRenderTarget)
		d.bindWorld()
		return nil
	}
	d.transition(out, 8, resourceCopySource)
	d.transition(color, targetRead, resourceCopyDest)
	d.transition(pos, targetRead, resourceRenderTarget)
	// Pitched copies require 256-byte rows even at odd window widths.
	pitch := (w*8 + 255) &^ 255
	source := out
	if h.padded != 0 {
		source = h.padded
		for y := range height {
			scalarCall(d.list, 15, source, uintptr(y*pitch), out, uintptr(y*w*8), uintptr(w*8))
		}
		d.transition(source, resourceCopyDest, resourceCopySource)
	}
	d.copyTexture(copyLocation{resource: color}, copyLocation{resource: source, kind: 1, format: worldFormats[0], width: uint32(w), height: uint32(height), depth: 1, rowPitch: uint32(pitch)})
	if h.padded != 0 {
		d.transition(source, resourceCopySource, resourceCopyDest)
	}
	d.transition(out, resourceCopySource, targetRead)
	d.transition(color, resourceCopyDest, resourceRenderTarget)
	d.bindWorld()
	return nil
}
