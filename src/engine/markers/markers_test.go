package markers

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func TestAudioMarkerHitAndVisibility(t *testing.T) {
	d := rendering.DefaultViewportDisplay().Markers
	for _, kind := range []Kind{Sound, Music} {
		for _, size := range []float32{12, 24, 48, 96} {
			if !Hit(kind, matrix.Vec2Zero(), size) || Hit(kind, matrix.NewVec2(size*.49, size*.49), size) {
				t.Fatalf("bad audio marker hit test for %d at size %v", kind, size)
			}
		}
		if !Enabled(kind, d) {
			t.Fatal("audio markers should be on by default")
		}
		d.Audio = false
		if Enabled(kind, d) || !Enabled(Light, d) {
			t.Fatal("audio filter leaked")
		}
		d.Audio = true
	}
}

func TestAnchorAndDisplayVisibility(t *testing.T) {
	e := engine.NewEntity(nil)
	m := Marker{draw: &shader_data_registry.ShaderDataWorldMarker{},
		pick: &shader_data_registry.ShaderDataWorldMarker{PickID: 7}, active: true}
	m.bind(e)
	d := rendering.DefaultViewportDisplay().Markers
	check := func(draw, pick bool) {
		t.Helper()
		if m.draw.IsInView() != draw || m.pick.IsInView() != pick || m.pick.Style != m.draw.Style {
			t.Fatalf("expected draw=%t pick=%t, got draw=%t pick=%t, styles %v %v",
				draw, pick, m.draw.IsInView(), m.pick.IsInView(), m.draw.Style, m.pick.Style)
		}
	}
	m.SetDisplay(d)
	check(true, true)
	m.SetSelected(true)
	m.SetHovered(true)
	m.SetHovered(false)
	m.SetSize(36)
	m.SetOcclusion("occluded")
	if m.draw.Style != (matrix.Vec4{0, 36, 2, 1}) {
		t.Fatal(m.draw.Style)
	}
	m.SetPickID(0)
	check(true, false)
	e.Deactivate()
	m.SetPickID(9)
	check(false, false)
	e.Activate()
	check(true, true)
	d.Lights = false
	m.SetDisplay(d)
	e.Deactivate()
	e.Activate()
	check(false, false)
	d.Lights = true
	m.Deactivate()
	m.SetDisplay(d)
	check(false, false)
	m.Activate()
	check(true, true)
	e.ForceCleanup()
	m.Destroy()
	if !m.draw.IsDestroyed() || !m.pick.IsDestroyed() || m.entity != nil {
		t.Fatal("destroyed anchor retained marker")
	}
}

func TestDetachBeforeAnchorCleanup(t *testing.T) {
	e := engine.NewEntity(nil)
	m := Marker{draw: &shader_data_registry.ShaderDataWorldMarker{}, enabled: true, active: true}
	m.bind(e)
	m.Destroy()
	m.Destroy()
	e.Deactivate()
	e.Activate()
	e.ForceCleanup()
	if !m.draw.IsDestroyed() || m.entity != nil {
		t.Fatal("marker survived detach")
	}
}
