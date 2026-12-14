package data_binding_renderer

import (
	"log/slog"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/engine_entity_data/engine_entity_data_effect"
	"kaijuengine.com/rendering"
)

type effectPreview struct {
	id       content_id.Effect
	icon     rendering.DrawInstance
	playback *effects.Playback
}
type effectRenderer struct {
	previews map[*editor_stage_manager.StageEntity]*effectPreview
}

func init() {
	AddRenderer(engine_entity_data_effect.BindingKey(), &effectRenderer{previews: make(map[*editor_stage_manager.StageEntity]*effectPreview)})
}

func (r *effectRenderer) Attached(host *engine.Host, m *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if r.previews[e] != nil {
		return
	}
	r.previews[e] = &effectPreview{icon: commonAttached(host, m, e, "particles.png")}
	e.OnDestroy.Add(func() { r.Detatched(host, m, e, d) })
	r.Update(host, e, d)
}

func (r *effectRenderer) Detatched(_ *engine.Host, _ *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, _ *entity_data_binding.EntityDataEntry) {
	if p := r.previews[e]; p != nil {
		p.icon.Destroy()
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
	if id == preview.id && e.Transform.IsDirty() {
		return
	}
	var next *effects.Playback
	if id != "" {
		plan, err := effects.Load(host, string(id))
		if err != nil {
			slog.Error("loading effect", "id", id, "error", err)
			return
		}
		next, err = effects.New(host, plan)
		if err != nil {
			slog.Error("previewing effect", "id", id, "error", err)
			return
		}
		next.Attach(&e.Entity)
	}
	if preview.playback != nil {
		preview.playback.Close()
	}
	preview.id = id
	preview.playback = next
}
