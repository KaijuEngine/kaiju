package jungle

import (
	"os"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func checkLOD(t *testing.T, vertices []vg.Vertex, indices []uint32, target int) {
	t.Helper()
	if len(indices) == 0 || len(indices)%3 != 0 || len(indices)/3 > target {
		t.Fatalf("budget %d produced %d indices", target, len(indices))
	}
	for _, id := range indices {
		if int(id) >= len(vertices) {
			t.Fatalf("bad vertex reference %d", id)
		}
	}
	for i := 0; i < len(indices); i += 3 {
		a, b, c := vertices[indices[i]], vertices[indices[i+1]], vertices[indices[i+2]]
		n := b.Position.Subtract(a.Position).Cross(c.Position.Subtract(a.Position))
		if !(n.Length() > 0) {
			t.Fatalf("degenerate triangle %d at budget %d", i/3, target)
		}
	}
}

func TestCompactSection(t *testing.T) {
	v := []vg.Vertex{{Position: matrix.Vec3{0, 0, 1}}, {}, {Position: matrix.Vec3{1, 0, 0}}, {Position: matrix.Vec3{1, 0, 0}, UV0: matrix.Vec2{1, 1}}, {Position: matrix.Vec3{0, 1, 0}}}
	idx := []uint32{4, 2, 0, 0, 3, 4}
	a, b := CompactSection(v, idx)
	if !slices.Equal(a, []vg.Vertex{v[4], v[2], v[0], v[3]}) || !slices.Equal(b, []uint32{0, 1, 2, 2, 3, 0}) {
		t.Fatal("section order or UV seam changed")
	}
	a[0] = vg.Vertex{}
	b[0] = 1
	if v[4].Position[1] != 1 || idx[0] != 4 {
		t.Fatal("output aliases source")
	}
	for _, invalid := range [][]uint32{nil, {0, 1}, {1, 2, 5}} {
		if a, b := CompactSection(v, invalid); len(a)+len(b) != 0 {
			t.Fatal("invalid input produced geometry")
		}
	}
}

func TestLODLeafCards(t *testing.T) {
	v := []vg.Vertex{{Position: matrix.Vec3{0, 0, 0}, UV0: matrix.Vec2{.1, .3}}, {Position: matrix.Vec3{1, 0, 0}, UV0: matrix.Vec2{.4, .3}}, {Position: matrix.Vec3{1, 2, 0}, UV0: matrix.Vec2{.4, .9}}, {Position: matrix.Vec3{0, 2, 0}, UV0: matrix.Vec2{.1, .9}}, {Position: matrix.Vec3{.5, 1, 0}, UV0: matrix.Vec2{.25, .6}}, {Position: matrix.Vec3{10, 20, 30}}}
	idx := []uint32{0, 1, 4, 1, 2, 4, 2, 3, 4, 3, 0, 4}
	original, originalIndices := slices.Clone(v), slices.Clone(idx)
	lod := NewSectionLOD(v, idx, true)
	for _, budget := range []int{1, 2, 3, 4} {
		verts, indices := lod.Simplify(budget)
		checkLOD(t, verts, indices, budget)
		if budget == 2 {
			if len(verts) != 4 {
				t.Fatal("expected a single leaf card")
			}
			for i, p := range verts {
				if p.Position.Subtract(v[i].Position).Length() > 1e-5 || p.UV0.Subtract(v[i].UV0).Length() > 1e-5 || p.Normal != (matrix.Vec3{0, 0, 1}) {
					t.Fatalf("leaf rectangle changed at %d: %+v", i, p)
				}
			}
		}
		if budget == 4 {
			for j, id := range indices {
				if verts[id] != v[idx[j]] {
					t.Fatal("near attributes changed")
				}
			}
		}
	}
	if !slices.Equal(original, v) || !slices.Equal(originalIndices, idx) {
		t.Fatal("mutated source")
	}
	for _, indices := range [][]uint32{nil, {0, 1}, {0, 1, 9}, {0, 0, 0, 0, 0, 0, 0, 0, 0}} {
		if a, b := SimplifySection(v, indices, true, 2); len(a)+len(b) != 0 {
			t.Fatal("invalid input produced geometry")
		}
	}
}

func TestLODMirroredBlade(t *testing.T) {
	// Two blades use different islands of the same atlas and a reversed V.
	var v []vg.Vertex
	var indices []uint32
	for _, offset := range []matrix.Float{0, .7} {
		start := uint32(len(v))
		for _, p := range []matrix.Vec2{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
			v = append(v, vg.Vertex{
				Position: matrix.Vec3{p[0] + 2*offset, p[1], p[0]},
				UV0:      matrix.Vec2{offset + p[0]*.2, 1 - p[1]},
			})
		}
		indices = append(indices, start, start+1, start+2, start, start+2, start+3)
	}
	verts, idx := SimplifySection(v, indices, true, 2)
	checkLOD(t, verts, idx, 2)
	a, b, c := verts[idx[0]], verts[idx[1]], verts[idx[2]]
	n := b.Position.Subtract(a.Position).Cross(c.Position.Subtract(a.Position)).Normal()
	if n.Dot(a.Normal) < .999 || n.Dot(matrix.Vec3{-1, 0, 1}.Normal()) < .999 || a.Tangent[3] != -1 {
		t.Fatalf("mirrored card frame was lost: %+v, normal %v", a, n)
	}
	for _, p := range verts {
		if matrix.Abs(p.UV0[0]-a.UV0[0]) > .21 {
			t.Fatal("neighboring chart leaked onto the blade")
		}
	}
}

func TestLODStem(t *testing.T) {
	// Split every quad at the seams like Blender's flat shaded bark.
	var v []vg.Vertex
	var idx []uint32
	ring := []matrix.Vec3{{1, 0, 0}, {0, 0, 1}, {-1, 0, 0}, {0, 0, -1}, {1, 0, 0}}
	for j := range 4 {
		for k := range 4 {
			base := uint32(len(v))
			for _, c := range [4][2]int{{0, 0}, {0, 1}, {1, 1}, {1, 0}} {
				col, row := k+c[0], j+c[1]
				p := ring[col]
				p[1] = matrix.Float(row)
				v = append(v, vg.Vertex{Position: p, Normal: ring[col], UV0: matrix.Vec2{matrix.Float(col) * .25, matrix.Float(row)}})
			}
			idx = append(idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
	lod := NewSectionLOD(v, idx, false)
	for _, budget := range []int{2, 4, 6, 12, 24} {
		verts, indices := lod.Simplify(budget)
		checkLOD(t, verts, indices, budget)
		if len(indices)/3 != budget {
			t.Fatalf("unexpected stem cost %d at budget %d", len(indices)/3, budget)
		}
		for _, p := range verts {
			if !slices.Contains(v, p) {
				t.Fatal("stem vertex did not come from source")
			}
		}
		a, b := lod.Simplify(budget)
		if !slices.Equal(a, verts) || !slices.Equal(b, indices) {
			t.Fatal("non-deterministic stem")
		}
	}
}

func TestLODExport(t *testing.T) {
	root := os.Getenv("KAIJU_JUNGLE")
	if root == "" {
		t.Skip("set KAIJU_JUNGLE to the Blender export")
	}
	scene, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	var found, sections int
	var cookTime time.Duration
	for id, mesh := range scene.Meshes {
		if mesh.Placements <= 1 || mesh.Triangles == 0 {
			continue
		}
		found++
		v, idx, err := scene.Geometry(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range mesh.Sections {
			if s.Triangles == 0 {
				continue
			}
			sections++
			ids := idx[:s.Triangles*3]
			idx = idx[len(ids):]
			mat := scene.Materials[s.Material]
			start := time.Now()
			lod := NewSectionLOD(v, ids, mat.AlphaLinked)
			for _, target := range []int{512, 24, 6, 4, 2} {
				verts, indices := lod.Simplify(target)
				checkLOD(t, verts, indices, target)
				if len(indices)/3 < target/2 && s.Triangles >= target {
					t.Errorf("%s at %d: unexpected collapse to %d", mat.Name, target, len(indices)/3)
				}
			}
			cookTime += time.Since(start)
		}
	}
	if found == 0 {
		t.Fatal("no instanced prototypes")
	}
	t.Logf("%d instanced prototypes, %d sections cooked in %s", found, sections, cookTime)
}
