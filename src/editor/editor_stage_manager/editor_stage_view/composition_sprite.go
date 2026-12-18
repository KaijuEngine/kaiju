package editor_stage_view

import (
	"bytes"
	"image"
	"slices"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/composition"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// The local visible rectangle can be asymmetric about the pivot. Project its
// basis once and retain the full affine mapping through flipped/scaled parents.
type composeSprite struct {
	e                   *editor_stage_manager.StageEntity
	binding             *entity_data_binding.EntityDataEntry
	origin, u, v, pivot matrix.Vec2
	bounds              composition.Box
}

func (view *StageView) composed(e *editor_stage_manager.StageEntity, expanded bool) (composeSprite, bool) {
	if e == nil || e.IsDeleted() || !e.IsActive() || e.IsIsolatedOut() {
		return composeSprite{}, false
	}
	b, _, binding, ok := data_binding_renderer.SpriteSurface(e)
	if !ok {
		return composeSprite{}, false
	}
	cam := view.activeCamera().Camera()
	var tr matrix.Mat4
	if expanded {
		tr = data_binding_renderer.SpriteDisplayMatrix(e, cam)
	} else {
		tr = data_binding_renderer.SpritePivotMatrix(e, cam)
	}
	lo, hi := b.Center.Subtract(b.Extent), b.Center.Add(b.Extent)
	p := tr.TransformPoint(lo).AsVec2()
	s := composeSprite{e: e, binding: binding, origin: p, pivot: tr.ExtractPosition().AsVec2(),
		u: tr.TransformPoint(matrix.Vec3{hi[0], lo[1], 0}).AsVec2().Subtract(p),
		v: tr.TransformPoint(matrix.Vec3{lo[0], hi[1], 0}).AsVec2().Subtract(p)}
	s.bounds = composition.Box{Min: p, Max: p}
	for _, c := range s.corners() {
		s.bounds = s.bounds.Union(composition.Box{Min: c, Max: c})
	}
	return s, s.bounds.Valid() && cross2(s.u, s.v) != 0
}
func cross2(a, b matrix.Vec2) matrix.Float { return a[0]*b[1] - a[1]*b[0] }
func (s composeSprite) corners() [4]matrix.Vec2 {
	return [4]matrix.Vec2{s.origin, s.origin.Add(s.u), s.origin.Add(s.u).Add(s.v), s.origin.Add(s.v)}
}
func (s composeSprite) local(p matrix.Vec2) matrix.Vec2 {
	q := p.Subtract(s.origin)
	return matrix.Vec2{cross2(q, s.v), cross2(s.u, q)}.Shrink(cross2(s.u, s.v))
}
func (s composeSprite) world(p matrix.Vec2) matrix.Vec2 {
	return s.origin.Add(s.u.Scale(p[0])).Add(s.v.Scale(p[1]))
}
func (s composeSprite) intersects(box composition.Box) bool {
	if s.bounds.Min[0] > box.Max[0] || s.bounds.Max[0] < box.Min[0] || s.bounds.Min[1] > box.Max[1] || s.bounds.Max[1] < box.Min[1] {
		return false
	}
	// The other separating axes are normals to the projected sprite edges.
	l := s.local(box.Min)
	lo, hi := l, l
	for _, p := range []matrix.Vec2{box.Max, {box.Max[0], box.Min[1]}, {box.Min[0], box.Max[1]}} {
		point := s.local(p)
		for i := range 2 {
			lo[i] = min(lo[i], point[i])
			hi[i] = max(hi[i], point[i])
		}
	}
	return lo[0] <= 1 && lo[1] <= 1 && hi[0] >= 0 && hi[1] >= 0
}

// The same UV lookup handles source flips, mirrored border patches and layers.
func spriteOpaque(img image.Image, uv matrix.Vec2) bool {
	if img == nil {
		return true
	}
	b := img.Bounds()
	x := min(b.Dx()-1, max(0, int(matrix.Floor(uv[0]*matrix.Float(b.Dx())))))
	y := min(b.Dy()-1, max(0, int(matrix.Floor(uv[1]*matrix.Float(b.Dy())))))
	_, _, _, alpha := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
	return alpha > 0
}

func (t *compositionTool) pick(point matrix.Vec2) []*editor_stage_manager.StageEntity {
	type hit struct {
		entity *editor_stage_manager.StageEntity
		order  rendering.DrawOrder
	}
	var hits []hit
	decoded := map[string]image.Image{}
	for _, e := range t.view.manager.List() {
		if e.IsLocked() {
			continue
		}
		s, ok := t.view.composed(e, true)
		if !ok {
			continue
		}
		l := s.local(point)
		if l[0] < 0 || l[1] < 0 || l[0] > 1 || l[1] > 1 {
			continue
		}
		var opaque func(string, matrix.Vec2) bool
		if t.alpha {
			opaque = func(key string, uv matrix.Vec2) bool {
				img, cached := decoded[key]
				if !cached {
					raw, err := t.view.host.AssetDatabase().Read(key)
					if err == nil {
						if textures.IsKTX(raw) {
							if thumbnail, err := textures.BakedThumbnail(raw); err == nil {
								img = thumbnail
							}
						} else {
							img, _, _ = image.Decode(bytes.NewReader(raw))
						}
					}
					decoded[key] = img
				}
				return spriteOpaque(img, uv)
			}
		}
		l = data_binding_renderer.SpriteHitUV(e, t.view.activeCamera().Camera(), l)
		if !data_binding_renderer.SpriteHit(e, l, opaque) {
			continue
		}
		if order, ok := data_binding_renderer.SpriteOrder(e); ok {
			hits = append(hits, hit{e, order})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return rendering.CompareDrawOrder(&b.order, &a.order) })
	result := make([]*editor_stage_manager.StageEntity, len(hits))
	for i, h := range hits {
		result[i] = h.entity
	}
	return result
}
