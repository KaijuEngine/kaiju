// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import "kaijuengine.com/matrix"

// axis returns a coordinate axis only for a nonzero axis-aligned edge.
// Tilted and partial blockers are still tested by the system's first-hit rays.
func axis(edge matrix.Vec3) int {
	for k := range 3 {
		if edge[k] != 0 && edge[(k+1)%3] == 0 && edge[(k+2)%3] == 0 {
			return k
		}
	}
	return -1
}

// A guided build has at most 512 faces. Keep just the first triangle of
// each axis-aligned pair, in face order. The two clipping sweeps can depend
// on this order. This index only filters proposal work, never first hits.
type openingIndex [3][]uint16

func indexOpenings(patches []areaPatch) *openingIndex {
	var index openingIndex
	for i := range patches {
		b := &patches[i]
		if !b.rect || b.other < i {
			continue
		}
		x, y := axis(b.u), axis(b.v)
		if x >= 0 && y >= 0 && x != y {
			z := 3 - x - y
			index[z] = append(index[z], uint16(i))
		}
	}
	return &index
}

// throughOpening projects parallel opaque rectangles onto a donor plane.
// Only discard strips covered from edge to edge. Each accepted strip leaves
// a rectangular support, so both area and cosine densities remain cheap.
// Two sweeps allow a second pair of jambs to span the narrowed footprint.
func throughOpening(p areaPatch, origin matrix.Vec3, blockers []areaPatch, index *openingIndex) areaPatch {
	x, y := axis(p.u), axis(p.v)
	if x < 0 || y < 0 || x == y {
		return p
	}
	z := 3 - x - y
	depth := p.a[z] - origin[z]
	if depth == 0 {
		return p
	}
	lo, hi := [2]matrix.Float{}, [2]matrix.Float{1, 1}
	count := len(blockers)
	if index != nil {
		count = len(index[z])
	}
	for range 2 {
		for i := range count {
			if index != nil {
				i = int(index[z][i])
			} else {
				b := &blockers[i]
				if !b.rect || b.other < i || b.u[z] != 0 || b.v[z] != 0 || axis(b.u) < 0 || axis(b.v) < 0 {
					continue
				}
			}
			b := &blockers[i]
			t := (b.a[z] - origin[z]) / depth
			if !(t > 1e-5 && t < 1-1e-5) {
				continue
			}
			var a, c [2]matrix.Float
			for j, k := range [2]int{x, y} {
				extent := p.u[k] + p.v[k]
				a[j] = (origin[k] + (b.a[k]-origin[k])/t - p.a[k]) / extent
				c[j] = a[j] + (b.u[k]+b.v[k])/(extent*t)
				if c[j] < a[j] {
					a[j], c[j] = c[j], a[j]
				}
			}
			for j := range 2 {
				other := 1 - j
				if a[other] > lo[other] || c[other] < hi[other] {
					continue
				}
				if a[j] <= lo[j] {
					lo[j] = max(lo[j], c[j])
				}
				if c[j] >= hi[j] {
					hi[j] = min(hi[j], a[j])
				}
				// Preserve the control if no useful rectangle remains.
				if hi[j]-lo[j] < 1e-5 {
					return p
				}
			}
		}
	}
	dx, dy := hi[0]-lo[0], hi[1]-lo[1]
	if dx*dy > .25 {
		return p
	}
	p.a = p.a.Add(p.u.Scale(lo[0])).Add(p.v.Scale(lo[1]))
	p.u, p.v = p.u.Scale(dx), p.v.Scale(dy)
	p.area *= dx * dy
	if p.u.LengthSquared() < p.v.LengthSquared() {
		p.u, p.v = p.v, p.u
	}
	return p
}
