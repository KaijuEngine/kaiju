// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "kaijuengine.com/matrix"

// The slot is the index in binding 3. light is the separate index into
// LightInfos and VertLights for this view. Publish ShadowIndex only after
// the six faces are available, never on the strength of selection alone.
type pointShadowSlot struct {
	light     int32
	near, far float32
	matrix    [cubeMapSides]matrix.Mat4
}

type pointShadowPlan struct {
	slots                    [MaxLocalLights]pointShadowSlot
	count, overflow, invalid int
}

// selectLights uses the same view-local order and truncation as viewLights.
// Capacity is the number of available cubes, independent of CSM capacity.
// No camera culling: a caster outside the eye frustum may block a point.
func (p *pointShadowPlan) selectLights(view LightsForRender, capacity int) {
	clear(p.slots[:p.count])
	p.count, p.overflow, p.invalid = 0, 0, 0
	if capacity <= 0 {
		return
	}
	for i := range min(len(view.Lights), MaxLocalLights) {
		l := &view.Lights[i]
		if !l.IsValid() || l.Type() != LightTypePoint || !l.CastsShadows() || l.intensity <= 0 {
			continue
		}
		if l.camera == nil || matrix.IsNaN(l.intensity) || matrix.IsInf(l.intensity, 0) {
			p.invalid++
			continue
		}
		// Use the same planes as transformToGPULightInfo. ClusterRange is
		// a lighting falloff setting and may deliberately be unbounded.
		slot := pointShadowSlot{light: int32(i), near: l.camera.NearPlane(), far: l.camera.FarPlane()}
		if !slot.project(l.position) {
			p.invalid++
			continue
		}
		if p.count >= capacity {
			p.overflow++
			continue
		}
		p.slots[p.count] = slot
		p.count++
	}
}

// project writes world-to-clip matrices for a positive-height Vulkan
// viewport. For d = world - eye, the selected face has w = max(abs(d)).
// Its depth is far/(far-near) * (1 - near/w), not radial distance/far.
// Use the cube sampler's own S,T axes without another projection Y flip.
// This reverses the usual camera winding, so invert front-face selection
// on culled caster pipelines.
func (slot *pointShadowSlot) project(eye matrix.Vec3) bool {
	near, far := slot.near, slot.far
	if !(near > 0 && far > near) || matrix.IsInf(far, 0) || eye.IsNaN() || eye.IsInf(0) {
		return false
	}
	scale := matrix.Float(far / (far - near))
	if !(scale > 1) || matrix.IsInf(scale, 0) {
		return false // near/far cannot be distinguished at GPU precision
	}
	// Vulkan, Cube Map Face and Coordinate Selection, in array-layer order.
	x, y, z := matrix.Vec3{1, 0, 0}, matrix.Vec3{0, 1, 0}, matrix.Vec3{0, 0, 1}
	for face, basis := range [cubeMapSides]struct{ s, t, major matrix.Vec3 }{
		{z.Negative(), y.Negative(), x},
		{z, y.Negative(), x.Negative()},
		{x, z, y},
		{x, z.Negative(), y.Negative()},
		{x, y.Negative(), z},
		{x.Negative(), y.Negative(), z.Negative()},
	} {
		s, t, w := basis.s, basis.t, basis.major
		offset := -w.Dot(eye)
		depth := (offset - matrix.Float(near)) * scale
		if matrix.IsInf(depth, 0) || depth == offset*scale {
			return false // lost the near-plane offset in world space
		}
		slot.matrix[face] = matrix.Mat4{
			s[0], t[0], w[0] * scale, w[0],
			s[1], t[1], w[1] * scale, w[1],
			s[2], t[2], w[2] * scale, w[2],
			-s.Dot(eye), -t.Dot(eye), depth, offset,
		}
	}
	return true
}
