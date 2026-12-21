//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"syscall"
	"unsafe"
)

// RayInputs borrows the world attachments between raster and temporal
// reconstruction. FinishRays restores them even if a dispatch fails.
func (d *Device) RayInputs() ([4]*Texture, error) {
	var inputs [4]*Texture
	if err := d.ResolveOIT(); err != nil {
		return inputs, err
	}
	scalarCall(d.list, 46, 0, 0, 0, 0)
	for i := range worldFormats {
		tex := &d.world.active.images[i]
		d.transition(tex.image, resourceRenderTarget, targetRead)
		inputs[i] = tex
	}
	inputs[3] = d.rigid
	if inputs[3] == nil {
		inputs[3] = inputs[1]
	}
	return inputs, nil
}

func (d *Device) FinishRays(result *Texture, width, height int) {
	for i := range worldFormats {
		tex := &d.world.active.images[i]
		if i == 0 && result != nil && result != tex {
			d.transition(result.image, targetRead, resourceCopySource)
			d.transition(tex.image, targetRead, resourceCopyDest)
			// Reconstruct only the active top-left raster when upscaling.
			box := [6]uint32{0, 0, 0, uint32(width), uint32(height), 1}
			dst, src := copyLocation{resource: tex.image}, copyLocation{resource: result.image}
			syscall.SyscallN(method(d.list, 16), d.list, uintptr(unsafe.Pointer(&dst)), 0, 0, 0, uintptr(unsafe.Pointer(&src)), uintptr(unsafe.Pointer(&box)))
			d.transition(tex.image, resourceCopyDest, resourceRenderTarget)
			d.transition(result.image, resourceCopySource, targetRead)
		} else {
			d.transition(tex.image, targetRead, resourceRenderTarget)
		}
	}
	d.bindWorld()
}
