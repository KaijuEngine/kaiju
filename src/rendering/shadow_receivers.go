package rendering

import "kaijuengine.com/matrix"

type shadowReceiverSlice struct {
	toLight                           matrix.Mat4
	near, far, px, py, guardX, guardY matrix.Float
}

func receiverSlice(c *cascadeCameraKey, cascade int, m matrix.Mat4, size matrix.Vec2) (shadowReceiverSlice, bool) {
	if c == nil || c.ortho || cascade < 0 || cascade >= c.count || c.count > MaxCascades ||
		!(size[0] >= 32 && size[1] >= 32) ||
		m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 ||
		c.view[3] != 0 || c.view[7] != 0 || c.view[11] != 0 || c.view[15] != 1 {
		return shadowReceiverSlice{}, false
	}
	near := c.near
	if cascade > 0 {
		near = c.splits[cascade-1]
	}
	far := c.splits[cascade]
	p := c.projections[cascade]
	if !(c.near > 0 && near >= c.near && far > near && far <= c.far && c.far <= matrix.FloatMax) ||
		p[0] == 0 || p[5] == 0 || p[11] != -1 || p[15] != 0 ||
		p[1] != 0 || p[2] != 0 || p[3] != 0 || p[4] != 0 || p[6] != 0 || p[7] != 0 ||
		p[8] != 0 || p[9] != 0 || p[12] != 0 || p[13] != 0 {
		return shadowReceiverSlice{}, false
	}
	for i := range m {
		if !(matrix.Abs(m[i]) <= matrix.FloatMax && matrix.Abs(p[i]) <= matrix.FloatMax && matrix.Abs(c.view[i]) <= matrix.FloatMax) {
			return shadowReceiverSlice{}, false
		}
	}
	toLight := c.view
	toLight.Inverse()
	toLight = matrix.Mat4Multiply(toLight, m)
	// The centered Halton sequence displaces each NDC coordinate by less
	// than 1/viewportSize. Include every phase so cached coverage remains valid.
	return shadowReceiverSlice{toLight: toLight, near: matrix.Float(near), far: matrix.Float(far), px: p[0], py: p[5], guardX: 1 + 1/size[0], guardY: 1 + 1/size[1]}, true
}

// At each depth the four corners are symmetric around the optical axis.
// Extrema of this affine projection occur on the two end faces.
func (s *shadowReceiverSlice) span(i int) (matrix.Float, matrix.Float) {
	r := s.guardX*matrix.Abs(s.toLight[i]/s.px) + s.guardY*matrix.Abs(s.toLight[i+4]/s.py)
	z := -s.toLight[i+8]
	lo := s.toLight[i+12] + min(s.near*(z-r), s.far*(z-r))
	hi := s.toLight[i+12] + max(s.near*(z+r), s.far*(z+r))
	return lo, hi
}

// coverage bounds all receiver samples of a perspective slice in
// logical shadow-map pixels. It never clips the caster depth interval. The
// caller verifies matching camera lenses and a viewport of at least 32x32.
func (s *shadowReceiverSlice) coverage() shadowUpdate {
	full := shadowUpdate{w: lightDepthMapWidth, h: lightDepthMapHeight}
	var start, end [2]int
	for i, size := range [2]int{lightDepthMapWidth, lightDepthMapHeight} {
		lo, hi := s.span(i)
		if !(lo < hi && lo < 1 && hi > -1 && lo >= -matrix.FloatMax && hi <= matrix.FloatMax) {
			return full
		}
		// Two extra texels cover gather's bilinear footprint and rounding.
		scale := matrix.Float(size) / 2
		left := (max(-1, lo)+1)*scale - 2
		right := (min(1, hi)+1)*scale + 2
		start[i] = max(0, int(matrix.Floor(left/shadowPageSize))) * shadowPageSize
		end[i] = min(size/shadowPageSize, int(matrix.Ceil(right/shadowPageSize))) * shadowPageSize
	}
	return shadowUpdate{x: start[0], y: start[1], w: end[0] - start[0], h: end[1] - start[1]}
}
