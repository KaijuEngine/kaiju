package virtual_geometry_test

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func TestFoliagePacksWholeCards(t *testing.T) {
	var verts []vg.Vertex
	var indices []uint32
	// Interleave long, narrow cards in Morton order, including pairs
	// with the same positions, opposite winding and distinct source IDs.
	const cards = 200
	for i := range cards {
		j := uint32(len(verts))
		for _, uv := range []matrix.Vec2{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
			verts = append(verts, vg.Vertex{Position: matrix.Vec3{uv[0] * 100, uv[1], matrix.Float(i / 2)}, UV0: uv})
		}
		if i%2 == 0 {
			indices = append(indices, j, j+1, j+2, j, j+2, j+3)
		} else {
			indices = append(indices, j+2, j+1, j, j+3, j+2, j)
		}
	}
	h, err := vg.BuildFoliage(verts, indices, nil)
	if err != nil {
		t.Fatal(err)
	}
	var seen [cards]bool
	for _, g := range h.Groups {
		if g.Depth != 0 {
			t.Fatal("simplified a card outline")
		}
		for _, c := range g.Clusters {
			if c.Count%6 != 0 || c.Count/6*4 > vg.MaxClusterVertices {
				t.Fatal("invalid cluster size")
			}
			for j := c.First; j < c.First+c.Count; j += 6 {
				id := h.Indices[j] / 4
				a, b := h.Indices[j:j+3], h.Indices[j+3:j+6]
				source := indices[id*6 : id*6+6]
				if seen[id] || !(slices.Equal(a, source[:3]) && slices.Equal(b, source[3:]) || slices.Equal(b, source[:3]) && slices.Equal(a, source[3:])) {
					t.Fatalf("split, rewound or duplicated card %d", id)
				}
				seen[id] = true
			}
		}
	}
	if slices.Contains(seen[:], false) {
		t.Fatal("lost card")
	}
}

func TestFoliageCoverage(t *testing.T) {
	// The sole removable vertex in each card is its center.
	var verts []vg.Vertex
	var indices []uint32
	const cards = 16
	for i := range cards {
		j := uint32(len(verts))
		for k, uv := range []matrix.Vec2{{0, 0}, {1, 0}, {1, 1}, {0, 1}, {.5, .5}} {
			verts = append(verts, vg.Vertex{Position: matrix.Vec3{uv[0] + matrix.Float(2*i), uv[1], 0}, UV0: uv, Color: matrix.ColorWhite()})
			if k < 4 {
				indices = append(indices, j+uint32(k), j+uint32((k+1)%4), j+4)
			}
		}
	}
	for _, tc := range []struct {
		name             string
		mutate           func(*vg.Vertex)
		reduced, invalid bool
	}{
		{"affine", func(*vg.Vertex) {}, true, false},
		{"static glTF", func(v *vg.Vertex) { v.MorphTarget = v.Position }, true, false},
		{"uv", func(v *vg.Vertex) { v.UV0[0] += .01 }, false, false},
		{"alpha", func(v *vg.Vertex) { v.Color[3] = .3 }, false, false},
		{"bend", func(v *vg.Vertex) { v.Position[2] = .01 }, false, false},
		{"skin", func(v *vg.Vertex) { v.JointWeights[0] = 1 }, false, true},
		{"morph", func(v *vg.Vertex) { v.MorphTarget[1] = 1 }, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := slices.Clone(verts)
			for i := 4; i < len(v); i += 5 {
				tc.mutate(&v[i])
			}
			locked := map[matrix.Vec3]bool{v[4].Position: true}
			h, err := vg.BuildFoliage(v, indices, locked)
			if tc.invalid {
				if err == nil {
					t.Fatal("accepted moving vertices")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			coarse := selection(h, 0)
			if (len(coarse) < len(indices)) != tc.reduced || len(selection(h, 8)) != len(indices) {
				t.Fatalf("unexpected root count %d", len(coarse)/3)
			}
			for i := range v {
				if (i%5 != 4 || i == 4 || !tc.reduced) && !slices.Contains(coarse, uint32(i)) {
					t.Fatalf("lost required vertex %d", i)
				}
			}
		})
	}
}
