package data_binding_renderer

import (
	"testing"

	light2d "kaijuengine.com/engine_entity_data/engine_entity_data_light2d"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/matrix"
)

func TestLighting2DPreviewLifecycle(t *testing.T) {
	h, m, e, wall := newConstraintRendererTestStage()
	r := make(light2DRenderer)
	light2d.Light2DEntityData{Kind: "point", Color: matrix.ColorWhite(), Intensity: 1, Radius: 8, Height: 2, Shadows: true}.Init(&e.Entity, h)
	wall.Transform.SetPosition(matrix.Vec3{1, 0, 0})
	caster := constraintTestEntry(&light2d.Occluder2DEntityData{Opacity: 1})
	wall.AddDataBinding(caster)
	r.Attached(h, m, wall, caster)
	r.Attached(h, m, wall, caster)
	point := matrix.Vec2{2, 0}
	read := func() matrix.Float {
		t.Helper()
		rows := h.Lights2D().Contributions(point, 0, matrix.Vec3{})
		if len(rows) != 1 || rows[0].ID != "owner" {
			t.Fatal(rows)
		}
		return rows[0].Color[0]
	}
	start := read()
	if start <= 0 {
		t.Fatal("unlit preview")
	}
	region := constraintTestEntry(&shape.ShapeEntityData{Kind: "rectangle", Size: matrix.Vec2{.5, 1}})
	wall.AddDataBinding(region)
	if read() != 0 {
		t.Fatal("late shape did not occlude")
	}
	view := h.Lights2D().Probe()
	region.SetFieldByName("Center", matrix.Vec2{0, 4})
	if read() != start || view.Contributions(point, 0, matrix.Vec3{})[0].Color[0] != 0 {
		t.Fatal("shape edit or diagnostic snapshot")
	}
	region.SetFieldByName("Center", matrix.Vec2{})
	caster.SetFieldByName("Opacity", matrix.Float(.5))
	r.Update(h, wall, caster)
	if read() != start*.5 {
		t.Fatal("stale opacity")
	}
	r.Detatched(h, m, wall, caster)
	r.Attached(h, m, wall, caster)
	destroyed := false
	wall.OnDestroy.Add(func() { destroyed = true })
	wall.ForceCleanup()
	e.ForceCleanup()
	if !destroyed || len(r) != 0 || len(h.Lights2D().Capture(nil)) != 0 {
		t.Fatal("leaked preview")
	}
}
