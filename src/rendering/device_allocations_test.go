//go:build debug

package rendering

import (
	"testing"
	"unsafe"
)

func TestDeviceAllocations(t *testing.T) {
	var g GPULogicalDevice
	var keys [2]int
	a, b := unsafe.Pointer(&keys[0]), unsafe.Pointer(&keys[1])
	g.allocations.add(a, 16, false)
	g.allocations.add(b, 64, true)
	if got := g.Allocations(); got != (DeviceAllocations{Allocated: 2, BufferBytes: 16, ImageBytes: 64, PeakBytes: 80}) {
		t.Fatal(got)
	}
	g.allocations.remove(a)
	g.allocations.add(a, 8, true)
	g.allocations.remove(b)
	if got := g.Allocations(); got != (DeviceAllocations{Allocated: 3, Freed: 2, ImageBytes: 8, PeakBytes: 80}) {
		t.Fatal(got)
	}
	g.allocations.remove(a)
	if got := g.Allocations(); got.Freed != 3 || got.BufferBytes+got.ImageBytes != 0 {
		t.Fatal(got)
	}
}
