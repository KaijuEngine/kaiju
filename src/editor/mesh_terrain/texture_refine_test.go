package mesh_terrain

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSparseTextureInterior(t *testing.T) {
	// The upper sheet is completely outside the projected height range.
	// None of the lower triangle's edges intersect this rotated footprint.
	base := Mesh{
		Positions: []matrix.Vec3{{}, {0, 0, 8}, {8, 0, 0}, {0, 4, 0}, {8, 4, 0}, {0, 4, 8}},
		Indices:   []uint32{0, 1, 2, 3, 4, 5}, Sections: []int{2, 5},
		UVs:     []matrix.Vec2{{}, {0, 1}, {1, 0}, {}, {}, {}},
		Weights: map[string][]matrix.Float{"wet": {1, 0, 0, 1, 1, 1}},
	}
	op := Operation{
		Tool: "texture", Size: matrix.Vec3{.25, 0, .125}, Center: matrix.Vec3{2, 0, 2},
		Rotation: matrix.Vec3{0, 31, 0}, Strength: 2, Iterations: 1, ReachUp: .5,
		Raster: &Raster{Width: 2, Height: 2, Values: []matrix.Float{1, 1, 1, 1}}, Mask: "wet",
	}
	out := modifierResult(t, base, op)
	if len(out.Positions) != 7 || out.Positions[6].Distance(matrix.Vec3{2, 1, 2}) > 1e-4 ||
		!slices.Equal(out.Sections, []int{2, 2, 2, 5}) || !slices.Equal(out.Indices[9:], base.Indices[3:]) {
		t.Fatalf("tiny rotated texture footprint changed the wrong surface: %v", out)
	}
	if out.UVs[6].Distance(matrix.Vec2{.25, .25}) > 1e-4 || matrix.Abs(out.Weights["wet"][6]-.5) > 1e-4 {
		t.Fatal("lost face attributes during refinement")
	}
	t.Run("selected component and alpha", func(t *testing.T) {
		project := op
		project.TextureComponent, project.AlphaCoverage = "green", true
		project.Raster = &Raster{Width: 2, Height: 2, Values: make([]matrix.Float, 4), Colors: make([]matrix.Color, 4)}
		for i := range project.Raster.Colors {
			project.Raster.Colors[i] = matrix.Color{0, .5, 0, .25}
		}
		s := modifierResult(t, base, project)
		if len(s.Positions) != 7 || matrix.Abs(s.Positions[6].Y()-.125) > 1e-4 {
			t.Fatal("selected texture channel was missing from the refinement sample")
		}
		project.DetailError = .2
		if s = modifierResult(t, base, project); !slices.Equal(s.Indices, base.Indices) {
			t.Fatal("alpha coverage was missing from the error estimate")
		}
	})
	t.Run("hard edge", func(t *testing.T) {
		refined := op
		refined.Iterations = 2
		s := modifierResult(t, base, refined)
		// All edges from the raised center should taper to the untouched
		// surface within the immediate neighborhood of the footprint.
		for i := 0; i < len(s.Indices); i += 3 {
			tri := s.Indices[i : i+3]
			if slices.Contains(tri, 6) {
				for _, id := range tri {
					if id != 6 && (s.Positions[id].Y() != 0 || s.Positions[id].Distance(op.Center) > .2) {
						t.Fatal("displacement spilled onto the surrounding coarse triangle", s.Positions[id])
					}
				}
			}
		}
	})
	for _, param := range []string{"mask", "threshold", "edge", "selfMask"} {
		t.Run(param, func(t *testing.T) {
			input, muted := base.Clone(), op
			switch param {
			case "mask":
				clear(input.Weights["wet"])
			case "threshold":
				muted.DetailError = 1.5
			case "edge":
				muted.Frequency = 16
			case "selfMask":
				muted.Value = .95
				muted.SelfMask = .1
			}
			got := modifierResult(t, input, muted)
			if !slices.Equal(got.Indices, base.Indices) || !slices.Equal(got.Positions, base.Positions) {
				t.Fatal("muted footprint refined the mesh")
			}
		})
	}
}

func TestSparseTextureSharedEdge(t *testing.T) {
	base, err := Grid(8, 8, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	base.Sections = []int{0, 1}
	op := Operation{
		Tool: "texture", Radius: .125, Center: matrix.Vec3{-3, 0, -3}, Strength: 1, Iterations: 1,
		Raster: &Raster{Width: 3, Height: 3, Values: []matrix.Float{0, 0, 0, 0, 1, 0, 0, 0, 0}},
	}
	out := modifierResult(t, base, op)
	if len(out.Positions) != 5 || out.Positions[4].Distance(matrix.Vec3{-3, 1, -3}) > 1e-4 ||
		!slices.Equal(out.Sections, []int{0, 0, 1, 1}) || len(borderEdges(&out)) != 4 {
		t.Fatal("shared edge did not get a single conforming texture split", out)
	}
	if out.UVs[4].Distance(matrix.Vec2{.125, .125}) > 1e-4 {
		t.Fatal("split UV used the midpoint instead of the clipped edge fraction")
	}
}
