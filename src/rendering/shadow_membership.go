package rendering

import (
	"slices"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/scene_visibility"
)

// A shared band can be restaged more than once before its next shadow draw.
// The GPU list version tracks writes, while revision tracks only differences
// from the last selection observed by the render thread.
type shadowPageMembership struct {
	spans                           []scene_visibility.Range
	delta                           []uint32
	version, revision, changedFrame uint64
	prepared                        uint64
	damage                          geometry.AABB
}

const removedShadowLeaf = uint32(1 << 31)

// PrepareShadowPages optionally computes the difference on the worker that
// selected the pages. Only the render thread commits the new membership.
// As with IncludePages, finish all writes before the next frame capture.
func (s *StaticInstances) PrepareShadowPages() {
	for k := range s.pages.chunks {
		s.pages.chunks[k].prepareShadowDelta(s.packed[k])
	}
}

func (p *staticPageSelection) prepareShadowDelta(b scene_visibility.CellBatch) {
	m := &p.membership
	if m.prepared == p.shadow.version {
		return
	}
	m.prepared = p.shadow.version
	if slices.Equal(m.spans, p.shadow.spans) {
		m.delta = m.delta[:0]
		return
	}
	m.damage = m.shadowLeafDelta(b, m.spans, p.shadow.spans)
}

// shadowMembership returns identical revisions and damage to every section
// and cascade in this frame. A skipped frame must fail the cache's normal
// predecessor check. Do not consume damage on the first cascade.
func (s *StaticInstances) shadowMembership(k int, frame uint64) (current, prior uint64, bounds geometry.AABB, changed bool) {
	p := &s.pages.chunks[k]
	m := &p.membership
	if m.version != p.shadow.version {
		p.prepareShadowDelta(s.packed[k])
		m.version = p.shadow.version
		if len(m.delta) != 0 {
			m.revision++
			m.changedFrame = frame
			m.spans = append(m.spans[:0], p.shadow.spans...)
		}
	}
	if m.revision != 0 && m.changedFrame == frame {
		return m.revision, m.revision - 1, s.expandShadowBounds(m.damage), true
	}
	return m.revision, m.revision, geometry.AABB{}, false
}

// Merge two sorted lists of disjoint leaf intervals by endpoint. Only leaves
// present on exactly one side can add or remove depth. Both lists are
// canonical, so unequal spans always contribute at least one leaf.
func (m *shadowPageMembership) shadowLeafDelta(b scene_visibility.CellBatch, old, next []scene_visibility.Range) geometry.AABB {
	m.delta = m.delta[:0]
	lo, hi := matrix.Vec3One().Scale(matrix.FloatMax), matrix.Vec3One().Scale(-matrix.FloatMax)
	boundary := func(spans []scene_visibility.Range, inside bool) uint32 {
		if len(spans) == 0 {
			return b.Words[0]
		}
		if inside {
			return spans[0].First + spans[0].Count
		}
		return spans[0].First
	}
	inOld, inNext := false, false
	var start uint32
	for len(old)+len(next) > 0 {
		a, z := boundary(old, inOld), boundary(next, inNext)
		end := min(a, z)
		if inOld != inNext {
			var flag uint32
			if inOld {
				flag = removedShadowLeaf
			}
			for id := start; id < end; id++ {
				m.delta = append(m.delta, id|flag)
				l, h := b.CellBounds(id)
				lo, hi = matrix.Vec3Min(lo, l), matrix.Vec3Max(hi, h)
			}
		}
		if end == a {
			if inOld {
				old = old[1:]
			}
			inOld = !inOld
		}
		if end == z {
			if inNext {
				next = next[1:]
			}
			inNext = !inNext
		}
		start = end
	}
	return geometry.AABBFromMinMax(lo, hi)
}

// visitShadowMembership runs after shadowMembership collected this frame's
// revisions. Removed leaves could have contributed only at the previous eye,
// and added leaves only at the new one. The index is shared across chunks.
func (s *StaticInstances) visitShadowMembership(frame uint64, f geometry.Frustum, oldEye, eye matrix.Vec3, scale matrix.Float, budget *int, visit func(geometry.AABB) bool) bool {
	if !s.affine || s.pages == nil {
		return false
	}
	band := scene_visibility.DetailBand{PixelScale: scale, MinPixels: s.minPixels, MaxPixels: s.maxPixels}
	var offset uint32
	for k, batch := range s.packed {
		ch := &s.pages.chunks[k]
		m := &ch.membership
		if m.version != ch.shadow.version {
			return false
		}
		if m.changedFrame == frame {
			if *budget < len(m.delta) {
				return false
			}
			*budget -= len(m.delta)
			query := s.index.DetailLeaves(f, band)
			for _, item := range m.delta {
				at := eye
				if item&removedShadowLeaf != 0 {
					at = oldEye
				}
				leaf := item &^ removedShadowLeaf
				if !query.Visit(batch, offset, leaf, at, func(id uint32) bool {
					return visit(s.shadowPlacementBounds(id))
				}) {
					return false
				}
			}
		}
		offset += batch.PlacementCount()
	}
	return true
}

// The selection index uses common prototype bounds across all LODs. Some
// cards extend beyond the source mesh. Expand only the damage footprint to
// cover this section's overshoot, leaving GPU visibility and LOD untouched.
func (s *StaticInstances) expandShadowBounds(b geometry.AABB) geometry.AABB {
	if !s.affine {
		// Unbounded damage triggers a full rebuild in shadowChanges.include.
		return geometry.AABB{Extent: matrix.Vec3{-1, -1, -1}}
	}
	pad := s.shadowPadding()
	b.Extent.AddAssign(matrix.Vec3{pad, pad, pad})
	return b
}

func (s *StaticInstances) shadowPadding() matrix.Float {
	mesh := s.mesh.bounds
	d := mesh.Center.Subtract(s.bounds.Center).Abs().Add(mesh.Extent).Subtract(s.bounds.Extent)
	return max(0, d[0], d[1], d[2]) * s.shadowStretch
}

func (s *StaticInstances) shadowPlacementBounds(id uint32) geometry.AABB {
	return s.expandShadowBounds(s.index.PlacementBounds(id))
}
