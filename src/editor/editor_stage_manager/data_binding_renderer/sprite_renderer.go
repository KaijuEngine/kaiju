package data_binding_renderer

import (
	"log/slog"
	"reflect"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/rendering"
)

type spritePreview struct {
	manager                       *editor_stage_manager.StageManager
	binding                       *entity_data_binding.EntityDataEntry
	draw                          rendering.Drawing
	pick                          rendering.DrawInstance
	bvh                           *geometry.BVH
	activate, deactivate, destroy events.Id
}

type spriteRenderer map[*editor_stage_manager.StageEntity]*spritePreview

var stageSprites = make(spriteRenderer)

func init() { AddRenderer(renderer.BindingKey(), stageSprites) }

// SpriteSettings also accepts anonymous structs created by the editor's
// component discovery, whose named fields may be represented by base types.
func SpriteSettings(d *entity_data_binding.EntityDataEntry) (renderer.SpriteRendererEntityData, bool) {
	var settings renderer.SpriteRendererEntityData
	value := reflect.ValueOf(&settings).Elem()
	for i := range value.NumField() {
		name := value.Type().Field(i).Name
		if err := engine.TrySetEntityDataValue(value.Field(i), d.FieldValueByName(name)); err != nil {
			slog.Warn("reading sprite component", "field", name, "error", err)
			return settings, false
		}
	}
	return settings, true
}

func (r spriteRenderer) Attached(host *engine.Host, m *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if old := r[e]; old != nil {
		if old.binding == d {
			return
		}
		r.Detatched(host, m, e, old.binding)
	}
	p := &spritePreview{manager: m, binding: d}
	r[e] = p
	p.activate = e.OnActivate.Add(func() {
		if p.draw.IsValid() {
			p.draw.ShaderData.Activate()
		}
	})
	p.deactivate = e.OnDeactivate.Add(func() {
		if p.draw.IsValid() {
			p.draw.ShaderData.Deactivate()
		}
	})
	p.destroy = e.OnDestroy.Add(func() { p.clear(host, e); delete(r, e) })
	r.Update(host, e, d)
}

func (p *spritePreview) clear(host *engine.Host, e *editor_stage_manager.StageEntity) {
	if p.pick != nil && p.pick == e.StageData.PickingShaderData {
		p.manager.ClearPickingDrawing(e)
	}
	if p.bvh != nil && e.StageData.Bvh == p.bvh {
		p.manager.RemoveEntityBVH(e)
		e.StageData.Bvh = nil
	}
	sprite.ReleaseDrawing(host, p.draw)
	p.draw, p.pick, p.bvh = rendering.Drawing{}, nil, nil
}

func (r spriteRenderer) Detatched(host *engine.Host, _ *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if p := r[e]; p != nil && p.binding == d {
		e.OnActivate.Remove(p.activate)
		e.OnDeactivate.Remove(p.deactivate)
		e.OnDestroy.Remove(p.destroy)
		p.clear(host, e)
		delete(r, e)
	}
}

func (spriteRenderer) Show(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}
func (spriteRenderer) Hide(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}

func (r spriteRenderer) Update(host *engine.Host, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	p := r[e]
	if p == nil || p.binding != d {
		return
	}
	p.clear(host, e)
	settings, ok := SpriteSettings(d)
	if !ok || settings.Sprite == "" && settings.Texture == "" {
		return
	}
	draw, err := settings.Drawing(&e.Entity, host, e.StageData.Description.Id)
	if err != nil {
		slog.Error("previewing sprite", "entity", e.Name(), "error", err)
		return
	}
	p.draw = draw
	if !e.IsActive() {
		draw.ShaderData.Deactivate()
	}
	host.Drawings.AddDrawing(draw)
	// Keep generated geometry out of the entity's authored mesh and shader
	// fields. The ordinary mesh owns picking when both surfaces are present.
	if e.StageData.Mesh != nil {
		return
	}
	p.bvh = geometry.NewBVH([]geometry.HitObject{draw.Mesh.Bounds()}, &e.Transform, e)
	e.StageData.Bvh = p.bvh
	p.manager.AddBVH(e)
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionEditorPicking)
	if err != nil {
		slog.Warn("sprite picking", "error", err)
		return
	}
	pick, sd, ok := p.manager.NewPickingDrawing(e, mat, draw.Mesh, &e.Transform)
	if !ok {
		return
	}
	order := *draw.Order
	order.FrontFirst = true
	pick.Order = &order
	p.pick, e.StageData.PickingShaderData = sd, sd
	if !e.IsActive() {
		sd.Deactivate()
	}
	host.Drawings.AddDrawing(pick)
}

func ReloadSprites(host *engine.Host, m *editor_stage_manager.StageManager, id string) {
	if id == "" {
		return
	}
	for e, p := range stageSprites {
		if p.manager != m {
			continue
		}
		d, ok := SpriteSettings(p.binding)
		if !ok {
			continue
		}
		if string(d.Sprite) == id || string(d.Texture) == id || string(d.Material) == id || p.draw.IsValid() && p.draw.Material.Textures[0].Key == id {
			stageSprites.Update(host, e, p.binding)
		}
	}
}
