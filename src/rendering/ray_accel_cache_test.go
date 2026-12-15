package rendering

import (
	"runtime"
	"testing"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
)

func idleTestBLAS(bytes uint64) *rayBLAS {
	b := &rayBLAS{built: true}
	b.structure.backing.allocated = vk.DeviceSize(bytes)
	return b
}

func TestRayWarmBudget(t *testing.T) {
	var c rayWarmCache
	for _, tc := range []struct {
		mb          uint64
		allocations uint32
		wantMB      uint64
		entries     int
	}{
		{0, 0, 0, 0},
		{768, 512, 16, 64},
		{6144, 2048, 128, 256},
		{16384, 65536, 256, 512},
	} {
		c.setBudget(tc.mb<<20, tc.allocations)
		if c.limit != tc.wantMB<<20 || c.maxEntries != tc.entries {
			t.Fatal(tc, c.limit, c.maxEntries)
		}
	}
}

func TestRayWarmReloadIdentity(t *testing.T) {
	g := &GPUDevice{rays: &rayRenderer{}}
	cache := NewMeshCache(g, nil)
	mesh := &Mesh{geometryRevision: 42}
	key := (&rayInstance{mesh: mesh}).meshKey(0)
	cache.refresh = map[*Mesh]*Mesh{mesh: {}}
	cache.ProcessPending()
	next := (&rayInstance{mesh: mesh}).meshKey(0)
	if key.mesh != next.mesh || key.idleKey() == next.idleKey() || next.revision != 43 {
		t.Fatal("in-place reload could reuse stale geometry")
	}
}

func TestRayWarmEligibility(t *testing.T) {
	_, s, items := cachedRayScene(1)
	s.warm.limit, s.warm.maxEntries = 512, 4
	k := items[0].meshKey(0)
	b := s.cache[k]
	b.structure.backing.allocated = 512
	s.retire(nil)
	if s.warm.bytes != 0 || len(s.cache) != 1 {
		t.Fatal("retained a structure still referenced by a frame")
	}
	s.beginSlot(0)
	s.retire(nil)
	if s.stats.WarmBytes != 512 || s.bytes() != 512 || len(s.cache) != 0 {
		t.Fatal("incorrect idle ownership or accounting", s.stats)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*rayMeshKey)
	}{
		{"slot", func(key *rayMeshKey) { key.slot = 1 }},
		{"masked", func(key *rayMeshKey) { key.masked = true }},
		{"vertices", func(key *rayMeshKey) { key.vertices = vk.Buffer(unsafe.Pointer(new(int))) }},
		{"indices", func(key *rayMeshKey) { key.indices = vk.Buffer(unsafe.Pointer(new(int))) }},
		{"revision", func(key *rayMeshKey) { key.revision++ }},
		{"identity", func(key *rayMeshKey) { key.mesh = new(Mesh) }},
	} {
		other := k
		tc.mutate(&other)
		if s.warm.take(other) != nil {
			t.Error("invalid reuse", tc.name)
		}
	}
	if s.warm.take(k) != b || s.warm.bytes != 0 || s.warm.newest != nil || s.warm.oldest != nil {
		t.Fatal("missing hit or orphaned entry")
	}
	b.built = false
	if s.warm.keep(k, b) {
		t.Fatal("unfinished BLAS")
	}
	b.built = true
	k.slot = 1
	if s.warm.keep(k, b) {
		t.Fatal("mutable geometry")
	}
	k.slot = 0
	if s.warm.keep(k, idleTestBLAS(513)) {
		t.Fatal("oversized entry")
	}
	k.mesh.geometryRevision++
	if s.warm.keep(k, b) {
		t.Fatal("stale mesh revision")
	}
}

func TestRayWarmEviction(t *testing.T) {
	c := rayWarmCache{limit: 100, maxEntries: 3}
	var keys [5]rayMeshKey
	var entries [5]*rayBLAS
	for i := range keys {
		keys[i].mesh = new(Mesh)
		entries[i] = idleTestBLAS(20)
	}
	for i := range 4 {
		c.frame++
		if !c.keep(keys[i], entries[i]) {
			t.Fatal(i)
		}
		c.trim(nil)
	}
	if c.oldest != entries[1] || c.bytes != 60 || c.take(keys[0]) != nil {
		t.Fatal("entry limit")
	}
	if c.take(keys[2]) != entries[2] || c.oldest.newer != c.newest || c.newest.older != c.oldest {
		t.Fatal("middle removal")
	}
	c.frame++
	c.keep(keys[2], entries[2])
	c.limit = 40
	c.trim(nil)
	if c.oldest != entries[3] || c.newest != entries[2] || c.bytes != 40 {
		t.Fatal("byte limit or recency order")
	}
	c.frame += rayWarmLifetime - 1
	c.trim(nil)
	if c.oldest != entries[2] || c.bytes != 20 {
		t.Fatal("expired a recently reused structure")
	}
	c.frame++
	c.trim(nil)
	if c.oldest != nil || c.newest != nil || c.bytes != 0 || len(c.entries) != 0 {
		t.Fatal("expired BLAS still present")
	}
	c.keep(keys[4], entries[4])
	c.flush(nil)
	if len(c.entries) != 0 || c.bytes != 0 {
		t.Fatal("pressure flush")
	}
	runtime.KeepAlive(keys)
}

func TestRayWarmCacheRoundTrip(t *testing.T) {
	g, s, items := cachedRayScene(3)
	k := items[0].meshKey(0)
	s.cache[k].structure.backing.allocated = 256
	s.warm.limit, s.warm.maxEntries = 512, 4
	revisit := func() {
		s.beginSlot(0)
		s.retire(nil)
		for range 40 {
			s.beginSlot(0)
			s.retire(nil)
		}
		s.beginSlot(0)
		if _, _, err := s.collect(g, 0, items, g.LogicalDevice.RayTracingLimits()); err != nil {
			t.Fatal(err)
		}
		s.retire(nil)
		if len(s.pending) != 0 || s.stats.WarmHits != 1 || s.stats.BLASCount != 1 || s.stats.WarmBytes != 0 || s.bytes() != 256 {
			t.Fatal(s.stats)
		}
	}
	if allocs := testing.AllocsPerRun(100, revisit); allocs != 0 {
		t.Fatal("steady-state cut allocated", allocs)
	}
	s.frames[0].top.handle = nil // cachedRayScene uses a dummy TLAS.
	s.destroy(g)
	if s.bytes() != 0 || s.warm.entries != nil || s.cache != nil {
		t.Fatal("retained data after device teardown")
	}
}

func BenchmarkRayWarmRevisit(b *testing.B) {
	c := rayWarmCache{limit: 256 << 20, maxEntries: 512}
	var keys [158]rayMeshKey
	var entries [158]*rayBLAS
	for i := range keys {
		keys[i].mesh = new(Mesh)
		entries[i] = idleTestBLAS(768 << 10)
		c.keep(keys[i], entries[i])
	}
	b.ReportAllocs()
	for b.Loop() {
		c.frame++
		for i, k := range keys {
			if c.take(k) != entries[i] {
				b.Fatal("missing warm BLAS")
			}
		}
		for i, k := range keys {
			c.keep(k, entries[i])
		}
		c.trim(nil)
	}
}
