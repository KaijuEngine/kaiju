package engine_entity_data_light2d

import (
	"slices"
	"testing"

	"kaijuengine.com/engine"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/matrix"
)

func TestLighting2DComponents(t *testing.T) {
	h := engine.NewHost("lights2d", nil, nil)
	light, blocker, ambient := h.NewEntity(), h.NewEntity(), h.NewEntity()
	h.SetEntityId(light, "local")
	h.SetEntityId(blocker, "blocker")
	h.SetEntityId(ambient, "ambient")
	w := h.Lights2D()
	l := Light2DEntityData{Kind: "cone", Color: matrix.ColorGreen(), Intensity: 1, Height: 2, Radius: 4, Angle: 40, Shadows: true, Layers: "-2, 7"}
	l.Init(light, h)
	Light2DEntityData{Kind: "global", Color: matrix.ColorRed(), Intensity: .25}.Init(ambient, h)
	blocker.Transform.SetPosition(matrix.Vec3{1, 0, 0})
	// Component load must allow either order in saved Stage data.
	var load engine.ComponentLoad
	if !load.Bind(h, blocker, Occluder2DEntityData{Opacity: .75, Layers: "7"}) || !load.Bind(h, blocker, shape.ShapeEntityData{Kind: "edge", Points: "[[0,-0.2],[0,0.2]]"}) {
		t.Fatal("failed to bind")
	}
	load.Finish(h)
	point := matrix.Vec2{2, 0}
	rows := w.Contributions(point, 7, matrix.Vec3{})
	if len(rows) != 2 || rows[0].ID != "ambient" || rows[0].Color != (matrix.Vec3{.25, 0, 0}) || rows[1].Shadow != .75 || rows[1].Color[1] <= 0 {
		t.Fatal(rows)
	}
	if r := w.Contributions(point, -2, matrix.Vec3{})[1]; r.Shadow != 0 || r.Color[1] != 4*rows[1].Color[1] {
		t.Fatal(r)
	}
	if r := w.Contributions(point, 0, matrix.Vec3{})[1]; !r.Filtered || r.Color != (matrix.Vec3{}) {
		t.Fatal(r)
	}
	snapshot := w.Capture(nil)
	if snapshot[0] != 2 || snapshot[1] != 1 || snapshot[2] != 38 || snapshot[4] != 20 || snapshot[20] != 38 || int32(snapshot[38+3]) != -2 || snapshot[38] != uint32(len(snapshot)) {
		t.Fatal(snapshot)
	}
	original := slices.Clone(snapshot)
	light.Transform.SetRotation(matrix.Vec3{0, 0, 90})
	if r := w.Contributions(point, 7, matrix.Vec3{})[1]; r.Color[1] != 0 {
		t.Fatal("unexpected cone lighting", r)
	}
	blocker.Transform.SetPosition(matrix.Vec3{0, 4, 0})
	next := w.Capture(nil)
	if slices.Equal(next, original) || !slices.Equal(snapshot, original) {
		t.Fatal("stale or aliased light data")
	}
	if n := testing.AllocsPerRun(100, func() { next = w.Capture(next) }); n != 0 {
		t.Fatalf("frame capture allocated %g times", n)
	}
	ambient.Deactivate()
	if len(w.Contributions(point, 7, matrix.Vec3{})) != 1 {
		t.Fatal("inactive light")
	}
	light.ForceCleanup()
	if len(w.Capture(next)) != 0 {
		t.Fatal("orphaned light or caster")
	}
	ambient.Activate()
	ambient.ForceCleanup()
	blocker.ForceCleanup()
}

func TestLighting2DValidation(t *testing.T) {
	region := shape.ShapeEntityData{Kind: "polygon", Points: "[[0,0],[1,0],[1,1],[0,1]]"}
	l := Light2DEntityData{Kind: "polygon", Height: 1}
	if Validate(&l, nil, nil) == nil || Validate(&l, nil, &region) != nil {
		t.Fatal("polygon shape requirement")
	}
	c := Occluder2DEntityData{Opacity: 1}
	if Validate(nil, &c, nil) == nil || Validate(nil, &c, &region) != nil {
		t.Fatal("occluder requirement")
	}
	c.Opacity = 2
	if Validate(nil, &c, &region) == nil {
		t.Fatal("invalid opacity")
	}
	l.Softness = -1
	if Validate(&l, nil, &region) == nil {
		t.Fatal("invalid softness")
	}
}
