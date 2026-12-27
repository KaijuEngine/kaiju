package mesh_terrain

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

type drawnSpline struct {
	points                    []matrix.Vec3
	closed, hidden, ambiguous bool
}

// Path references resolve only against earlier operations in stack order.
// Evaluate a fitted path on its original surface once. Downstream edits
// can change the mesh without moving a second consumer of the same path.
func (checked sourceChecks) evaluatePath(m, base *Mesh, op Operation) error {
	if op.Tool == "drawSpline" {
		points, closed, err := DrawnPath(m, op)
		if err != nil {
			return err
		}
		if op.Label != "" {
			prior, exists := checked.paths[op.Label]
			checked.paths[op.Label] = drawnSpline{points: points, closed: closed, ambiguous: exists && !prior.hidden}
		}
		return nil
	}
	if (op.Tool == "spline" || op.Tool == "splineRemesh" || op.Tool == "water" && op.Mode != "ocean") && op.PathLabel != "" {
		path, ok := checked.paths[op.PathLabel]
		if !ok || path.ambiguous {
			return fmt.Errorf("choose a unique earlier Draw Spline label, got %q", op.PathLabel)
		}
		if path.hidden {
			checked.recordHidden(op)
			return nil
		}
		op.Points = path.points
		if op.Tool == "water" {
			if path.closed != (op.Mode == "lake") {
				return fmt.Errorf("use an open path for a river or a closed path for a lake")
			}
			op.Segments = 0 // Draw Spline already tessellated this path.
		}
		shape := "open"
		if path.closed {
			shape = "closed"
		}
		if op.Tool == "spline" {
			op.Mode = shape
		} else {
			op.PathShape = shape
		}
	}
	if op.Tool == "water" {
		return checked.water.apply(m, op)
	}
	return applyOperation(m, base, op)
}

// DrawnPath produces a path without displacing any vertices. The stored
// control points are independent of the sampled, optionally fitted path.
func DrawnPath(m *Mesh, op Operation) ([]matrix.Vec3, bool, error) {
	if len(op.Points) > MaxVertices {
		return nil, false, fmt.Errorf("too many path points")
	}
	pts, closed, err := SplinePoints(op)
	if err != nil {
		return nil, false, err
	}
	pts = slices.Clone(pts)
	switch op.PathTarget {
	case "ground":
		for i := range pts {
			pts[i][1] = 0
		}
	case "plane":
		if op.Normal.LengthSquared() == 0 {
			return nil, false, fmt.Errorf("a drawing plane requires a normal")
		}
		n := op.Normal.Normal()
		for i, p := range pts {
			pts[i] = p.Subtract(n.Scale(p.Subtract(op.Center).Dot(n)))
		}
	}
	direction := matrix.Vec3Up()
	if op.OffsetAlong == "direction" && op.Value != 0 {
		if op.Delta.LengthSquared() == 0 {
			return nil, false, fmt.Errorf("provide the offset direction in Translation")
		}
		direction = op.Delta.Normal()
	}
	var tree tinybvh.BVH
	needsNormal := op.OffsetAlong == "normal" && op.Value != 0
	if op.FitSurface || needsNormal {
		if len(m.Indices) == 0 {
			return nil, false, fmt.Errorf("surface fitting and normal offset require a mesh")
		}
		if err := tree.Build(m.Positions, m.Indices, tinybvh.Options{Builder: tinybvh.Quick}); err != nil {
			return nil, false, err
		}
	}
	sample := func(p matrix.Vec3) (matrix.Vec3, matrix.Vec3, bool) {
		// Look in both directions and take the nearest crossing. A high
		// bridge must not pull a path from the cave floor to its roof.
		limit := matrix.Float(matrix.FloatMax)
		target, normal := p, matrix.Vec3Up()
		hit := false
		for _, d := range []matrix.Vec3{matrix.Vec3Down(), matrix.Vec3Up()} {
			h, ok := tree.Intersect(tinybvh.Ray{Origin: p, Direction: d, Limit: limit})
			if !ok {
				continue
			}
			hit = true
			limit = h.T
			target = p.Add(d.Scale(h.T))
			if needsNormal {
				tri := m.Indices[3*int(h.Prim):]
				a, b, c := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
				normal = b.Subtract(a).Cross(c.Subtract(a)).Normal()
			}
		}
		return target, normal, hit
	}
	if op.FitSurface {
		budget, tolerance := op.MaxFitPoints, op.FitTolerance
		if budget == 0 {
			budget = 100
		}
		if tolerance == 0 {
			tolerance = .01
		}
		budget = min(budget, MaxVertices-len(pts))
		for i, p := range pts {
			pts[i], _, _ = sample(p)
		}
		fitted := make([]matrix.Vec3, 0, len(pts))
		var subdivide func(matrix.Vec3, matrix.Vec3, int)
		subdivide = func(a, b matrix.Vec3, depth int) {
			if budget <= 0 || depth >= 20 {
				return
			}
			mid := a.Add(b).Scale(.5)
			p, _, hit := sample(mid)
			if !hit || matrix.Abs(mid[1]-p[1]) <= tolerance {
				return
			}
			budget--
			subdivide(a, p, depth+1)
			fitted = append(fitted, p)
			subdivide(p, b, depth+1)
		}
		for i, p := range pts {
			fitted = append(fitted, p)
			if i+1 < len(pts) || closed {
				subdivide(p, pts[(i+1)%len(pts)], 0)
			}
		}
		pts = fitted
	}
	if op.Value != 0 {
		for i, p := range pts {
			if needsNormal {
				_, direction, _ = sample(p)
			}
			pts[i] = p.Add(direction.Scale(op.Value))
		}
	}
	for _, p := range pts {
		if !validVector(p) {
			return nil, false, fmt.Errorf("invalid fitted path point")
		}
	}
	return pts, closed, nil
}
