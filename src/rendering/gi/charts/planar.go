// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"

	"kaijuengine.com/matrix"
)

// PlanarMates reports a one-based face opposite each longest edge, or zero
// if the pair cannot safely form a convex planar quadrilateral. It certifies
// only geometry. A segment across the diagonal must still pass both faces'
// contact and uncertainty guards. IDs use the order in layout.FaceChart.
func PlanarMates(parts []Placement, layout Layout) ([]uint32, error) {
	faces, err := contactGeometry(parts, layout)
	if err != nil {
		return nil, err
	}
	mates := make([]uint32, len(faces))
	for i, f := range faces {
		k := planarLongest(f)
		// contactGeometry welds positions within a placement and records
		// only edges used exactly twice, in opposite directions.
		id := f.neighbor[k]
		if id <= uint32(i+1) || layout.FaceChart[i] != layout.FaceChart[id-1] {
			continue
		}
		g := faces[id-1]
		j := planarLongest(g)
		if g.neighbor[j] != uint32(i+1) || f.p[k] != g.p[(j+1)%3] || f.p[(k+1)%3] != g.p[j] {
			continue
		}
		axis := layout.Charts[layout.FaceChart[i]].axis
		if planarJoint(f.p[k], f.p[(k+1)%3], f.p[(k+2)%3], g.p[(j+2)%3], axis) {
			mates[i], mates[id-1] = id, uint32(i+1)
		}
	}
	return mates, nil
}

// Match firsthit.requestAxes, including the first directed edge on ties.
func planarLongest(f contactFace) int {
	best := 0
	length := func(i int) matrix.Float { return f.p[(i+1)%3].Subtract(f.p[i]).LengthSquared() }
	for i := 1; i < 3; i++ {
		if length(i) > length(best) {
			best = i
		}
	}
	return best
}

func planarJoint(a, b, c, d matrix.Vec3, axis int) bool {
	// The shared diagonal is a->b. Check all four turns, including the
	// diagonal endpoints, in the chart's signed dominant projection.
	// Reject projections too skinny for reliable FP32 interpolation.
	q := [4]contactPoint{solidPoint(a), solidPoint(d), solidPoint(b), solidPoint(c)}
	x, y := (axis+1)%3, (axis+2)%3
	length2 := q[2].Subtract(q[0]).LengthSquared()
	margin := max(64*0x1p-23*length2, contactTolerance*math.Sqrt(length2))
	for i, p := range q {
		u, v := q[(i+1)%4].Subtract(p), q[(i+2)%4].Subtract(p)
		turn := u[x]*v[y] - u[y]*v[x]
		if axis >= 3 {
			turn = -turn
		}
		if !(turn > margin) {
			return false
		}
	}
	k := axis % 3
	if a[k] == b[k] && a[k] == c[k] && a[k] == d[k] {
		return true
	}
	// Reject clear bends in FP64. A rounded zero or tiny nonzero value
	// is never evidence of coplanarity. Reuse the exact determinant on the
	// original coordinates, at most once per mutually selected pair.
	u, v, w := q[2].Subtract(q[0]), q[3].Subtract(q[0]), q[1].Subtract(q[0])
	var weight contactPoint
	for i := range 3 {
		j, k := (i+1)%3, (i+2)%3
		weight[i] = math.Abs(u[j]*v[k]) + math.Abs(u[k]*v[j])
	}
	if math.Abs(u.Cross(v).Dot(w)) > 32*0x1p-52*weight.Dot(w.Abs())+1e-300 {
		return false
	}
	return solidOrientation([3]matrix.Vec3{a, b, c}, d) == 0
}
