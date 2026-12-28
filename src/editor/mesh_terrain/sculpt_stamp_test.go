package mesh_terrain

import (
	"encoding/json"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSculptStampDefaults(t *testing.T) {
	for _, tc := range []struct {
		id                string
		strength, falloff matrix.Float
		passes            int
	}{
		{"offset", .5, 1, 1}, {"move", 1, .5, 1}, {"smooth", .5, .5, 1},
		{"pinch", .5, .75, 1}, {"flatten", .5, .5, 1}, {"erase", .5, .5, 1},
		{"heightSculpt", .5, .85, 1}, {"heightSmooth", .5, .5, 1},
		{"heightFlatten", .5, .85, 1}, {"slopeErode", .5, .5, 20},
	} {
		op := DefaultOperation(tc.id)
		if !IsSculptStamp(tc.id) || op.Strength != tc.strength || op.Falloff != tc.falloff || op.Iterations != tc.passes {
			t.Errorf("unexpected %s brush defaults: %v/%v/%d", tc.id, op.Strength, op.Falloff, op.Iterations)
		}
	}
	if !DefaultOperation("heightFlatten").Brush.StrokeStart || DefaultOperation("slopeErode").Brush.ErosionBias != .5 {
		t.Fatal("height defaults")
	}
}

func TestSculptStampReplay(t *testing.T) {
	for _, tc := range []struct {
		id     string
		amount matrix.Float
	}{{"offset", .18}, {"heightSculpt", .06}} {
		op := DefaultOperation(tc.id)
		op.Radius = 2
		base := brushTent(0)
		m := base.Clone()
		requireBrush(t, &m, &base, op)
		if m.Positions[0].Y() != .5 {
			t.Fatal("legacy numerically specified stamp changed")
		}
		op.Brush.SculptStamp = true
		data, err := json.Marshal(op)
		if err != nil {
			t.Fatal(err)
		}
		var restored Operation
		if err := json.Unmarshal(data, &restored); err != nil {
			t.Fatal(err)
		}
		m = base.Clone()
		requireBrush(t, &m, &base, restored)
		if !matrix.ApproxTo(m.Positions[0].Y(), tc.amount, .00001) {
			t.Errorf("%s displaced by %v", tc.id, m.Positions[0])
		}
		if tc.id == "offset" && !matrix.ApproxTo(m.Positions[1].Y(), tc.amount*.75*.75*.75, .00001) {
			t.Errorf("incorrect shoulder %v", m.Positions[1])
		}
	}
}

func TestSculptStampSmoothing(t *testing.T) {
	// An uneven planar fan should stay planar without lateral drift.
	for _, id := range []string{"smooth", "heightSmooth"} {
		base := brushTent(0)
		base.Positions[1] = matrix.Vec3{-2, -2, 0}
		base.Positions[3] = matrix.Vec3{1, 1, 0}
		m := base.Clone()
		op := DefaultOperation(id)
		op.Radius, op.Strength, op.Brush.SculptStamp = .5, 1, true
		requireBrush(t, &m, &base, op)
		if m.Positions[0].Length() > .00001 {
			t.Errorf("%s moved planar center %v", id, m.Positions[0])
		}
	}
	base := brushTent(1)
	m := base.Clone()
	erosion := DefaultOperation("slopeErode")
	erosion.Brush.SculptStamp = true
	erosion.Iterations = 1
	erosion.Radius = 1
	erosion.Center = matrix.Vec3{.8, 0, 0}
	requireBrush(t, &m, &base, erosion)
	if m.Positions[0] != base.Positions[0] {
		t.Fatal("eroded below the rim-adjusted threshold")
	}
	erosion.Center = matrix.Vec3{}
	m = base.Clone()
	requireBrush(t, &m, &base, erosion)
	want := 1 - .375*(1-matrix.Tan(matrix.Deg2Rad(30)))
	if !matrix.ApproxTo(m.Positions[0].Y(), want, .00001) {
		t.Fatalf("slope center %v want %v", m.Positions[0].Y(), want)
	}
}

func TestSculptStampPlanePinchAndErase(t *testing.T) {
	base := brushTent(0)
	m := brushTent(1)
	op := DefaultOperation("flatten")
	op.Brush.SculptStamp, op.Radius, op.Falloff = true, 2, 0
	requireBrush(t, &m, &base, op)
	if !matrix.ApproxTo(m.Positions[0].Y(), .94, .00001) || m.Positions[1].Y() <= 0 {
		t.Fatal("flatten plane did not fit the surface", m.Positions)
	}
	m = brushTent(1)
	op = DefaultOperation("erase")
	op.Brush.SculptStamp, op.Radius = true, 2
	requireBrush(t, &m, &base, op)
	if !matrix.ApproxTo(m.Positions[0].Y(), .97, .00001) {
		t.Fatal("erase was not distance-limited")
	}
	m = base.Clone()
	op = DefaultOperation("pinch")
	op.Brush.SculptStamp, op.Radius, op.Delta = true, 2, matrix.Vec3Right()
	requireBrush(t, &m, &base, op)
	if m.Positions[1] != base.Positions[1] || m.Positions[2].Z() >= 1 {
		t.Fatal("pinch should damp motion along the stroke")
	}
	op = DefaultOperation("heightFlatten")
	op.Brush.SculptStamp, op.Brush.Snap, op.Brush.PlaneOrigin = true, 1, &matrix.Vec3{0, .3, 0}
	op.SetStrokeHeight(matrix.Vec3{0, 1.6, 0})
	if !matrix.ApproxTo(op.Value, 1.7, .00001) {
		t.Fatalf("expected terrain-aligned snapping, got %v", op.Value)
	}
	m = base.Clone()
	op.Radius = 2
	requireBrush(t, &m, &base, op)
	if !matrix.ApproxTo(m.Positions[0].Y(), .06, .00001) {
		t.Fatal("height flatten was not distance-limited")
	}
}

func TestSculptStampMoveStroke(t *testing.T) {
	base := brushTent(0)
	s, err := New("Move", base)
	if err != nil {
		t.Fatal(err)
	}
	op := DefaultOperation("move")
	op.Brush.SculptStamp, op.Brush.MoveAxis, op.Radius = true, "y", .5
	s.BeginStroke()
	if err := s.Apply(op); err != nil {
		t.Fatal(err)
	}
	for _, y := range []matrix.Float{4, -2, 0, 1} {
		if err := s.UpdateMoveStroke(matrix.Vec3{5, y, 2}); err != nil {
			t.Fatal(err)
		}
		if s.Mesh.Positions[0] != (matrix.Vec3{0, y, 0}) || !slices.Equal(s.Mesh.Positions[1:], base.Positions[1:]) {
			t.Fatalf("drag drifted: %v", s.Mesh.Positions)
		}
	}
	s.EndStroke()
	if len(s.Layer(0).Operations) != 1 || !s.Undo() || !slices.Equal(s.Mesh.Positions, base.Positions) || !s.Redo() || s.Mesh.Positions[0].Y() != 1 {
		t.Fatal("drag did not behave as one stroke")
	}
	if s.UpdateMoveStroke(matrix.Vec3{}) == nil {
		t.Fatal("drag accepted after release")
	}
}
