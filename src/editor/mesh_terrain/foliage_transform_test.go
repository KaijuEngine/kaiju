// Copyright (c) 2015-present Brent Farris. MIT License.
package mesh_terrain

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestFoliageTransform(t *testing.T) {
	s := plantedGrid(t, 2)
	old := slices.Clone(s.Placements)
	p := old[2]
	ids := []uint64{p.Candidate}
	do := func(e FoliageEdit) {
		t.Helper()
		if err := s.EditFoliage(0, e); err != nil {
			t.Fatal(err)
		}
	}
	r, v, d := matrix.Vec3{12, 53, -6}, matrix.Vec3{.5, 2, 1}, matrix.Vec3{.1, -.25, .5}
	do(FoliageEdit{Action: "transform", Candidates: ids, Rotation: &r, Scale: &v, Offset: &d})
	want := slices.Clone(old)
	want[2].Rotation = r
	want[2].Scale = v
	want[2].Position.AddAssign(d)
	r[0] = 90
	clone := s.Clone()
	clone.Doc.Foliage[0].Overrides[0].Scale[1] = 3
	if !slices.Equal(want, s.Placements) || len(s.Doc.Foliage[0].Pins) != 0 || !s.Undo() || !slices.Equal(old, s.Placements) || !s.Redo() || !slices.Equal(want, s.Placements) {
		t.Fatal("override moved neighbors, pinned the plant, aliased a clone or did not survive undo")
	}
	do(FoliageEdit{Action: "resetTransform", Candidates: ids, Reset: []string{"rotation"}})
	want[2].Rotation = p.Rotation
	if !slices.Equal(want, s.Placements) {
		t.Fatal("partial reset lost unrelated fields")
	}
	if err := s.Edit(func(doc *Document) error { doc.Foliage[0].ReapplyScale = true; return nil }); err != nil {
		t.Fatal(err)
	}
	do(FoliageEdit{Action: "reapply", Center: want[2].Position, Radius: .01})
	want[2].Scale = p.Scale
	if !slices.Equal(want, s.Placements) {
		t.Fatal("selective reapply failed")
	}
	do(FoliageEdit{Action: "resetTransform", Candidates: ids})
	if !slices.Equal(s.Placements, old) || len(s.Doc.Foliage[0].Overrides) != 0 {
		t.Fatal("reset did not regenerate")
	}
	rev := s.Revision
	for _, bad := range []FoliageEdit{
		{Action: "transform", Candidates: ids},
		{Action: "transform", Candidates: ids, Scale: &matrix.Vec3{1, 0, 2}},
		{Action: "transform", Candidates: []uint64{p.Candidate, p.Candidate}, Rotation: &r},
		{Action: "transform", Candidates: []uint64{p.Candidate, firstManualPlant}, Rotation: &r},
		{Action: "resetTransform", Candidates: ids},
		{Action: "resetTransform", Candidates: ids, Reset: []string{"foo"}},
		{Action: "move", Candidates: ids, Offset: &d},
	} {
		if s.EditFoliage(0, bad) == nil || s.Revision != rev {
			t.Fatal("invalid edit changed the source", bad)
		}
	}
}

func TestFoliageTransformManualPin(t *testing.T) {
	s := plantedGrid(t, 0)
	apply := func(action string, ids ...uint64) {
		t.Helper()
		if err := s.EditFoliage(0, FoliageEdit{Action: action, Center: matrix.Vec3{2, 0, 1}, Candidates: ids}); err != nil {
			t.Fatal(err)
		}
	}
	apply("single")
	id := s.Placements[0].Candidate
	tr := FoliageEdit{Action: "transform", Candidates: []uint64{id}, Rotation: &matrix.Vec3{}, Offset: &matrix.Vec3{1, .25, 0}}
	if err := s.EditFoliage(0, tr); err != nil {
		t.Fatal(err)
	}
	apply("move", id)
	if s.Placements[0].Position != (matrix.Vec3{3, .25, 1}) || s.Placements[0].Rotation != matrix.Vec3Zero() {
		t.Fatal(s.Placements)
	}
	apply("resetTransform", id)
	if s.Placements[0].Position != (matrix.Vec3{2, 0, 1}) || !s.Undo() {
		t.Fatal("reset erased the manual target")
	}
	apply("erase", id)
	if len(s.Doc.Foliage[0].Overrides) != 0 || !s.Undo() || len(s.Doc.Foliage[0].Overrides) != 1 {
		t.Fatal("dangling transform on erase or undo")
	}
	if err := s.Edit(func(doc *Document) error { doc.Foliage[0].Hidden = true; return nil }); err != nil {
		t.Fatal(err)
	}
	apply("resetTransform", id)
	if len(s.Doc.Foliage[0].Overrides) != 0 || len(s.Doc.Foliage[0].Pins) != 1 {
		t.Fatal("hidden pin reset failed")
	}
}
