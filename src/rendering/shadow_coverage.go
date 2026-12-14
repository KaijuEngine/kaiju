package rendering

import "kaijuengine.com/matrix"

// SetShadowReceiverCulling restricts paged static casters to the portion
// sampled by the view's perspective cascade slices. Enable only for views
// using the standard directional receiver and conservative mesh bounds.
func (v *RenderView) SetShadowReceiverCulling(enabled bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if v.options.shadowReceivers != enabled {
		v.options.shadowReceivers = enabled
		v.geometry.shadowRevision++
	}
}

func (v *viewLights) receiverLensMatches(cascade int) bool {
	c := &v.camera
	if !c.paged || cascade < 0 || cascade >= c.count {
		return false
	}
	size, p := v.receiverViewport, v.receiverProjection
	// Compare everything except depth mapping, which depends on the split.
	p[10], p[14] = c.projections[cascade][10], c.projections[cascade][14]
	return size[2] >= 32 && size[3] >= 32 && p == c.projections[cascade]
}

// Scrolled strips are redrawn over the whole edge. Extend the translated
// valid rectangle into a strip only when they touch. A gap stays invalid.
func (r shadowUpdate) scrollCoverage(dx, dy int) shadowUpdate {
	axis := func(start, width, delta, size int) (int, int) {
		end := min(size, start+width+delta)
		if start+width == size {
			end = size
		}
		if start != 0 {
			start = max(0, start+delta)
		}
		return start, max(0, end-start)
	}
	r.x, r.w = axis(r.x, r.w, dx, lightDepthMapWidth)
	r.y, r.h = axis(r.y, r.h, dy, lightDepthMapHeight)
	return r
}

func (e *staticShadowEntry) coversReceivers(needed shadowUpdate, next staticShadowKey) bool {
	dx := int((next.matrix[12] - e.key.matrix[12]) * (lightDepthMapWidth / 2))
	dy := int((next.matrix[13] - e.key.matrix[13]) * (lightDepthMapHeight / 2))
	r := e.coverage.scrollCoverage(dx, dy)
	return r.x <= needed.x && r.y <= needed.y && r.x+r.w >= needed.x+needed.w && r.y+r.h >= needed.y+needed.h
}

// When only one edge needs new depth, clear and replay that edge. Two
// adjacent edges can span the entire new slice, in which case a fresh
// render is cheaper. Do not treat stale texels beyond old as valid.
func (e *staticShadowEntry) receiverRepair(needed shadowUpdate, key staticShadowKey, frame uint64, uploaded bool) shadowUpdate {
	if uploaded || !e.fullCut || e.frame+1 != frame {
		return shadowUpdate{}
	}
	u := shadowUpdate{}
	if e.key != key {
		u = shadowStrip(e.key, key)
		if u.w == 0 || (u.dx != 0 && u.dy != 0) {
			return shadowUpdate{}
		}
	}
	old := e.coverage
	old.x += u.dx
	old.y += u.dy
	x, y := max(old.x, needed.x), max(old.y, needed.y)
	right, bottom := needed.x+needed.w, needed.y+needed.h
	x1, y1 := min(old.x+old.w, right), min(old.y+old.h, bottom)
	if x1 <= x || y1 <= y {
		return shadowUpdate{}
	}
	needed.dx, needed.dy = u.dx, u.dy
	switch {
	case x > needed.x && x1 == right && y == needed.y && y1 == bottom:
		needed.w = x - needed.x
	case x == needed.x && x1 < right && y == needed.y && y1 == bottom:
		needed.x, needed.w = x1, right-x1
	case x == needed.x && x1 == right && y > needed.y && y1 == bottom:
		needed.h = y - needed.y
	case x == needed.x && x1 == right && y == needed.y && y1 < bottom:
		needed.y, needed.h = y1, bottom-y1
	default:
		return shadowUpdate{}
	}
	return needed
}

// Expand the inward side planes by the world-space overhang of generated
// cards. Never admit placements rejected by the original full cascade.
func (k *casterFrusta) padShadowProxy(m matrix.Mat4, pad matrix.Float) {
	if pad <= 0 {
		return
	}
	full := shadowCasterFrustum(m, shadowUpdate{})
	for i := range 4 {
		p := &k.frustum.Planes[i]
		n := p.Normal.Abs()
		d := pad * (n[0] + n[1] + n[2])
		p.Dot = min(full.Planes[i].Dot, p.Dot+d)
		if k.twoStrips {
			k.otherSides[i] = min(full.Planes[i].Dot, k.otherSides[i]+d)
		}
	}
}
