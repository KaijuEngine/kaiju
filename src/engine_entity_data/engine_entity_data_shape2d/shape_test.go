package engine_entity_data_shape2d

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/shape2d"
	"kaijuengine.com/matrix"
)

func TestShapeBinding(t *testing.T) {
	if err := (ShapeEntityData{}).Validate(); err != nil {
		t.Fatal(err)
	}
	for _, points := range []string{"null", "[[],[1,2]]", "[[null,0],[1,2]]", "[[1,2,3],[2,3]]", "[[1,0],[1,0]]", "[[0,0],[1,1],[1,2]]"} {
		if err := (ShapeEntityData{Kind: "edge", Points: points}).Validate(); err == nil {
			t.Errorf("invalid edge %s", points)
		}
	}
	h := engine.NewHost("shape", nil, nil)
	e := engine.NewEntity(h.WorkGroup())
	if !h.SetEntityId(e, "hotspot") {
		t.Fatal("entity ID")
	}
	d := FromShape(shape2d.Shape{Kind: "polygon", Points: []matrix.Vec2{{0, 0}, {2, 0}, {0, 2}}})
	d.Priority = 9
	d.Init(e, h)
	e.Transform.SetPosition(matrix.Vec3{2, 4, 0})
	at := matrix.Vec2{2.5, 4.5}
	if hits := shape2d.Point(Instances(h), at, 0); len(hits) != 1 || hits[0].ID != "hotspot" || hits[0].Priority != 9 {
		t.Fatal(hits)
	}
	e.Deactivate()
	if len(Instances(h)) != 0 {
		t.Error("hidden hit")
	}
	e.Activate()
	ShapeFor(e).Center = matrix.Vec2{10, 0}
	if hits := shape2d.Point(Instances(h), at, 0); len(hits) > 0 {
		t.Fatal("stale geometry", hits)
	}
	if hits := shape2d.Point(Instances(h), matrix.Vec2{12.5, 4.5}, 0); len(hits) != 1 {
		t.Fatal("missed changed shape", hits)
	}
}
