// Copyright (c) 2015-present Brent Farris. MIT License.
package mesh_terrain

import (
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestScatterReplaysPaintedLayer(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	grid, err := Grid(8, 8, 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New("Ground cover", grid)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(Operation{Tool: "paint", Radius: 3, Value: 1, Strength: 1, Channel: "grass"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Edit(func(d *Document) error {
		d.Foliage = []Foliage{{Mesh: "fern", Mask: "grass", Density: 4, RandomYaw: true, Seed: 42}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	original := slices.Clone(s.Placements)
	if len(original) == 0 || len(original) >= 8*8*4 {
		t.Fatalf("expected localized mask, got %d placements", len(original))
	}
	for _, hidden := range []bool{false, true, false} {
		if s.Layer(0).Hidden != hidden {
			if err := s.LayerAction("hide"); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.Save(root, ""); err != nil {
			t.Fatal(err)
		}
		s, err = Open(root, s.Path)
		if err != nil {
			t.Fatal(err)
		}
		if hidden && len(s.Placements) != 0 || !hidden && !slices.Equal(s.Placements, original) {
			t.Fatalf("placements after reloading with layer hidden=%v: %+v", hidden, s.Placements)
		}
	}
}

func scatterTest(t *testing.T, m *Mesh, species ...Foliage) []Placement {
	t.Helper()
	placements, err := Scatter(m, species)
	if err != nil {
		t.Fatal(err)
	}
	return placements
}

func TestScatterAreaAndMask(t *testing.T) {
	m := Mesh{
		Positions: []matrix.Vec3{{0, 0, 0}, {0, 0, 2}, {1, 0, 0}, {4, 0, 2}},
		Indices:   []uint32{0, 1, 2, 2, 1, 3},
		Weights:   map[string][]matrix.Float{"paint": {1, 1, 1, 1}},
	}
	f := Foliage{Mesh: "tree", Seed: 12, Density: 100, Mask: "paint", MinScale: 0.5, MaxScale: 2, RandomYaw: true}
	all := scatterTest(t, &m, f)
	if len(all) != 500 || !slices.Equal(all, scatterTest(t, &m, f)) {
		t.Fatal("area sampling did not give 500 repeatable placements")
	}
	for i, p := range all {
		id := uint64(i)
		if i >= 100 {
			id = 1<<20 | uint64(i-100)
		}
		if p.Candidate != id {
			t.Fatalf("candidate %d, want %d", p.Candidate, id)
		}
		if p.Scale.X() < 0.5 || p.Scale.X() > 2 || p.Scale != matrix.NewVec3XYZ(p.Scale.X()) || p.Rotation.Y() < 0 || p.Rotation.Y() >= 360 {
			t.Fatalf("transform out of range %+v", p)
		}
	}
	m.Weights["paint"][0] = 0
	filtered := scatterTest(t, &m, f)
	if len(filtered) <= 400 || len(filtered) >= 500 || !slices.Equal(filtered[len(filtered)-400:], all[100:]) {
		t.Fatalf("painting a vertex unexpectedly changed the other triangle, %d candidates", len(filtered))
	}
	for _, p := range filtered {
		if !slices.Contains(all, p) {
			t.Fatal("mask changed surviving placements")
		}
	}
	m.Weights = nil
	if len(scatterTest(t, &m, f)) != 0 {
		t.Fatal("missing weight channel must not cause unmasked scattering")
	}
}

func TestScatterSpacingAcrossSections(t *testing.T) {
	m := Mesh{
		Positions: []matrix.Vec3{{-2, 0, -2}, {-2, 0, 2}, {2, 0, -2}, {2, 0, 2}},
		Indices:   []uint32{0, 1, 2, 2, 1, 3},
		Sections:  []int{0, 1},
	}
	f := Foliage{Mesh: "pine", Density: 40, Spacing: 0.5}
	hidden := f
	hidden.Hidden = true
	placements := scatterTest(t, &m, hidden, f)
	if len(placements) < 10 {
		t.Fatalf("expected more than %d placements", len(placements))
	}
	for i, p := range placements {
		if p.Species != 1 || p.Scale != matrix.Vec3One() || p.Rotation != matrix.Vec3Zero() {
			t.Fatalf("incorrect placement %+v", p)
		}
		for _, q := range placements[:i] {
			if p.Position.Distance(q.Position) < f.Spacing {
				t.Fatalf("spacing violated between %v and %v", p.Position, q.Position)
			}
		}
	}
}

func TestScatterOverhang(t *testing.T) {
	m := Mesh{
		Positions: []matrix.Vec3{{0, 0, 0}, {0, 3, 4}, {2, 0, 0}},
		Indices:   []uint32{0, 1, 2, 0, 2, 1},
	}
	f := Foliage{Mesh: "vine", Density: 50, MinSlope: 100, MaxSlope: 180,
		MinHeight: 1, MaxHeight: 2, Offset: 0.5, RandomYaw: true, AlignNormal: true}
	all := scatterTest(t, &m, f)
	if len(all) == 0 {
		t.Fatal("no placements below overhang")
	}
	normal := matrix.Vec3{0, -0.8, 0.6}
	for _, p := range all {
		up := matrix.QuaternionFromEuler(p.Rotation).MultiplyVec3(matrix.Vec3Up())
		y := p.Position.Subtract(normal.Scale(f.Offset)).Y()
		if y < 1 || y > 2 || !matrix.Vec3ApproxTo(up, normal, 1e-4) ||
			matrix.Abs(p.Position.Dot(normal)-f.Offset) > 1e-5 {
			t.Fatalf("wrong placement on underside %+v with up %v", p, up)
		}
	}
}

func TestScatterValidation(t *testing.T) {
	m := Mesh{
		Positions: []matrix.Vec3{{0, 0, 0}, {0, 0, 2}, {1, 0, 0}},
		Indices:   []uint32{0, 1, 2},
	}
	for _, f := range []Foliage{
		{}, {Mesh: "test", Density: -1}, {Mesh: "test", MaxSlope: 181},
		{Mesh: "test", MinHeight: 2, MaxHeight: 1}, {Mesh: "test", MaxScale: -1},
		{Mesh: "test", Density: 1_000_001},
	} {
		if _, err := Scatter(&m, []Foliage{f}); err == nil {
			t.Fatalf("accepted invalid species %+v", f)
		}
	}
}
