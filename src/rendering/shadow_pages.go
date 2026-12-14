package rendering

import "kaijuengine.com/matrix"

// Each existing D16 attachment is a dense 32x32 page grid. Coordinates
// refer to the light plane, not the swapchain or a particular frame slot.
const (
	shadowPageSize = 128
	shadowPages    = (lightDepthMapWidth / shadowPageSize) * (lightDepthMapHeight / shadowPageSize)
	// ShadowDetailScale converts radius / distance from the shadow anchor
	// to a radial detail budget in texels for paged placement bands.
	ShadowDetailScale = 3 * lightDepthMapWidth / 8
)

// SetIncrementalShadows enables a page-aligned directional projection and
// bounded shadow LOD anchor. Enable SetStaticShadowCache for immutable casters
// to retain depth across frames. Animated casters must invalidate or opt out.
func (v *RenderView) SetIncrementalShadows(enabled bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if v.options.incrementalShadows != enabled {
		v.options.incrementalShadows = enabled
		v.geometry.shadowRevision++
	}
}

// SetShadowScrollEnabled(false) redraws the whole cascade on a page crossing
// using exactly the same projection and detail selection. Useful as a reference.
func (v *RenderView) SetShadowScrollEnabled(enabled bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.options.disableShadowScroll = !enabled
}

func (v RenderViewFrame) incrementalShadowView() bool {
	return v.Options.incrementalShadows && v.IsEnabled() && v.ViewMode() == RenderViewModeNormal &&
		!v.Options.UIIsolation && v.View.GeometryView() == GeometryShaded && !v.View.GeometryFrozen()
}

type shadowGrid struct {
	eye         matrix.Vec3
	depth       [MaxCascades]matrix.Float
	initialized [MaxCascades]bool
}

func (s *shadowGrid) move(eye matrix.Vec3, firstSplit matrix.Float, reset bool) {
	// Static instance tiers depend on distance to the eye. Use one real
	// camera pose across small changes so overlapping pages agree exactly.
	// Recompute the depth origins on each anchor crossing. Even a constant
	// shift can change the D16 comparisons and which upstream casters fit.
	bound := firstSplit / 8
	if reset || eye.Subtract(s.eye).LengthSquared() > bound*bound {
		*s = shadowGrid{eye: eye}
	}
}

func (s *shadowGrid) cascade(index int, rotation matrix.Mat4, center matrix.Vec4, sphere matrix.Float) matrix.Mat4 {
	// The slice can move half a page before XY snaps, plus two texels of
	// filtering margin. Keep all translation steps exact powers of two in NDC.
	const step = matrix.Float(2*shadowPageSize) / lightDepthMapWidth
	radius := sphere * lightDepthMapWidth / (lightDepthMapWidth - shadowPageSize - 4)
	// A floating Z origin would invalidate every stored depth value. Hold
	// it fixed until the slice exhausts its guard on either end of the range.
	guard := sphere / 4
	if !s.initialized[index] || matrix.Abs(center.Z()-s.depth[index]) > guard {
		s.depth[index], s.initialized[index] = center.Z(), true
	}
	var projection matrix.Mat4
	projection.Orthographic(-radius, radius, -radius, radius, -sphere-guard-lightDirectionalScaleOut, sphere+guard)
	rotation.Translate(matrix.Vec3{0, 0, -s.depth[index]})
	m := matrix.Mat4Multiply(rotation, projection)
	// Stagger page boundaries across cascades to spread strip work over
	// camera motion. Anchor the coarsest grid at zero. Whole-texel offsets
	// preserve the light-space sample lattice and the half-page guard.
	offset := (MaxCascades - 1 - index) * shadowPageSize / MaxCascades
	phase := matrix.Float(2*offset) / lightDepthMapWidth
	m[12] = matrix.Round((-center.X()*projection[0]-phase)/step)*step + phase
	m[13] = matrix.Round((-center.Y()*projection[5]-phase)/step)*step + phase
	return m
}

func (g *GPUDevice) shadowDetailEye(eye matrix.Vec3) matrix.Vec3 {
	if g.passes.shadowEyeOverride {
		return g.passes.shadowEye
	}
	return eye
}

// A zero update means a conventional full draw. A stationary patch has
// nonzero dimensions but no displacement. For a diagonal scroll the first
// strip owns the corner shared by the two newly exposed edges.
type shadowUpdate struct {
	dx, dy     int
	x, y, w, h int
	// A page repair has one explicit rectangle even on a diagonal scroll.
	repair bool
}

func shadowStrip(old, next staticShadowKey) shadowUpdate {
	dx := (next.matrix[12] - old.matrix[12]) * (lightDepthMapWidth / 2)
	dy := (next.matrix[13] - old.matrix[13]) * (lightDepthMapHeight / 2)
	old.matrix[12], old.matrix[13] = next.matrix[12], next.matrix[13]
	if old != next || (dx == 0 && dy == 0) || !(matrix.Abs(dx) < lightDepthMapWidth && matrix.Abs(dy) < lightDepthMapHeight) {
		return shadowUpdate{}
	}
	u := shadowUpdate{dx: int(dx), dy: int(dy), w: lightDepthMapWidth, h: lightDepthMapHeight}
	if matrix.Float(u.dx) != dx || matrix.Float(u.dy) != dy || u.dx%shadowPageSize != 0 || u.dy%shadowPageSize != 0 {
		return shadowUpdate{}
	}
	if u.dx != 0 {
		u.w = max(u.dx, -u.dx)
		if u.dx < 0 {
			u.x = lightDepthMapWidth - u.w
		}
	} else {
		u.h = max(u.dy, -u.dy)
		if u.dy < 0 {
			u.y = lightDepthMapHeight - u.h
		}
	}
	return u
}

func (u shadowUpdate) second() shadowUpdate {
	if u.repair || u.dx == 0 || u.dy == 0 {
		return shadowUpdate{}
	}
	y := 0
	if u.dy < 0 {
		y = lightDepthMapHeight + u.dy
	}
	return shadowUpdate{
		x: max(0, u.dx), y: y,
		w: lightDepthMapWidth - u.w, h: max(u.dy, -u.dy),
	}
}

func (u shadowUpdate) pages() int {
	v := u.second()
	return (u.w*u.h + v.w*v.h) / (shadowPageSize * shadowPageSize)
}
