package rendering

import "kaijuengine.com/matrix"

// Support planes for a receiver frustum extruded towards the sun. XYZ is
// a light-space normal. W excludes the light translation so that scrolling
// the grid doesn't move the retained half-space in world coordinates.
type shadowHull [3]matrix.Vec4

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

func (s *shadowReceiverSlice) hull(m matrix.Mat4) shadowHull {
	var out shadowHull
	var scores [3]matrix.Float
	var lo, hi matrix.Vec3
	for i := range 3 {
		lo[i], hi[i] = s.span(i)
	}
	inv := s.toLight
	inv.Inverse()
	inv.TransposeAssign()
	x, y := s.guardX/matrix.Abs(s.px), s.guardY/matrix.Abs(s.py)
	// Use the faces cutting the largest distance off the loose box.
	// Clamping Z makes movement upstream non-decreasing in signed
	// distance. Recompute support for the resulting direction.
	for _, face := range [...]matrix.Vec4{{1, 0, -x, 0}, {-1, 0, -x, 0}, {0, 1, -y, 0}, {0, -1, -y, 0}, {0, 0, -1, 0}, {0, 0, 1, 0}} {
		n := matrix.Mat4MultiplyVec4(inv, face).AsVec3()
		n[2] = min(n[2], 0)
		if !(n.LengthSquared() > 1e-8 && n.LengthSquared() < matrix.FloatMax) {
			continue
		}
		n = n.Normal()
		w := s.support(n, m)
		score := -w
		for i := range 3 {
			score -= min(n[i]*(lo[i]-m[12+i]), n[i]*(hi[i]-m[12+i]))
		}
		// Leave one page of guard for small changes of view direction.
		const guard = 2.0 * shadowPageSize / lightDepthMapWidth
		if !(score > guard && score < matrix.FloatMax) {
			continue
		}
		plane := n.AsVec4WithW(w + guard)
		for i := range out {
			if score > scores[i] {
				scores[i], score = score, scores[i]
				out[i], plane = plane, out[i]
			}
		}
	}
	return out
}

func (h shadowHull) covers(s *shadowReceiverSlice, m matrix.Mat4) bool {
	for _, p := range h {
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
