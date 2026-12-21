//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"unsafe"
)

const queryTimestamp = 2 // D3D12_QUERY_TYPE_TIMESTAMP

// Timer partitions a single query heap and readback by flight slot. Read
// after Begin has retired that slot. Recording never waits for a sample.
type Timer struct {
	heap, buffer uintptr
	ticks        []uint64
	stride       int
	Frequency    uint64
}

func (d *Device) NewTimer(pairs int) (*Timer, error) {
	if pairs <= 0 || pairs > (1<<30)/len(d.slots) {
		return nil, errors.New("d3d12: invalid timestamp count")
	}
	t := &Timer{stride: 2 * pairs}
	if err := check(call(d.queue, 16, uintptr(unsafe.Pointer(&t.Frequency))), "GetTimestampFrequency"); err != nil {
		return nil, err
	}
	if t.Frequency == 0 {
		return nil, errors.New("d3d12: no timestamp frequency")
	}
	count := t.stride * len(d.slots)
	desc := [3]uint32{1, uint32(count), 0} // D3D12_QUERY_HEAP_TYPE_TIMESTAMP
	iid := guid("0d9658ae-ed45-469e-a61d-970ec583cab4")
	if err := check(call(d.device, 39, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&t.heap))), "CreateQueryHeap"); err != nil {
		return nil, err
	}
	var err error
	t.buffer, err = d.buffer(count*8, heapReadback, resourceCopyDest)
	if err != nil {
		t.Close()
		return nil, err
	}
	mapped, err := mapBuffer(t.buffer, count*8, true)
	if err != nil {
		t.Close()
		return nil, err
	}
	t.ticks = unsafe.Slice((*uint64)(unsafe.Pointer(&mapped[0])), count)
	return t, nil
}

func (t *Timer) Stamp(d *Device, index int) {
	scalarCall(d.list, 53, t.heap, queryTimestamp, uintptr(d.FrameSlot()*t.stride+index))
}

func (t *Timer) Resolve(d *Device, count int) {
	base := uintptr(d.FrameSlot() * t.stride)
	scalarCall(d.list, 54, t.heap, queryTimestamp, base, uintptr(count), t.buffer, base*8)
}

func (t *Timer) Read(d *Device, dst []uint64) {
	base := d.FrameSlot() * t.stride
	copy(dst, t.ticks[base:base+t.stride])
}

// Close after the queue is idle.
func (t *Timer) Close() {
	if t == nil {
		return
	}
	if t.ticks != nil {
		scalarCall(t.buffer, 9, 0, 0)
	}
	release(t.buffer)
	release(t.heap)
	*t = Timer{}
}
