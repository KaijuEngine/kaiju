package rendering

import "kaijuengine.com/matrix"

// Support planes for a receiver frustum extruded towards the sun. XYZ is
// a light-space normal. W excludes the light translation so that scrolling
// the grid doesn't move the retained half-space in world coordinates.
type shadowHull [3]matrix.Vec4

// Keep the four axis-aligned cuts in the primary frustum. The placement
// shader's three extra slots are then all available for oblique cuts.
type shadowReceiverHull struct {
	shadowHull
	sides matrix.Vec4
	tight bool
}

func (s *shadowReceiverSlice) sideOffsets(m matrix.Mat4) matrix.Vec4 {
	return matrix.Vec4{
		s.support(matrix.Vec3{1, 0, 0}, m), s.support(matrix.Vec3{-1, 0, 0}, m),
		s.support(matrix.Vec3{0, 1, 0}, m), s.support(matrix.Vec3{0, -1, 0}, m),
	}
}

// Apply before widening the crop for proxy overhang. A diagonal strip
// repair never uses the receiver hull.
func (h *shadowReceiverHull) clip(f *casterFrusta) {
	if h.tight && !f.twoStrips {
		for i, d := range h.sides {
			f.frustum.Planes[i].Dot = min(f.frustum.Planes[i].Dot, d)
		}
	}
}

func (s *shadowReceiverSlice) support(n matrix.Vec3, m matrix.Mat4) matrix.Float {
	column := func(i int) matrix.Float {
		return n.Dot(matrix.Vec3{s.toLight[i], s.toLight[i+1], s.toLight[i+2]})
	}
	r := s.guardX*matrix.Abs(column(0)/s.px) + s.guardY*matrix.Abs(column(4)/s.py)
	d := -column(8) - r
	offset := n.Dot(matrix.Vec3{s.toLight[12] - m[12], s.toLight[13] - m[13], s.toLight[14] - m[14]})
	// A gather can sample an adjacent texel on either axis. Include
	// quantization and cancellation when the origin is far from the eye.
	guard := 4*matrix.Abs(n[0])/lightDepthMapWidth + 4*matrix.Abs(n[1])/lightDepthMapHeight +
		2*matrix.Abs(n[2])/65535 + .00002*(1+matrix.Abs(m[12])+matrix.Abs(m[13])+matrix.Abs(m[14]))
	return guard - offset - min(s.near*d, s.far*d)
}

// A turn moving the projection beyond one page has already exhausted the
// extra page we normally keep for the next view. Retain that margin during
// translations and small turns where a scroll can reuse most of the map.
func (e *staticShadowEntry) fastTurn(next staticShadowKey) bool {
	old := &e.key
	return old.view == next.view && old.projection.eye == next.projection.eye &&
		(matrix.Abs(old.matrix[12]-next.matrix[12]) > 2.0*shadowPageSize/lightDepthMapWidth ||
			matrix.Abs(old.matrix[13]-next.matrix[13]) > 2.0*shadowPageSize/lightDepthMapHeight)
}

func (s *shadowReceiverSlice) hull(m matrix.Mat4, tight, receiverSides bool) shadowReceiverHull {
	out := shadowReceiverHull{tight: tight && receiverSides}
	var scores [3]matrix.Float
	var lo, hi matrix.Vec3
	margin := matrix.Float(2.0 * shadowPageSize / lightDepthMapWidth)
	if tight {
		// Rank oblique cuts against the original page-rounded volume.
		// Keep all safety padding in support, dropping only speculative reuse.
		margin = 0
		if receiverSides {
			out.sides = s.sideOffsets(m)
		}
		c := s.coverage()
		lo[0], hi[0] = matrix.Float(c.x)*2/lightDepthMapWidth-1, matrix.Float(c.x+c.w)*2/lightDepthMapWidth-1
		lo[1], hi[1] = matrix.Float(c.y)*2/lightDepthMapHeight-1, matrix.Float(c.y+c.h)*2/lightDepthMapHeight-1
		hi[2] = s.volume(m, false).end
	} else {
		for i := range 3 {
			lo[i], hi[i] = s.span(i)
		}
	}
	add := func(n matrix.Vec3) {
		w := s.support(n, m)
		score := -w
		for i := range 3 {
			score -= min(n[i]*(lo[i]-m[12+i]), n[i]*(hi[i]-m[12+i]))
		}
		if !(score > margin && score < matrix.FloatMax) {
			return
		}
		plane := n.AsVec4WithW(w + margin)
		for i := range out.shadowHull {
			if score > scores[i] {
				scores[i], score = score, scores[i]
				out.shadowHull[i], plane = plane, out.shadowHull[i]
			}
		}
	}
	inv := s.toLight
	inv.Inverse()
	inv.TransposeAssign()
	x, y := s.guardX/matrix.Abs(s.px), s.guardY/matrix.Abs(s.py)
	// Clamping Z makes movement upstream non-decreasing in signed
	// distance. Recompute support for the resulting direction.
	for _, face := range [...]matrix.Vec4{{1, 0, -x, 0}, {-1, 0, -x, 0}, {0, 1, -y, 0}, {0, -1, -y, 0}, {0, 0, -1, 0}, {0, 0, 1, 0}} {
		n := matrix.Mat4MultiplyVec4(inv, face).AsVec3()
		n[2] = min(n[2], 0)
		if n.LengthSquared() > 1e-8 && n.LengthSquared() < matrix.FloatMax {
			add(n.Normal())
		}
	}
	if tight && !receiverSides {
		// By default all six faces and the four page edges compete for
		// the same three slots, as in the original rapid-turn crop.
		for _, n := range [...]matrix.Vec3{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}} {
			add(n)
		}
	}
	return out
}

func (h shadowReceiverHull) covers(s *shadowReceiverSlice, m matrix.Mat4) bool {
	if h.tight {
		for i, d := range s.sideOffsets(m) {
			if !(d <= h.sides[i]) {
				return false
			}
		}
	}
	for _, p := range h.shadowHull {
		if p != (matrix.Vec4{}) && !(s.support(p.AsVec3(), m) <= p[3]) {
			return false
		}
	}
	return true
}

func (h shadowHull) world(m matrix.Mat4, pad matrix.Float) shadowHull {
	for i, p := range h {
		n := p.AsVec3()
		for j := range 3 {
			h[i][j] = n.Dot(matrix.Vec3{m[j*4], m[j*4+1], m[j*4+2]})
			h[i][3] += pad * matrix.Abs(h[i][j])
		}
	}
	return h
}
