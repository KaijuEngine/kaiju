package engine_entity_data_gameplay

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

func TestRouteSnapshotsStageHierarchy(t *testing.T) {
	if err := engine.EntityDataRegistrationErrors(); err != nil {
		t.Fatal(err)
	}
	var h engine.Host
	h.WorkGroup().Init()
	var load engine.ComponentLoad
	guard := h.NewEntity()
	load.Bind(&h, guard, Patrol{Wait: 1.5})
	for i, w := range []Waypoint{{Order: 2, Wait: -1}, {Order: 1, Wait: 0}} {
		c := h.NewEntity()
		c.SetParent(guard)
		c.Transform.SetLocalPosition(matrix.Vec3{matrix.Float(i + 1), 0, 1})
		load.Bind(&h, c, w)
	}
	h.NewEntity().SetParent(guard)
	load.Finish(&h)
	guard.Transform.SetScale(matrix.Vec3{2, 1, 1})
	guard.Transform.SetPosition(matrix.Vec3{10, 0, -3})
	path := Route(guard)
	guard.Transform.SetPosition(matrix.Vec3Zero())
	if len(path) != 2 || path[0] != (Stop{Position: matrix.Vec2{14, -2}, Order: 1}) || path[1] != (Stop{Position: matrix.Vec2{12, -2}, Order: 2, Wait: 1.5}) {
		t.Fatalf("wrong route: %+v", path)
	}
}

func TestCoverDrivesBothSightAndFan(t *testing.T) {
	var tr matrix.Transform
	tr.SetupRawTransform()
	c := Cover{Size: matrix.Vec2{2, 1}}
	at := func(x, z matrix.Float) Box {
		tr.SetPosition(matrix.Vec3{x, 0, z})
		return c.Box(&tr)
	}
	walls := []Box{at(0, 7), at(0, 2)}
	origin, forward, target := matrix.Vec2{}, matrix.Vec2{0, 1}, matrix.Vec2{0, 4}
	p := Patrol{SightAngle: 90, SightRange: 10, ContactRadius: .5}
	check := func(visible bool, distance matrix.Float) {
		t.Helper()
		if p.Sees(origin, forward, target, walls) != visible {
			t.Errorf("expected visibility %v", visible)
		}
		fan := p.Fan(nil, origin, forward, walls, 16)
		if len(fan) != 17 || fan[8] != (matrix.Vec2{0, distance}) {
			t.Errorf("expected center ray to end at %v, fan: %v", distance, fan)
		}
	}
	check(false, 1.5)
	walls[1] = at(-4, 2)
	check(true, 6.5)
	walls = nil
	check(true, 10)
	if p.Sees(origin, forward, matrix.Vec2{4, 1}, walls) || p.Sees(origin, forward, matrix.Vec2{0, 11}, walls) || !p.Sees(origin, forward, matrix.Vec2{0, -.4}, walls) {
		t.Fatal("field of view, range or contact check failed")
	}
	walls = []Box{at(0, 0)}
	check(false, 0)
}

func TestTransformedCover(t *testing.T) {
	var tr matrix.Transform
	tr.SetupRawTransform()
	tr.SetPosition(matrix.Vec3{3, 0, 4})
	tr.SetRotation(matrix.Vec3{0, 90, 0})
	tr.SetScale(matrix.Vec3{2, 1, 1})
	c := Cover{Size: matrix.Vec2{3, 1}, Offset: matrix.Vec2{.5, 0}}
	b := c.Box(&tr)
	center := tr.WorldMatrix()
	v := center.TransformPoint(matrix.Vec3{.5, 0, 0})
	p := matrix.Vec2{v[0], v[2]}
	if !b.Contains(p.Add(matrix.Vec2{0, 2.5}), 0) || b.Contains(p.Add(matrix.Vec2{.6, 0}), 0) || !b.Contains(p.Add(matrix.Vec2{.6, 0}), .2) {
		t.Fatalf("bad rotated footprint: %v", b)
	}
	if hit, ok := Clip(p.Add(matrix.Vec2{-2, 0}), p, []Box{b}); !ok || matrix.Abs(hit[0]-(p[0]-.5)) > .0001 {
		t.Fatalf("rotated clip: %v %v", hit, ok)
	}
}
