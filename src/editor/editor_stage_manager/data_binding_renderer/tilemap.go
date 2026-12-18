package data_binding_renderer

import (
	"errors"
	"log/slog"
	"reflect"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/systems/tilemap"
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
var isolatedTile = map[*editor_stage_manager.StageManager]*editor_stage_manager.StageEntity{}

// TileStats reports the actual editor preview. A Stage without a prepared
// renderer has no resident pages.
func TileStats(e *editor_stage_manager.StageEntity) grid.StreamStats {
	if p := stageTiles[e]; p != nil {
		return p.layer.Stats()
	}
	return grid.StreamStats{}
}

func TileResident(e *editor_stage_manager.StageEntity, key tilemap.Coord) bool {
	if p := stageTiles[e]; p != nil {
		return p.layer.Resident(key)
	}
	return false
}

// IsolateTileLayer affects tile previews only. Preserve ordinary sprites,
// Stage visibility flags and any user-authored locks.
func IsolateTileLayer(m *editor_stage_manager.StageManager, target *editor_stage_manager.StageEntity) {
	if isolatedTile[m] == target {
		return
	}
	if target == nil {
		delete(isolatedTile, m)
	} else {
		isolatedTile[m] = target
	}
	for e, p := range stageTiles {
		if p.manager == m {
			p.layer.SetIsolatedOut(target != nil && target != e)
			p.sync(e)
		}
	}
}

func (p *tilePreview) detach(e *editor_stage_manager.StageEntity) {
	p.manager.OnEntityChangedParent.Remove(p.reparent)
	p.clear(e)
	delete(stageTiles, e)
	if isolatedTile[p.manager] == e {
		IsolateTileLayer(p.manager, nil)
	}
}

func init() {
	AddRenderer(grid.GridBindingKey(), gridRenderer{})
	AddRenderer(grid.LayerBindingKey(), stageTiles)
	AddRenderer(grid.ColliderBindingKey(), tileColliderRenderer{})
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
	if p.layer.Visible() {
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
	p.layer.DrawingsChanged = func() { p.sync(e) }
	if selected := isolatedTile[m]; selected != nil && selected != e {
		p.layer.SetIsolatedOut(true)
	}
	p.activate = e.OnActivate.Add(func() { p.sync(e) })
	p.deactivate = e.OnDeactivate.Add(p.layer.SyncVisibility)
	p.reparent = m.OnEntityChangedParent.Add(func(child *editor_stage_manager.StageEntity) {
		if child == e {
			r.Update(h, e, d)
		}
	})
	p.destroy = e.OnDestroy.Add(func() {
		p.detach(e)
	})
	r.Update(h, e, d)
}
func (r layerRenderer) Detatched(_ *engine.Host, _ *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if p := r[e]; p != nil && p.binding == d {
		e.OnActivate.Remove(p.activate)
		e.OnDeactivate.Remove(p.deactivate)
		e.OnDestroy.Remove(p.destroy)
		p.detach(e)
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
	var settings grid.TileColliderEntityData
	var collider *grid.TileColliderEntityData
	if tileSettings(e, grid.ColliderBindingKey(), &settings) {
		collider = &settings
	}
	if err := p.layer.ConfigureCollider(collider); err != nil {
		p.clear(e)
		slog.Warn("previewing tile collider", "entity", e.Name(), "error", err)
		return
	}
	if err := p.layer.Refresh(g, l); err != nil {
		p.clear(e)
		slog.Warn("previewing tiles", "entity", e.Name(), "error", err)
		return
	}
	p.sync(e)
}

// UpdatedTileCells receives the painter's existing validated cell map.
// Avoid re-reading the sheet and decoding the full Stage JSON per stroke.
func UpdatedTileCells(d *entity_data_binding.EntityDataEntry, h *engine.Host, e *editor_stage_manager.StageEntity, cells tilemap.Cells) error {
	p := stageTiles[e]
	if p == nil || p.binding != d {
		return nil
	}
	if !p.layer.Ready() {
		stageTiles.Update(h, e, d)
		if !p.layer.Ready() {
			return errors.New("check tile layer settings and collision shape keys")
		}
		return nil
	}
	return p.layer.ReplaceCells(cells)
}

func TileReplacementBuilder(d *entity_data_binding.EntityDataEntry, e *editor_stage_manager.StageEntity) grid.ReplacementBuilder {
	if p := stageTiles[e]; p != nil && p.binding == d {
		return p.layer.ReplacementBuilder()
	}
	return nil
}

func ReloadTiles(h *engine.Host, id string) {
	for e, p := range stageTiles {
		if d, ok := TileLayer(e); ok && string(d.Tileset) == id {
			p.clear(e)
			stageTiles.Update(h, e, p.binding)
		}
	}
}
