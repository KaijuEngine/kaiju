package data_binding_renderer

import (
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// SpriteSurface exposes the bounds of all visible parts, the first texture
// and their shared binding. Use SpriteHit to sample layered artwork.
func SpriteSurface(e *editor_stage_manager.StageEntity) (geometry.AABB, *rendering.Texture, *entity_data_binding.EntityDataEntry, bool) {
	p := stageSprites[e]
	if p == nil || !p.draw.IsValid() || len(p.draw.Material.Textures) == 0 {
		return geometry.AABB{}, nil, nil, false
	}
	return p.mesh.Bounds(), p.draw.Material.Textures[0], p.binding, true
}

func (p *spritePreview) localPoint(uv matrix.Vec2) matrix.Vec2 {
	b := p.mesh.Bounds()
	return b.Center.AsVec2().Add(uv.Scale(2).Subtract(matrix.Vec2{1, 1}).Multiply(b.Extent.AsVec2()))
}

// SpriteLogicalPoint maps a handle position into the untrimmed canvas,
// even if the selected layers occupy an asymmetric subset of it.
func SpriteLogicalPoint(e *editor_stage_manager.StageEntity, uv matrix.Vec2) (matrix.Vec2, bool) {
	p := stageSprites[e]
	if p == nil || len(p.parts) == 0 {
		return matrix.Vec2{}, false
	}
	part := p.parts[0]
	return part.Pivot.Add(p.localPoint(uv).Multiply(part.PixelsPerUnit)), true
}

// SpriteHit visits the topmost layers first. Gaps and hollow nine-slice
// centers always pass through. An optional callback tests texture alpha.
func SpriteHit(e *editor_stage_manager.StageEntity, uv matrix.Vec2, opaque func(string, matrix.Vec2) bool) bool {
	p := stageSprites[e]
	if p == nil || p.mesh == nil {
		return false
	}
	point := p.localPoint(uv)
	for i := len(p.parts) - 1; i >= 0; i-- {
		part := &p.parts[i]
		sample, inside := part.Sample(point)
		if inside && (opaque == nil || part.Tint[3] > 0 && opaque(part.Texture, sample)) {
			return true
		}
	}
	return false
}
