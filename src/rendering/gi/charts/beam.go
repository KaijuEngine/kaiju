// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import "math"

type beamClass uint8

const (
	beamMixed beamClass = iota // contact, partial cover or uncertified
	beamClear
	beamBlocked
)

// A plane through a, b and c. Keep the absolute products before
// cancellation in the cross product. No normalized directions, divisions
// by depth or world-space plane offsets are needed.
type beamPlane struct {
	origin, n, products contactPoint
	margin              float64
}

func beamBoundary(a, b, c contactPoint) beamPlane {
	u, v := b.Subtract(a), c.Subtract(a)
	n := u.Cross(v)
	p := contactPoint{
		math.Abs(u[1]*v[2]) + math.Abs(u[2]*v[1]),
		math.Abs(u[2]*v[0]) + math.Abs(u[0]*v[2]),
		math.Abs(u[0]*v[1]) + math.Abs(u[1]*v[0]),
	}
	return beamPlane{a, n, p.Scale(16 * 0x1p-24), 1e-8 * (math.Abs(n[0]) + math.Abs(n[1]) + math.Abs(n[2]))}
}

// The absolute sum of the six terms bounds cancellation in the scalar
// triple product. Reserve 16 FP32 unit roundoffs even though the test
// itself uses FP64. Also require separation for axis-aligned contacts
// where no cancellation occurs. Ties go to the original hit test.
func (b beamPlane) side(q contactPoint) int {
	v := q.Subtract(b.origin)
	d := v.Dot(b.n)
	e := b.margin + v.Abs().Dot(b.products)
	if d > e {
		return 1
	}
	if d < -e {
		return -1
	}
	return 0
}

// beamCoverage tests all finite eye-to-point segments, including their
// endpoints, against a single original two-sided triangle. The convex hull
// of region must include the actual reconstructed donor points. A clear or
// blocked result is a strict certificate for that entire hull.
func beamCoverage(eye contactPoint, region exteriorPolygon, blocker [3]contactPoint) beamClass {
	if len(region) == 0 {
		return beamMixed
	}
	// The shadow is the intersection of the half-space beyond the
	// blocker and the three inward cone half-spaces. All four have the
	// same sign because the edges follow triangle winding. Affinity
	// extends a strict vertex certificate to every convex combination.
	p := beamBoundary(blocker[0], blocker[1], blocker[2])
	inside := -p.side(eye)
	if inside == 0 {
		return beamMixed
	}
	full := true
	for i := range 4 {
		if i != 0 {
			p = beamBoundary(blocker[i-1], blocker[i%3], eye)
		}
		out := true
		for _, q := range region {
			side := p.side(q)
			if side != inside {
				full = false
			}
			if side != -inside {
				out = false
			}
			if !full && !out {
				break
			}
		}
		if out {
			return beamClear
		}
	}
	if full {
		return beamBlocked
	}
	// Disjoint angular polygons may be separated only by a donor edge.
	// Check every remaining donor vertex too, so even a nonplanar hull
	// or extra reconstructed points cannot invalidate the certificate.
	a := region[len(region)-1]
	for _, b := range region {
		p := beamBoundary(a, b, eye)
		s := p.side(blocker[0])
		if s != 0 && p.side(blocker[1]) == s && p.side(blocker[2]) == s {
			separate := true
			for _, q := range region {
				if q != a && q != b && p.side(q) != -s {
					separate = false
					break
				}
			}
			if separate {
				return beamClear
			}
		}
		a = b
	}
	return beamMixed
}
