package rendering

import (
	"testing"

	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func (s *rayAccel) bytes() uint64 {
	s.updateMemoryStats()
	return s.stats.Bytes
}

func TestRayCompactionBuildFlags(t *testing.T) {
	for _, tc := range []struct{ enabled, mutable, compact bool }{
		{true, false, true}, {true, true, false}, {false, false, false}, {false, true, false},
	} {
		b := rayBuild{blas: new(rayBLAS), mesh: MeshId{vertexCount: 3, indexCount: 3}, compact: tc.enabled, mutable: tc.mutable}
		info := b.info(0, new(vk.AccelerationStructureGeometryKHR))
		if (info.Flags&vc.BuildAccelerationStructureAllowCompactionBitKHR != 0) != tc.compact ||
			(info.Flags&vc.BuildAccelerationStructureAllowUpdateBitKHR != 0) != tc.mutable {
			t.Fatal(tc, info.Flags)
		}
	}
}

func TestRayCompactionRetirementOrder(t *testing.T) {
	c := rayWarmCache{limit: 1024, maxEntries: 4}
	var keys [4]rayMeshKey
	var entries [4]*rayBLAS
	for i := range keys {
		keys[i].mesh = new(Mesh)
		entries[i] = idleTestBLAS(256)
		if i != 0 {
			entries[i].compactSize = 128
		}
		if !c.keep(keys[i], entries[i]) {
			t.Fatal("failed to retain entry")
		}
	}
	if c.nextCompact != entries[1] {
		t.Fatal("incorrect first candidate")
	}
	// A camera return before the copy must cancel the candidate.
	if c.take(keys[1]) != entries[1] || c.nextCompact != entries[2] {
		t.Fatal("candidate lost on camera return")
	}
	c.take(keys[3])
	c.take(keys[2])
	if c.nextCompact != nil || c.bytes != 256 {
		t.Fatal("retained detached candidates")
	}
	if !c.keep(keys[1], entries[1]) || c.nextCompact != entries[1] {
		t.Fatal("did not reconsider a retired structure")
	}
	c.flush(nil)
	if c.bytes != 0 || c.nextCompact != nil {
		t.Fatal("pressure flush retained work")
	}
}

func TestRayCompactionInFlight(t *testing.T) {
	for _, evict := range []bool{false, true} {
		s := &rayAccel{}
		c := new(rayCompactSlot)
		s.frames[0].compaction = c
		s.warm.limit, s.warm.maxEntries = 1024, 8
		b := idleTestBLAS(256)
		k := rayMeshKey{mesh: new(Mesh)}
		c.count = 1
		c.copies[0] = rayCompactCopy{source: idleTestBLAS(512).structure, target: b}
		b.copying = &c.copies[0]
		s.warm.keep(k, b)
		if s.bytes() != 768 || c.bytes() != 512 {
			t.Fatal("source and destination must both count")
		}
		if evict {
			s.flushWarm(nil)
			if s.stats.WarmBytes != 0 || s.stats.CompactionBytes != 768 || s.stats.Bytes != 768 {
				t.Fatal("stale memory stats after pressure eviction", s.stats)
			}
			if !c.copies[0].discard || b.structure.backing.allocated == 0 || s.warm.bytes != 0 || s.bytes() != 768 {
				t.Fatal("eviction released a busy destination")
			}
		} else {
			s.cache = map[rayMeshKey]*rayBLAS{k: s.warm.take(k)}
			if s.bytes() != 768 || c.copies[0].discard {
				t.Fatal("lost an immediately reused destination")
			}
		}
		c.resolve(nil, nil)
		if c.count != 0 || c.bytes() != 0 || b.copying != nil || c.copies[0].target != nil {
			t.Fatal("fence did not release source")
		}
		want := uint64(256)
		if evict {
			want = 0
		}
		if s.bytes() != want || uint64(b.structure.backing.allocated) != want {
			t.Fatal("wrong live bytes", evict, s.bytes())
		}
		s.destroy(new(GPUDevice))
		if s.bytes() != 0 {
			t.Fatal("leaked compacted geometry at teardown")
		}
	}
}

func TestRayCompactionSkipsOversized(t *testing.T) {
	var s rayAccel
	s.warm.limit, s.warm.maxEntries = 64<<20, 2
	b := idleTestBLAS(16 << 20)
	b.compactSize = rayCompactBudget + 1
	k := rayMeshKey{mesh: new(Mesh)}
	if !s.warm.keep(k, b) {
		t.Fatal("failed to populate cache")
	}
	g := new(GPUDevice)
	// A nil device and command buffer would fail if we tried to allocate
	// or record anything for an oversized candidate.
	if _, err := s.build(g, nil, 0, nil); err != nil {
		t.Fatal(err)
	}
	if s.stats.BLASCompactions != 0 || s.stats.CompactionBytes != 0 ||
		s.stats.WarmBytes != 16<<20 || s.warm.nextCompact != nil || s.warm.take(k) != b {
		t.Fatal("oversized candidate was lost or repeatedly scheduled", s.stats)
	}
}

func BenchmarkRayCompactionIdle(b *testing.B) {
	var s rayAccel
	g := new(GPUDevice)
	s.warm.limit, s.warm.maxEntries = 256<<20, 512
	for range 512 {
		if !s.warm.keep(rayMeshKey{mesh: new(Mesh)}, idleTestBLAS(512<<10)) {
			b.Fatal("failed to fill cache")
		}
	}
	for i := range s.frames {
		s.frames[i].compaction = new(rayCompactSlot)
	}
	b.ReportAllocs()
	for b.Loop() {
		// Hold the cache at age zero to measure the full idle set.
		s.warm.frame = 0
		if _, err := s.build(g, nil, 0, nil); err != nil {
			b.Fatal(err)
		}
	}
	if s.stats.WarmBytes != 256<<20 {
		b.Fatal("lost idle geometry", s.stats)
	}
}
