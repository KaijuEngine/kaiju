package virtual_geometry_test

import (
	"bytes"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/rendering/virtual_geometry/fixture"
)

// Adapted from Adventure's TestMissingSharedRefinement. Under every
// residency mask, either both coarse patches or the entire fine group draw.
func TestMissingSharedRefinement(t *testing.T) {
	h := vg.Hierarchy{Groups: []vg.Group{
		{Clusters: []vg.Cluster{{Refined: -1, Count: 3}}},
		{Depth: 1, Clusters: []vg.Cluster{{Refined: 0, First: 3, Count: 3}}},
		{Depth: 1, Clusters: []vg.Cluster{{Refined: 0, First: 6, Count: 3}}},
		{Depth: 2, Clusters: []vg.Cluster{{Refined: 1, First: 9, Count: 3}, {Refined: 2, First: 12, Count: 3}}},
	}, Indices: make([]uint32, 15)}
	if err := h.Validate(1); err != nil {
		t.Fatal(err)
	}
	for mask := 0; mask < 8; mask++ {
		var seen [4]int
		var evaluated [4]bool
		h.Cut(make([]bool, 4), func(i int) bool { evaluated[i] = true; return true },
			func(i int) bool { return i == 3 || (1<<i)&mask != 0 }, func(int) {}, func(i, j int) { seen[i]++ })
		if evaluated != ([4]bool{mask&6 == 6, true, true, false}) {
			t.Fatalf("mask %03b evaluated %v", mask, evaluated)
		}
		if mask == 7 {
			if seen != ([4]int{1, 0, 0, 0}) {
				t.Fatal(mask, seen)
			}
		} else if seen[0] != 0 || seen[1]+seen[2]+seen[3] != 2 {
			t.Fatal(mask, seen)
		}
	}
}

func TestInvalidHierarchy(t *testing.T) {
	for _, mutate := range []func(*vg.Hierarchy){
		func(h *vg.Hierarchy) { h.Groups[0].Radius = -1 },
		func(h *vg.Hierarchy) { h.Groups[0].Center = matrix.Vec3NaN() },
		func(h *vg.Hierarchy) { h.Groups[0].Clusters[0].First = 1 },
		func(h *vg.Hierarchy) { h.Groups[0].Clusters[0].Count = 2 },
		func(h *vg.Hierarchy) { h.Groups[0].Clusters[0].Refined = 0 },
		func(h *vg.Hierarchy) { h.Groups[0].Clusters[0].Refined = -2 },
		func(h *vg.Hierarchy) { h.Groups[1].Depth = 0 },
		func(h *vg.Hierarchy) { h.Groups[1].Error = 0 },
		func(h *vg.Hierarchy) { h.Indices[0] = 3 },
		func(h *vg.Hierarchy) { h.Indices = h.Indices[:5] },
	} {
		h := vg.Hierarchy{Groups: []vg.Group{
			{Error: 1, Clusters: []vg.Cluster{{Refined: -1, Count: 3}}},
			{Error: 2, Depth: 1, Clusters: []vg.Cluster{{Refined: 0, First: 3, Count: 3}}},
		}, Indices: []uint32{0, 1, 2, 0, 1, 2}}
		if err := h.Validate(3); err != nil {
			t.Fatal(err)
		}
		mutate(&h)
		if h.Validate(3) == nil {
			t.Fatalf("accepted invalid hierarchy %+v", h)
		}
	}
}

func TestInvalidSource(t *testing.T) {
	verts := make([]vg.Vertex, 3)
	for _, idx := range [][]uint32{nil, {1, 2}, {0, 1, 3}} {
		if _, err := vg.Build(verts, idx, nil); err == nil {
			t.Fatalf("accepted invalid indices %v", idx)
		}
	}
	verts[2].Position = matrix.Vec3NaN()
	if _, err := vg.Build(verts, []uint32{0, 1, 2}, nil); err == nil {
		t.Fatal("accepted nonfinite vertex")
	}
}

// Adapted from Adventure's TestCookedCliff. Every original triangle should
// survive the finest cut with exactly the original index order and multiplicity.
func TestArchHierarchy(t *testing.T) {
	verts, idx := fixture.Arch(96, 0)
	original := slices.Clone(idx)
	lock := uint32(29*97 + 43)
	locked := map[matrix.Vec3]bool{verts[lock].Position: true}
	h, err := vg.Build(verts, idx, locked)
	if err != nil {
		t.Fatal(err)
	}
	again, err := vg.Build(verts, idx, locked)
	if err != nil || !bytes.Equal(h.Encode(), again.Encode()) || !slices.Equal(idx, original) {
		t.Fatal("non-deterministic or destructive cook", err)
	}
	source := make(map[[3]uint32]int)
	for i := 0; i < len(idx); i += 3 {
		source[[3]uint32(idx[i:i+3])]++
	}
	for _, g := range h.Groups {
		for _, c := range g.Clusters {
			unique := map[uint32]bool{}
			for _, id := range h.Indices[c.First : c.First+c.Count] {
				unique[id] = true
				if verts[id].Position.Distance(g.Center) > g.Radius+matrix.Tiny {
					t.Fatalf("vertex outside group ball %v", id)
				}
			}
			if len(unique) > vg.MaxClusterVertices {
				t.Fatal("cluster too large", len(unique))
			}
		}
	}
	for mask := 0; mask <= 8; mask++ {
		cut := selection(h, mask)
		if mask == 0 && len(cut) >= len(idx)/2 {
			t.Fatalf("only reduced %d to %d", len(idx)/3, len(cut)/3)
		}
		if !slices.Contains(cut, lock) {
			t.Fatalf("lost locked vertex at mask %d", mask)
		}
		if mask == 8 {
			for i := 0; i < len(cut); i += 3 {
				source[[3]uint32(cut[i:i+3])]--
			}
			for tri, n := range source {
				if n != 0 {
					t.Fatalf("changed source triangle %v by %d", tri, n)
				}
			}
		}
	}
}

// The two halves have distinct materials, and duplicate positions with
// different UVs along their seams. Test for cracks and overlaps under
// independent, partial residency in each section.
func TestMixedCutsRemainClosed(t *testing.T) {
	type section struct {
		verts []vg.Vertex
		h     *vg.Hierarchy
	}
	var parts [2]section
	for i := range parts {
		v, idx := fixture.Arch(128, i)
		h, err := vg.Build(v, idx, nil)
		if err != nil {
			t.Fatal(err)
		}
		parts[i] = section{v, h}
	}
	type edge [2]matrix.Vec3
	for mask := 0; mask <= 8; mask++ {
		edges := make(map[edge]int)
		for i, part := range parts {
			cut := selection(part.h, (mask+i*5)%9)
			for j := 0; j < len(cut); j += 3 {
				for k := range 3 {
					a, b := part.verts[cut[j+k]].Position, part.verts[cut[j+(k+1)%3]].Position
					edges[edge{a, b}]++
				}
			}
		}
		for e, n := range edges {
			if n != 1 || e[0] == e[1] || edges[edge{e[1], e[0]}] != 1 {
				t.Fatalf("mask %d: non-manifold edge %v", mask, e)
			}
		}
	}
}

func selection(h *vg.Hierarchy, mask int) []uint32 {
	var out []uint32
	h.Cut(make([]bool, len(h.Groups)), func(int) bool { return mask > 0 },
		func(i int) bool { return h.Root(i) || (i*7+3)%8 < mask }, func(int) {}, func(i, j int) {
			c := h.Groups[i].Clusters[j]
			out = append(out, h.Indices[c.First:c.First+c.Count]...)
		})
	return out
}

// Every other vertex is a removable peak over a locked plane. The exact
// surface deviation after removing the peaks is their height. This catches
// accidental use of squared quadric cost or edge length as projected error.
func TestKnownSurfaceError(t *testing.T) {
	const side = 9
	for _, height := range []matrix.Float{0, .125} {
		var verts []vg.Vertex
		var indices []uint32
		locked := make(map[matrix.Vec3]bool)
		for z := range side {
			for x := range side {
				p := matrix.Vec3{matrix.Float(x), 0, matrix.Float(z)}
				if x%2 == 1 && z%2 == 1 {
					p[1] = height
				} else {
					locked[p] = true
				}
				i := uint32(len(verts))
				verts = append(verts, vg.Vertex{Position: p})
				if x+1 < side && z+1 < side {
					indices = append(indices, i, i+side, i+1, i+1, i+side, i+side+1)
				}
			}
		}
		h, err := vg.Build(verts, indices, locked)
		if err != nil {
			t.Fatal(err)
		}
		if len(h.Groups) < 2 || matrix.Abs(h.Groups[0].Error-height) > matrix.Tiny {
			t.Fatalf("expected peak height %f, got %f", height, h.Groups[0].Error)
		}
		cut := selection(h, 0)
		if len(cut) != 96*3 {
			t.Fatalf("expected all 16 peaks removed, got %d triangles", len(cut)/3)
		}
		for _, v := range cut {
			if verts[v].Position[1] != 0 {
				t.Fatal("coarse surface retained a peak")
			}
		}
	}
}

func BenchmarkArch(b *testing.B) {
	for _, size := range []struct {
		name  string
		cells int
	}{{"32K", 128}, {"2M", 1024}} {
		b.Run(size.name, func(b *testing.B) {
			v0, i0 := fixture.Arch(size.cells, 0)
			v1, i1 := fixture.Arch(size.cells, 1)
			b.ReportAllocs()
			for b.Loop() {
				if _, err := vg.Build(v0, i0, nil); err != nil {
					b.Fatal(err)
				}
				if _, err := vg.Build(v1, i1, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
