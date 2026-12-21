//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"math"
	"unsafe"
)

// RayBuffer is a raw SRV on the direct queue. A single GPU copy can be
// shared across frame slots since all edits are ordered after the previous
// frame's traces. Growth keeps the original allocation alive until retirement.
type RayBuffer struct {
	owner             *Device
	resource, address uintptr
	size, capacity    int
}

func (b *RayBuffer) Close() {
	if b.resource != 0 {
		b.owner.retire(b.resource)
		*b = RayBuffer{}
	}
}

// Prepare for CopyBufferRegion. Mesh uploads have no host mirror, so growth
// must preserve the prefix of already-resident vertices and indices.
func (b *RayBuffer) beginCopy(d *Device, size, keep int) error {
	if !d.recording || size <= 0 || size > math.MaxUint32 || keep < 0 || keep > min(size, b.size) || (b.owner != nil && b.owner != d) {
		return errors.New("invalid DXR scene buffer range")
	}
	if size <= b.capacity {
		d.transition(b.resource, computeRead, resourceCopyDest)
		b.size = size
		return nil
	}
	capacity := (max(size, b.capacity+b.capacity/2) + 65535) &^ 65535
	next, err := d.buffer(capacity, heapDefault, resourceCopyDest)
	if err != nil {
		return err
	}
	if keep != 0 {
		d.transition(b.resource, computeRead, resourceCopySource)
		scalarCall(d.list, 15, next, 0, b.resource, 0, uintptr(keep))
	}
	b.Close()
	*b = RayBuffer{d, next, scalarCall(next, 11), size, capacity}
	return nil
}

// Upload replaces a word range starting at 'first'. Immutable mask and
// texture atlases append new records without restaging existing texels.
func (b *RayBuffer) Upload(d *Device, words []uint32, first int) (uintptr, error) {
	if !d.recording || first < 0 || first > len(words) || len(words) > math.MaxUint32/4 || first*4 > b.size {
		return 0, errors.New("invalid DXR atlas range")
	}
	if first == len(words) {
		return b.address, nil
	}
	n := (len(words) - first) * 4
	src := unsafe.Slice((*byte)(unsafe.Pointer(&words[first])), n)
	source, offset, err := d.stageRayData(src)
	if err != nil {
		return 0, err
	}
	if err := b.beginCopy(d, len(words)*4, first*4); err != nil {
		return 0, err
	}
	scalarCall(d.list, 15, b.resource, uintptr(first*4), source, offset, uintptr(n))
	d.transition(b.resource, resourceCopyDest, computeRead)
	return b.address, nil
}

// Large mask and texture atlases usually change only at load or on a
// camera cut. Retire their staging memory with this submission instead of
// permanently expanding the reusable per-frame upload pages.
func (d *Device) stageRayData(src []byte) (uintptr, uintptr, error) {
	if len(src) < 1<<20 {
		page, offset, err := d.stageRange(src)
		if err != nil {
			return 0, 0, err
		}
		return page.resource, uintptr(offset), nil
	}
	upload, err := d.buffer(len(src), heapUpload, resourceGenericRead)
	if err != nil {
		return 0, 0, err
	}
	dst, err := mapBuffer(upload, len(src), false)
	if err != nil {
		release(upload)
		return 0, 0, err
	}
	copy(dst, src)
	scalarCall(upload, 9, 0, 0)
	d.retire(upload)
	return upload, 0, nil
}

type RayMeshCopy struct {
	Mesh       *Mesh
	WordOffset int
}

func (b *RayBuffer) UploadMeshes(d *Device, words, keep int, changed []RayMeshCopy) (uintptr, error) {
	if len(changed) == 0 {
		return b.address, nil
	}
	for _, c := range changed {
		m := c.Mesh
		if m == nil || m.owner != d || m.buffer == 0 || c.WordOffset < 0 || words > math.MaxUint32/4 ||
			c.WordOffset+int(m.vertexCount)*int(unsafe.Sizeof(Vertex{})/4)+int(m.indexCount) > words {
			return 0, errors.New("invalid DXR mesh upload")
		}
	}
	if err := b.beginCopy(d, words*4, keep*4); err != nil {
		return 0, err
	}
	for _, c := range changed {
		m := c.Mesh
		size := uintptr(m.vertexCount)*unsafe.Sizeof(Vertex{}) + uintptr(m.indexCount)*4
		d.transition(m.buffer, meshRead, resourceCopySource)
		scalarCall(d.list, 15, b.resource, uintptr(c.WordOffset*4), m.buffer, 0, size)
		d.transition(m.buffer, resourceCopySource, meshRead)
	}
	d.transition(b.resource, resourceCopyDest, computeRead)
	return b.address, nil
}
