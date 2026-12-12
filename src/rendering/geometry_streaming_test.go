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
