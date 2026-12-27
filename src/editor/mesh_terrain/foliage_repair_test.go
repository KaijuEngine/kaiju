package mesh_terrain

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestFoliageRepairAfterTopologyChange(t *testing.T) {
	s := plantedGrid(t, 0)
	place := func(e FoliageEdit) {
		t.Helper()
		if err := s.EditFoliage(0, e); err != nil {
			t.Fatal(err)
		}
	}
	place(FoliageEdit{Action: "single", Center: matrix.Vec3{1.25, 0, -.25}})
	place(FoliageEdit{Action: "single", Center: matrix.Vec3{-.25, 0, .25}})
	ids := s.AllFoliageCandidates(0)
	if err := s.Apply(Operation{Tool: "heightSculpt", Strength: 2, Radius: 3}); err != nil {
		t.Fatal(err)
	}
	before := slices.Clone(s.Placements)
	if err := s.Apply(Operation{Tool: "resection", SectionsX: 2}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(before, s.Placements) || len(s.InvalidFoliageCandidates(0)) != 0 {
		t.Fatal("resection detached pins with unchanged topology")
	}
	if err := s.Edit(func(d *Document) error {
		for i := 0; i < len(d.Base.Indices); i += 3 {
			d.Base.Indices[i], d.Base.Indices[i+1], d.Base.Indices[i+2] = d.Base.Indices[i+1], d.Base.Indices[i+2], d.Base.Indices[i]
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(s.Placements) != 0 || !slices.Equal(s.InvalidFoliageCandidates(0), ids) {
		t.Fatal("detached pins missing from selection")
	}
	if err := s.EditFoliage(0, FoliageEdit{Action: "snap", Candidates: []uint64{ids[0], 5}}); err == nil || len(s.Placements) != 0 {
		t.Fatal("partial snap")
	}
	place(FoliageEdit{Action: "snap", Candidates: ids})
	if !slices.Equal(s.Placements, before) || len(s.InvalidFoliageCandidates(0)) != 0 {
		t.Fatalf("expected previous positions %v, got %v", before, s.Placements)
	}
	if !s.Undo() || len(s.InvalidFoliageCandidates(0)) != 2 || !s.Redo() {
		t.Fatal("snap undo/redo")
	}
	place(FoliageEdit{Action: "transform", Candidates: ids, Offset: &matrix.Vec3{0, 1, 0}, Rotation: &matrix.Vec3{0, 30, 0}})
	if !slices.Equal(s.InvalidFoliageCandidates(0), ids) {
		t.Fatal("floating transform not found")
	}
	place(FoliageEdit{Action: "snap", Candidates: ids})
	if s.Placements[0].Rotation.Y() != 30 || len(s.InvalidFoliageCandidates(0)) != 0 {
		t.Fatal("snap lost rotation or kept offset")
	}
}

func TestFoliageDensityBrush(t *testing.T) {
	s := plantedGrid(t, 4)
	if err := s.Edit(func(d *Document) error {
		f := &d.Foliage[0]
		f.EraseDensity = .5
		f.ReapplyDensity = true
		f.DensityAdjustmentFactor = .5
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	apply := func(action string, radius matrix.Float) {
		t.Helper()
		if err := s.EditFoliage(0, FoliageEdit{Action: action, Radius: radius}); err != nil {
			t.Fatal(err)
		}
	}
	apply("erase", 2)
	if n := len(s.SelectFoliage(0, matrix.Vec3{}, 2, true)); n != 25 {
		t.Fatal("expected 25 remaining in erase brush", n)
	}
	rev := s.Revision
	apply("erase", 2)
	if s.Revision != rev || !s.Undo() {
		t.Fatal("erase failed to stop at target density")
	}
	s.BeginStroke()
	apply("reapply", 20)
	apply("reapply", 20)
	s.EndStroke()
	if len(s.Placements) != 128 || !s.Undo() || len(s.Placements) != 256 {
		t.Fatal("repeated stroke changed the target")
	}
	if err := s.Edit(func(d *Document) error { d.Foliage[0].DensityAdjustmentFactor = 1.5; return nil }); err != nil {
		t.Fatal(err)
	}
	apply("reapply", 20)
	if len(s.Placements) != 384 {
		t.Fatal("density increase failed", len(s.Placements))
	}
	apply("reapply", 20)
	if len(s.Placements) != 576 {
		t.Fatal("new stroke did not increase the previous count", len(s.Placements))
	}
}
