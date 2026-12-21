package agents_test

import (
	"testing"

	"kaijuengine.com/box3d"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/agents"
)

func TestMotorAgainstWorld(t *testing.T) {
	def := box3d.DefaultWorldDef()
	scene := agents.Box3D{World: box3d.CreateWorld(&def), Filter: box3d.DefaultQueryFilter()}
	defer box3d.DestroyWorld(scene.World)
	block := func(x, y, hx, hy float32, sensor bool) box3d.BodyId {
		d := box3d.DefaultBodyDef()
		d.Position = box3d.Pos{X: x, Y: y}
		id := box3d.CreateBody(scene.World, &d)
		h := box3d.MakeBoxHull(hx, hy, 3)
		shape := box3d.DefaultShapeDef()
		shape.IsSensor = sensor
		box3d.CreateHullShape(id, &shape, &h.Base)
		return id
	}
	block(5, -.5, 6, .5, false)
	scene.Self = block(1.5, .5, .1, .5, false)
	block(2, .5, .1, .5, true)
	wall := block(5, .5, .02, .5, false)
	block(8, .04, .5, .04, false)
	block(9, 1.25, .5, .1, false)
	box3d.WorldStep(scene.World, 1.0/60, 1)
	c := &scene
	start := nav.Position{1, 0, 0}
	if p, hit := c.Walk(start, nav.Position{6, 0, 0}, .2, 1, .11); !hit || p[0] < 4.7 || p[0] > 4.81 {
		t.Fatalf("thin wall, sensor or self filter: %v %v", p, hit)
	}
	if p, hit := c.Vertical(nav.Position{9, 0, 0}, 1, .2, 1); !hit || p[1] < .1 || p[1] > .16 {
		t.Fatalf("headroom: %v %v", p, hit)
	}
	if p, hit := c.Walk(nav.Position{7, 0, 0}, nav.Position{1, 0, 0}, .2, 1, .11); hit || p[1] < .07 || p[1] > .11 {
		t.Fatalf("low step: %v %v", p, hit)
	}
	if floor := c.Floor(start, .2, .1); floor < -.02 || floor > .02 {
		t.Fatalf("support: %v", floor)
	}
	asset, err := (nav.TerrainBaker{}).Bake(t.Context(), nav.Source{Faces: []nav.Face{
		{Points: [3]nav.Position{{0, 0, -2}, {10, 0, 2}, {10, 0, -2}}, Area: nav.Walk},
		{Points: [3]nav.Position{{0, 0, -2}, {0, 0, 2}, {10, 0, 2}}, Area: nav.Walk},
	}}, []nav.Profile{{Name: "p", Radius: .2, Height: 1, Step: .11, Grade: 1, Speed: 3}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := nav.Open(asset, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := agents.New(r, agents.Options{Collision: func(string, nav.Position, float32) agents.Collision { return c }})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.MoveTo("a", start, nav.Position{7, 0, 0}, "p"); err != nil {
		t.Fatal(err)
	}
	run := func() {
		for range 160 {
			if err := w.Step(1.0/60, 128); err != nil {
				t.Fatal(err)
			}
		}
	}
	run()
	a, _ := w.Agent("a")
	if a.Status != nav.Blocked || a.Position[0] < 4.7 || a.Position[0] > 4.81 || a.Position[1] < -.02 {
		t.Fatalf("agent crossed obstacle or lost support: %+v", a)
	}
	box3d.DestroyBody(wall)
	run()
	if w.NavStatus("a") != nav.Arrived {
		a, _ = w.Agent("a")
		t.Fatalf("agent did not resume: %+v", a)
	}
}
