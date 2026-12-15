package rendering

import (
	"runtime"
	"testing"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
)

// Simulate occupied slots without Vulkan handles. The real driver test also
// records a returning scene after its slot's TLAS has been destroyed.
func TestRayIdleTopSlotRetirement(t *testing.T) {
	var s rayAccel
	device := new(GPUDevice)
	for i := range 2 {
		f := &s.frames[i]
		f.top.backing.allocated = 4096
		f.input.allocated = 1024
		f.scratch.allocated = 2048
		f.previous = make([]vk.AccelerationStructureInstanceKHR, 1, 8)
	}
	const slotBytes = 4096 + 1024 + 2048
	const warmBytes = 512
	mesh := new(Mesh)
	s.warm.setBudget(1<<30, 512)
	if !s.warm.keep(rayMeshKey{mesh: mesh}, idleTestBLAS(warmBytes)) {
		t.Fatal("failed to seed warm BLAS")
	}
	empty := func(slot, occupied int) {
		t.Helper()
		top, err := s.build(device, nil, slot, nil)
		if err != nil || top != nil || s.stats.TLASBuilds != 0 || s.stats.BLASBuilds != 0 {
			t.Fatal("unexpected empty build", top, err, s.stats)
		}
		if s.stats.WarmBytes != warmBytes || s.stats.Bytes != uint64(occupied*slotBytes+warmBytes) {
			t.Fatal("wrong retained bytes", slot, occupied, s.stats)
		}
		f := &s.frames[slot]
		if len(f.previous) != 0 || cap(f.previous) != 8 || f.canRefit(f.previous[:1]) {
			t.Fatal("stale TLAS history or lost instance capacity")
		}
	}
	empty(0, 2)
	// An intervening populated frame restarts the grace period.
	s.frames[0].previous = s.frames[0].previous[:1]
	empty(0, 2)
	empty(0, 1)
	if f := &s.frames[0]; f.top != (rayStructure{}) || f.input != (rayBuffer{}) || f.scratch != (rayBuffer{}) {
		t.Fatal("retained empty TLAS buffers")
	}
	if len(s.frames[1].previous) == 0 || s.frames[1].top.backing.allocated == 0 {
		t.Fatal("retired a different slot before its fence")
	}
	empty(0, 1)
	empty(1, 1)
	empty(1, 0)
	empty(0, 0)
	runtime.KeepAlive(mesh)
}

func TestRayIdleTopSeparateBuildBuffers(t *testing.T) {
	g := new(GPUDevice)
	g.LogicalDevice.Handle = unsafe.Pointer(new(byte))
	var s rayAccel
	defer s.destroy(g)
	const top = rayCompactBudget
	const input, scratch = 5 << 20, 6 << 20
	f := &s.frames[0]
	f.top.backing.allocated, f.input.allocated, f.scratch.allocated = top, input, scratch
	f.previous = make([]vk.AccelerationStructureInstanceKHR, 1, 8)
	s.frames[1].input.allocated = 256
	empty := func() {
		t.Helper()
		if handle, err := s.build(g, nil, 0, nil); handle != nil || err != nil {
			t.Fatalf("empty build returned %v, %v", handle, err)
		}
	}
	empty()
	if f.top.backing.allocated != top || f.input != (rayBuffer{}) || f.scratch != (rayBuffer{}) ||
		s.stats.RetirementBytes != input+scratch || s.stats.Bytes != top+input+scratch+256 {
		t.Fatal("first visit did not isolate the build buffers", s.stats)
	}
	if f.canRefit(f.previous[:1]) || len(f.previous) != 0 || cap(f.previous) != 8 {
		t.Fatal("return could bypass build buffer allocation, or lost CPU capacity")
	}
	s.retirement.drain()
	if s.bytes() != top+256 {
		t.Fatal("first batch released another slot or retained detached storage")
	}
	empty()
	if f.top != (rayStructure{}) || s.stats.RetirementBytes != top || s.stats.Bytes != top+256 {
		t.Fatal("second visit did not retire the TLAS", s.stats)
	}
	s.retirement.drain()
	empty()
	if s.stats.Bytes != 256 || s.stats.RetirementBytes != 0 || s.frames[1].input.allocated != 256 {
		t.Fatal("repeated visit touched the wrong slot or retained memory", s.stats)
	}
}

func TestRayIdleTopSteadyState(t *testing.T) {
	var s rayAccel
	device := new(GPUDevice)
	if n := testing.AllocsPerRun(100, func() {
		if top, err := s.build(device, nil, 0, nil); err != nil || top != nil {
			t.Fatal(top, err)
		}
	}); n != 0 || s.bytes() != 0 {
		t.Fatal("idle resources", n, s.bytes())
	}
}

func BenchmarkRayIdleTop(b *testing.B) {
	var s rayAccel
	device := new(GPUDevice)
	b.ReportAllocs()
	for b.Loop() {
		if top, err := s.build(device, nil, 0, nil); err != nil || top != nil {
			b.Fatal(top, err)
		}
	}
}
