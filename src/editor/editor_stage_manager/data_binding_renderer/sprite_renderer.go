/******************************************************************************/
/* sprite_renderer.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package data_binding_renderer

import (
	"kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"log/slog"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

type spritePreview struct {
	manager   *editor_stage_manager.StageManager
	cfg       engine_entity_data_sprite.SpriteEntityData
	ctrl      *engine_entity_data_sprite.SpriteController
	outlineID events.Id
}

type spriteRenderer struct {
	previews map[*editor_stage_manager.StageEntity]*spritePreview
}

var stageSprites = spriteRenderer{previews: make(map[*editor_stage_manager.StageEntity]*spritePreview)}

func init() { AddRenderer(engine_entity_data_sprite.BindingKey(), &stageSprites) }

func (r *spriteRenderer) Attached(host *engine.Host, m *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if r.previews[e] != nil {
		return
	}
	r.previews[e] = &spritePreview{manager: m}
	e.OnDestroy.Add(func() { r.Detatched(host, m, e, d) })
	r.Update(host, e, d)
}

func (r *spriteRenderer) Detatched(host *engine.Host, _ *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, _ *entity_data_binding.EntityDataEntry) {
	if p := r.previews[e]; p != nil {
		p.clear(host, e)
		delete(r.previews, e)
	}
}

func (*spriteRenderer) Show(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}
func (*spriteRenderer) Hide(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}

func readSpriteConfig(d *entity_data_binding.EntityDataEntry) engine_entity_data_sprite.SpriteEntityData {
	var cfg engine_entity_data_sprite.SpriteEntityData
	cfg.TextureId, _ = d.FieldValueByName("TextureId").(content_id.Texture)
	cfg.SpriteKey, _ = d.FieldValueByName("SpriteKey").(string)
	cfg.ClipName, _ = d.FieldValueByName("ClipName").(string)
	cfg.FPS, _ = d.FieldValueByName("FPS").(float32)
	cfg.Loop, _ = d.FieldValueByName("Loop").(string)
	cfg.AutoPlay, _ = d.FieldValueByName("AutoPlay").(bool)
	cfg.NineSlice, _ = d.FieldValueByName("NineSlice").(bool)
	cfg.Width, _ = d.FieldValueByName("Width").(float32)
	cfg.Height, _ = d.FieldValueByName("Height").(float32)
	cfg.PlaneXZ, _ = d.FieldValueByName("PlaneXZ").(bool)
	cfg.FlipX, _ = d.FieldValueByName("FlipX").(bool)
	cfg.FlipY, _ = d.FieldValueByName("FlipY").(bool)
	cfg.RenderMode, _ = d.FieldValueByName("RenderMode").(string)
	if col, ok := d.FieldValueByName("Color").(matrix.Color); ok {
		cfg.Color = col
	} else {
		cfg.Color = matrix.ColorWhite()
	}
	return cfg
}

func (r *spriteRenderer) Update(host *engine.Host, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	p := r.previews[e]
	if p == nil {
		return
	}
	cfg := readSpriteConfig(d)
	if p.ctrl != nil && p.cfg == cfg {
		return
	}
	p.cfg = cfg
	p.rebuild(host, e)
}

func (p *spritePreview) clear(host *engine.Host, e *editor_stage_manager.StageEntity) {
	if p.ctrl != nil {
		p.ctrl.Destroy(host)
		p.ctrl = nil
	}
	p.clearOutline(e)
	p.manager.SetSpritePick(e, rendering.Drawing{})
}

func (p *spritePreview) clearOutline(e *editor_stage_manager.StageEntity) {
	if p.outlineID != 0 {
		e.OnSelectionOutline.Remove(p.outlineID)
		p.outlineID = 0
	}
}

func (p *spritePreview) rebuild(host *engine.Host, e *editor_stage_manager.StageEntity) {
	p.clear(host, e)
	p.ctrl = engine_entity_data_sprite.NewSpriteController(&e.Entity, host, p.cfg)
	if p.ctrl == nil {
		return
	}
	p.ctrl.OnDrawingAdded.Add(func(sprite rendering.Drawing) {
		p.clearOutline(e)
		p.manager.SetSpritePick(e, sprite)
		p.outlineID = e.OnSelectionOutline.Add(spriteOutline(host, sprite))
		p.manager.RefreshSelectionOutline(e)
		material, err := host.MaterialCache().Material(assets.MaterialDefinitionEditorPicking)
		if err != nil {
			slog.Warn("failed to load sprite picking material", "error", err)
			return
		}
		// Pick the whole sprite geometry, including transparent areas. Keep
		// this pass independent of any mesh already attached to the entity.
		draw, sd, ok := p.manager.NewPickingDrawing(e, material, sprite.Mesh, sprite.Transform)
		if ok {
			rendering.LinkDrawInstanceLifecycle(sprite.ShaderData, sd)
			host.Drawings.AddDrawing(draw)
		}
	})
}

// Outline the full pickable sprite, including transparent areas. The mask
// skips depth testing so foreground objects don't cut holes in the outline.
func spriteOutline(host *engine.Host, sprite rendering.Drawing) func(uint32) {
	var mask *shader_data_registry.ShaderDataEditorPicking
	return func(flags uint32) {
		if flags == 0 {
			if mask != nil {
				mask.Deactivate()
			}
			return
		}
		if mask == nil {
			mat, err := host.MaterialCache().Material(assets.MaterialDefinitionSpriteSelection)
			if err != nil {
				slog.Warn("failed to load sprite selection material", "error", err)
				return
			}
			mask = shader_data_registry.Create("editor_pick").(*shader_data_registry.ShaderDataEditorPicking)
			rendering.LinkDrawInstanceLifecycle(sprite.ShaderData, mask)
			host.Drawings.AddDrawing(rendering.Drawing{
				Material: mat, Mesh: sprite.Mesh, ShaderData: mask, Transform: sprite.Transform,
				ViewCuller: sprite.ViewCuller, Layer: rendering.RenderLayerEditor,
			})
		}
		mask.PickID = flags
		mask.MarkDataChanged()
		mask.Activate()
	}
}

// ReloadSprites rebuilds all Stage sprite previews referencing the given texture
// after its nine-slice, sprite rects, or animation clips change.
func ReloadSprites(host *engine.Host, m *editor_stage_manager.StageManager, id content_id.Texture) {
	if id == "" || host == nil {
		return
	}
	for e, p := range stageSprites.previews {
		if p.manager != m || p.cfg.TextureId != id {
			continue
		}
		p.rebuild(host, e)
	}
}

// ApplyProjectPPU refreshes only previews belonging to the active Stage.
func ApplyProjectPPU(host *engine.Host, m *editor_stage_manager.StageManager, ppu float32) {
	if host == nil || host.PixelsPerUnit() == ppu {
		return
	}
	host.SetPixelsPerUnit(ppu)
	key := engine_entity_data_camera.BindingKey()
	if r, ok := renderers[key].(*CameraEntityDataRenderer); ok {
		for e, frustum := range r.Frustums {
			if frustum.manager == m {
				for _, binding := range e.DataBindingsByKey(key) {
					r.Update(host, e, binding)
				}
			}
		}
	}
	for e, p := range stageSprites.previews {
		if p.manager == m {
			p.rebuild(host, e)
		}
	}
}
