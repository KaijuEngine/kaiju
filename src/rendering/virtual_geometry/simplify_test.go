package virtual_geometry

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Exercise the small-mesh cases from meshoptimizer's demo/tests.cpp
// directly, below the hierarchy builder's minimum triangle threshold.
func simplifyFixture(t *testing.T, verts []Vertex, indices []uint32) []uint32 {
	t.Helper()
	b := builder{verts: verts, remap: make([]uint32, len(verts)), fixed: make([]bool, len(verts))}
	if err := b.prepare(nil); err != nil {
		t.Fatal(err)
	}
	var s simplifier
	out, _ := s.reduce(&b, indices)
	return out
}

func TestSimplifyStuck(t *testing.T) {
	// A tetrahedron cannot lose an edge without duplicating a face.
	v := []Vertex{{Position: matrix.Vec3Up()}, {Position: matrix.Vec3Forward()}, {Position: matrix.Vec3Left()}, {}}
	idx := []uint32{3, 1, 0, 3, 0, 2, 3, 2, 1, 0, 1, 2}
	if out := simplifyFixture(t, v, idx); !slices.Equal(idx, out) {
		t.Fatalf("collapsed a tetrahedron to %v", out)
	}
}

func TestSimplifyLockBorder(t *testing.T) {
	var verts []Vertex
	var idx []uint32
	for z := range 3 {
		for x := range 3 {
			i := uint32(len(verts))
			verts = append(verts, Vertex{Position: matrix.NewVec3(x, 0, z)})
			if z < 2 && x < 2 {
				idx = append(idx, i, i+3, i+1, i+1, i+3, i+4)
			}
		}
	}
	out := simplifyFixture(t, verts, idx)
	if len(out) != 6*3 {
		t.Fatalf("expected 6 triangles after removing center, got %v", out)
	}
	for id := range verts {
		if slices.Contains(out, uint32(id)) != (id != 4) {
			t.Fatalf("changed border or retained center: %v", out)
		}
	}

	// A folded surface and fake reverse edges from degenerate triangles
	// must not turn an open edge into a valid interior collapse.
	doubled := slices.Clone(idx)
	for i := 0; i < len(idx); i += 3 {
		doubled = append(doubled, idx[i], idx[i+2], idx[i+1])
	}
	if out := simplifyFixture(t, verts, doubled); !slices.Equal(out, doubled) {
		t.Fatal("collapsed a two-sided fold")
	}
	degenerate := append(slices.Clone(idx), 1, 0, 1, 0, 3, 0)
	out = simplifyFixture(t, verts, degenerate)
	for id := range verts {
		if id != 4 && !slices.Contains(out, uint32(id)) {
			t.Fatalf("lost border vertex %d after fake reverse edges", id)
		}
	}
}
