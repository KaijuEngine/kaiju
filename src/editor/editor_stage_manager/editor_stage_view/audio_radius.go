package editor_stage_view

import (
	"fmt"
	"slices"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine/cameras"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// Drag a visible radius wire outward or inward. The Inspector owns history.
type audioRadiusTool struct {
	OnEdit                     func(*entity_data_binding.EntityDataEntry, float32, float32)
	hover                      bool
	entity                     *editor_stage_manager.StageEntity
	data                       *entity_data_binding.EntityDataEntry
	center                     matrix.Vec2
	startDistance, startRadius float32
}

func (t *audioRadiusTool) cancel() {
	if t.data != nil {
		t.data.SetFieldByName("Radius", t.startRadius)
		t.entity, t.data = nil, nil
	}
}

func (t *audioRadiusTool) drag(cursor matrix.Vec2, released bool) {
	radius := matrix.Float(t.startRadius) * cursor.Distance(t.center) / matrix.Float(t.startDistance)
	t.data.SetFieldByName("Radius", radius)
	if released {
		if radius != matrix.Float(t.startRadius) {
			t.OnEdit(t.data, t.startRadius, float32(radius))
		}
		t.entity, t.data = nil, nil
	}
}

func radiusWireHit(cam cameras.Camera, lines []matrix.Vec3, cursor matrix.Vec2, threshold float32) bool {
	view, proj, vp := cam.View(), cam.Projection(), cam.Viewport()
	for i := 0; i+1 < len(lines); i += 2 {
		a, ok := matrix.Mat4ToScreenSpace(lines[i], view, proj, vp)
		if !ok || a.Z() < 0 || a.Z() > 1 {
			continue
		}
		b, ok := matrix.Mat4ToScreenSpace(lines[i+1], view, proj, vp)
		if !ok || b.Z() < 0 || b.Z() > 1 {
			continue
		}
		ab, ac := b.AsVec2().Subtract(a.AsVec2()), cursor.Subtract(a.AsVec2())
		length2 := ab[0]*ab[0] + ab[1]*ab[1]
		if length2 == 0 {
			continue
		}
		u := max(0, min(1, (ac[0]*ab[0]+ac[1]*ab[1])/length2))
		if ac.Distance(ab.Scale(u)) <= matrix.Float(threshold) {
			return true
		}
	}
	return false
}

func (v *StageView) updateAudioRadius() bool {
	t := &v.AudioRadius
	t.hover = false
	if t.OnEdit == nil {
		return false
	}
	win := v.host.Window
	mouse, kb := &win.Mouse, &win.Keyboard
	cursor := v.viewport.LocalTopFromScreen(mouse.ScreenPosition())
	if t.data != nil {
		if kb.KeyDown(hid.KeyboardKeyEscape) || !v.manager.AudioMarkersVisible() || !v.manager.IsSelected(t.entity) || t.entity.IsDeleted() || t.entity.IsLocked() || !slices.Contains(t.entity.DataBindings(), t.data) {
			t.cancel()
		} else {
			t.drag(cursor, mouse.Released(hid.MouseButtonLeft) || !mouse.Held(hid.MouseButtonLeft))
		}
		return true
	}
	if v.toolOwner != nil || v.transformMan.IsBusy() || v.vertexSnap.IsBusy() || v.selectTool.IsActive() || v.transformTool.IsActive() || !v.manager.AudioMarkersVisible() || kb.HasAlt() || kb.HasShift() || kb.HasCtrlOrMeta() || !v.viewport.ContainsScreenPosition(mouse.ScreenPosition()) {
		return false
	}
	selected := v.manager.Selection()
	if len(selected) != 1 || selected[0].IsLocked() || !selected[0].IsActive() {
		return false
	}
	e := selected[0]
	for _, d := range e.DataBindings() {
		if d.Gen.RegisterKey != stageaudio.SoundBindingKey() {
			continue
		}
		radius, _ := d.FieldValueByName("Radius").(float32)
		if radius <= 0 {
			continue
		}
		cam := v.activeCamera().Camera()
		center, ok := matrix.Mat4ToScreenSpace(e.Transform.WorldPosition(), cam.View(), cam.Projection(), cam.Viewport())
		if !ok || cursor.Distance(center.AsVec2()) < matrix.Float(win.ScalePixels(16)) || !radiusWireHit(cam, data_binding_renderer.SoundRadiusLines(d), cursor, win.ScalePixels(4)) {
			continue
		}
		if mouse.Pressed(hid.MouseButtonLeft) {
			if mouse.Released(hid.MouseButtonLeft) {
				return true
			}
			t.entity, t.data = e, d
			t.startRadius = radius
			t.center = center.AsVec2()
			t.startDistance = float32(cursor.Distance(t.center))
			v.hideMarkerHover()
			return true
		}
		if !stageMouseHeld(mouse) && !stageMousePressed(mouse) {
			t.hover = true
			v.markerTip.show(v.host, v.host.Messages.FormatLabel("editor.stage.ui.resizeRadius", "Radius {radius} · Drag to resize", localization.Args{"radius": fmt.Sprintf("%.2f", radius)}))
			return false
		}
	}
	return false
}
