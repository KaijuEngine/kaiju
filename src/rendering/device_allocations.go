package rendering

import (
	"sync"
	"unsafe"

	"kaijuengine.com/build"
)

// DeviceAllocations counts explicit Vulkan buffer and image memory on a
// debug logical device. Includes host-visible and staging allocations.
// Excludes driver-owned swapchain memory and dedicated ray tracing arenas.
// These are allocation requests, not physical memory residency.
type DeviceAllocations struct {
	Allocated   uint64 `json:"allocated"`
	Freed       uint64 `json:"freed"`
	BufferBytes uint64 `json:"bufferBytes"`
	ImageBytes  uint64 `json:"imageBytes"`
	PeakBytes   uint64 `json:"peakBytes"`
}

type deviceAllocation struct {
	bytes uint64
	image bool
}

type allocationTracker struct {
	mu     sync.Mutex
	live   map[uintptr]deviceAllocation
	totals DeviceAllocations
}

func (t *allocationTracker) add(handle unsafe.Pointer, size uint64, image bool) {
	if !build.Debug {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.live == nil {
		t.live = make(map[uintptr]deviceAllocation)
	}
	t.live[uintptr(handle)] = deviceAllocation{size, image}
	s := &t.totals
	s.Allocated++
	if image {
		s.ImageBytes += size
	} else {
		s.BufferBytes += size
	}
	s.PeakBytes = max(s.PeakBytes, s.BufferBytes+s.ImageBytes)
}

func (t *allocationTracker) remove(handle unsafe.Pointer) {
	if !build.Debug {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if a, ok := t.live[uintptr(handle)]; ok {
		delete(t.live, uintptr(handle))
		t.totals.Freed++
		if a.image {
			t.totals.ImageBytes -= a.bytes
		} else {
			t.totals.BufferBytes -= a.bytes
		}
	}
}

// Allocations returns zero counters outside debug builds.
func (g *GPULogicalDevice) Allocations() DeviceAllocations {
	t := &g.allocations
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.totals
}
