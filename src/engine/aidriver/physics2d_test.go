package aidriver

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/physics2d"
	"kaijuengine.com/matrix"
)

func TestPhysics2DInspection(t *testing.T) {
	h := engine.NewHost("physics", nil, nil)
	e := h.NewEntity()
	h.SetEntityId(e, "body")
	e.SetName("Falling")
	if _, err := body2DInfo(h, "body"); err == nil {
		t.Fatal("missing body accepted")
	}
	w := h.Physics2D()
	box := []physics2d.Contour{{Points: []matrix.Vec2{{0, 0}, {1, 0}, {1, 1}, {0, 1}}, Closed: true}}
	settings := physics2d.DefaultSettings()
	if _, err := w.Add("surface", settings, box); err != nil {
		t.Fatal(err)
	}
	settings.Kind = "dynamic"
	b, err := w.Add("body", settings, box)
	if err != nil {
		t.Fatal(err)
	}
	b.Position = matrix.Vec2{0, 1}
	w.Step(1.0 / 60)
	info, err := body2DInfo(h, "Falling")
	if err != nil || info["id"] != e.Id() || info["kind"] != "dynamic" || info["grounded"] != true || info["position"] != b.Position || info["velocity"] != b.Velocity {
		t.Fatal(info, err)
	}
	contacts := info["contacts"].([]physics2d.Contact)
	if len(contacts) != 1 || contacts[0].Other != "surface" || contacts[0].Normal[1] != 1 {
		t.Fatal(contacts)
	}
	w.Remove("surface")
	info, err = body2DInfo(h, "body")
	if err != nil || info["grounded"] != false || len(info["contacts"].([]physics2d.Contact)) != 0 {
		t.Fatal(info, err)
	}
	for _, q := range []string{`{}`, `{"from":[1,2],"to":[1,2]}`, `{"from":[1,2,3],"to":[1,2]}`, `{"from":[1,2],"to":[0,0],"mask":-1}`} {
		if _, err := (&batch{}).inspectPhysics2D(h, "game.ray2d", []byte(q)); err == nil {
			t.Errorf("accepted malformed ray %s", q)
		}
	}
}
