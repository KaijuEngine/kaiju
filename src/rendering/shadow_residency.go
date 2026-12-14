package rendering

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// Pages have stable addresses within a virtual mesh. Record the index before
// an eviction clears the page, so each caster can test ownership in O(1)
// without retaining a link from the shared pool back to the entire mesh.
type shadowPageChange struct {
	page   *geometryPage
	group  uint32
	upload bool
}

// Only the current frame's changes are needed. Cache reuse always requires
// consecutive frames, and a pool flush clears every cached shadow entry.
type shadowPageChanges struct {
	events   [128]shadowPageChange
	count    int
	overflow bool
}

func (c *shadowPageChanges) reset() {
	clear(c.events[:c.count])
	c.count, c.overflow = 0, false
}

func (c *shadowPageChanges) record(page *geometryPage, upload bool) {
	if c.count == len(c.events) {
		c.overflow = true
		return
	}
	c.events[c.count] = shadowPageChange{page, page.group, upload}
	c.count++
}

func shadowPixelScale(m matrix.Mat4) matrix.Float {
	return .5 * lightDepthMapWidth * max(matrix.Vec3{m[0], m[4], m[8]}.Length(), matrix.Vec3{m[1], m[5], m[9]}.Length())
}

type shadowResidency struct {
	damage            *shadowPageDamage
	events            []shadowPageChange
	frustum           geometry.Frustum
	scale, limit      matrix.Float
	uploaded, evicted bool
	uncertain         bool
}

func (r *shadowResidency) begin(p *geometryPool, key, previous staticShadowKey) {
	*r = shadowResidency{uploaded: p.uploaded != 0}
	if !key.paged {
		return
	}
	c := &p.shadowPages
	if c.overflow || (c.count == 0 && (r.uploaded || p.streaming.EvictedPages != 0)) {
		// An incomplete history can never authorize a partial update.
		r.evicted, r.uncertain = p.streaming.EvictedPages != 0, true
		return
	}
	if c.count == 0 {
		return
	}
	r.uploaded = false
	r.events = c.events[:c.count]
	r.scale, r.limit = shadowPixelScale(key.matrix), key.settings.PixelError
	r.frustum = shadowCasterFrustum(key.matrix, shadowUpdate{})
	// On a scroll include both slices, even though only the overlap is
	// retained. An orientation change already prevents scrolling.
	if key.matrix != previous.matrix {
		old := shadowCasterFrustum(previous.matrix, shadowUpdate{})
		for i, plane := range old.Planes {
			if plane.Normal != r.frustum.Planes[i].Normal {
				r.frustum = shadowCasterFrustum(key.matrix, shadowUpdate{})
				return
			}
			r.frustum.Planes[i].Dot = max(r.frustum.Planes[i].Dot, plane.Dot)
		}
	}
}

func (r *shadowResidency) include(a *virtualMesh, state *DrawInstanceViewState) {
	if a == nil || len(r.events) == 0 || state.frameData.visibleCount == 0 || (r.damage == nil && r.evicted && r.uploaded) {
		return
	}
	for _, change := range r.events {
		if r.damage == nil && ((change.upload && r.uploaded) || (!change.upload && r.evicted)) {
			continue
		}
		i := change.group
		if int(i) >= len(a.pages) || &a.pages[i] != change.page {
			continue
		}
		f := &state.frameData
		if a.h != nil && int(i) < len(a.h.Groups) && len(f.models) == f.visibleCount &&
			!r.maySelect(a.h.Groups[i], f.models) {
			continue
		}
		if r.damage != nil {
			if a.h == nil || int(i) >= len(a.h.Groups) || len(f.models) != f.visibleCount {
				r.damage.full = true
			} else {
				group := &a.h.Groups[i]
				// The cooker's sphere includes every descendant and the
				// coarser replacement, even for shared refinements.
				local := geometry.AABBFromWidth(group.Center, group.Radius)
				for _, model := range f.models {
					if model[3] != 0 || model[7] != 0 || model[11] != 0 || model[15] != 1 {
						r.damage.full = true
						break
					}
					r.damage.add(local.Transform(model))
				}
			}
		}
		if change.upload {
			r.uploaded = true
		} else {
			r.evicted = true
		}
	}
}

// Only non-root pages stream. Both selectors require an above-threshold
// projected error and visibility before expanding a non-root group. Ignore
// parent rejection here and bias boundary cases toward invalidation.
func (r *shadowResidency) maySelect(group vg.Group, models []matrix.Mat4) bool {
	if !(r.scale > 0 && r.limit > 0) || len(models) > 64 {
		return true
	}
	for _, model := range models {
		if model[3] != 0 || model[7] != 0 || model[11] != 0 || model[15] != 1 {
			return true
		}
		scale := geometryScale(model)
		if group.Error*scale*r.scale < r.limit*.99999 {
			continue
		}
		center := model.TransformPoint(group.Center)
		guard := matrix.Float(.00001)
		for i := range 3 {
			guard += .00001 * (matrix.Abs(model[12+i]) + matrix.Abs(group.Center[i])*scale)
		}
		box := geometry.AABBFromWidth(center, group.Radius*scale+guard)
		if box.IntersectsFrustum(r.frustum) {
			return true
		}
	}
	return false
}

func (r *shadowResidency) finish(key *staticShadowKey, previous staticShadowKey) {
	if !key.paged {
		return
	}
	// Keep a local generation instead of reverting to the global eviction
	// counter next frame. A camera upload can beat fenced shadow requests.
	// With no pending feedback to drive a repair, invalidate immediately.
	key.evictions = previous.evictions
	if r.uncertain || r.evicted || (r.uploaded && !key.refining) {
		key.evictions++
	}
}
