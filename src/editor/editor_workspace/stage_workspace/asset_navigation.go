package stage_workspace

import (
	"slices"

	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui/markup/document"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func (dui *WorkspaceDetailsUI) openRelatedAsset(e *document.Element) {
	target := editor_workspace.AssetTarget{Asset: e.Attribute("data-asset"), Region: e.Attribute("data-region")}
	if e.Attribute("data-type") == "Sprite" {
		if _, binding, ok := dui.entityDataForElement(e); ok {
			target.Region, _ = binding.FieldValueByName("Region").(string)
		}
	}
	editor_workspace.VisitAsset(dui.workspace.Value().ed, target)
}

// Prefer an editable material, then a mesh or a component reference. An
// explicit Details field always bypasses this palette default.
func (w *StageWorkspace) SelectedAsset() editor_workspace.AssetTarget {
	if tool := w.tileUI.active; tool != nil {
		return tool.selectedTile()
	}
	selected := w.detailsUI.selection()
	if len(selected) != 1 {
		return editor_workspace.AssetTarget{}
	}
	entity := selected[0]
	for _, binding := range entity.DataBindingsByKey(sprite.BindingKey()) {
		if binding.BoundData == nil {
			continue
		}
		if d, ok := data_binding_renderer.SpriteSettings(binding); ok && d.Sprite != "" {
			return editor_workspace.AssetTarget{Asset: string(d.Sprite), Region: d.Region}
		}
	}
	d := entity.StageData.Description
	if _, err := w.ed.Cache().Read(d.Material); err == nil {
		return editor_workspace.AssetTarget{Asset: d.Material}
	}
	ref := kaiju_mesh.ParseMeshRef(d.Mesh)
	if _, err := w.ed.Cache().Read(ref.Asset); err == nil {
		return editor_workspace.AssetTarget{Asset: ref.Asset, Region: ref.Key}
	}
	for _, binding := range entity.DataBindings() {
		if binding.BoundData == nil {
			continue
		}
		for _, field := range binding.Fields {
			if !field.Schema.Hidden && field.IsContentId() {
				if id := binding.FieldString(field.Idx); id != "" {
					return editor_workspace.AssetTarget{Asset: id}
				}
			}
		}
	}
	return editor_workspace.AssetTarget{}
}

// CaptureAssetReturn retains no in-progress gesture. A removed layer or
// destination must not reactivate its brush against a different selection.
func (w *StageWorkspace) CaptureAssetReturn() func(bool) {
	v := w.stageView
	m := v.Manager()
	stage := m.StageId()
	selected := slices.Clone(m.Selection())
	resume := v.InteractiveToolResume()
	restoreCamera := cameraReturn(v.Camera().Camera())
	return func(available bool) {
		if m.StageId() != stage {
			return
		}
		restoreCamera()
		for _, e := range selected {
			current, ok := m.EntityById(e.StageData.Description.Id)
			if !ok || current != e || e.IsDeleted() || e.IsLocked() {
				return
			}
		}
		if !slices.Equal(m.Selection(), selected) {
			history := w.ed.History()
			history.LockAdditions()
			defer history.UnlockAdditions()
			m.ClearSelection()
			for _, e := range selected {
				m.SelectEntity(e)
			}
		}
		if available && resume != nil {
			resume()
		}
	}
}

func cameraReturn(camera cameras.Camera) func() {
	if camera == nil {
		return func() {}
	}
	look := camera.LookAt()
	if t, ok := camera.(*cameras.TurntableCamera); ok {
		yaw, pitch, zoom := t.Yaw(), t.Pitch(), t.Zoom()
		return func() {
			if t.Yaw() != yaw || t.Pitch() != pitch || t.Zoom() != zoom || t.LookAt() != look {
				t.SetYawPitchZoom(matrix.Rad2Deg(yaw), matrix.Rad2Deg(pitch), zoom)
				t.SetLookAt(look)
			}
		}
	}
	position, up, width, height := camera.Position(), camera.Up(), camera.Width(), camera.Height()
	return func() {
		if camera.Width() != width || camera.Height() != height {
			camera.SetWidth(width)
			camera.SetHeight(height)
		}
		if camera.Position() != position || camera.LookAt() != look || camera.Up() != up {
			camera.SetPosition(position)
			camera.SetLookAtWithUp(look, up)
		}
	}
}
