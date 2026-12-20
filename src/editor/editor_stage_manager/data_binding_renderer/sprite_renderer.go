/******************************************************************************/
/* sprite_renderer.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package data_binding_renderer

import (
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
)

type spritePreview struct {
	manager *editor_stage_manager.StageManager
	cfg     engine_entity_data_sprite.SpriteEntityData
	ctrl    *engine_entity_data_sprite.SpriteController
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
		if p.ctrl != nil {
			p.ctrl.Destroy(host)
		}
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
	if p.ctrl != nil {
		p.ctrl.Destroy(host)
		p.ctrl = nil
	}
	p.cfg = cfg
	if cfg.TextureId != "" {
		p.ctrl = engine_entity_data_sprite.NewSpriteController(&e.Entity, host, cfg)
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
		if p.ctrl != nil {
			p.ctrl.Destroy(host)
			p.ctrl = nil
		}
		p.ctrl = engine_entity_data_sprite.NewSpriteController(&e.Entity, host, p.cfg)
	}
}
