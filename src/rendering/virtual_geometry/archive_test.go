package virtual_geometry_test

import (
	"encoding/binary"
	"reflect"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/rendering/virtual_geometry/fixture"
)

type indexedDB struct {
	assets.Database
	files map[string][]byte
}

func (d indexedDB) AssetSize(key string) (int, bool) {
	data, ok := d.files[key]
	return len(data), ok
}

func TestArchivePages(t *testing.T) {
	const ref = "arch#mesh=left"
	verts, indices := fixture.Arch(64, 0)
	h, err := vg.Build(verts, indices, nil)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	h.ArchiveEntries(ref, 1, verts, func(key string, b []byte) { files[key] = b })
	db := assets.NewMockDB(files)
	if m, err := vg.OpenArchiveMesh(db, "unknown"); err != nil || m != nil {
		t.Fatal(m, err)
	}
	// Opening metadata and reading roots must work even when a detail
	// page is missing. A missing page cannot cause a fallback source read.
	const pageKey = ".vg/arch/1/0"
	first := files[pageKey]
	delete(files, pageKey)
	m, err := vg.OpenArchiveMesh(indexedDB{db, files}, ref)
	if err != nil || m == nil {
		t.Fatal(err)
	}
	// The archive stores IEEE binary32 values in both precision builds.
	round := func(data []matrix.Float) {
		for i, x := range data {
			data[i] = matrix.Float(float32(x))
		}
	}
	for i := range h.Groups {
		g := &h.Groups[i]
		round(g.Center[:])
		g.Radius, g.Error = matrix.Float(float32(g.Radius)), matrix.Float(float32(g.Error))
	}
	for i := range verts {
		v := &verts[i]
		round(v.Position[:])
		round(v.Normal[:])
		round(v.Tangent[:])
		round(v.UV0[:])
	}
	if m.SourceTriangles != len(indices)/3 || m.Hierarchy.Indices != nil || !reflect.DeepEqual(m.Hierarchy.Groups, h.Groups) {
		t.Fatal("archive metadata changed")
	}
	if _, _, ok := m.PageCounts(0); ok {
		t.Fatal("missing page reported a valid size")
	}
	if _, _, err := m.ReadPage(0); err == nil {
		t.Fatal("accepted missing detail page")
	}
	for i := range h.Groups {
		if m.Hierarchy.Root(i) != h.Root(i) {
			t.Fatal("incorrect parent links")
		}
		if h.Root(i) {
			if _, _, err := m.ReadPage(i); err != nil {
				t.Fatal(err)
			}
		}
	}
	files[pageKey] = first
	scratch := make([]vg.Vertex, vg.ClustersPerGroup*vg.MaxClusterTriangles*3)
	idxScratch := make([]uint32, len(scratch))
	for i, g := range h.Groups {
		v, idx, err := m.ReadPage(i)
		if err != nil {
			t.Fatal(err)
		}
		if nv, ni, ok := m.PageCounts(i); !ok || nv != len(v) || ni != len(idx) {
			t.Fatalf("page %d size mismatch (%d, %d, %t)", i, nv, ni, ok)
		}
		scratch[0].JointWeights[0] = 1
		reused, local, err := m.ReadPageInto(i, scratch[:0], idxScratch[:0])
		if err != nil || &reused[0] != &scratch[0] || &local[0] != &idxScratch[0] ||
			!reflect.DeepEqual(reused, v) || !reflect.DeepEqual(local, idx) {
			t.Fatalf("page %d failed scratch decode: %v", i, err)
		}
		for j, n := range idx {
			source := h.Indices[int(g.Clusters[0].First)+j]
			if v[n] != verts[source] {
				t.Fatalf("page %d, index %d: wrong vertex", i, j)
			}
		}
	}
	for _, index := range []int{-1, len(h.Groups)} {
		if _, _, err := m.ReadPage(index); err == nil {
			t.Fatal("accepted invalid page")
		}
	}
	files[pageKey] = first[:len(first)-1]
	if _, _, err := m.ReadPage(0); err == nil {
		t.Fatal("accepted truncated page")
	}
	files[pageKey] = first
	binary.LittleEndian.PutUint16(first[len(first)-2:], 0xffff)
	if _, _, err := m.ReadPage(0); err == nil {
		t.Fatal("accepted invalid local index")
	}
	meta := files[vg.ArchiveMeshKey(ref)]
	meta[len(meta)-1] ^= 1
	if _, err := vg.OpenArchiveMesh(db, ref); err == nil {
		t.Fatal("accepted corrupt metadata")
	}
}
