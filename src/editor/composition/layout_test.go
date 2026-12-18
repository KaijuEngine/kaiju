package composition

import (
	"kaijuengine.com/matrix"
	"slices"
	"testing"
)

func TestArrange(t *testing.T) {
	items := []Item{
		{"b", Box{matrix.Vec2{0, -1}, matrix.Vec2{2, 2}}},
		{"c", Box{matrix.Vec2{5, 6}, matrix.Vec2{7, 7}}},
		{"a", Box{matrix.Vec2{-7, -5}, matrix.Vec2{-4, -3}}},
	}
	original := slices.Clone(items)
	for _, test := range []struct {
		op   string
		want matrix.Vec2
	}{
		{"left", matrix.Vec2{-7, 0}}, {"right", matrix.Vec2{5, 0}}, {"centerX", matrix.Vec2{-1, 0}},
		{"bottom", matrix.Vec2{0, -4}}, {"top", matrix.Vec2{0, 5}}, {"centerY", matrix.Vec2{0, .5}},
		{"distributeX", matrix.Vec2{-.5, 0}}, {"distributeY", matrix.Vec2{0, 1}},
	} {
		got, err := Arrange(items, test.op)
		if err != nil || got["b"] != test.want {
			t.Errorf("%s got %v, %v", test.op, got, err)
		}
	}
	if !slices.Equal(items, original) {
		t.Fatal("modified caller's selection")
	}
	if _, err := Arrange(items[:2], "distributeX"); err == nil {
		t.Fatal("accepted two items")
	}
	if _, err := Arrange(items, "leftX"); err == nil {
		t.Fatal("accepted invalid operation")
	}
	items[2].ID = "b"
	if _, err := Arrange(items, "left"); err == nil {
		t.Fatal("accepted duplicate IDs")
	}
}

func TestIndependentSnaps(t *testing.T) {
	box := Box{matrix.Vec2{-1.125, .125}, matrix.Vec2{1, 1.875}}
	targets := []Box{{matrix.Vec2{1.125, -2}, matrix.Vec2{4, 4.25}}}
	s := Snapping{Tolerance: .25, Degrees: 15, GridSize: matrix.Vec2{.5, .25}, CameraBounds: Box{matrix.Vec2{-1.25, -3}, matrix.Vec2{3, 2}}}
	check := func(want matrix.Vec2) {
		t.Helper()
		if got := Snap(box, targets, s); got != want {
			t.Errorf("%+v: got %v want %v", s, got, want)
		}
	}
	check(matrix.Vec2{})
	s.Edges = true
	check(matrix.Vec2{.125, 0})
	s.Edges, s.Centers = false, true
	check(matrix.Vec2{0, .125})
	s.Centers, s.Camera = false, true
	check(matrix.Vec2{-.125, .125})
	s.Camera, s.Grid = false, true
	check(matrix.Vec2{.125, .125})
	s.Grid = false
	s.GuidesX = []matrix.Float{1.12, 1.0625, 5}
	s.GuidesY = []matrix.Float{1}
	check(matrix.Vec2{.0625, 0})
	m := MatchGuides(box, targets, s)
	if !m.Active[1] || m.Guide != (matrix.Vec2{1.0625, 1}) {
		t.Fatal("lost exact guide", m)
	}
	if SnapRotation(-26, s) != -26 {
		t.Fatal("unexpected snap")
	}
	s.Rotation = true
	if SnapRotation(-26, s) != -30 {
		t.Fatal("negative rotation")
	}
}
