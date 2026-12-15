package rendering

import (
	"testing"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
)

// Synthetic allocations have no native handles and never call Vulkan.
func TestRayRetirementLazy(t *testing.T) {
	device := vk.Device(unsafe.Pointer(new(byte)))
	var q rayRetirement
	defer q.destroy()
	if n := testing.AllocsPerRun(100, func() {
		q.buffer(device, &rayBuffer{})
		q.structure(nil, &rayStructure{backing: rayBuffer{allocated: 256}})
		q.buffer(device, &rayBuffer{allocated: rayRetirementLimit + 1})
		q.drain()
	}); n != 0 || q.worker != nil || q.bytes() != 0 {
		t.Fatal("unexpected work for empty, synthetic or oversized resources", n)
	}
	var direct *rayRetirement
	b := rayBuffer{allocated: 256}
	direct.buffer(device, &b)
	if b != (rayBuffer{}) || direct.bytes() != 0 {
		t.Fatal("teardown must release synchronously")
	}
}

func TestRayRetirementBackpressure(t *testing.T) {
	device := vk.Device(unsafe.Pointer(new(byte)))
	// Hold the worker until the queue is full to exercise both limits
	// deterministically, independently of goroutine scheduling.
	w := &rayRetirementWorker{jobs: make(chan rayStructure, 2), batches: make(chan int, 2), done: make(chan struct{})}
	q := rayRetirement{worker: w}
	a := rayStructure{backing: rayBuffer{allocated: rayRetirementLimit - 256}}
	b := rayBuffer{allocated: 256}
	q.structure(device, &a)
	large := rayBuffer{allocated: 257}
	q.buffer(device, &large)
	if a != (rayStructure{}) || large != (rayBuffer{}) || q.bytes() != rayRetirementLimit-256 || len(w.jobs) != 1 {
		t.Fatal("retired bytes exceeded budget or ownership not transferred")
	}
	q.buffer(device, &b)
	if b != (rayBuffer{}) || q.bytes() != rayRetirementLimit || len(w.jobs) != 2 {
		t.Fatal("exact fit should use remaining budget")
	}
	go w.run(device)
	q.drain()
	if q.bytes() != 0 || len(w.jobs) != 0 {
		t.Error("pressure drain left outstanding allocations")
	}
	q.destroy()

	// A full queue may still have room in its byte budget.
	w = &rayRetirementWorker{jobs: make(chan rayStructure, 1), batches: make(chan int, 1), done: make(chan struct{})}
	q.worker = w
	q.buffer(device, &rayBuffer{allocated: 512})
	overflow := rayStructure{backing: rayBuffer{allocated: 1024}}
	q.structure(device, &overflow)
	if overflow != (rayStructure{}) || q.bytes() != 512 || len(w.jobs) != 1 {
		t.Fatal("saturated queue did not fall back to inline release")
	}
	go w.run(device)
	q.destroy()
}

func TestRayRetirementSubmission(t *testing.T) {
	device := vk.Device(unsafe.Pointer(new(byte)))
	var r rayRenderer
	q := &r.accel.retirement
	defer q.destroy()
	q.buffer(device, &rayBuffer{allocated: 256})
	q.buffer(device, &rayBuffer{allocated: 512})
	w := q.worker
	if w.staged != 2 || len(w.jobs) != 2 || q.bytes() != 768 {
		t.Fatal("worker started freeing during command recording")
	}
	r.submitted(new(GPUDevice))
	w.active.Wait()
	if w.staged != 0 || q.bytes() != 0 || len(w.jobs) != 0 {
		t.Fatal("submission did not release both resources")
	}
	// A failed submission may leave a batch staged until teardown.
	q.buffer(device, &rayBuffer{allocated: 1024})
	q.destroy()
	if w.pending.Load() != 0 {
		t.Fatal("unsubmitted batch leaked storage")
	}
}

func TestRayRetirementLifecycle(t *testing.T) {
	device := vk.Device(unsafe.Pointer(new(byte)))
	var q rayRetirement
	defer q.destroy()
	for range 3 {
		for range 1024 {
			q.buffer(device, &rayBuffer{allocated: 1024})
			q.structure(device, &rayStructure{backing: rayBuffer{allocated: 4096}})
			q.submitted()
		}
		w := q.worker
		if w == nil {
			t.Fatal("failed to start worker")
		}
		q.destroy()
		select {
		case <-w.done:
		default:
			t.Fatal("destroy did not join worker")
		}
		if q.worker != nil || w.pending.Load() != 0 || len(w.jobs) != 0 {
			t.Fatal("teardown left pending resources")
		}
	}
}

func TestRayRetirementAccounting(t *testing.T) {
	// A completed GPU copy and a completed driver free are distinct events.
	// Run the worker only after observing the intermediate counters.
	device := vk.Device(unsafe.Pointer(new(byte)))
	w := &rayRetirementWorker{jobs: make(chan rayStructure, 8), batches: make(chan int, 8), done: make(chan struct{})}
	var s rayAccel
	s.retirement.worker = w
	f := &s.frames[0]
	c := new(rayCompactSlot)
	f.compaction = c
	b := idleTestBLAS(128)
	s.warm.limit, s.warm.maxEntries = 1024, 2
	s.warm.keep(rayMeshKey{mesh: new(Mesh)}, b)
	c.count = 1
	c.copies[0] = rayCompactCopy{source: idleTestBLAS(256).structure, target: b}
	b.copying = &c.copies[0]
	f.top.backing.allocated, f.input.allocated, f.scratch.allocated = 512, 64, 32
	s.updateMemoryStats()
	before := s.stats
	if before.Bytes != 992 || before.CompactionBytes != 256 || before.RetirementBytes != 0 {
		t.Fatal(before)
	}
	c.resolve(device, &s.retirement)
	f.retireIdleTop(device, &s.retirement)
	s.updateMemoryStats()
	if s.stats.Bytes != before.Bytes || s.stats.CompactionBytes != 0 || s.stats.RetirementBytes != 864 ||
		s.stats.WarmBytes != 128 || b.copying != nil || len(w.jobs) != 4 {
		t.Fatal("lost or duplicated storage during transfer", s.stats)
	}
	go w.run(device)
	defer s.destroy(new(GPUDevice))
	s.retirement.drain()
	s.updateMemoryStats()
	if s.stats.Bytes != 128 || s.stats.RetirementBytes != 0 || s.stats.WarmBytes != 128 {
		t.Fatal("unexpected storage after pressure drain", s.stats)
	}
}

func TestRayRetirementBuildBuffers(t *testing.T) {
	var s rayAccel
	g := new(GPUDevice)
	g.LogicalDevice.Handle = unsafe.Pointer(new(byte))
	defer s.destroy(g)
	f := &s.frames[0]
	f.staging.allocated, f.bottomScratch.allocated = 4096, 8192
	// A different slot may still be in flight.
	s.frames[1].staging.allocated = 512
	if top, err := s.build(g, nil, 0, nil); err != nil || top != nil {
		t.Fatal("empty slot recorded a build", top, err)
	}
	w := s.retirement.worker
	if f.staging != (rayBuffer{}) || f.bottomScratch != (rayBuffer{}) ||
		w == nil || w.staged != 2 || len(w.jobs) != 2 {
		t.Fatal("build inputs and scratch were not transferred together")
	}
	if s.stats.RetirementBytes != 4096+8192 || s.stats.Bytes != 4096+8192+512 {
		t.Fatal("incorrect allocation ownership during retirement", s.stats)
	}
	s.retirement.drain()
	s.updateMemoryStats()
	if s.stats.Bytes != 512 || s.stats.RetirementBytes != 0 || s.frames[1].staging.allocated != 512 {
		t.Fatal("retirement did not release exactly the cleared slot's buffers", s.stats)
	}
}

func TestRayRetirementLargeTopDefersCopies(t *testing.T) {
	g, s, items := cachedRayScene(1)
	g.LogicalDevice.Handle = unsafe.Pointer(new(byte))
	f := &s.frames[0]
	f.top.handle = nil // Drop the dummy handle before retirement.
	defer s.destroy(g)
	f.top.backing.allocated = rayCompactBudget
	f.previous = nil // The empty slot's grace visit already passed.
	s.warm.limit, s.warm.maxEntries = 4096, 2
	key := items[0].meshKey(0)
	b := s.cache[key]
	b.structure.backing.allocated, b.compactSize = 1024, 512
	if top, err := s.build(g, nil, 0, nil); err != nil || top != nil {
		t.Fatal("unexpected work retiring a large TLAS", top, err)
	}
	if f.top != (rayStructure{}) || s.stats.RetirementBytes != rayCompactBudget ||
		s.stats.WarmBytes != 1024 || s.stats.Bytes != rayCompactBudget+1024 ||
		s.stats.BLASCompactions != 0 || f.compaction != nil || s.warm.nextCompact != b || b.compactSize != 512 {
		t.Fatal("large TLAS retirement should leave the compact candidate untouched", s.stats)
	}
	// Return through normal scene collection before the worker runs. Stop
	// before the new TLAS would require a real device.
	s.beginSlot(1)
	if _, _, err := s.collect(g, 1, items, g.LogicalDevice.RayTracingLimits()); err != nil {
		t.Fatal(err)
	}
	s.updateMemoryStats()
	if s.stats.WarmHits != 1 || len(s.pending) != 0 || s.cache[key] != b ||
		s.warm.nextCompact != nil || s.stats.WarmBytes != 0 || s.stats.Bytes != rayCompactBudget+1024 {
		t.Fatal("early return did not reclaim the original BLAS", s.stats)
	}
	s.retirement.drain()
	s.updateMemoryStats()
	if s.stats.Bytes != 1024 || s.stats.RetirementBytes != 0 || b.structure.backing.allocated != 1024 {
		t.Fatal("retirement lost the reactivated BLAS", s.stats)
	}
}

func TestRayRetirementDefersCopies(t *testing.T) {
	var s rayAccel
	g := new(GPUDevice)
	defer s.destroy(g)
	s.warm.limit, s.warm.maxEntries = 1<<20, 512
	s.cache = make(map[rayMeshKey]*rayBLAS)
	var meshes [rayCompactCopies + 1]Mesh
	for i := range meshes {
		b := idleTestBLAS(1024)
		b.slots, b.compactSize = 1, 512
		s.cache[rayMeshKey{mesh: &meshes[i]}] = b
	}
	s.frames[0].previous = make([]vk.AccelerationStructureInstanceKHR, 1)
	// A newly empty view with a full batch should keep the originals
	// available without allocating any destinations on its first visit.
	if _, err := s.build(g, nil, 0, nil); err != nil || s.warm.nextCompact == nil || s.stats.BLASCompactions != 0 {
		t.Fatal("unexpected work on first empty visit", err, s.stats)
	}
	candidate := s.warm.nextCompact
	q := &s.retirement
	q.buffer(vk.Device(unsafe.Pointer(new(byte))), &rayBuffer{allocated: 1024})
	if _, err := s.build(g, nil, 0, nil); err != nil || s.warm.nextCompact != candidate ||
		candidate.compactSize != 512 || s.stats.RetirementBytes != 1024 {
		t.Fatal("pending frees must defer optional allocation without losing the candidate", err, s.stats)
	}
	q.drain()
	hit := false
	for i := range meshes {
		b := s.warm.take(rayMeshKey{mesh: &meshes[i]})
		if b == candidate && b.structure.backing.allocated == 1024 {
			hit = true
		}
	}
	if !hit {
		t.Fatal("early return lost deferred geometry")
	}
}

// Measure queue overhead only. Real release costs are driver-dependent.
func BenchmarkRayRetirementBatch(b *testing.B) {
	var q rayRetirement
	device := vk.Device(unsafe.Pointer(new(byte)))
	defer q.destroy()
	q.buffer(device, &rayBuffer{allocated: 1024})
	q.drain()
	b.ReportAllocs()
	for b.Loop() {
		for range rayCompactCopies {
			q.structure(device, &rayStructure{backing: rayBuffer{allocated: 1 << 20}})
		}
		q.drain()
	}
}
