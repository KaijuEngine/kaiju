//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"errors"
	"math"
	"math/rand/v2"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// AreaSamples allocates whole cells to large triangles. The remaining
// area is stratified jointly across all original faces. Even a face with
// no realized area sample has the same density for angular first hits.
func AreaSamples(faces []incident.Triangle, seed uint32) ([]Query, matrix.Float, error) {
	if len(faces) == 0 || len(faces) > 65536 {
		return nil, 0, errors.New("firsthit: unsupported area sample geometry")
	}
	const cells = CubatureDonors / 3
	area := make([]float64, len(faces))
	var total float64
	for i, f := range faces {
		p := f.P
		a := .5 * float64(p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Length())
		if !(a > 0 && a <= 1e14) {
			return nil, 0, errors.New("firsthit: invalid surface area")
		}
		total += a
		area[i] = a
	}
	pdf := matrix.Float(CubatureDonors / total)
	if !(pdf > 0 && pdf <= math.MaxFloat32) {
		return nil, 0, errors.New("firsthit: invalid sample density")
	}
	// Express area in cells. Use the measured fractional sum for the CDF
	// so accumulated roundoff cannot leave the final stratum unassigned.
	scale := cells / total
	whole := 0
	var fraction float64
	for i := range area {
		area[i] *= scale
		n := int(area[i])
		whole += n
		fraction += area[i] - float64(n)
	}
	residual := 3 * (cells - whole)
	if residual < 0 || residual > 0 && fraction <= 0 {
		return nil, 0, errors.New("firsthit: inconsistent area partition")
	}
	points := make([]Query, 0, CubatureDonors)
	emit := func(q Query) { points = append(points, q) }
	rng := rand.New(rand.NewPCG(uint64(seed), 0xd6e8feb86659fd93))
	type uv = matrix.Vec2T[float64]
	unit := [3]uv{{0, 0}, {1, 0}, {0, 1}}
	draw := 0
	var end float64
	next := rng.Float64()
	for i, size := range area {
		n := int(size)
		// Splitting at n/size along the longest edge leaves one
		// residual triangle on this face. Never mix its UVs with another.
		t := unit
		if n > 0 {
			axis := 0
			var longest matrix.Float
			for j, p := range faces[i].P {
				if d := p.Subtract(faces[i].P[(j+1)%3]).LengthSquared(); d > longest {
					axis, longest = j, d
				}
			}
			a, b, c := unit[axis], unit[(axis+1)%3], unit[(axis+2)%3]
			m := a.Add(b.Subtract(a).Scale(float64(n) / size))
			integrateTriangle(faces[i], uint32(i), n, [3]uv{a, m, c}, emit)
			t = [3]uv{m, b, c}
		}
		end += size - float64(n)
		for draw < residual && next*fraction < end*float64(residual) {
			r, v := math.Sqrt(rng.Float64()), rng.Float64()
			p := t[0].Scale(1 - r).Add(t[1].Scale(r * v)).Add(t[2].Scale(r * (1 - v)))
			emit(Query{Face: uint32(i), U: matrix.Float(p[0]), V: matrix.Float(p[1])})
			draw++
			next = float64(draw) + rng.Float64()
		}
	}
	if len(points) != CubatureDonors {
		return nil, 0, errors.New("firsthit: incomplete area sample set")
	}
	return points, pdf, nil
}
