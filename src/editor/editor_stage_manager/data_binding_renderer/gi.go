// Copyright (c) 2015-present Brent Farris. MIT License.
package data_binding_renderer

import (
	"kaijuengine.com/editor/codegen/entity_data_binding"
	stage "kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/events"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
	shaders "kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

type giPreviews map[*entity_data_binding.EntityDataEntry]*giPreview

type giPreview struct {
	destroy, surface events.Id
	update           engine.UpdateId
	bounds           matrix.Transform
	mode             string
	wire             rendering.DrawInstance
}

func init() {
	r := make(giPreviews)
	AddRenderer(light.GIContributionKey(), r)
	AddRenderer(light.GIVolumeKey(), r)
}

func (r giPreviews) Attached(h *engine.Host, m *stage.StageManager, e *stage.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if r[d] != nil {
		return
	}
	p := &giPreview{}
	r[d] = p
	p.destroy = e.OnDestroy.Add(func() {
		r.Hide(h, e, d)
		delete(r, d)
	})
	if d.Gen.RegisterKey == light.GIContributionKey() {
		p.surface = e.OnSurfaceChanged.Add(func() { r.Update(h, e, d) })
		r.Update(h, e, d)
	} else {
		p.bounds.SetupRawTransform()
		if m != nil && m.IsSelected(e) {
			r.Show(h, e, d)
		}
	}
}

func (r giPreviews) Detatched(h *engine.Host, _ *stage.StageManager, e *stage.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if p := r[d]; p != nil {
		r.Hide(h, e, d)
		e.OnDestroy.Remove(p.destroy)
		if d.Gen.RegisterKey == light.GIContributionKey() {
			e.OnSurfaceChanged.Remove(p.surface)
			shaders.StandardShaderDataFlagsClear(e.StageData.ShaderData, shaders.ShaderDataStandardFlagNoBakedGI)
		}
		delete(r, d)
	}
}

func (r giPreviews) Show(h *engine.Host, e *stage.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if p := r[d]; p != nil && d.Gen.RegisterKey == light.GIVolumeKey() && !p.update.IsValid() {
		// The selected volume can move through its parent, without an edit to its fields.
		p.update = h.LateUpdater.AddUpdate(func(float64) { r.Update(h, e, d) })
		r.Update(h, e, d)
	}
}

func (p *giPreview) clear() {
	if p.wire != nil {
		p.wire.Destroy()
		p.wire = nil
	}
}

func (r giPreviews) Hide(h *engine.Host, _ *stage.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if p := r[d]; p != nil && p.update.IsValid() {
		h.LateUpdater.RemoveUpdate(&p.update)
		p.clear()
	}
}

func (r giPreviews) Update(h *engine.Host, e *stage.StageEntity, d *entity_data_binding.EntityDataEntry) {
	p := r[d]
	if p == nil {
		return
	}
	mode, _ := d.FieldValueByName("Mode").(string)
	if d.Gen.RegisterKey == light.GIContributionKey() {
		if mode == "disabled" {
			shaders.StandardShaderDataFlagsSet(e.StageData.ShaderData, shaders.ShaderDataStandardFlagNoBakedGI)
		} else {
			shaders.StandardShaderDataFlagsClear(e.StageData.ShaderData, shaders.ShaderDataStandardFlagNoBakedGI)
		}
		return
	}
	if !p.update.IsValid() {
		return
	}
	v := light.GIVolume{Mode: mode}
	v.Enabled, _ = d.FieldValueByName("Enabled").(bool)
	v.Spacing, _ = d.FieldValueByName("Spacing").(float32)
	v.Size, _ = d.FieldValueByName("Size").(matrix.Vec3)
	if !v.Enabled || !e.IsActive() || v.ValidateGI() != nil {
		p.clear()
		return
	}
	box := v.Bounds(e.Transform.WorldMatrix())
	p.bounds.SetWorldPosition(box.Center)
	p.bounds.SetScale(box.Size())
	if mode != p.mode {
		p.clear()
		p.mode = mode
	}
	if p.wire == nil && h.HasRenderer() {
		color := matrix.NewColor(.2, 1, .55, 1)
		switch mode {
		case "exclude":
			color = matrix.NewColor(1, .25, .15, 1)
		case "density":
			color = matrix.NewColor(.2, .65, 1, 1)
		}
		mesh := rendering.NewMeshWireCube(h.MeshCache(), "editor.gi.bounds", matrix.ColorWhite())
		p.wire, _ = addWireDrawing(h, mesh, &p.bounds, color)
	}
}
