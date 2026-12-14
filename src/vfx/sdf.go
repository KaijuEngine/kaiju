package vfx

import "kaijuengine.com/matrix"

// SignedDistanceField samples true world-space distance to the nearest surface,
// positive outside and negative inside. Epsilon is the contact tolerance in
// world units and defaults to 0.0001. Overestimating distance can skip a hit.
type SignedDistanceField struct {
	Distance func(matrix.Vec3) matrix.Float
	Epsilon  matrix.Float
}

// Sweep implements CollisionQuery by sphere tracing. Each sample bounds the
// next safe step. Limit work to 64 steps and six samples for a contact normal.
// Initial overlaps, invalid samples and exhausted traces count as misses.
func (s *SignedDistanceField) Sweep(from, to matrix.Vec3) (Hit, bool) {
	delta := to.Subtract(from)
	length := delta.Length()
	if s.Distance == nil || length == 0 || !finite(length) || s.Epsilon < 0 || !finite(s.Epsilon) {
		return Hit{}, false
	}
	eps := s.Epsilon
	if eps == 0 {
		eps = matrix.Tiny
	}
	var travel matrix.Float
	for i := range 64 {
		t := travel / length
		point := from.Add(delta.Scale(t))
		d := s.Distance(point)
		if !finite(d) || (i == 0 && d < 0) || d < -eps || d > length-travel {
			break
		}
		if d > eps {
			travel += d
			continue
		}
		// Central differences, widened at large coordinates so both offsets
		// remain representable. Divide by each actual rounded sample span.
		var gradient matrix.Vec3
		for axis, x := range point {
			h := max(eps, 8*matrix.FloatEpsilon*matrix.Abs(x))
			a, b := point, point
			a[axis], b[axis] = x-h, x+h
			gradient[axis] = (s.Distance(b) - s.Distance(a)) / (b[axis] - a[axis])
		}
		n := gradient.Length()
		if n > 0 && finite(n) && gradient.Dot(delta) < 0 {
			return Hit{point, gradient.Shrink(n), t}, true
		}
		break
	}
	return Hit{}, false
}
