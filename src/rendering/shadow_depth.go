package rendering

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// A fractional change of Z cannot be added to a quantized D16 sample.
// Instead keep the pages outside the swept caster footprint and replay
// everything that could have written depth in either coordinate system.
// Both selectors and the receiver always see the current canonical matrix.
func (e *staticShadowEntry) depthRepair(key staticShadowKey, frame uint64, pass *RenderPassGroup, needed shadowUpdate, residency *shadowResidency) (shadowUpdate, bool) {
	old := e.key
	if !key.paged || !e.fullCut || e.frame+1 != frame || residency.uploaded || residency.evicted || residency.uncertain || old.matrix[14] == key.matrix[14] || !e.coversReceivers(needed, key) {
		return shadowUpdate{}, false
	}
	old.matrix[14] = key.matrix[14]
	// All immutable static placements are visited regardless of membership
	// and detail. Non-static changes must still fail the key comparison.
	old.projection.eye = key.projection.eye
	old.membership = key.membership
	var area shadowUpdate
	if old != key {
		area = shadowStrip(old, key)
		if area.w == 0 || area.dx != 0 && area.dy != 0 {
			return shadowUpdate{}, false
		}
	}
	f := shadowCasterFrustum(key.matrix, needed)
	// The previous rectangle has already been translated into the new XY
	// basis. Union both complete Z intervals including upstream casters.
	z := e.key.matrix[14]
	guard := matrix.Float(.00001) * (1 + matrix.Abs(z) + matrix.Abs(key.matrix[14]))
	f.Planes[4].Dot = max(z, key.matrix[14]) + guard
	f.Planes[5].Dot = 1 - min(z, key.matrix[14]) + guard
	// Limit tree traversal even for a dense cut. A stopped query or a
	// single rectangle as expensive as the full crop takes the full path.
	budget := 16384
	var last *StaticInstances
	var overhang matrix.Float
	include := func(b geometry.AABB) bool {
		hit, box := shadowBoundsUpdate(key.matrix, b)
		if hit {
			return true
		}
		if box.w == 0 {
			return false
		}
		r, t := min(box.x+box.w, needed.x+needed.w), min(box.y+box.h, needed.y+needed.h)
		box.x, box.y = max(box.x, needed.x), max(box.y, needed.y)
		if r <= box.x || t <= box.y {
			return true
		}
		if area.w == 0 {
			area.x, area.y = box.x, box.y
		} else {
			r, t = max(r, area.x+area.w), max(t, area.y+area.h)
			area.x, area.y = min(box.x, area.x), min(box.y, area.y)
		}
		area.w, area.h = r-area.x, t-area.y
		return area.pages() < needed.pages()
	}
	for i := range pass.draws {
		groups := pass.draws[i].instanceGroups
		for j := range groups {
			group := &groups[j]
			if group.destroyed || !group.MatchesLayer(key.layer) {
				continue
			}
			if group.MaterialInstance == nil || !group.MaterialInstance.Shader.clipsShadowDepth() {
				return shadowUpdate{}, false
			}
			if s := group.static; s != nil {
				if s.pages != nil && e.key.membership == key.membership && !s.hasShadowPages() {
					continue
				}
				if !s.affine || !s.ordered {
					return shadowUpdate{}, false
				}
				pad := s.expandShadowBounds(geometry.AABB{}).Extent[0]
				// Sections sharing the same placement index are already
				// covered if the preceding query included their overhang.
				if last != nil && last.index == s.index && overhang >= pad {
					continue
				}
				last, overhang = s, pad
				clip := f
				if pad > 0 {
					for k := range clip.Planes {
						n := clip.Planes[k].Normal.Abs()
						clip.Planes[k].Dot += pad * (n[0] + n[1] + n[2])
					}
				}
				if !s.index.VisitCasterBlocks(clip, &budget, func(b geometry.AABB) bool {
					return include(s.expandShadowBounds(b))
				}) {
					return shadowUpdate{}, false
				}
				continue
			}
			data := &group.viewStates[key.view].frameData
			if data.visibleCount > budget || group.instanceSize < int(ShaderBaseDataSize) || data.visibleCount > len(data.raw)/group.instanceSize {
				return shadowUpdate{}, false
			}
			budget -= data.visibleCount
			for k := range data.visibleCount {
				var b shadowDamage
				if !b.include(group.Mesh.bounds, data.raw[k*group.instanceSize:]) {
					return shadowUpdate{}, false
				}
				if !b.bounds.IntersectsFrustum(f) {
					continue
				}
				if a := group.Mesh.virtual; a != nil && a.shadowBounds != nil && len(data.models) == data.visibleCount {
					if !a.visitShadowBounds(data.models[k], f, &budget, include) {
						return shadowUpdate{}, false
					}
				} else if !include(b.bounds) {
					return shadowUpdate{}, false
				}
			}
		}
	}
	return area, area.pages() < needed.pages()
}
