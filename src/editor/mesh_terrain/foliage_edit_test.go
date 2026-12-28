package mesh_terrain

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func plantedGrid(t *testing.T, density matrix.Float) *Session {
	t.Helper()
	m, err := Grid(8, 8, 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New("Garden", m)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Edit(func(d *Document) error {
		d.Foliage = []Foliage{{Mesh: "grass", Density: density, RandomYaw: true, MinScale: .6, MaxScale: 1.2}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFoliageSingleFollowsSculpt(t *testing.T) {
	s := plantedGrid(t, 0)
	p := matrix.Vec3{-.25, 0, .5}
	for _, pos := range []matrix.Vec3{p, {4.5, 2, .5}} {
		if err := s.EditFoliage(0, FoliageEdit{Action: "single", Center: pos}); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.Placements) != 2 || s.Placements[0].Position != p || s.Placements[1].Position != (matrix.Vec3{4, 0, .5}) {
		t.Fatalf("failed to snap pins to mesh %+v", s.Placements)
	}
	if err := s.Apply(Operation{Tool: "heightSculpt", Strength: 2, Radius: 2}); err != nil {
		t.Fatal(err)
	}
	if s.Placements[0].Position.Y() != 2 || s.Placements[1].Position.Y() != 0 {
		t.Fatalf("expected one pin to follow local sculpt %+v", s.Placements)
	}
	selected := s.SelectFoliage(0, p, 6, true)
	if len(selected) != 2 {
		t.Fatal(selected)
	}
	if err := s.EditFoliage(0, FoliageEdit{Action: "erase", Candidates: selected}); err != nil {
		t.Fatal(err)
	}
	if len(s.Placements) != 0 || len(s.Doc.Foliage[0].Pins) != 0 || !s.Undo() || len(s.Placements) != 2 {
		t.Fatal("manual erase or undo failed")
	}
}

func TestFoliageSelectMoveReapply(t *testing.T) {
	s := plantedGrid(t, 2)
	initial := slices.Clone(s.Placements)
	p := initial[7]
	ids := s.SelectFoliage(0, p.Position, .5, false)
	if len(ids) != 1 || ids[0] != p.Candidate {
		t.Fatal(ids)
	}
	center := matrix.Vec3{1.5, 0, -2}
	if err := s.EditFoliage(0, FoliageEdit{Action: "move", Candidates: ids, Center: center}); err != nil {
		t.Fatal(err)
	}
	p.Position = center
	if len(s.Placements) != len(initial) || !slices.Contains(s.Placements, p) {
		t.Fatal("move changed plant count, yaw or scale")
	}
	if err := s.EditFoliage(0, FoliageEdit{Action: "erase", Candidates: ids}); err != nil {
		t.Fatal(err)
	}
	if len(s.Placements) != len(initial)-1 {
		t.Fatal("erased candidate returned")
	}
	if err := s.EditFoliage(0, FoliageEdit{Action: "reapply", Radius: .1, Center: center}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.Placements, initial) {
		t.Fatal("reapply did not restore procedural placement")
	}
}

func TestFoliageFillAndPaint(t *testing.T) {
	s := plantedGrid(t, 2)
	initial := slices.Clone(s.Placements)
	if err := s.EditFoliage(0, FoliageEdit{Action: "paint", Radius: 2}); err != nil {
		t.Fatal(err)
	}
	if len(s.Placements) == 0 || len(s.Placements) >= len(initial) || s.Doc.Foliage[0].Mask == "" {
		t.Fatal("expected a new local density mask")
	}
	painted := slices.Clone(s.Placements)
	s.BeginStroke()
	if err := s.EditFoliage(0, FoliageEdit{Action: "paint", Radius: 5, Strength: -1}); err != nil {
		t.Fatal(err)
	}
	if len(s.Placements) != 0 {
		t.Fatal("inverse paint left plants")
	}
	s.CancelStroke()
	if !slices.Equal(painted, s.Placements) {
		t.Fatal("cancel failed")
	}
	if err := s.EditFoliage(0, FoliageEdit{Action: "fill"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(initial, s.Placements) {
		t.Fatal("fill failed")
	}
	if err := s.LayerAction("lock"); err != nil {
		t.Fatal(err)
	}
	if err := s.EditFoliage(0, FoliageEdit{Action: "paint", Radius: 2}); err == nil {
		t.Fatal("paint on locked layer")
	}
}

func TestFoliageEraseRespectsSpacing(t *testing.T) {
	s := plantedGrid(t, 30)
	if err := s.Edit(func(d *Document) error { d.Foliage[0].Spacing = .65; return nil }); err != nil {
		t.Fatal(err)
	}
	before := slices.Clone(s.Placements)
	if err := s.EditFoliage(0, FoliageEdit{Action: "erase", Radius: 2}); err != nil {
		t.Fatal(err)
	}
	expected := slices.DeleteFunc(before, func(p Placement) bool { return p.Position.Length() <= 2 })
	if !slices.Equal(s.Placements, expected) {
		t.Fatal("erase refilled the removed spacing cells or modified neighbors")
	}
}
