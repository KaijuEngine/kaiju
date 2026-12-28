package mesh_terrain

import "kaijuengine.com/matrix"

// For a localized modifier, midpoint probes may miss the whole footprint.
// The edge callback works in canonical order across seams. The face callback
// is only needed when none of a triangle's boundary edges are subdivided.
type refinementRegion struct {
	edge     func(a, b matrix.Vec3) (matrix.Float, bool)
	face     func(a, b, c matrix.Vec3) (matrix.Vec3, bool)
	overlaps func(a, b, c matrix.Vec3) bool
}

// Clip against three slabs in modifier coordinates. The midpoint of the
// remaining interval lies on the original terrain edge, not the stamp plane.
func clippedEdgeFraction(a, b, lo, hi matrix.Vec3) (matrix.Float, bool) {
	start, end := matrix.Float(0), matrix.Float(1)
	for axis, x := range a {
		y := b[axis]
		if max(x, y) < lo[axis] || min(x, y) > hi[axis] {
			return 0, false
		}
		if y == x {
			continue
		}
		from, to := (lo[axis]-x)/(y-x), (hi[axis]-x)/(y-x)
		start = max(start, min(from, to))
		end = min(end, max(from, to))
		if start >= end {
			return 0, false
		}
	}
	return (start + end) * .5, true
}

// Follow the original triangle's barycentric coordinates through six
// half-space clips. A convex polygon gains at most one vertex per clip.
// The average of its vertices stays inside both the face and the volume,
// including when a tilted box intersects only one corner of a steep face.
func clippedFaceSeed(a, b, c, lo, hi matrix.Vec3) (matrix.Vec3, bool) {
	type corner struct{ p, w matrix.Vec3 }
	var first, second [9]corner
	first[0] = corner{a, matrix.Vec3{1, 0, 0}}
	first[1] = corner{b, matrix.Vec3{0, 1, 0}}
	first[2] = corner{c, matrix.Vec3{0, 0, 1}}
	src, dst := first[:3], second[:0]
	for axis := range a {
		for _, sign := range [2]matrix.Float{1, -1} {
			limit := lo[axis]
			if sign < 0 {
				limit = hi[axis]
			}
			prev := src[len(src)-1]
			u := (prev.p[axis] - limit) * sign
			for _, next := range src {
				v := (next.p[axis] - limit) * sign
				if u < 0 && v > 0 || u > 0 && v < 0 {
					t := u / (u - v)
					dst = append(dst, corner{matrix.Vec3Lerp(prev.p, next.p, t), matrix.Vec3Lerp(prev.w, next.w, t)})
				}
				if v >= 0 {
					dst = append(dst, next)
				}
				prev, u = next, v
			}
			if len(dst) < 3 {
				return matrix.Vec3{}, false
			}
			src, dst = dst, src[:0]
		}
	}
	var w matrix.Vec3
	for _, v := range src {
		w.AddAssign(v.w)
	}
	w = w.Shrink(matrix.Float(len(src)))
	return w, min(w[0], w[1], w[2]) > matrix.FloatEpsilon
}

func touchesBounds(a, b, c, lo, hi matrix.Vec3) bool {
	for axis, x := range a {
		if min(x, b[axis], c[axis]) > hi[axis] || max(x, b[axis], c[axis]) < lo[axis] {
			return false
		}
	}
	return true
}

func boxRegion(op *Operation, inv matrix.Quaternion) *refinementRegion {
	var half matrix.Vec3
	for i := range half {
		half[i] = op.extent(i)
		if half[i] <= 0 {
			half[i] = matrix.FloatMax
		}
	}
	lo := half.Negative()
	local := func(p matrix.Vec3) matrix.Vec3 { return inv.Rotate(p.Subtract(op.Center)) }
	return &refinementRegion{
		overlaps: func(a, b, c matrix.Vec3) bool { return touchesBounds(local(a), local(b), local(c), lo, half) },
		edge:     func(a, b matrix.Vec3) (matrix.Float, bool) { return clippedEdgeFraction(local(a), local(b), lo, half) },
		face: func(a, b, c matrix.Vec3) (matrix.Vec3, bool) {
			return clippedFaceSeed(local(a), local(b), local(c), lo, half)
		},
	}
}

// Between path knots the center height is affine in the longitudinal
// coordinate. Subtract that height to make even a steeply graded strip
// axis-aligned. Its Y bounds then have exactly the reach of the modifier.
func splineRegion(op *Operation, path modifierPath) *refinementRegion {
	up, down := op.ReachUp, op.ReachDown
	if up <= 0 {
		up = matrix.FloatMax
	}
	if down <= 0 {
		down = matrix.FloatMax
	}
	r := op.Radius
	padLo, padHi := matrix.Vec3{r, down, r}, matrix.Vec3{r, up, r}
	bounds := matrix.NewVec3MinMax()
	for _, p := range path.points {
		bounds.Min = matrix.Vec3Min(bounds.Min, p)
		bounds.Max = matrix.Vec3Max(bounds.Max, p)
	}
	lo, hi := bounds.Min.Subtract(padLo), bounds.Max.Add(padHi)
	n := len(path.points) - 1
	if path.closed {
		n++
	}
	clip := func(a, b, c matrix.Vec3, edge bool) (matrix.Vec3, bool) {
		for i := 0; i < n; i++ {
			if i%splineGroupSize == 0 && len(path.groups) > 0 {
				group := path.groups[i/splineGroupSize]
				if !touchesBounds(a, b, c, group.Min.Subtract(padLo), group.Max.Add(padHi)) {
					i += splineGroupSize - 1
					continue
				}
			}
			start, end := path.points[i], path.points[(i+1)%len(path.points)]
			if !touchesBounds(a, b, c, matrix.Vec3Min(start, end).Subtract(padLo), matrix.Vec3Max(start, end).Add(padHi)) {
				continue
			}
			d := end.Subtract(start)
			length := d.XZ().Length()
			axis := matrix.Vec3{1, 0, 0}
			var slope matrix.Float
			lower, upper := matrix.Vec3{0, -down, -r}, matrix.Vec3{length, up, r}
			if length > 0 {
				axis = matrix.Vec3{d.X() / length, 0, d.Z() / length}
				slope = d.Y() / length
			} else {
				// A zero projected length is a point in path.sample.
				lower[0], upper[0] = -r, r
			}
			local := func(p matrix.Vec3) matrix.Vec3 {
				v := p.Subtract(start)
				u := v.Dot(axis)
				return matrix.Vec3{u, v.Y() - slope*u, v.Z()*axis.X() - v.X()*axis.Z()}
			}
			x, y := local(a), local(b)
			if edge {
				if t, ok := clippedEdgeFraction(x, y, lower, upper); ok {
					return matrix.Vec3{t, 0, 0}, true
				}
			} else if w, ok := clippedFaceSeed(x, y, local(c), lower, upper); ok {
				return w, true
			}
		}
		return matrix.Vec3{}, false
	}
	return &refinementRegion{
		overlaps: func(a, b, c matrix.Vec3) bool { return touchesBounds(a, b, c, lo, hi) },
		edge: func(a, b matrix.Vec3) (matrix.Float, bool) {
			w, ok := clip(a, b, b, true)
			return w[0], ok
		},
		face: func(a, b, c matrix.Vec3) (matrix.Vec3, bool) { return clip(a, b, c, false) },
	}
}
