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

func TestSplitNormalSeams(t *testing.T) {
	// Either tilted normal is compatible with the center, but the pair
	// spans a crease. Test both discovery orders, including a late seam.
	flat := Vertex{Normal: matrix.Vec3{0, 1, 0}}
	left := Vertex{Normal: matrix.Vec3{-.35, 1, 0}.Normal()}
	right := Vertex{Normal: matrix.Vec3{.35, 1, 0}.Normal()}
	for _, tc := range []struct {
		name  string
		verts []Vertex
		fixed bool
	}{
		{"soft", []Vertex{flat, left, flat}, false},
		{"crease", []Vertex{flat, left, right}, true},
		{"chain", []Vertex{left, flat, right}, true},
		{"opposite", []Vertex{flat, left, {Normal: matrix.Vec3{0, -1, 0}}}, true},
		{"missing", []Vertex{flat, left, {}}, true},
		{"uv", []Vertex{flat, left, {Normal: flat.Normal, UV0: matrix.Vec2{1, 0}}}, true},
		{"tangent", []Vertex{flat, left, {Normal: flat.Normal, Tangent: matrix.Vec4{1, 0, 0, -1}}}, true},
		{"color", []Vertex{flat, left, {Normal: flat.Normal, Color: matrix.ColorWhite()}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := builder{verts: tc.verts, remap: make([]uint32, len(tc.verts)), fixed: make([]bool, len(tc.verts))}
			if err := b.prepare(nil); err != nil {
				t.Fatal(err)
			}
			for i := range b.verts {
				if b.fixed[i] != tc.fixed || (tc.fixed && b.remap[i] != uint32(i)) || (!tc.fixed && b.remap[i] != 0) {
					t.Fatalf("incorrect corner mapping %v, pinned %v", b.remap, b.fixed)
				}
			}
		})
	}
}

func TestSplitNormalPlanarError(t *testing.T) {
	// Only the center of this planar fan can collapse. A purely geometric
	// error would make the tilted center normal disappear at every distance.
	var verts []Vertex
	var indices []uint32
	up := matrix.Vec3{0, 1, 0}
	tilt := matrix.Vec3{.1, 1, 0}.Normal()
	for i, p := range []matrix.Vec3{{-1, 0, -1}, {-1, 0, 1}, {1, 0, 1}, {1, 0, -1}} {
		verts = append(verts, Vertex{Position: p, Normal: up})
		indices = append(indices, uint32(i), uint32((i+1)%4), 4)
	}
	verts = append(verts, Vertex{Normal: up}, Vertex{Normal: tilt})
	indices[2] = 5
	b := builder{verts: verts, remap: make([]uint32, len(verts)), fixed: make([]bool, len(verts))}
	if err := b.prepare(nil); err != nil {
		t.Fatal(err)
	}
	var s simplifier
	out, deviation := s.reduce(&b, indices)
	if len(out) != 6 || deviation < tilt.Distance(up) || !finite(deviation) {
		t.Fatalf("planar split collapse produced %v, error %g", out, deviation)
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
