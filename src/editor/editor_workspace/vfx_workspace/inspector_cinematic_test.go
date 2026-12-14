package vfx_workspace

import (
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestInspectorCinematic(t *testing.T) {
	w := headlessWorkspace(t)
	w.refreshInspector()
	pick := func(id, value string) {
		w.fx(id).UI.ToSelect().PickOptionByLabel(value)
		w.refreshInspector()
	}
	submit := func(id, value string) {
		u := w.fx(id).UI
		u.ToInput().SetTextWithoutEvent(value)
		u.ExecuteEvent(ui.EventTypeSubmit)
		w.refreshInspector()
	}
	volume := func(enabled bool) {
		u := w.fx("Volume").UI
		u.ToCheckbox().SetCheckedWithoutEvent(enabled)
		u.ExecuteEvent(ui.EventTypeChange)
		w.refreshInspector()
	}
	pick("Lighting", "lit")
	submit("Scattering", ".55")
	submit("Shadow", ".4")
	volume(true)
	w.editLayer(func(l *vfx.Layer) { setTexture(l, "voxelAtlas") })
	w.refreshInspector()
	submit("Voxels", "8")
	submit("Density", "4")
	submit("FlowU", ".2")
	submit("FlowV", "-.5")
	submit("Fresnel", "1.5")
	submit("Erosion", ".85")
	submit("Edge", "2")
	submit("Edge", "30")
	want := vfx.Cinematic{
		Lighting: "lit", Scattering: .55, Shadow: .4, Volume: true, Density: 4, Voxels: 8,
		Flow: matrix.Vec2{.2, -.5}, Fresnel: 1.5, Erosion: .85, Edge: 2,
	}
	if c := w.model.Plan().Cinematic(0); c != want || w.fx("NormalMapRow").UI.IsActive() {
		t.Fatalf("incorrect smoke volume: %+v", c)
	}
	pick("Shape", "distortion")
	if c := w.model.Plan().Cinematic(0); c != (vfx.Cinematic{Flow: want.Flow, Erosion: want.Erosion}) {
		t.Fatalf("incompatible fields after changing to distortion: %+v", c)
	}
	w.Undo()
	w.refreshInspector()
	if c := w.model.Plan().Cinematic(0); c != want {
		t.Fatalf("shape undo lost material settings: %+v", c)
	}
	volume(false)
	if c := w.model.Plan().Cinematic(0); c.Volume || c.Density != 0 || c.Voxels != 0 || !w.fx("NormalMapRow").UI.IsActive() {
		t.Fatalf("turning off volume should restore normal mapping: %+v", c)
	}
	pick("Pattern", "veins")
	submit("PatternFrequency", "7.5")
	if c := w.model.Plan().Cinematic(0); c.Pattern != "veins" || c.Frequency != 7.5 {
		t.Fatalf("incorrect procedural mask: %+v", c)
	}
	w.editLayer(func(l *vfx.Layer) {
		c := &l.Appearance.Cinematic
		c.Lighting, c.Positive, c.Negative = "sixWay", "positive", "negative"
	})
	w.refreshInspector()
	if !w.fx("SixWayFields").UI.IsActive() || w.fx("Negative").InnerLabel().Text() != "negative" {
		t.Fatal("missing six-way maps")
	}
	pick("Lighting", "unlit")
	submit("Erosion", "0")
	if c := w.model.Plan().Cinematic(0); c.Lighting != "" || c.Scattering != 0 || c.Shadow != 0 ||
		c.Positive != "" || c.Negative != "" || c.Edge != 0 {
		t.Fatalf("stale shading settings: %+v", c)
	}
	pick("Shape", "arc")
	if w.fx("Cinematic").UI.IsActive() || w.model.Plan().Cinematic(0) != (vfx.Cinematic{}) {
		t.Fatal("unsupported shapes should clear the material")
	}
}
