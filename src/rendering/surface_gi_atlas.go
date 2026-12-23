// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/incident"
)

// surfaceAtlas is a readonly std430 uint array for the opaque pass. An
// immutable cell directory and triangle bases precede the incident values.
// Offsets are absolute word indices. See surface_gi.glsl.
type surfaceAtlas struct {
	words   []uint32
	samples int
}

const (
	surfaceGridDim = 24
	surfaceHeader  = 12
	surfaceCells   = surfaceGridDim * surfaceGridDim * surfaceGridDim
	surfaceChart   = 16
)

func putSurfaceVector(dst []uint32, v matrix.Vec3) {
	for k, x := range v {
		dst[k] = math.Float32bits(float32(x))
	}
}

func (a *surfaceAtlas) update(values []matrix.Vec3) {
	for i, v := range values {
		putSurfaceVector(a.words[a.samples+3*i:], v)
	}
}

func buildSurfaceAtlas(faces []incident.Triangle, n int) (surfaceAtlas, error) {
	if len(faces) == 0 || len(faces) > 4096 || n < 1 || n > 128 || len(faces)*gi.Stride(n) > 65536 {
		return surfaceAtlas{}, errors.New("invalid surface atlas dimensions")
	}
	lo, hi := faces[0].P[0], faces[0].P[0]
	for _, t := range faces {
		for _, p := range t.P {
			for _, x := range p {
				if !(x >= -1e6 && x <= 1e6) {
					return surfaceAtlas{}, errors.New("invalid surface chart point")
				}
			}
			lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
		}
	}
	var scale matrix.Vec3
	for k := range scale {
		pad := max(.001, (hi[k]-lo[k])*.0001)
		lo[k] -= pad
		scale[k] = surfaceGridDim / (hi[k] - lo[k] + pad)
	}
	// A conservative box covers every raster sample, including cells
	// across an exact grid boundary. Cap bin occupancy before allocation.
	visit := func(t incident.Triangle, fn func(int)) {
		b, e := matrix.Vec3Min(t.P[:]...), matrix.Vec3Max(t.P[:]...)
		var l, h [3]int
		for k := range l {
			l[k] = max(0, min(surfaceGridDim-1, int((b[k]-lo[k]-.0002)*scale[k])))
			h[k] = max(0, min(surfaceGridDim-1, int((e[k]-lo[k]+.0002)*scale[k])))
		}
		for z := l[2]; z <= h[2]; z++ {
			for y := l[1]; y <= h[1]; y++ {
				for x := l[0]; x <= h[0]; x++ {
					fn(x + surfaceGridDim*(y+surfaceGridDim*z))
				}
			}
		}
	}
	counts := make([]int, surfaceCells)
	total := 0
	for _, t := range faces {
		visit(t, func(i int) { counts[i]++; total++ })
		if total > 1<<18 {
			return surfaceAtlas{}, errors.New("surface atlas directory full")
		}
	}
	cursor := surfaceHeader + surfaceCells + 1
	charts := cursor + total
	samples := charts + surfaceChart*len(faces)
	words := make([]uint32, samples+3*gi.Stride(n)*len(faces))
	words[1], words[2] = uint32(n), surfaceGridDim
	putSurfaceVector(words[4:], lo)
	putSurfaceVector(words[8:], scale)
	for i, count := range counts {
		if count > 128 {
			return surfaceAtlas{}, errors.New("surface atlas cell over capacity")
		}
		words[surfaceHeader+i] = uint32(cursor)
		counts[i] = cursor
		cursor += count
	}
	words[surfaceHeader+surfaceCells] = uint32(cursor)
	for i, t := range faces {
		start := charts + surfaceChart*i
		u, v := t.P[1].Subtract(t.P[0]), t.P[2].Subtract(t.P[0])
		cross := u.Cross(v)
		length2 := cross.LengthSquared()
		if !(length2 >= 1e-20) {
			return surfaceAtlas{}, errors.New("degenerate surface chart")
		}
		putSurfaceVector(words[start:], t.P[0])
		words[start+3] = uint32(samples + 3*gi.Stride(n)*i)
		putSurfaceVector(words[start+4:], cross.Normal())
		putSurfaceVector(words[start+8:], v.Cross(cross).Scale(1/length2))
		putSurfaceVector(words[start+12:], cross.Cross(u).Scale(1/length2))
		visit(t, func(k int) { words[counts[k]] = uint32(start); counts[k]++ })
	}
	return surfaceAtlas{words, samples}, nil
}
