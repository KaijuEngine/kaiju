// Package fixture generates geometry shared by renderer and cooker tests.
package fixture

import (
	"math"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// Arch is one material section (0 or 1) of Adventure's geometrycook
// verification arch. At 1024 cells the two sections total 2,097,152
// triangles. Both have a split UV seam and localized surface relief.
func Arch(cells, section int) ([]vg.Vertex, []uint32) {
	if cells < 8 || cells%2 != 0 || section < 0 || section > 1 {
		panic("invalid arch dimensions")
	}
	verts := make([]vg.Vertex, 0, (cells/2+1)*(cells+1))
	indices := make([]uint32, 0, cells*cells*3)
	scale := matrix.Float(2*math.Pi) / matrix.Float(cells)
	for i := 0; i <= cells/2; i++ {
		u := section*cells/2 + i
		a := matrix.Float(u%cells) * scale
		ca, sa := matrix.Cos(a), matrix.Sin(a)
		h := (1 + ca) / 2
		weight := h * h * h * h
		for v := 0; v <= cells; v++ {
			b := matrix.Float(v%cells) * scale
			cb, sb := matrix.Cos(b), matrix.Sin(b)
			phase := 12*a + 5*b
			c, s := matrix.Cos(phase), matrix.Sin(phase)
			r := 1.5 + .25*weight*c
			ra := -.25 * (2*sa*h*h*h*c + 12*weight*s)
			rb := -1.25 * weight * s
			center := 10 + r*cb
			du := matrix.Vec3{-sa*center + ca*ra*cb, ca*center + sa*ra*cb, ra * sb}
			dv := matrix.Vec3{ca * (rb*cb - r*sb), sa * (rb*cb - r*sb), rb*sb + r*cb}
			start := uint32(len(verts))
			verts = append(verts, vg.Vertex{
				Position: matrix.Vec3{ca * center, sa * center, r * sb},
				Normal:   du.Cross(dv).Normal(),
				Tangent:  du.Normal().AsVec4WithW(1),
				UV0:      matrix.Vec2{matrix.Float(u) / matrix.Float(cells), matrix.Float(v) / matrix.Float(cells)},
				Color:    matrix.Color{.7 + .2*float32(cb), .6 + .15*float32(sa), .5 + .1*float32(sb), 1},
			})
			if i < cells/2 && v < cells {
				k := uint32(cells + 1)
				indices = append(indices, start, start+k, start+1, start+1, start+k, start+k+1)
			}
		}
	}
	return verts, indices
}
