//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"math/bits"
	"unsafe"
)

const localLightBinding = 12

// LocalLightBuffer keeps the packed view grid and shadow transforms in GPU
// memory. A view uploads once, then all its depth and surface draws share it.
type LocalLightBuffer struct {
	data     cameraBuffer
	capacity int
}

func (d *Device) ReleaseLocalLights(b *LocalLightBuffer) {
	d.retire(b.data.resource)
	*b = LocalLightBuffer{}
}

func (d *Device) UploadLocalLights(b *LocalLightBuffer, words []uint32) error {
	if !d.recording || len(words) > 1<<28 {
		return errors.New("invalid D3D12 local light upload")
	}
	if len(words) == 0 {
		// Bind a null SRV rather than let an empty view see an earlier grid.
		b.data.bytes = 0
		return nil
	}
	size := 4 * len(words)
	if b.capacity < size {
		capacity := 1 << bits.Len(uint(max(256, size)-1))
		resource, err := d.buffer(capacity, heapDefault, targetRead)
		if err != nil {
			return err
		}
		d.retire(b.data.resource)
		b.data.resource, b.capacity = resource, capacity
	}
	page, offset, err := d.stageRange(unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), size))
	if err != nil {
		return err
	}
	b.data.bytes = uint32(size)
	d.transition(b.data.resource, targetRead, resourceCopyDest)
	scalarCall(d.list, 15, b.data.resource, 0, page.resource, uintptr(offset), uintptr(size))
	d.transition(b.data.resource, resourceCopyDest, targetRead)
	return nil
}
