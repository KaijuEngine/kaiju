package mesh_terrain

import (
	"os"
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

func TestModifierInstancesReplay(t *testing.T) {
	base, err := Grid(8, 8, 4, 4)
	requireEdit(t, err)
	source, err := Grid(2, 2, 1, 1)
	requireEdit(t, err)
	for _, op := range []Operation{
		{Tool: "mesh", Source: &source, Delta: matrix.Vec3{0, 1, 0}, InstanceMode: "axis"},
		{Tool: "mesh", Source: &source, Delta: matrix.Vec3{0, 1, 0}, InstanceMode: "closest"},
		{Tool: "texture", Raster: &Raster{Width: 2, Height: 2, Values: []matrix.Float{1, 1, 1, 1}}, InstanceMode: "replace"},
	} {
		t.Run(op.Tool+"-"+op.InstanceMode, func(t *testing.T) {
			root, err := os.OpenRoot(t.TempDir())
			requireEdit(t, err)
			defer root.Close()
			op.Mode, op.Strength, op.Radius = "instances", 1, 1
			op.Points = []matrix.Vec3{{-2, 1, 0}, {2, 2, 0}}
			op.Outputs = []ModifierOutput{{Channel: "grass", Source: "constant", Value: .5}}
			s, err := New("Instance stack", base)
			requireEdit(t, err)
			requireEdit(t, s.Apply(op))
			if p, w := s.Mesh.Positions, s.Mesh.Weights["grass"]; p[11].Y() != 2 || p[12].Y() != 0 || p[13].Y() != 3 || w[11] != .5 || w[12] != 0 || w[13] != .5 {
				t.Fatal("missing placements or weight transfer", p[11:14], w)
			}
			// Ordinary modes use Center and Delta, ignoring stored instance points.
			ordinary := op
			ordinary.Mode = op.InstanceMode
			one := modifierResult(t, base, ordinary)
			if p := one.Positions; p[11].Y() != 0 || p[12].Y() != 1 || p[13].Y() != 0 {
				t.Fatal("ordinary operation used the point list", p[11:14])
			}
			requireEdit(t, s.Save(root, ""))
			again, err := Open(root, s.Path)
			requireEdit(t, err)
			if !reflect.DeepEqual(s.Mesh, again.Mesh) || len(again.Layer(0).Operations) != 1 {
				t.Fatal("shared operation lost during replay")
			}
			edit := again.Layer(0).Operations[0].CloneSettings()
			edit.Points[0] = matrix.Vec3{0, 3, 0}
			requireEdit(t, again.OperationAction(0, "update", edit))
			if p := again.Mesh.Positions; p[11].Y() != 0 || p[12].Y() != 4 || p[13].Y() != 3 {
				t.Fatal("moving one center left old geometry", p[11:14])
			}
			if !again.Undo() || !reflect.DeepEqual(s.Mesh, again.Mesh) || !again.Redo() {
				t.Fatal("instance update failed undo/redo")
			}
			edit.Points = nil
			if again.OperationAction(0, "update", edit) == nil {
				t.Fatal("accepted empty list")
			}
			edit.Points = op.Points
			edit.InstanceMode = "instances"
			if again.OperationAction(0, "update", edit) == nil {
				t.Fatal("accepted recursive mode")
			}
		})
	}
}

func TestModifierTextureInstanceRefinement(t *testing.T) {
	// Two islands require two insertions, each interpolating its own mask.
	base := Mesh{
		Positions: []matrix.Vec3{{}, {0, 0, 8}, {8, 0, 0}, {10, 0, 0}, {10, 0, 8}, {18, 0, 0}},
		Indices:   []uint32{0, 1, 2, 3, 4, 5},
		Weights:   map[string][]matrix.Float{"wet": {1, 0, 0, 1, 1, 1}},
	}
	op := Operation{Tool: "texture", Mode: "instances", InstanceMode: "add",
		Points: []matrix.Vec3{{2, 0, 2}, {12, 0, 2}}, Size: matrix.Vec3{.25, 0, .125},
		Strength: 2, Iterations: 1, Mask: "wet",
		Raster: &Raster{Width: 2, Height: 2, Values: []matrix.Float{1, 1, 1, 1}}}
	out := modifierResult(t, base, op)
	if len(out.Positions) != 8 || out.Positions[6].Y() != 1 || out.Positions[7].Y() != 2 {
		t.Fatalf("lost a refined instance or mask %v", out.Positions)
	}
}

func TestModifierInstanceBounds(t *testing.T) {
	source, err := Grid(2, 2, 1, 1)
	requireEdit(t, err)
	op := Operation{Tool: "mesh", Mode: "instances", Source: &source, DrawAffectedBox: true, DrawGlobalBounds: true,
		Delta: matrix.Vec3{0, 1, 0}, Scale: matrix.Vec3{2, 1, 1}, Points: []matrix.Vec3{{-3, 0, 0}, {3, 4, 0}}}
	var boxes [][2]matrix.Vec3
	op.DrawProjectionBounds(func(a, b matrix.Vec3) { boxes = append(boxes, [2]matrix.Vec3{a, b}) })
	want := [][2]matrix.Vec3{{{-5, 1, -1}, {-1, 1, 1}}, {{1, 5, -1}, {5, 5, 1}}, {{-5, 1, -1}, {5, 5, 1}}}
	if !reflect.DeepEqual(boxes, want) {
		t.Fatalf("wrong instance and global boxes %v", boxes)
	}
}
