package rendering

import (
	"errors"
	"testing"
	"time"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type testGeometryArchive struct {
	assets.Database
	entries map[string][]byte
}

func (db testGeometryArchive) Read(key string) ([]byte, error) {
	if b, ok := db.entries[key]; ok {
		return b, nil
	}
	return nil, errors.New("missing page")
}

func (db testGeometryArchive) Exists(key string) bool {
	_, ok := db.entries[key]
	return ok
}

func TestArchivedGeometryPaging(t *testing.T) {
	for _, missing := range []bool{false, true} {
		a := selectionFixture(t).virtual
		db := testGeometryArchive{entries: make(map[string][]byte)}
		a.h.ArchiveEntries("arch", 0, a.vertices, func(k string, b []byte) {
			db.entries[k] = b
		})
		// Keep the detail page out of the archive until after the mesh opens.
		const key = ".vg/arch/0/0"
		page := db.entries[key]
		delete(db.entries, key)
		cache := NewMeshCache(nil, db)
		originalReads := 0
		m, err := cache.ArchivedGeometry("arch", func() ([]Vertex, []uint32, error) {
			originalReads++
			return a.vertices, a.indices, nil
		})
		if err != nil || m == nil || len(m.pendingIndexes) != 3 || m.virtual.h.Indices != nil {
			t.Fatalf("expected pinned roots only: %v", err)
		}
		if !missing {
			db.entries[key] = page
		}
		pool := geometryPool{settings: vg.DefaultSettings(), frame: 1, blocks: []*geometryBlock{
			{mapped: make([]byte, 1024), free: []geometrySpan{{0, 1024}}},
		}}
		s := geometryDrawState{models: []matrix.Mat4{matrix.Mat4Identity()}}
		p := geometryProjection{pixelScale: 10, ortho: true}
		draw := func() GeometryStats {
			return s.selectRanges(&pool, m.virtual, p, GeometryShaded, false)
		}
		if got := draw(); got.Triangles != 1 || got.PendingPages != 1 {
			t.Fatalf("cold draw: %+v", got)
		}
		pool.beginFrame(&GPUDevice{}, pool.settings)
		read := pool.reads[&m.virtual.pages[0]]
		if read == nil || draw().Triangles != 1 {
			t.Fatal("expected coarse draw during read")
		}
		select {
		case <-read.done:
		case <-time.After(5 * time.Second):
			t.Fatal("timed out reading detail")
		}
		pool.beginFrame(&GPUDevice{}, pool.settings)
		got := draw()
		if missing {
			if got.Triangles != 1 || !m.virtual.pages[0].failed || len(pool.queue) != 0 {
				t.Fatalf("failed read lost coverage or kept retrying: %+v", got)
			}
		} else if got.Triangles != 2 || got.ResidentPages != 2 || got.PendingPages != 0 {
			t.Fatalf("refined draw: %+v", got)
		}
		if originalReads != 0 || !m.virtual.ensureSource() || !m.virtual.ensureSource() || originalReads != 1 {
			t.Fatal("authored geometry should be loaded once, on demand")
		}
	}
}

func TestGeometryColdResetPreservesRoots(t *testing.T) {
	g := &GPUDevice{}
	p := &g.geometry
	p.settings = vg.DefaultSettings()
	p.frame = 42
	g.passes.shadowCache[0].frame = p.frame
	a := selectionFixture(t).virtual
	root := a.pages[1]
	state := geometryDrawState{models: []matrix.Mat4{matrix.Mat4Identity()}}
	p.request(a, 0, 1)
	// An older submitted slot also requested this refinement. Its feedback
	// must not cause an upload when the slot is reused after the reset.
	f := &p.compute.frames[1]
	f.words = make([]uint32, 0, 256)
	if !p.compute.pack(f, &state, a, geometryProjection{}, 1, 100, nil) {
		t.Fatal("pack failed")
	}
	f.words[f.words[18]+3] = floatWord(9)
	f.submitted = true
	other := geometryPage{block: &geometryBlock{}}
	p.resident = map[*geometryPage]struct{}{&other: {}}
	p.allocated, p.deviceLocalBytes = 1<<20, 1<<20
	g.RequestGeometryFlush()
	if !p.flushRequested || other.block == nil {
		t.Fatal("flush must be deferred until the frame boundary")
	}
	// Model the post-wait reset with no native buffers.
	p.resetDetail(g)
	if s := g.GeometryStreamingStats(); !s.Flushed || s.FlushedPages != 1 || s.EvictedPages != 0 {
		t.Fatalf("unexpected reset stats: %+v", s)
	}
	if other.block != nil || len(p.resident) != 0 || p.allocated != 0 || p.deviceLocalBytes != 0 ||
		g.passes.shadowCache[0].frame != 0 || a.pages[1] != root || p.evictions != 0 {
		t.Fatal("detail reset changed roots or retained cached geometry")
	}
	if p.flushRequested || len(p.queue) != 0 || len(p.requested) != 0 || len(f.feedback) != 0 || !f.submitted {
		t.Fatal("old requests survived reset or submission accounting was lost")
	}
	projection := geometryProjection{pixelScale: 10, ortho: true}
	got := state.selectRanges(p, a, projection, GeometryShaded, false)
	if got.Triangles != 1 || got.PendingPages != 1 || len(p.queue) != 1 {
		t.Fatalf("cold cut did not request fresh detail: %+v", got)
	}
	p.blocks = []*geometryBlock{{mapped: make([]byte, 1024), free: []geometrySpan{{0, 1024}}}}
	p.beginFrame(g, p.settings)
	got = state.selectRanges(p, a, projection, GeometryShaded, false)
	if got.Triangles != 2 || got.PendingPages != 0 || g.GeometryStreamingStats().Flushed {
		t.Fatalf("cold cut did not recover: %+v", got)
	}
}

func TestGeometryStreamingPressureCounters(t *testing.T) {
	g := &GPUDevice{}
	p := &g.geometry
	settings := vg.Settings{MemoryBudgetMiB: 1, UploadBudgetMiB: 1, PixelError: 1}
	p.frame, p.allocated = maxFramesInFlight, 1<<20
	block := &geometryBlock{mapped: make([]byte, p.allocated)}
	p.blocks = []*geometryBlock{block}
	old := &geometryPage{block: block, size: 1024, last: 1}
	tied := &geometryPage{block: block, size: 1024, offset: 1024, last: 1}
	recent := &geometryPage{block: block, size: p.allocated - 2048, offset: 2048, last: p.frame}
	p.resident = map[*geometryPage]struct{}{old: {}, tied: {}, recent: {}}
	a := selectionFixture(t).virtual
	p.request(a, 0, 1)
	p.beginFrame(g, settings)
	s := g.GeometryStreamingStats()
	if s.Frame != p.frame || s.Flushed || s.EvictedPages != 1 || s.UploadedPages != 1 ||
		s.UploadedBytes != a.pages[0].size || s.UploadedBytes <= 0 || s.ResidentPages != 3 || s.PoolBytes != p.allocated {
		t.Fatalf("unexpected pressure counters: %+v", s)
	}
	if old.block != nil || recent.block == nil || tied.block == nil || a.pages[0].offset != 0 {
		t.Fatal("failed to reuse the oldest safe low-address range")
	}
	c := &p.shadowPages
	if c.count != 2 || c.events[0].page != old || c.events[0].upload ||
		c.events[1].page != &a.pages[0] || !c.events[1].upload {
		t.Fatal("expected the evicted and newly uploaded virtual pages in the shadow change set")
	}
	p.beginFrame(g, settings)
	if c.count != 0 || c.events[0].page != nil {
		t.Fatal("retained shadow changes into the next frame")
	}
	if got := g.GeometryStreamingStats(); got != (GeometryStreamingStats{Frame: s.Frame + 1, ResidentPages: 3, PoolBytes: p.allocated}) {
		t.Fatalf("idle frame retained stale pressure counters: %+v", got)
	}
}
