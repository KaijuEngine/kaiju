package vfx_workspace

import (
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/vfx"
)

func TestPreviewFloor(t *testing.T) {
	w := headlessWorkspace(t)
	bindPreview(t, &w.player, *w.model.Effect(), true)
	w.origin = matrix.Vec3{3, 2, 1}
	// Exercise the real template, capture and draw visibility without a GPU.
	data := shader_data_registry.Create("pbr").(*shader_data_registry.ShaderDataPBR)
	w.floor.data = data
	w.syncFloor()
	if data.IsInView() {
		t.Fatal("preview floor changed an ordinary effect")
	}
	for _, layer := range []vfx.Layer{vfx.Decal("Decal"), vfx.Light("Light"), vfx.Distortion("Heat")} {
		bindPreview(t, &w.original, vfx.NewEffect("Original", layer), true)
		w.syncFloor()
		if !data.IsInView() || data.ModelPtr().ExtractPosition().Subtract(w.origin).Length() > .003 {
			t.Fatalf("missing or misplaced receiver for %s", layer.Name)
		}
		w.original.close()
		w.syncFloor()
		if data.IsInView() {
			t.Fatal("receiver leaked out of comparison")
		}
	}
	var tr transport
	preview := bindPreview(t, &tr, vfx.NewEffect("Variation", vfx.Decal("Scorch")), true)
	capture := w.beginCapture(preview, tr.plan, 2, nil)
	w.syncFloor()
	if !data.IsInView() {
		t.Fatal("capture did not use variation's receiver")
	}
	toggle := func() { w.element("floor").UI.ExecuteEvent(ui.EventTypeClick) }
	toggle()
	if data.IsInView() || w.floor.mode != floorOff {
		t.Fatal("floor opt-out did not hide receiver")
	}
	capture.Close()
	toggle()
	if !data.IsInView() || w.floor.mode != floorOn {
		t.Fatal("manual floor did not apply to the artist's effect")
	}
	toggle()
	if data.IsInView() || w.floor.mode != floorAuto || w.model.Dirty() {
		t.Fatal("floor control changed document or lost automatic selection")
	}
	w.Shutdown()
	if !data.IsDestroyed() {
		t.Fatal("floor resource survived workspace shutdown")
	}
}
