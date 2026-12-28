// Copyright (c) 2015-present Brent Farris. MIT License.
package mesh_terrain

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestFoliageGroupedBrush(t *testing.T) {
	s := plantedGrid(t, 0)
	err := s.Edit(func(d *Document) error {
		d.Foliage = []Foliage{
			{Mesh: "a", BrushGroup: "forest", Mask: "fern"},
			{Mesh: "b", BrushGroup: "forest", Mask: "fern"},
			{Mesh: "c", BrushGroup: "forest"},
			{Mesh: "d", BrushGroup: "forest", Hidden: true},
			{Mesh: "e", BrushGroup: "desert"},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dab := func(action string) {
		t.Helper()
		if err := s.EditFoliage(0, FoliageEdit{Action: action, Radius: 3, Strength: .5}); err != nil {
			t.Fatal(err)
		}
	}
	s.BeginStroke()
	dab("paint")
	s.EndStroke()
	if s.Mesh.Weights["fern"][40] != .5 || s.Mesh.Weights["Foliage1"][40] != .5 || len(s.Layer(0).Operations) != 2 {
		t.Fatal("group reapplied shared mask")
	}
	for i, f := range s.Doc.Foliage {
		if (i < 3) != (f.Density == 1) {
			t.Fatal("wrong species edited", i, f)
		}
	}
	if !s.Undo() || len(s.Layer(0).Operations) != 0 || s.Doc.Foliage[2].Mask != "" {
		t.Fatal("group undo split")
	}
	dab("single")
	if len(s.Placements) != 3 {
		t.Fatal(s.Placements)
	}
	if err := s.EditFoliage(0, FoliageEdit{Action: "erase", Candidates: []uint64{firstManualPlant}}); err != nil || len(s.Placements) != 2 || s.Placements[0].Species != 1 {
		t.Fatal("candidate leaked across species", err)
	}
	dab("erase")
	if len(s.Placements) != 0 {
		t.Fatal("area erase missed species")
	}
	if err := s.Edit(func(d *Document) error { d.Foliage[0].SingleMode = "cycle"; return nil }); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		dab("single")
		if len(s.Placements) != i+1 || s.Placements[i].Species != i {
			t.Fatal("cycle", s.Placements)
		}
	}
	if err := s.Edit(func(d *Document) error { d.Foliage[0].SingleMode = "all"; d.Foliage[2].SingleRadius = 2; return nil }); err != nil {
		t.Fatal(err)
	}
	if s.EditFoliage(0, FoliageEdit{Action: "single"}) == nil || s.Doc.Foliage[0].NextPin != 2 || len(s.Placements) != 3 {
		t.Fatal("partial group edit on failure")
	}
}

func TestFoliageSelectiveReapply(t *testing.T) {
	s := plantedGrid(t, 1)
	first, second := s.Placements[0].Candidate, s.Placements[1].Candidate
	apply := func(action string, ids ...uint64) {
		t.Helper()
		if err := s.EditFoliage(0, FoliageEdit{Action: action, Candidates: ids}); err != nil {
			t.Fatal(err)
		}
	}
	set := func(fn func(*Foliage)) {
		t.Helper()
		if err := s.Edit(func(d *Document) error { fn(&d.Foliage[0]); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	apply("move", first)
	apply("erase", second)
	apply("single")
	set(func(f *Foliage) { f.ReapplyExclusions = true })
	apply("reapply")
	if p := s.Doc.Foliage[0].Pins; len(p) != 2 || p[0].Candidate != first {
		t.Fatal("exclusions", p)
	}
	set(func(f *Foliage) { f.ReapplyExclusions = false; f.ReapplyMoves = true })
	apply("reapply")
	if p := s.Doc.Foliage[0].Pins; len(p) != 1 || !p[0].Manual() {
		t.Fatal("moves", p)
	}
	set(func(f *Foliage) { f.Density = 0; f.ReapplyMoves = false })
	for _, change := range []func(*Foliage){
		func(f *Foliage) { f.MinSlope = 5; f.ReapplySlope = true },
		func(f *Foliage) { f.MinHeight = 1; f.MaxHeight = 2; f.ReapplyHeight = true },
		func(f *Foliage) { f.RedMask = "below"; f.RedThreshold = .1; f.ReapplyColor = true },
		func(f *Foliage) { f.Mask = "absent"; f.ReapplyMask = true },
	} {
		set(change)
		apply("reapply")
		if len(s.Placements) != 0 || !s.Doc.Foliage[0].Pins[0].Suppressed || !s.Undo() || len(s.Placements) != 1 || !s.Undo() {
			t.Fatal("filter did not suppress reversibly", s.Placements)
		}
	}
	set(func(f *Foliage) { f.Spacing = 2; f.ReapplySpacing = true })
	if err := s.EditFoliage(0, FoliageEdit{Action: "single", Center: matrix.Vec3{.5, 0, 0}}); err != nil {
		t.Fatal(err)
	}
	apply("reapply", firstManualPlant)
	if len(s.Placements) != 1 || s.Placements[0].Candidate != firstManualPlant+1 {
		t.Fatal("spacing moved unselected pin")
	}
	set(func(f *Foliage) { f.Spacing = .25 })
	apply("reapply")
	if len(s.Placements) != 2 {
		t.Fatal("reapplying relaxed spacing should restore pin")
	}
}
