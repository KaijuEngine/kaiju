package jungle

import (
	"os"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func TestShadowStems(t *testing.T) {
	// A single corner bends away from its chord at the middle ring.
	// Every side has a UV seam and both end caps have split centers.
	var v []vg.Vertex
	var idx []uint32
	ring := [...]matrix.Vec3{{1, 0, 0}, {0, 0, 1}, {-1, 0, 0}, {0, 0, -1}}
	for k := range ring {
		base := uint32(len(v))
		for j := range 5 {
			for _, col := range []int{k, k + 1} {
				p := ring[col%4]
				p[1] = matrix.Float(j)
				if col%4 == 0 {
					p[0] += matrix.Float(min(j, 4-j)) * .125
				}
				v = append(v, vg.Vertex{Position: p, UV0: matrix.Vec2{matrix.Float(col), p[1]}})
			}
			if j > 0 {
				a := base + uint32(2*j-2)
				idx = append(idx, a, a+2, a+1, a+1, a+2, a+3)
			}
		}
		v = append(v,
			vg.Vertex{UV0: matrix.Vec2{0, -1}},
			vg.Vertex{Position: matrix.Vec3{0, 4, 0}, UV0: matrix.Vec2{0, 5}})
		idx = append(idx, base+10, base, base+1, base+11, base+9, base+8)
	}
	source, original := slices.Clone(v), slices.Clone(idx)
	for _, c := range []struct {
		tolerance matrix.Float
		rings     int
	}{{.24, 3}, {.25, 2}} {
		a, b := ShadowStems(v, idx, c.tolerance)
		if len(a) != c.rings*4+2 || len(b) != c.rings*24 {
			t.Fatalf("at %g got %d vertices and %d triangles", c.tolerance, len(a), len(b)/3)
		}
		checkLOD(t, a, b, len(b)/3)
		for _, p := range a {
			if !slices.Contains(v, p) || p.Position[1] == 1 || p.Position[1] == 3 {
				t.Fatalf("unexpected retained vertex %+v", p)
			}
		}
		again, ids := ShadowStems(v, idx, c.tolerance)
		if !slices.Equal(a, again) || !slices.Equal(b, ids) {
			t.Fatal("non-deterministic proxy")
		}
	}
	if !slices.Equal(source, v) || !slices.Equal(original, idx) {
		t.Fatal("mutated source")
	}
	bad := slices.Clone(idx)
	bad[len(bad)-1] = uint32(len(v))
	for _, invalid := range [][]uint32{nil, {0, 1}, bad, idx[:6]} {
		if a, b := ShadowStems(v, invalid, 1); a != nil || b != nil {
			t.Fatal("invalid or irreducible input produced geometry")
		}
	}
	if a, b := ShadowStems(v, idx, 0); a != nil || b != nil {
		t.Fatal("nonpositive tolerance produced geometry")
	}
	// Keep every UV, vertex and count. Only change connectivity.
	for _, change := range []struct{ at, replace int }{
		{1, 4},  // skip a ring
		{1, 3},  // conflicting diagonals
		{2, 13}, // skip a column
		{25, 2}, // cap reaches an interior ring
	} {
		broken := slices.Clone(idx)
		broken[change.at] = uint32(change.replace)
		if a, b := ShadowStems(v, broken, 1); a != nil || b != nil {
			t.Fatalf("irregular strip at %d produced geometry", change.at)
		}
	}
}

func TestShadowStemsExport(t *testing.T) {
	root := os.Getenv("KAIJU_JUNGLE")
	if root == "" {
		t.Skip("set KAIJU_JUNGLE to the Blender export")
	}
	scene, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	tested := 0
	for id, mesh := range scene.Meshes {
		if !strings.HasPrefix(mesh.Name, "RiverForest_01") && !strings.HasPrefix(mesh.Name, "RiverSeedling_01") {
			continue
		}
		v, idx, err := scene.Geometry(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, section := range mesh.Sections {
			ids := idx[:section.Triangles*3]
			idx = idx[len(ids):]
			mat := scene.Materials[section.Material]
			if mat.AlphaLinked || !strings.Contains(mat.Name, "Branches") {
				continue
			}
			tested++
			for _, tol := range []matrix.Float{.001, .002, .005} {
				verts, tris := ShadowStems(v, ids, tol)
				if len(tris) == 0 {
					t.Fatalf("%s had no reducible stems", mesh.Name)
				}
				checkLOD(t, verts, tris, section.Triangles-1)
				t.Logf("%s at %g retained %d vertices and %d of %d triangles", mesh.Name, tol, len(verts), len(tris)/3, section.Triangles)
			}
		}
	}
	if tested != 2 {
		t.Fatalf("expected both branch samples, got %d", tested)
	}
}
