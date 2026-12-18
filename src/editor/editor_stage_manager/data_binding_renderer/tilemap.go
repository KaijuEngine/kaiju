package data_binding_renderer

import (
	"log/slog"
	"reflect"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/events"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
)

type gridRenderer struct{}
type layerRenderer map[*editor_stage_manager.StageEntity]*tilePreview

type tilePreview struct {
	binding                                 *entity_data_binding.EntityDataEntry
	layer                                   *grid.Layer
	manager                                 *editor_stage_manager.StageManager
	activate, deactivate, destroy, reparent events.Id
}

var stageTiles = make(layerRenderer)

func init() {
	AddRenderer(grid.GridBindingKey(), gridRenderer{})
	AddRenderer(grid.LayerBindingKey(), stageTiles)
}

// Editor-discovered anonymous structs can represent content_id.Sprite as string.
func tileSettings(e *editor_stage_manager.StageEntity, key string, out any) bool {
	if e == nil {
		return false
	}
	entries := e.DataBindingsByKey(key)
	if len(entries) != 1 {
		return false
	}
	v := reflect.ValueOf(out).Elem()
	for i := range v.NumField() {
		if err := engine.TrySetEntityDataValue(v.Field(i), entries[0].FieldValueByName(v.Type().Field(i).Name)); err != nil {
			return false
		}
	}
	return true
}

func TileGrid(e *editor_stage_manager.StageEntity) (grid.GridEntityData, bool) {
	var g grid.GridEntityData
	if e != nil && len(e.DataBindingsByKey(grid.LayerBindingKey())) > 0 {
		e = editor_stage_manager.EntityToStageEntity(e.Parent)
	}
	ok := tileSettings(e, grid.GridBindingKey(), &g)
	return g, ok
}

func TileLayer(e *editor_stage_manager.StageEntity) (grid.LayerEntityData, bool) {
	var d grid.LayerEntityData
	ok := tileSettings(e, grid.LayerBindingKey(), &d)
	return d, ok
}

func (r gridRenderer) Attached(h *engine.Host, _ *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	r.Update(h, e, d)
}
func (gridRenderer) Detatched(_ *engine.Host, _ *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, _ *entity_data_binding.EntityDataEntry) {
	for layer, p := range stageTiles {
		if layer.Parent == &e.Entity {
			p.clear(layer)
		}
	}
}
func (gridRenderer) Show(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}
func (gridRenderer) Hide(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}
func (gridRenderer) Update(h *engine.Host, e *editor_stage_manager.StageEntity, _ *entity_data_binding.EntityDataEntry) {
	for layer, p := range stageTiles {
		if layer.Parent == &e.Entity {
			stageTiles.Update(h, layer, p.binding)
		}
	}
}

func (p *tilePreview) clear(e *editor_stage_manager.StageEntity) {
	p.manager.SetSpritePreview(e, nil)
	p.layer.Close()
}
func (p *tilePreview) sync(e *editor_stage_manager.StageEntity) {
	p.layer.SyncVisibility()
	if p.layer.Settings().Visible {
		p.manager.SetSpritePreview(e, p.layer.Drawings())
	} else {
		p.manager.SetSpritePreview(e, nil)
	}
}
func (r layerRenderer) Attached(h *engine.Host, m *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if p := r[e]; p != nil {
		r.Detatched(h, m, e, p.binding)
	}
	p := &tilePreview{manager: m, binding: d, layer: grid.NewLayer(h, &e.Entity, e.StageData.Description.Id)}
	r[e] = p
	p.activate = e.OnActivate.Add(func() { p.sync(e) })
	p.deactivate = e.OnDeactivate.Add(p.layer.SyncVisibility)
	p.reparent = m.OnEntityChangedParent.Add(func(child *editor_stage_manager.StageEntity) {
		if child == e {
			r.Update(h, e, d)
		}
	})
	p.destroy = e.OnDestroy.Add(func() {
		m.OnEntityChangedParent.Remove(p.reparent)
		p.clear(e)
		delete(r, e)
	})
	r.Update(h, e, d)
}
func (r layerRenderer) Detatched(_ *engine.Host, _ *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if p := r[e]; p != nil && p.binding == d {
		e.OnActivate.Remove(p.activate)
		e.OnDeactivate.Remove(p.deactivate)
		e.OnDestroy.Remove(p.destroy)
		p.manager.OnEntityChangedParent.Remove(p.reparent)
		p.clear(e)
		delete(r, e)
	}
}
func (layerRenderer) Show(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}
func (layerRenderer) Hide(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}
func (r layerRenderer) Update(_ *engine.Host, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	p := r[e]
	if p == nil || p.binding != d {
		return
	}
	g, ok := TileGrid(e)
	l, valid := TileLayer(e)
	if !ok || !valid || l.Tileset == "" {
		p.clear(e)
		return
	}
	if err := p.layer.Refresh(g, l); err != nil {
		p.clear(e)
		slog.Warn("previewing tiles", "entity", e.Name(), "error", err)
		return
	}
	p.sync(e)
}

func ReloadTiles(h *engine.Host, id string) {
	for e, p := range stageTiles {
		if d, ok := TileLayer(e); ok && string(d.Tileset) == id {
			p.clear(e)
			stageTiles.Update(h, e, p.binding)
		}
	}
}
