package data_binding_renderer

import (
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/rendering"
)

// SpriteSurface exposes the exact trimmed, resized quad rendered by Stage.
// Its local bounds already reflect pivot overrides and source flips.
func SpriteSurface(e *editor_stage_manager.StageEntity) (geometry.AABB, *rendering.Texture, *entity_data_binding.EntityDataEntry, bool) {
	p := stageSprites[e]
	if p == nil || !p.draw.IsValid() || len(p.draw.Material.Textures) == 0 {
		return geometry.AABB{}, nil, nil, false
	}
	return p.draw.Mesh.Bounds(), p.draw.Material.Textures[0], p.binding, true
}
