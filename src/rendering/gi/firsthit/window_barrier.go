// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// WindowBarriers returns the union of exact axis-aligned rectangles made of
// two input triangles. Match opposite diagonal endpoints and complementary
// corners by value. Even a one-ULP separation must remain a possible opening.
// The original triangles, including their edges and both sides, still define
// the hits. A false result means unresolved, never unobstructed.
func WindowBarriers(faces []incident.Triangle) []bool {
	type diagonal struct {
		a, b matrix.Vec3
		axis int
	}
	type halves [2]bool
	found := make(map[diagonal]halves)
	mask := make([]bool, len(faces))
	for pass := range 2 {
		for i, f := range faces {
			for k, c := range f.P {
				a, b := f.P[(k+1)%3], f.P[(k+2)%3]
				for axis := range 3 {
					if a[axis] != b[axis] || c[axis] != a[axis] {
						continue
					}
					x, y := (axis+1)%3, (axis+2)%3
					if a[x] == b[x] || a[y] == b[y] {
						continue
					}
					if a[x] > b[x] {
						a, b = b, a
					}
					side := 0
					if c[x] == b[x] && c[y] == a[y] {
						side = 1
					} else if c[x] != a[x] || c[y] != b[y] {
						continue
					}
					key := diagonal{a, b, axis}
					h := found[key]
					if pass == 0 {
						h[side] = true
						found[key] = h
					} else if h[1-side] {
						mask[i] = true
					}
				}
			}
		}
	}
	return mask
}
