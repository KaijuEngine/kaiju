package rendering

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/rendering/scene_visibility"
)

// Restore exactly the part of a translated depth image touched by a change
// of static caster membership or detail. The caster shader still uses the
// new common eye. Only the area cleared and replayed changes.
func (e *staticShadowEntry) placementUpdate(key staticShadowKey, frame uint64, pass *RenderPassGroup, c *shadowChanges) (shadowUpdate, bool) {
	old := e.key
	moved := old.projection.eye != key.projection.eye
	restaged := old.membership != key.membership
	if !key.paged || !e.fullCut || e.frame+1 != frame || c.residency.uploaded ||
		(!moved && !restaged) || c.overflow {
		return shadowUpdate{}, false
	}
	if restaged {
		if !c.valid || old.membership != c.fromMembership {
			return shadowUpdate{}, false
		}
		old.membership = key.membership
	}
	old.projection.eye = key.projection.eye
	area := shadowUpdate{}
	if old != key {
		area = shadowStrip(old, key)
		if area.w == 0 || (area.dx != 0 && area.dy != 0) {
			return shadowUpdate{}, false
		}
	}
	// Limit CPU traversal on a large camera cut or a dense transition.
	// Giving up always means a complete redraw at the requested detail.
	budget := 12000
	f := shadowCasterFrustum(key.matrix, shadowUpdate{})
	for i := range pass.draws {
		groups := pass.draws[i].instanceGroups
		for j := range groups {
			g := &groups[j]
			s := g.static
			if s == nil || g.destroyed || !g.MatchesLayer(key.layer) {
				continue
			}
			if restaged && s.pages != nil && !s.visitShadowMembership(frame, f, e.key.projection.eye, key.projection.eye, key.projection.pixelScale, &budget, func(b geometry.AABB) bool {
				return area.includeShadowBox(key.matrix, b)
			}) {
				return shadowUpdate{}, false
			}
			if !moved || key.projection.pixelScale == 0 || (s.minPixels == 0 && s.maxPixels == 0) {
				continue
			}
			if s.pages == nil || !s.affine {
				return shadowUpdate{}, false
			}
			if !s.hasShadowPages() {
				continue
			}
			band := scene_visibility.DetailBand{Eye: key.projection.eye, PixelScale: key.projection.pixelScale, MinPixels: s.minPixels, MaxPixels: s.maxPixels}
			if !s.index.VisitDetailChanges(f, band, e.key.projection.eye, &budget, func(id uint32) bool {
				return !s.shadowSelected(id) || area.includeShadowBox(key.matrix, s.shadowPlacementBounds(id))
			}) {
				return shadowUpdate{}, false
			}
		}
	}
	return area, true
}

func (s *StaticInstances) hasShadowPages() bool {
	for i := range s.pages.chunks {
		if s.pages.chunks[i].shadow.count > 0 {
			return true
		}
	}
	return false
}

// The ordered placement index has the same leaf boundaries as the GPU
// chunks. The current selection suffices because the symmetric difference
// of the two membership lists is already included above.
func (s *StaticInstances) shadowSelected(id uint32) bool {
	for k, b := range s.packed {
		if n := b.PlacementCount(); id >= n {
			id -= n
			continue
		}
		leaf := id / placementsPerLeaf
		spans := s.pages.chunks[k].shadow.spans
		lo, hi := 0, len(spans)
		for lo < hi {
			mid := (lo + hi) / 2
			if spans[mid].First <= leaf {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		return lo > 0 && leaf-spans[lo-1].First < spans[lo-1].Count
	}
	return false
}
