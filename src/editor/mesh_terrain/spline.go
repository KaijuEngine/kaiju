package mesh_terrain

import (
	"fmt"

	"kaijuengine.com/matrix"
)

// The displacement and the density modifier share the same path, including
// the closing segment. Distances are measured in the terrain's local XZ
// plane so a second pass follows the first after changing elevation.
type modifierPath struct {
	points  []matrix.Vec3
	closed  bool
	rimOnly bool
	groups  []matrix.Vec3MinMax
}

const splineGroupSize = 12

// SplinePoints returns the read-only path used for projection and remeshing.
// A closed path has an implicit edge from the last point back to the first.
func SplinePoints(op Operation) (points []matrix.Vec3, closed bool, err error) {
	path, err := newModifierPath(op)
	return path.points, path.closed, err
}

func modifierPathMode(op Operation) string {
	if op.Tool == "water" {
		if op.Mode == "lake" {
			if op.Segments > 1 {
				return "closedCurve"
			}
			return "closed"
		}
		if op.Segments > 1 {
			return "curve"
		}
		return "open"
	}
	if op.Tool == "splineRemesh" && op.PathShape != "" && op.PathShape != "inherit" {
		return op.PathShape
	}
	return op.Mode
}

func newModifierPath(op Operation) (modifierPath, error) {
	op.Mode = modifierPathMode(op)
	closed := op.Mode == "closed" || op.Mode == "closedCurve"
	points := op.Points
	if closed && len(points) > 1 && points[0] == points[len(points)-1] {
		points = points[:len(points)-1]
	}
	if len(points) < 2 || (closed && len(points) < 3) {
		return modifierPath{}, fmt.Errorf("%s needs two path points or three for a closed loop", op.Tool)
	}
	if op.Mode == "curve" || op.Mode == "closedCurve" || op.Tool == "drawSpline" && op.DrawMode == "tangent" {
		// Interpolating cubic Hermite segments with centered tangents.
		// Repeat end knots on open strokes and wrap them on closed ones.
		knot := func(i int) matrix.Vec3 {
			if closed {
				return points[(i+len(points))%len(points)]
			}
			return points[max(0, min(len(points)-1, i))]
		}
		steps := min(64, max(1, op.Segments))
		if op.Segments == 0 {
			steps = 12
		}
		n := len(points) - 1
		if closed {
			n++
		}
		if n > (MaxVertices-1)/steps {
			return modifierPath{}, fmt.Errorf("spline exceeds %d samples", MaxVertices)
		}
		samples := make([]matrix.Vec3, 0, n*steps+1)
		for i := range n {
			a, b := knot(i), knot(i+1)
			m0, m1 := b.Subtract(knot(i-1)).Scale(.5), knot(i+2).Subtract(a).Scale(.5)
			if op.Tool == "drawSpline" && len(op.PathTangents) >= len(points) {
				if t := op.PathTangents[i]; !t.IsZero() {
					m0 = t
				}
				if t := op.PathTangents[(i+1)%len(points)]; !t.IsZero() {
					m1 = t
				}
			}
			for j := range steps {
				t := matrix.Float(j) / matrix.Float(steps)
				u := 1 - t
				p := matrix.Vec3Lerp(a, b, t*t*(3-2*t))
				samples = append(samples, p.Add(m0.Scale(t*u*u)).Subtract(m1.Scale(t*t*u)))
			}
		}
		if !closed {
			samples = append(samples, points[n])
		}
		points = samples
	}
	path := modifierPath{points: points, closed: closed, rimOnly: op.RimOnly}
	// Consecutive segments are spatially coherent in a drawn spline.
	// Cache their bounds once, keeping sample queries allocation-free.
	n := len(points) - 1
	if closed {
		n++
	}
	if n > splineGroupSize {
		for i := 0; i < n; i += splineGroupSize {
			bounds := matrix.NewVec3MinMax()
			for j := i; j <= min(n, i+splineGroupSize); j++ {
				p := points[j%len(points)]
				bounds.Min = matrix.Vec3Min(bounds.Min, p)
				bounds.Max = matrix.Vec3Max(bounds.Max, p)
			}
			path.groups = append(path.groups, bounds)
		}
	}
	return path, nil
}

// sample returns the distance to the stroke and the interpolated target
// elevation. An even-odd test fills the interior of closed paths.
func (path modifierPath) sample(p matrix.Vec3) (matrix.Float, matrix.Float) {
	dist, height, _, _, inside := path.closest(p)
	if inside && !path.rimOnly {
		return 0, height
	}
	return dist, height
}

func (path modifierPath) closest(p matrix.Vec3) (matrix.Float, matrix.Float, int, matrix.Float, bool) {
	segment, along := 0, matrix.Float(0)
	inside := false
	d2, height := matrix.Float(matrix.FloatMax), p.Y()
	n := len(path.points) - 1
	if path.closed {
		n++
	}
	for i := 0; i < n; i++ {
		if i%splineGroupSize == 0 && len(path.groups) > 0 {
			group := path.groups[i/splineGroupSize]
			dx := max(group.Min.X()-p.X(), p.X()-group.Max.X(), 0)
			dz := max(group.Min.Z()-p.Z(), p.Z()-group.Max.Z(), 0)
			canCross := path.closed && group.Max.X() >= p.X() && dz == 0
			if !canCross && dx*dx+dz*dz > d2 {
				i += splineGroupSize - 1
				continue
			}
		}
		a, b := path.points[i], path.points[(i+1)%len(path.points)]
		edge := b.XZ().Subtract(a.XZ())
		delta := p.XZ().Subtract(a.XZ())
		if path.closed && (a.Z() > p.Z()) != (b.Z() > p.Z()) && delta.X() < edge.X()*delta.Y()/edge.Y() {
			inside = !inside
		}
		t := matrix.Float(0)
		if l2 := matrix.Vec2Dot(edge, edge); l2 > 0 {
			t = matrix.Clamp(matrix.Vec2Dot(delta, edge)/l2, 0, 1)
		}
		r := delta.Subtract(edge.Scale(t))
		if dist := matrix.Vec2Dot(r, r); dist < d2 {
			d2, height = dist, matrix.Lerp(a.Y(), b.Y(), t)
			segment, along = i, t
		}
	}
	return matrix.Sqrt(d2), height, segment, along, inside
}
