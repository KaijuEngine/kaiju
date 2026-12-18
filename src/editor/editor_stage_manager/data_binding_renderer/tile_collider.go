package data_binding_renderer

import (
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
)

type tileColliderRenderer struct{}

func TileCollider(e *editor_stage_manager.StageEntity) *grid.Collider {
	if p := stageTiles[e]; p != nil {
		return p.layer.Collider()
	}
	return nil
}

func (r tileColliderRenderer) Attached(h *engine.Host, _ *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	r.Update(h, e, d)
}
func (tileColliderRenderer) Detatched(h *engine.Host, _ *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, _ *entity_data_binding.EntityDataEntry) {
	if p := stageTiles[e]; p != nil {
		p.layer.ConfigureCollider(nil)
		g, ok := TileGrid(e)
		l, valid := TileLayer(e)
		if ok && valid && p.layer.Refresh(g, l) == nil {
			p.sync(e)
		} else {
			p.clear(e)
		}
	}
}
func (tileColliderRenderer) Show(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}
func (tileColliderRenderer) Hide(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}
func (tileColliderRenderer) Update(h *engine.Host, e *editor_stage_manager.StageEntity, _ *entity_data_binding.EntityDataEntry) {
	if p := stageTiles[e]; p != nil {
		stageTiles.Update(h, e, p.binding)
	}
}
