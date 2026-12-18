package data_binding_renderer

import (
	"log/slog"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/engine/markers"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/engine_entity_data/engine_entity_data_effect"
	"kaijuengine.com/vfx"
)

type effectPreview struct {
	manager    *editor_stage_manager.StageManager
	id         content_id.Effect
	settings   engine_entity_data_effect.EffectEntityData
	parameters string
	plan       *vfx.Plan
	playback   *effects.Playback
}
type effectRenderer struct {
	previews map[*editor_stage_manager.StageEntity]*effectPreview
}

var stageEffects = effectRenderer{previews: make(map[*editor_stage_manager.StageEntity]*effectPreview)}

func init() { AddRenderer(engine_entity_data_effect.BindingKey(), &stageEffects) }

func (r *effectRenderer) Attached(host *engine.Host, m *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if r.previews[e] != nil {
		return
	}
	m.AttachMarker(e, markers.Effect)
	r.previews[e] = &effectPreview{manager: m}
	e.OnDestroy.Add(func() { r.Detatched(host, m, e, d) })
	r.Update(host, e, d)
}

func (r *effectRenderer) Detatched(_ *engine.Host, _ *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, _ *entity_data_binding.EntityDataEntry) {
	if p := r.previews[e]; p != nil {
		p.manager.DetachMarker(e, markers.Effect)
		if p.playback != nil {
			p.playback.Close()
		}
		delete(r.previews, e)
	}
}

func (*effectRenderer) Show(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}
func (*effectRenderer) Hide(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}

func (r *effectRenderer) Update(host *engine.Host, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	preview := r.previews[e]
	if preview == nil {
		return
	}
	id, _ := d.FieldValueByName("Id").(content_id.Effect)
	parameters, _ := d.FieldValueByName("Parameters").(string)
	var settings engine_entity_data_effect.EffectEntityData
	settings.Ordered2D, _ = d.FieldValueByName("Ordered2D").(bool)
	if settings.Ordered2D {
		settings.SortingLayer, _ = d.FieldValueByName("SortingLayer").(int32)
		settings.Order, _ = d.FieldValueByName("Order").(int32)
		settings.Sprite, _ = d.FieldValueByName("Sprite").(content_id.Sprite)
		settings.Region, _ = d.FieldValueByName("Region").(string)
	}
	if id == preview.id && settings == preview.settings {
		// Attachment already tracks the transform. Keep live particles when
		// editing controls, including when undoing the last override.
		if preview.playback != nil && parameters != preview.parameters {
			engine_entity_data_effect.ApplyOverrides(preview.plan, preview.playback, parameters)
			if preview.playback.Finished() {
				preview.playback.Restart()
			}
			preview.parameters = parameters
		}
		return
	}
	var plan *vfx.Plan
	if id != "" {
		var err error
		plan, err = effects.Load(host, string(id))
		if err != nil {
			slog.Error("loading effect", "id", id, "error", err)
			return
		}
	}
	preview.replace(host, e, id, parameters, plan, settings)
}

// ReloadEffects updates both newly placed and restored entities. Compile the
// changed file once for all previews, retaining the previous plan on error.
func ReloadEffects(host *engine.Host, m *editor_stage_manager.StageManager, id content_id.Effect) {
	if id == "" {
		return
	}
	var plan *vfx.Plan
	for e, preview := range stageEffects.previews {
		if preview.manager != m || preview.id != id {
			continue
		}
		if plan == nil {
			var err error
			plan, err = effects.Load(host, string(id))
			if err != nil {
				slog.Error("reloading effect", "id", id, "error", err)
				return
			}
		}
		preview.replace(host, e, id, preview.parameters, plan, preview.settings)
	}
}

func (preview *effectPreview) replace(host *engine.Host, e *editor_stage_manager.StageEntity, id content_id.Effect, parameters string, plan *vfx.Plan, settings engine_entity_data_effect.EffectEntityData) {
	var next *effects.Playback
	if plan != nil {
		var err error
		next, err = settings.NewPlayback(host, plan, string(e.Id()))
		if err != nil {
			slog.Error("previewing effect", "id", id, "error", err)
			return
		}
		engine_entity_data_effect.ApplyOverrides(plan, next, parameters)
		next.Attach(&e.Entity)
	}
	if preview.playback != nil {
		preview.playback.Close()
	}
	preview.id = id
	preview.settings = settings
	preview.plan = plan
	preview.parameters = parameters
	preview.playback = next
}
