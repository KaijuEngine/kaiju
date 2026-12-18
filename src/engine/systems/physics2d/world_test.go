package physics2d

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func block(x, y scalar) Contour {
	return Contour{Closed: true, Points: []vec{{-x, -y}, {x, -y}, {x, y}, {-x, y}}}
}
func makeBody(t *testing.T, w *World, id, kind string, at vec, c ...Contour) *Body {
	t.Helper()
	s := DefaultSettings()
	s.Kind = kind
	b, err := w.Add(id, s, c)
	if err != nil {
		t.Fatal(err)
	}
	b.Position = at
	return b
}

func TestMasksTriggersAndRaycast(t *testing.T) {
	var w World
	w.SetGravity(vec{})
	s := makeBody(t, &w, "sensor", "static", vec{}, block(.1, 2))
	s.Layer, s.Mask, s.Trigger = 2, 4, true
	blocked := makeBody(t, &w, "filtered", "static", vec{-1, 0}, block(.1, 1))
	blocked.Layer, blocked.Mask = 1, 0
	b := makeBody(t, &w, "mover", "dynamic", vec{-2, 0}, block(.2, .2))
	b.Layer, b.Mask, b.Velocity = 4, 3, vec{10, 0}
	w.Step(.3)
	if b.Position[0] < .99 || b.Velocity[0] != 10 || b.Grounded() || w.Stats().Triggers != 1 || w.Stats().Contacts != 0 {
		t.Fatal(b, w.Stats())
	}
	if c := b.Contacts(); len(c) != 1 || !c[0].Trigger || c[0].Other != "sensor" {
		t.Fatal(c)
	}
	if c := s.Contacts(); len(c) != 1 || c[0].Other != "mover" {
		t.Fatal(c)
	}
	w.Step(.1)
	if len(b.Contacts()) != 0 || len(s.Contacts()) != 0 {
		t.Fatal("stale contacts")
	}
	ray, ok := w.Raycast(vec{-3, 0}, vec{3, 0}, 2)
	if !ok || ray.ID != "sensor" || !ray.Trigger || matrix.Abs(ray.Point[0]+.1) > .0001 || ray.Normal[0] != -1 {
		t.Fatal(ray)
	}
	if _, ok := w.Raycast(vec{-3, 0}, vec{3, 0}, 0); ok {
		t.Fatal("zero mask hit")
	}
	if ids := w.Point(vec{}, 2); !slices.Equal(ids, []string{"sensor"}) {
		t.Fatal(ids)
	}
	s.Enabled = false
	if ids := w.Point(vec{}, 2); len(ids) > 0 {
		t.Fatal(ids)
	}
}

func TestPhysicsQueryOrderAndSegment(t *testing.T) {
	var w World
	b := makeBody(t, &w, "second", "static", vec{2, 1}, block(1, 1))
	a := makeBody(t, &w, "first", "static", vec{2, 1}, block(1, 1))
	if ids := w.Point(vec{2, 1}, 1); !slices.Equal(ids, []string{"first", "second"}) {
		t.Fatal(ids)
	}
	hit, ok := w.Raycast(vec{2, 1}, vec{4, 1}, 1)
	if !ok || hit.ID != a.ID || hit.Fraction != .5 || hit.Normal != (vec{1, 0}) || hit.Point != (vec{3, 1}) {
		t.Fatal("exit or tie", hit)
	}
	if _, ok := w.Raycast(vec{2, 1}, vec{2.5, 1}, 1); ok {
		t.Fatal("hit beyond segment")
	}
	a.Enabled = false
	hit, ok = w.Raycast(vec{0, 1}, vec{1, 1}, 1)
	if !ok || hit.ID != b.ID || hit.Fraction != 1 {
		t.Fatal("disabled or endpoint", hit)
	}
}

func TestOneWaySurfaces(t *testing.T) {
	for _, platform := range []Contour{
		block(4, .1),
		{Points: []vec{{-4, .1}, {4, .1}}},
		{Points: []vec{{4, .1}, {0, .1}, {-4, .1}}},
	} {
		var w World
		floor := makeBody(t, &w, "floor", "static", vec{}, platform)
		floor.OneWay = true
		actor := makeBody(t, &w, "actor", "dynamic", vec{0, -1}, block(.25, .5))
		actor.Velocity = vec{0, 7}
		peak := actor.Position[1]
		for i := range 150 {
			w.Step(1.0 / 60)
			peak = max(peak, actor.Position[1])
			if i < 40 && actor.Grounded() {
				t.Fatal("caught while ascending", i, actor.Position)
			}
		}
		if peak < 1 || matrix.Abs(actor.Position[1]-.6) > .001 || !actor.Grounded() {
			t.Fatal(peak, actor.Position, actor.Contacts())
		}
		actor.Velocity[1] = 5
		w.Step(1.0 / 60)
		if actor.Grounded() || actor.Position[1] < .65 {
			t.Fatal("jump blocked")
		}
		w.Remove("floor")
		if w.Body("floor") != nil || w.Stats().Bodies != 1 {
			t.Fatal(w.Stats())
		}
	}
}

func TestHolesChainsAndEdits(t *testing.T) {
	var w World
	outer, hole := block(5, 5), block(3, 3)
	slices.Reverse(hole.Points)
	terrain := makeBody(t, &w, "ring", "static", vec{}, outer, hole)
	if len(w.Point(vec{}, 1)) != 0 || len(w.Point(vec{4, 0}, 1)) != 1 {
		t.Fatal("incorrect winding")
	}
	ray, ok := w.Raycast(vec{}, vec{0, -6}, 1)
	if !ok || ray.Point != (vec{0, -3}) || ray.Normal[1] != 1 {
		t.Fatal(ray)
	}
	b := makeBody(t, &w, "box", "dynamic", vec{}, block(.5, .5))
	for range 90 {
		w.Step(1.0 / 60)
	}
	if matrix.Abs(b.Position[1]+2.5) > .001 || !b.Grounded() {
		t.Fatal(b.Position, b.Contacts())
	}
	if err := terrain.Replace([]Contour{{Points: []vec{{0, 0}, {0, 0}}}}); err == nil || terrain.ContourCount() != 2 {
		t.Fatal("bad replacement changed old geometry")
	}
	if err := terrain.Replace([]Contour{{Points: []vec{{-4, -4}, {0, -4}, {4, -4}}}}); err != nil {
		t.Fatal(err)
	}
	for range 90 {
		w.Step(1.0 / 60)
	}
	if matrix.Abs(b.Position[1]+3.5) > .001 || !b.Grounded() {
		t.Fatal(b.Position, b.Contacts())
	}
	if err := terrain.Replace(nil); err != nil {
		t.Fatal(err)
	}
	w.Step(.1)
	if b.Grounded() || b.Position[1] >= -3.5 {
		t.Fatal("retired contact", b.Position)
	}
}

func TestDynamicExchangeAndKinematicPush(t *testing.T) {
	var w World
	w.SetGravity(vec{})
	a := makeBody(t, &w, "a", "dynamic", vec{-1, 0}, block(.5, .5))
	b := makeBody(t, &w, "b", "dynamic", vec{1, 0}, block(.5, .5))
	a.Velocity, a.Restitution, b.Mass = vec{6, 0}, 1, 2
	w.Step(.25)
	if matrix.Abs(a.Velocity[0]+2) > .001 || matrix.Abs(b.Velocity[0]-4) > .001 {
		t.Fatal(a.Velocity, b.Velocity)
	}
	w.Clear()
	w.SetGravity(vec{})
	platform := makeBody(t, &w, "platform", "kinematic", vec{0, -1}, block(4, .5))
	platform.Velocity = vec{0, 1}
	rider := makeBody(t, &w, "rider", "dynamic", vec{}, block(.5, .5))
	for range 60 {
		w.Step(1.0 / 60)
	}
	if matrix.Abs(rider.Position[1]-1) > .001 || !rider.Grounded() {
		t.Fatal(rider.Position, rider.Contacts())
	}
}

func TestConcaveCornerContacts(t *testing.T) {
	var w World
	terrain := Contour{Closed: true, Points: []vec{{-4, -1}, {1, -1}, {1, 4}, {0, 4}, {0, 0}, {-4, 0}}}
	makeBody(t, &w, "corner", "static", vec{}, terrain)
	box := makeBody(t, &w, "box", "dynamic", vec{-2, .5}, block(.5, .5))
	box.Friction = 0
	for range 90 {
		box.Velocity[0] = 3
		w.Step(1.0 / 60)
		if !box.Grounded() || box.Position[0] > -.4999 {
			t.Fatal("one contact masked another", box.Position, box.Contacts())
		}
	}
	if len(box.Contacts()) != 2 || matrix.Abs(box.Position[0]+.5) > .001 {
		t.Fatal("corner contacts", box.Position, box.Contacts())
	}
}
