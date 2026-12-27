package mesh_terrain

import (
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSparseRegionInsideFace(t *testing.T) {
	// Two opposing overlapping sheets. The target is strictly inside the
	// second face, away from every vertex, midpoint and boundary edge.
	for _, tc := range []struct {
		name     string
		vertical bool
		op       Operation
	}{
		{"box", false, Operation{Tool: "remesh", Center: matrix.Vec3{2, 4, 2}, Rotation: matrix.Vec3{12, 37, 23}, Size: matrix.Vec3{.25, .5, .125}}},
		{"boxWall", true, Operation{Tool: "remesh", Center: matrix.Vec3{4, 2, 2}, Rotation: matrix.Vec3{27, 9, 58}, Size: matrix.Vec3{.25, .5, .125}}},
		{"corridor", false, Operation{Tool: "splineRemesh", Points: []matrix.Vec3{{1.8, 4, 1.8}, {2.2, 4, 2.2}}}},
		{"corridorWall", true, Operation{Tool: "splineRemesh", Points: []matrix.Vec3{{3.5, 2, 2}, {4.5, 2, 2}}}},
		// Neither anchor projects onto the mesh. Both edge crossings are
		// outside the vertical reach. The grade crosses y=4 only near x=2.
		{"graded", false, Operation{Tool: "splineRemesh", Points: []matrix.Vec3{{-5, -3, 2}, {11, 13, 2}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := Mesh{
				Positions: []matrix.Vec3{{}, {0, 0, 8}, {8, 0, 0}, {0, 4, 0}, {8, 4, 0}, {0, 4, 8}},
				Indices:   []uint32{0, 1, 2, 3, 4, 5}, Sections: []int{2, 5},
				UVs:          []matrix.Vec2{{}, {}, {}, {}, {1, 0}, {0, 1}},
				Colors:       []matrix.Color{{}, {}, {}, matrix.ColorRed(), matrix.ColorBlue(), matrix.ColorBlue()},
				NormalGroups: []uint32{0, 0, 0, 17, 17, 17},
				Weights:      map[string][]matrix.Float{"wet": {1, 1, 1, 1, 0, 0}},
			}
			center := matrix.Vec3{2, 4, 2}
			if tc.vertical {
				for i, p := range m.Positions {
					m.Positions[i] = matrix.Vec3{p.Y(), p.Z(), p.X()}
				}
				center = matrix.Vec3{4, 2, 2}
			}
			op := tc.op
			op.Radius, op.ReachDown, op.ReachUp, op.Falloff = .025, .125, .125, .5
			op.Frequency, op.Mask, op.WeightThreshold = .01, "wet", .3
			result := modifierResult(t, m, op)
			if len(result.Positions) != 7 || result.Positions[6].Distance(center) > 1e-4 || !slices.Equal(result.Sections, []int{2, 5, 5, 5}) || !slices.Equal(result.Indices[:3], m.Indices[:3]) {
				t.Fatalf("wrong seed or spill to second sheet: positions %v sections %v", result.Positions, result.Sections)
			}
			if matrix.Abs(result.Weights["wet"][6]-.5) > 1e-4 || result.NormalGroups[6] != 17 || matrix.Abs(result.Colors[6][0]-.5) > 1e-4 || result.UVs[6].Distance(matrix.Vec2{.25, .25}) > 1e-4 {
				t.Fatal("missing interpolated channels")
			}
			op.WeightThreshold = .6
			if got := modifierResult(t, m, op); len(got.Positions) != 6 {
				t.Fatal("ignored mask threshold")
			}
			op.WeightThreshold = 0
			op.Frequency = 30
			if got := modifierResult(t, m, op); len(got.Positions) != 6 {
				t.Fatal("ignored target edge length")
			}
			op.Frequency = .01
			op.Iterations = 3
			refined := modifierResult(t, m, op)
			if len(refined.Positions) <= 7 || !slices.Equal(refined.Indices[:3], m.Indices[:3]) || !reflect.DeepEqual(refined, modifierResult(t, m, op)) {
				t.Fatal("missed second pass, nondeterministic refinement or changed other sheet")
			}
			for _, p := range refined.Positions[6:] {
				if op.Tool == "splineRemesh" {
					path, _ := newModifierPath(op)
					distance, y := path.sample(p)
					if distance > op.Radius || !op.inReach(p.Y()-y) {
						t.Fatalf("spline leaked outside reach at %v", p)
					}
				} else {
					q := matrix.QuaternionFromEuler(op.Rotation)
					q.Conjugate()
					if op.boxWeight(q.Rotate(p.Subtract(center))) <= 0 {
						t.Fatal("box leaked", p)
					}
				}
			}
		})
	}
}

func TestSparseRegionSharedEdge(t *testing.T) {
	base, _ := Grid(8, 8, 1, 1)
	base.Sections = []int{3, 12}
	for _, op := range []Operation{
		{Tool: "remesh", Center: matrix.Vec3{-2, 0, -2}, Size: matrix.Vec3{.12, .2, .25}, Rotation: matrix.Vec3{13, 55, 19}},
		{Tool: "splineRemesh", Radius: .025, Points: []matrix.Vec3{{-2.5, 0, -2}, {-1.5, 0, -2}}},
	} {
		r := modifierResult(t, base, op)
		if len(r.Positions) != 5 || r.Positions[4].Distance(matrix.Vec3{-2, 0, -2}) > 1e-4 || len(borderEdges(&r)) != 4 || !slices.Equal(r.Sections, []int{3, 3, 12, 12}) {
			t.Fatalf("%s split failed to propagate to both faces: %v", op.Tool, r.Positions)
		}
	}
}
