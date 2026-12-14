package rendering

import "kaijuengine.com/matrix"

// shadowReceivers bounds all receiver samples of a perspective slice in
// logical shadow-map pixels. It never clips the caster depth interval. The
// caller verifies matching camera lenses and a viewport of at least 32x32.
func shadowReceivers(c *cascadeCameraKey, cascade int, m matrix.Mat4, size matrix.Vec2) shadowUpdate {
	full := shadowUpdate{w: lightDepthMapWidth, h: lightDepthMapHeight}
	if c == nil || c.ortho || cascade < 0 || cascade >= c.count || c.count > MaxCascades ||
		!(size[0] >= 32 && size[1] >= 32) ||
		m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 ||
		c.view[3] != 0 || c.view[7] != 0 || c.view[11] != 0 || c.view[15] != 1 {
		return full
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
		return full
	}
	for i := range m {
		if !(matrix.Abs(m[i]) <= matrix.FloatMax && matrix.Abs(p[i]) <= matrix.FloatMax) {
			return full
		}
	}
	toLight := c.view
	toLight.Inverse()
	toLight = matrix.Mat4Multiply(toLight, m)
	// The centered Halton sequence displaces each NDC coordinate by less
	// than 1/viewportSize. Include every phase so cached coverage remains valid.
	guardX, guardY := 1+1/size[0], 1+1/size[1]
	var start, end [2]int
	for i, size := range [2]int{lightDepthMapWidth, lightDepthMapHeight} {
		// At each depth the four corners are symmetric around the optical
		// axis. Extrema of this affine projection occur on the two end faces.
		r := guardX*matrix.Abs(toLight[i]/p[0]) + guardY*matrix.Abs(toLight[i+4]/p[5])
		z := -toLight[i+8]
		lo := toLight[i+12] + min(matrix.Float(near)*(z-r), matrix.Float(far)*(z-r))
		hi := toLight[i+12] + max(matrix.Float(near)*(z+r), matrix.Float(far)*(z+r))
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
