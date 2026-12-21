//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"unsafe"
)

type dxrPostbuild struct {
	address uintptr
	kind    uint32 // zero requests COMPACTED_SIZE
}

// Batch the optional size queries into one readback copy per frame. Each
// result belongs to a build, not an Acceleration, which can be moved, freed
// or rebuilt before its query retires. A zero result means no saving.
type dxrQueries struct {
	post  dxrBuffer
	slots [2]dxrQuerySlot
}

type dxrQuerySlot struct {
	readback uintptr
	pending  []*uint64
}

const dxrSizePending = ^uint64(0)

func (q *dxrQueries) close(d *Device) {
	d.retire(q.post.resource)
	for i := range q.slots {
		s := &q.slots[i]
		s.finish(nil)
		d.retire(s.readback)
	}
}

func (d *Device) requestCompaction(a *Acceleration) uintptr {
	if d.dxr.queries == nil {
		d.dxr.queries = new(dxrQueries)
	}
	q := d.dxr.queries
	s := &q.slots[d.current]
	if len(s.pending) >= dxrAllocation/8 {
		return 0
	}
	if q.post.ensure(d, dxrAllocation, 0) != nil {
		return 0
	}
	if s.readback == 0 {
		r, err := d.buffer(dxrAllocation, heapReadback, resourceCopyDest)
		if err != nil {
			return 0
		}
		s.readback = r
	}
	addr := q.post.address + uintptr(len(s.pending))*8
	a.compact = new(uint64)
	*a.compact = dxrSizePending
	s.pending = append(s.pending, a.compact)
	return addr
}

func (d *Device) copyDXRSizes() {
	q := d.dxr.queries
	if q == nil {
		return
	}
	s := &q.slots[d.current]
	if len(s.pending) == 0 {
		return
	}
	d.transition(q.post.resource, uavState, resourceCopySource)
	scalarCall(d.list, 15, s.readback, 0, q.post.resource, 0, uintptr(len(s.pending))*8)
	d.transition(q.post.resource, resourceCopySource, uavState)
}

func (s *dxrQuerySlot) finish(sizes []uint64) {
	for i, result := range s.pending {
		*result = 0
		if i < len(sizes) {
			*result = sizes[i]
		}
	}
	clear(s.pending)
	s.pending = s.pending[:0]
}

// Begin has already reclaimed the slot's allocator and waited for its fence.
func (d *Device) resolveDXRSizes() {
	q := d.dxr.queries
	if q == nil {
		return
	}
	s := &q.slots[d.current]
	if len(s.pending) == 0 {
		return
	}
	data, err := mapBuffer(s.readback, 8*len(s.pending), true)
	if err != nil {
		s.finish(nil)
		return
	}
	s.finish(unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(data))), len(s.pending)))
	scalarCall(s.readback, 9, 0, 0)
}

// CompactBLAS only copies when it saves a committed allocation page. Call
// before packing TLAS records, since a successful copy changes the address.
// No CPU wait is required. The old storage retires on the submission fence.
func (d *Device) CompactBLAS(a *Acceleration) (bool, error) {
	if !d.validBuild(a) || a.owner == nil {
		return false, errors.New("invalid DXR compaction")
	}
	if a.compact == nil || *a.compact == dxrSizePending {
		return false, nil
	}
	n := *a.compact
	a.compact = nil
	if n == 0 || n >= a.Bytes() || dxrAligned(n) >= a.Bytes() {
		return false, nil
	}
	var dst dxrBuffer
	if err := dst.ensure(d, n, dxrASState); err != nil {
		return false, err
	}
	scalarCall(d.dxr.list, 74, dst.address, a.Address(), 1)
	d.dxrBarrier()
	d.retire(a.storage.resource)
	a.storage = dst
	return true, nil
}
