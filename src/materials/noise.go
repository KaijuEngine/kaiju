// Copyright (c) 2015-present Brent Farris. MIT License.
package materials

import "kaijuengine.com/matrix"

// Noise evaluates the shader's integer lattice and smoothstep weights for
// Material Studio thumbnails and projected RVT material outputs.
func Noise(x, y matrix.Float) matrix.Float {
	hash := func(x, y int32) matrix.Float {
		h := uint32(x)*1597334677 + uint32(y)*3812015801
		h = (h ^ (h >> 16)) * 2246822519
		return matrix.Float((h^(h>>13))>>8) / 16777216
	}
	i, j := int32(matrix.Floor(x)), int32(matrix.Floor(y))
	u, v := x-matrix.Float(i), y-matrix.Float(j)
	u, v = u*u*(3-2*u), v*v*(3-2*v)
	return matrix.Lerp(matrix.Lerp(hash(i, j), hash(i+1, j), u), matrix.Lerp(hash(i, j+1), hash(i+1, j+1), u), v)
}
