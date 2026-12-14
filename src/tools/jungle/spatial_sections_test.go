package jungle

import (
	"os"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func TestSpatialSectionsOverlappingCards(t *testing.T) {
	// Interleaved cards overlap along X. Each pair of triangles shares a
	// diagonal, while coincident seam positions have different attributes.
	v := []vg.Vertex{
		{Position: matrix.Vec3{0, 0, 0}},
		{Position: matrix.Vec3{3, 0, 0}, UV0: matrix.Vec2{1, 0}},
		{Position: matrix.Vec3{3, 2, 0}, Tangent: matrix.Vec4{0, 1, 0, -1}},
		{Position: matrix.Vec3{0, 2, 0}},
		{Position: matrix.Vec3{2, 0, 0}, Color: matrix.ColorWhite()},
		{Position: matrix.Vec3{5, 0, 0}},
		{Position: matrix.Vec3{5, 2, 0}},
		{Position: matrix.Vec3{2, 2, 0}},
		{Position: matrix.Vec3{3, 0, 0}, Normal: matrix.Vec3{0, 0, 1}},
		{Position: matrix.Vec3{100, 100, 100}},
	}
	idx := []uint32{0, 1, 2, 4, 5, 6, 2, 3, 0, 6, 7, 4, 0, 8, 2}
	originalV, originalIdx := slices.Clone(v), slices.Clone(idx)
	ordered, parts := SpatialSections(v, idx, 3)
	if len(parts) != 2 {
		t.Fatalf("got %d sections, want 2", len(parts))
	}
	checkSpatialSections(t, v, idx, ordered, parts, 3)
	for i, want := range [][]uint32{{0, 1, 2, 2, 3, 0, 0, 8, 2}, {4, 5, 6, 6, 7, 4}} {
		p := parts[i]
		x := matrix.Float(2 * i)
		if p.Low != (matrix.Vec3{x, 0, 0}) || p.High != (matrix.Vec3{x + 3, 2, 0}) {
			t.Fatalf("section %d loose or incomplete bounds %v .. %v", i, p.Low, p.High)
		}
		if !slices.Equal(ordered[p.First:p.First+p.Count], want) {
			t.Fatalf("section %d lost source order or changed vertex IDs", i)
		}
	}
	again, ranges := SpatialSections(v, idx, 3)
	if !slices.Equal(parts, ranges) || !slices.Equal(ordered, again) {
		t.Fatal("non-deterministic partition")
	}
	ordered[0]++
	if !slices.Equal(v, originalV) || !slices.Equal(idx, originalIdx) {
		t.Fatal("input modified or aliased")
	}
}

func TestSpatialSectionsCoincident(t *testing.T) {
	v := []vg.Vertex{{}, {}, {}}
	idx := []uint32{0, 1, 2, 0, 0, 0, 2, 1, 0, 1, 1, 2, 0, 1, 2}
	for limit := 1; limit <= 5; limit++ {
		ordered, parts := SpatialSections(v, idx, limit)
		checkSpatialSections(t, v, idx, ordered, parts, limit)
		if !slices.Equal(ordered, idx) {
			t.Fatalf("changed coincident faces at limit %d", limit)
		}
	}
}

func checkSpatialSections(t *testing.T, v []vg.Vertex, src, ordered []uint32, parts []SpatialSection, limit int) {
	t.Helper()
	if len(ordered) != len(src) {
		t.Fatalf("got %d reordered indices, want %d", len(ordered), len(src))
	}
	// Count oriented triples, including repeats and degenerate triangles.
	remaining := make(map[[3]uint32]int, len(src)/3)
	for i := 0; i < len(src); i += 3 {
		remaining[[3]uint32(src[i:i+3])]++
	}
	at := 0
	for _, p := range parts {
		n := int(p.Count)
		if int(p.First) != at || n <= 0 || n%3 != 0 || n/3 > limit || n > len(ordered)-at {
			t.Fatalf("invalid range at index %d: %+v", at, p)
		}
		box := matrix.NewVec3MinMax()
		for end := at + n; at < end; at += 3 {
			face := [3]uint32(ordered[at : at+3])
			if remaining[face] == 0 {
				t.Fatalf("unexpected oriented triangle %v at %d", face, at)
			}
			remaining[face]--
			for _, id := range face {
				box.Min = matrix.Vec3Min(box.Min, v[id].Position)
				box.Max = matrix.Vec3Max(box.Max, v[id].Position)
			}
		}
		if p.Low != box.Min || p.High != box.Max {
			t.Fatalf("range %d got bounds %v .. %v, want %v .. %v", p.First, p.Low, p.High, box.Min, box.Max)
		}
	}
	if at != len(src) {
		t.Fatalf("ranges cover %d of %d indices", at, len(src))
	}
}

func TestSpatialSectionsInvalid(t *testing.T) {
	v := []vg.Vertex{{}, {Position: matrix.Vec3{0, matrix.NaN(), 0}}}
	for _, idx := range [][]uint32{nil, {0, 0}, {0, 0, 0, 0, 0, 2}, {0, 1, 0}} {
		if ordered, parts := SpatialSections(v, idx, 1); ordered != nil || parts != nil {
			t.Fatal("accepted invalid triangle list")
		}
	}
	if ordered, parts := SpatialSections(v, []uint32{0, 0, 0}, 0); ordered != nil || parts != nil {
		t.Fatal("accepted empty budget")
	}
}

func TestSpatialSectionsExport(t *testing.T) {
	root := os.Getenv("KAIJU_JUNGLE")
	if root == "" {
		t.Skip("set KAIJU_JUNGLE to the Blender export")
	}
	scene, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for id, mesh := range scene.Meshes {
		if !strings.HasPrefix(mesh.Name, "RiverForest_") || mesh.Placements <= 1 {
			continue
		}
		v, idx, err := scene.Geometry(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range mesh.Sections {
			src := idx[:3*s.Triangles]
			idx = idx[len(src):]
			if !scene.Materials[s.Material].AlphaLinked || s.Triangles < 100000 {
				continue
			}
			for _, limit := range []int{16384, 4096, 1024} {
				ordered, parts := SpatialSections(v, src, limit)
				checkSpatialSections(t, v, src, ordered, parts, limit)
				var size matrix.Float
				for _, p := range parts {
					size += p.High.Subtract(p.Low).Length() * matrix.Float(p.Count/3)
				}
				ratio := size / (matrix.Float(s.Triangles) * mesh.High.Subtract(mesh.Low).Length())
				t.Logf("%s limit=%d sections=%d mean diagonal=%.2f%% of prototype", mesh.Name, limit, len(parts), 100*ratio)
			}
		}
	}
}
