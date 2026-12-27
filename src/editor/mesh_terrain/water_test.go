package mesh_terrain

import (
	"kaijuengine.com/matrix"
	"testing"
)

func waterSession(t *testing.T) *Session {
	t.Helper()
	m, err := Grid(16, 16, 16, 16)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New("Water", m)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestWaterFoliageExclusionAndLayerCopy(t *testing.T) {
	s := waterSession(t)
	op := DefaultOperation("water")
	op.Points = []matrix.Vec3{{-8, 0, 0}, {8, 0, 0}}
	op.WaterWidth = 6
	if err := s.Apply(op); err != nil {
		t.Fatal(err)
	}
	id := s.Mesh.Water[0].ID
	if err := s.LayerAction("duplicate"); err != nil {
		t.Fatal(err)
	}
	if len(s.Mesh.Water) != 2 || s.Mesh.Water[1].ID == id {
		t.Fatal("copy inherited Stage identity")
	}
	copyID := s.Mesh.Water[1].ID
	if err := s.LayerActionAt(0, "hide"); err != nil {
		t.Fatal(err)
	}
	if len(s.Mesh.Water) != 1 || s.Mesh.Water[0].ID != copyID {
		t.Fatal("hidden source changed copied identity")
	}
	if err := s.Edit(func(d *Document) error {
		d.Foliage = []Foliage{{Mesh: "fern", ExcludeMask: "Water", ExcludeWeight: .5, Density: 3}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(s.Placements) == 0 {
		t.Fatal("missing dry foliage")
	}
	for _, p := range s.Placements {
		if matrix.Abs(p.Position.Z()) < 3 {
			t.Fatal("plant in water", p.Position)
		}
	}
}

func TestWaterAngleShelfAndBankWeights(t *testing.T) {
	s := waterSession(t)
	op := DefaultOperation("water")
	op.Points = []matrix.Vec3{{-8, -2, 0}, {8, -2, 0}}
	op.WaterAngle, op.WaterBank, op.WaterShelf, op.WaterRamp = 45, 1, 1, 2
	op.Outputs = []ModifierOutput{{Channel: "Sand", Source: "coverage", WaterBank: 4, Blend: "max"}, {Channel: "Reed", Source: "sample", Scale: .5}}
	if err := s.Apply(op); err != nil {
		t.Fatal(err)
	}
	const center = 144
	if s.Mesh.Positions[center].Y() != -4 || s.Mesh.Positions[center+17*3].Y() != -2 || s.Mesh.Positions[center+17*2].Y() != -3 || matrix.Abs(s.Mesh.Positions[center+17*5].Y()+1) > .0001 {
		t.Fatal("incorrect shelf or slope")
	}
	if s.Mesh.Weights["Reed"][center+17*2] != .5 || s.Mesh.Weights["Sand"][center+17*6] != .5 || s.Mesh.Weights["Water"][center+17*6] != 0 {
		t.Fatal("bank weights")
	}
	if err := s.Apply(op); err != nil || s.Mesh.Weights["Sand"][center+17*6] != .5 {
		t.Fatal("overlapping banks increased coverage", err)
	}
	op.WaterAngle = 90
	if err := s.Apply(op); err == nil {
		t.Fatal("invalid bank angle")
	}
}

func TestWaterRiverReplay(t *testing.T) {
	s := waterSession(t)
	op := DefaultOperation("water")
	op.Points = []matrix.Vec3{{-6, 0, 0}, {6, -2, 0}}
	op.WaterKnots = []matrix.Vec3{{4, 1, 4}, {8, 3, -4}}
	op.WaterMaterial = "River Graph"
	op.Segments = 4
	if err := s.Apply(op); err != nil {
		t.Fatal(err)
	}
	op.WaterKnots[0][1] = 99
	if len(s.Mesh.Water) != 1 || s.Doc.Layers[0].Operations[0].WaterKnots[0].Y() != 1 {
		t.Fatal("missing body or aliased knot state")
	}
	body := s.Mesh.Water[0]
	m := body.Mesh
	if len(m.Positions) != 10 || len(m.Indices) != 24 || m.Positions[4].Distance(m.Positions[5]) != 6 || m.UVs[9][1] <= 12 || m.Normals[0].Y() <= 0 {
		t.Fatalf("bad river strip %+v", m)
	}
	if m.Colors[0][0] != .625 || m.Colors[8][0] != .375 || m.Colors[4][2] != .125 {
		t.Fatal("flow/depth", m.Colors)
	}
	if s.Mesh.Positions[144].Y() != -3 || s.Mesh.Weights["Water"][144] != 1 || s.Mesh.Weights["Water"][0] != 0 {
		t.Fatal("bed", s.Mesh.Positions[144], s.Mesh.Weights["Water"][144])
	}
	if !s.Undo() || len(s.Mesh.Water) != 0 || s.Mesh.Positions[144].Y() != 0 || !s.Redo() || s.Mesh.Water[0].ID != body.ID {
		t.Fatal("water undo/redo")
	}
	if err := s.OperationAction(0, "duplicate", Operation{}); err != nil || len(s.Mesh.Water) != 2 || s.Mesh.Water[1].ID == body.ID {
		t.Fatal("duplicate", err)
	}
	if err := s.OperationAction(0, "hide", Operation{}); err != nil || len(s.Mesh.Water) != 1 || s.Mesh.Water[0].ID == body.ID {
		t.Fatal("hide", err)
	}
}

func TestWaterLakeOceanAndLimits(t *testing.T) {
	s := waterSession(t)
	path := DefaultOperation("drawSpline")
	path.DrawMode = "click"
	path.Mode, path.Label = "closed", "Shore"
	path.Points = []matrix.Vec3{{-5, 0, -5}, {5, 2, -5}, {5, 1, 5}, {3, 1, 3}, {-5, 0, 5}}
	if err := s.Apply(path); err != nil {
		t.Fatal(err)
	}
	op := DefaultOperation("water")
	op.Mode, op.PathLabel = "lake", "Shore"
	if err := s.Apply(op); err != nil {
		t.Fatal(err)
	}
	if s.Mesh.Positions[144].Y() != -2 || len(s.Mesh.Water[0].Mesh.Indices) != 9 {
		t.Fatal("lake", s.Mesh.Positions[144])
	}
	for i, p := range s.Mesh.Water[0].Mesh.Positions {
		if p.Y() != 0 || s.Mesh.Water[0].Mesh.Normals[i].Y() <= 0 {
			t.Fatal("shoreline", p)
		}
	}
	river := DefaultOperation("water")
	river.Points = []matrix.Vec3{{-6, 0, 0}, {6, 0, 0}}
	river.WaterDepth = 1
	if err := s.Apply(river); err != nil || s.Mesh.Positions[144].Y() != -2 {
		t.Fatal("shallower river overwrote lake", err)
	}
	op.Mode, op.Center = "ocean", matrix.Vec3{0, -8, 0}
	if err := s.Apply(op); err != nil || s.Mesh.Positions[144].Y() != -2 || s.Mesh.Water[2].Mesh.Positions[1].Y() != -8 {
		t.Fatal("ocean altered bed", err)
	}
	if err := s.OperationAction(0, "hide", Operation{}); err != nil || len(s.Mesh.Water) != 2 || s.Mesh.Positions[144].Y() != -1 {
		t.Fatal("hidden source", err)
	}
	river.Points[1] = river.Points[0]
	if err := s.Apply(river); err == nil {
		t.Fatal("accepted duplicate point")
	}
	river.Points[1] = matrix.Vec3{6, -5, 0}
	river.WaterKnots = []matrix.Vec3{{1, 1, 1}}
	if err := s.Apply(river); err == nil {
		t.Fatal("accepted mismatched knots")
	}
	river.WaterKnots = nil
	river.Points[0][1] = -5
	river.Channel = "Deep"
	if err := s.Apply(river); err != nil || s.Mesh.Weights["Deep"][0] != 0 || s.Mesh.Weights["Deep"][145] != 1 || s.Mesh.Weights["Deep"][145+17*3] != 0 {
		t.Fatal("reach limit", err)
	}
}
