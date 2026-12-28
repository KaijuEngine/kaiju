// Copyright (c) 2015-present Brent Farris. MIT License.
package mesh_terrain

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestFoliageAxisScalingAndOrientation(t *testing.T) {
	m, err := Grid(8, 8, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	f := Foliage{Mesh: "oak", Density: 1, MinScale: 1, MaxScale: 2, MinScaleY: 2, MaxScaleY: 4, MinScaleZ: 3, MaxScaleZ: 6, Offset: -.5, OffsetRange: 1, RandomPitch: 15}
	original := scatterTest(t, &m, f)
	if len(original) != 64 {
		t.Fatal(len(original))
	}
	for _, mode := range ToolChoices("foliage", "plantScaling") {
		f.Scaling = mode
		rows := scatterTest(t, &m, f)
		if len(rows) != len(original) || !slices.Equal(rows, scatterTest(t, &m, f)) {
			t.Fatal("scale mode changed distribution or broke replay", mode)
		}
		var independent bool
		for i, p := range rows {
			if p.Position != original[i].Position || p.Position.Y() < -.5 || p.Position.Y() > .5 || p.Rotation[0] < 0 || p.Rotation[0] > 15 {
				t.Fatal(p)
			}
			if mode == "uniform" {
				if p != original[i] || p.Scale != matrix.NewVec3XYZ(p.Scale.X()) {
					t.Fatalf("uniform: %+v", p)
				}
				continue
			}
			x, y, z := p.Scale.X(), p.Scale.Y()/2, p.Scale.Z()/3
			if min(x, y, z) < 1 || max(x, y, z) > 2 {
				t.Fatal("scale out of range", p)
			}
			if mode == "lockXY" && matrix.Abs(x-y) > .00001 || mode == "lockXZ" && matrix.Abs(x-z) > .00001 || mode == "lockYZ" && matrix.Abs(y-z) > .00001 {
				t.Fatal(mode, p)
			}
			independent = independent || min(matrix.Abs(x-y), matrix.Abs(y-z), matrix.Abs(z-x)) > .00001
		}
		if independent != (mode == "free") {
			t.Fatal("unexpected axis coupling", mode)
		}
	}
	m.Normals = make([]matrix.Vec3, len(m.Positions))
	for i := range m.Normals {
		m.Normals[i] = matrix.Vec3{1, 1, 0}.Normal()
	}
	f.RandomPitch, f.AlignNormal, f.AverageNormal, f.AlignMaxAngle = 0, true, true, 15
	for _, p := range scatterTest(t, &m, f) {
		up := matrix.QuaternionFromEuler(p.Rotation).Rotate(matrix.Vec3Up())
		if matrix.Abs(up.Y()-matrix.Cos(matrix.Deg2Rad(matrix.Float(15)))) > .0001 {
			t.Fatal("tilt limit", p)
		}
	}
}

func TestFoliagePaintFilters(t *testing.T) {
	m, err := Grid(8, 8, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	m.Weights = map[string][]matrix.Float{"grass": {.75, .75, .75, .75}, "water": {.25, .25, .25, .25}}
	m.Colors = make([]matrix.Color, len(m.Positions))
	for i, p := range m.Positions {
		m.Colors[i] = matrix.Color{.5, .2, .75, 1}
		if p.X() < 0 {
			m.Colors[i][0] = 0
		}
	}
	f := Foliage{Mesh: "fern", Density: 4, Mask: "grass", MinWeight: .75, ExcludeMask: "water", ExcludeWeight: .25, RedMask: "above", RedThreshold: .25, GreenMask: "below", GreenThreshold: .3, BlueMask: "above", BlueThreshold: .75, AlphaMask: "above", AlphaThreshold: 1}
	plants := scatterTest(t, &m, f)
	if len(plants) < 20 {
		t.Fatal("missed eligible plants", len(plants))
	}
	for _, p := range plants {
		if p.Position.X() < 0 {
			t.Fatal("red interpolation", p)
		}
	}
	for _, edit := range []func(*Foliage){
		func(f *Foliage) { f.MinWeight = .8 },
		func(f *Foliage) { f.ExcludeWeight = .2 },
		func(f *Foliage) { f.GreenThreshold = .1 },
		func(f *Foliage) { f.BlueThreshold = .8 },
		func(f *Foliage) { f.AlphaMask = "below"; f.AlphaThreshold = .99 },
	} {
		changed := f
		edit(&changed)
		if len(scatterTest(t, &m, changed)) != 0 {
			t.Fatal("filter ignored", changed)
		}
	}
}

func TestFoliageSingleRadiusAndValidation(t *testing.T) {
	m, err := Grid(8, 8, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New("Trees", m)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Edit(func(d *Document) error { d.Foliage = []Foliage{{Mesh: "fir", SingleRadius: 2}}; return nil }); err != nil {
		t.Fatal(err)
	}
	add := func(x matrix.Float) error {
		return s.EditFoliage(0, FoliageEdit{Action: "single", Center: matrix.Vec3{x, 0, 0}})
	}
	if add(0) != nil || add(1) == nil || add(2) != nil || len(s.Placements) != 2 || s.Doc.Foliage[0].NextPin != 2 {
		t.Fatal("single radius failed", s.Placements)
	}
	if !s.Undo() || len(s.Placements) != 1 || !s.Redo() || len(s.Placements) != 2 {
		t.Fatal("single radius undo/redo")
	}
	for _, bad := range []Foliage{{Scaling: "bad"}, {MinScaleY: 3, MaxScaleY: 1}, {MaxScaleZ: -1}, {SingleRadius: -1}, {OffsetRange: -1}, {RandomPitch: 181}, {AlignMaxAngle: -1}, {RedMask: "bad"}, {BlueThreshold: 2}, {MinWeight: 2}, {ExcludeWeight: -1}} {
		bad.Mesh = "fern"
		bad.Hidden = true
		if ValidateFoliage([]Foliage{bad}) == nil {
			t.Fatal("accepted", bad)
		}
	}
}
