package engine_entity_data_physics2d

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/shape2d"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/matrix"
)

func TestBody2DStageLifecycle(t *testing.T) {
	h := engine.NewHost("shape", nil, nil)
	parent, e := h.NewEntity(), h.NewEntity()
	h.SetEntityId(e, "body")
	e.SetParent(parent)
	parent.Transform.SetScale(matrix.Vec3{-2, 1, 1})
	e.Transform.SetPosition(matrix.Vec3{1, 2, 3})
	d := BodyEntityData{Kind: "dynamic", Mask: ^uint32(0), Layer: 1, Mass: 1, Velocity: matrix.Vec2{2, 0}}
	region := shape.ShapeEntityData{Kind: "rectangle", Size: matrix.Vec2{1, 1}}
	var load engine.ComponentLoad
	if !load.Bind(h, e, d) || !load.Bind(h, e, region) {
		t.Fatal("binding")
	}
	load.Finish(h)
	w := h.Physics2D()
	b := w.Body("body")
	if b == nil {
		t.Fatal("body must initialize after shape")
	}
	start := e.Transform.WorldPosition()
	w.Step(.5)
	pos := e.Transform.WorldPosition()
	if pos.Distance(start.Add(matrix.Vec3{1, 0, 0})) > .001 {
		t.Fatal(start, pos)
	}
	if len(w.Point(b.Position.Add(matrix.Vec2{.75, 0}), 1)) != 1 {
		t.Fatal("mirrored scale")
	}
	parent.Deactivate()
	w.Step(.5)
	if b.Enabled || e.Transform.WorldPosition() != pos {
		t.Fatal("inactive body moved")
	}
	parent.Activate()
	e.Transform.SetWorldPosition(matrix.Vec3{10, 5, 3})
	e.Transform.SetScale(matrix.Vec3{.25, .25, 1})
	b.Velocity = matrix.Vec2{}
	w.Step(.1)
	if !b.Enabled || b.Position != (matrix.Vec2{10, 5}) || len(w.Point(matrix.Vec2{10.75, 5}, 1)) != 0 {
		t.Fatal("transform refresh", b.Position)
	}
	e.ForceCleanup()
	if w.Body("body") != nil {
		t.Fatal("retained destroyed body")
	}
}

func TestBody2DValidation(t *testing.T) {
	d := BodyEntityData{Kind: "dynamic", Layer: 1, Mass: 1}
	for _, s := range []shape2d.Shape{{Kind: "circle", Radius: 1}, {Kind: "capsule", Radius: 1, Height: 3}, {Kind: "polygon", Points: []matrix.Vec2{{0, 0}, {1, 0}, {1, 1}}}} {
		if err := d.ValidateShape(s); err != nil {
			t.Fatal(err)
		}
	}
	concave := shape2d.Shape{Kind: "polygon", Points: []matrix.Vec2{{0, 0}, {2, 0}, {1, 1}, {2, 2}, {0, 2}}}
	if d.ValidateShape(concave) == nil {
		t.Fatal("accepted concave dynamic shape")
	}
	d.Kind = "static"
	if err := d.ValidateShape(concave); err != nil {
		t.Fatal(err)
	}
	d.OneWay, d.Trigger = true, true
	if d.Validate() == nil {
		t.Fatal("one-way trigger")
	}
}
