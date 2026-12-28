package mesh_terrain

import (
	"errors"

	"kaijuengine.com/matrix"
)

// IsSculptStamp reports which brushes support normalized viewport strokes.
func IsSculptStamp(tool string) bool {
	switch tool {
	case "offset", "move", "smooth", "pinch", "flatten", "erase":
		return true
	}
	return IsHeightBrush(tool)
}

// UpdateMoveStroke edits the single drag command created since mouse-down.
// The original center, pressure, selection and brush settings stay fixed.
func (s *Session) UpdateMoveStroke(point matrix.Vec3) error {
	start := s.history.stroke
	if start == nil || s.Active != start.active || !validVector(point) {
		return errors.New("start a move stroke first")
	}
	d := s.Doc.clone(false)
	before, now := layerRefs(&start.doc), layerRefs(&d)
	if s.Active < 0 || s.Active >= len(before) || s.Active >= len(now) {
		return errors.New("select a terrain layer")
	}
	ops := now[s.Active].layer.Operations
	if len(ops) <= len(before[s.Active].layer.Operations) || ops[len(ops)-1].Tool != "move" {
		return errors.New("move can only update its own stroke")
	}
	last := &ops[len(ops)-1]
	last.Delta = point.Subtract(last.Center)
	return s.replace(d, s.Active)
}

// SetStrokeHeight resolves a first-hit target once, before a stroke is split
// into editable stamps. Plane grid snapping uses the terrain's origin, even
// when the artist has moved the reference plane away from the origin.
func (op *Operation) SetStrokeHeight(first matrix.Vec3) {
	h, axis := op.HeightReference(first)
	if op.Brush.SculptStamp && op.Brush.Snap > 0 && op.Brush.SphereCenter == nil {
		step := op.Brush.Snap
		distance := first.Dot(axis)
		h += matrix.Round(distance/step)*step - distance
	}
	op.Value = h
	op.Brush.StrokeStart = false
}

func sculptInfluence(op Operation, r matrix.Float) matrix.Float {
	if op.Tool == "pinch" {
		edge := max(0, 1-r)
		return matrix.Lerp(edge, edge*edge*edge, op.Falloff)
	}
	if op.Falloff == 0 || r <= 1-op.Falloff {
		return 1
	}
	x := matrix.Clamp((1-r)/op.Falloff, 0, 1)
	parabola := x * (2 - x)
	switch op.Brush.Profile {
	case "smooth", "boxSmooth", "":
		return parabola * parabola * parabola
	case "round", "boxRound", "sphere":
		return parabola
	}
	return brushWeight(r, op.Falloff, op.Brush.Profile)
}

// A fixed interval makes a saved sequence independent of playback speed.
const sculptInterval matrix.Float = .03

func applySculptStamp(m, base *Mesh, op Operation, region []brushVertex) error {
	switch op.Tool {
	case "smooth", "heightSmooth", "slopeErode":
		smoothSculptStamp(m, op, region)
		return nil
	case "erase":
		if !sameBrushTopology(m, base) {
			return errors.New("erase requires matching layer topology")
		}
	case "heightFlatten":
		if op.Brush.SphereCenter != nil && op.Value < 0 {
			return errors.New("height flatten requires a nonnegative sphere radius")
		}
	}
	axis, origin := sculptPlane(m, op, region)
	power := matrix.Clamp(op.Strength, -1, 1)
	if op.Tool == "heightSculpt" || op.Tool == "heightFlatten" {
		power = matrix.Clamp(op.Strength, -10, 10)
	}
	step := power * op.Radius * sculptInterval
	pinchTarget := op.Center.Subtract(axis.Scale(op.Radius * op.Brush.Depth))
	motion := op.Delta
	if motion.LengthSquared() > 1e-12 {
		motion = motion.Normal()
	}
	for _, v := range region {
		if v.weight <= 0 {
			continue
		}
		p := m.Positions[v.id]
		w := v.weight
		var delta matrix.Vec3
		switch op.Tool {
		case "offset":
			delta = axis.Scale(6 * step * w)
		case "heightSculpt":
			_, up := op.HeightReference(p)
			delta = up.Scale(2 * step * w)
		case "move":
			delta = op.Brush.constrainMotion(op.Delta).Scale(matrix.Abs(power) * w)
		case "pinch":
			toward := pinchTarget.Subtract(p)
			if toward.LengthSquared() > 1e-12 {
				dir := toward.Normal()
				if op.Brush.PerpDamping && w < .7 {
					w *= max(0, 1-matrix.Abs(dir.Dot(motion)))
				}
				delta = dir.Scale(3 * step * w)
			}
		case "flatten":
			distance := planeStep(origin.Subtract(p).Dot(axis), op.Brush.Side)
			delta = axis.Scale(distance * min(1, 5*sculptInterval*matrix.Abs(power)*w*w))
		case "heightFlatten":
			height, up := op.HeightReference(p)
			distance := planeStep(op.Value-height, op.Brush.Side)
			limit := 2 * matrix.Abs(step)
			delta = up.Scale(w * matrix.Clamp(distance, -limit, limit))
		case "erase":
			delta = base.Positions[v.id].Subtract(p)
			limit := matrix.Abs(step) * w
			if delta.LengthSquared() > limit*limit {
				delta = delta.Normal().Scale(limit)
			}
		}
		m.Positions[v.id] = p.Add(delta)
	}
	return nil
}

// Refit the flatten plane at every stamp, before mutating any vertices.
func sculptPlane(m *Mesh, op Operation, region []brushVertex) (axis, origin matrix.Vec3) {
	axis, origin = op.Normal, op.Center
	if op.Brush.PlaneOrigin != nil {
		origin = *op.Brush.PlaneOrigin
	}
	fit := op.Tool == "flatten" && op.Brush.PlaneOrigin == nil
	if fit || axis.LengthSquared() < 1e-16 {
		var normal, offset matrix.Vec3
		var weight matrix.Float
		for _, v := range region {
			normal.AddAssign(v.normal.Scale(v.weight))
			offset.AddAssign(m.Positions[v.id].Subtract(origin).Scale(v.weight))
			weight += v.weight
		}
		if normal.LengthSquared() > 1e-16 {
			axis = normal
		}
		if fit && weight > 0 {
			origin.AddAssign(offset.Scale(1 / weight))
		}
	}
	return brushAxis(axis), origin
}

// Each triangle contributes a cotangent to both outgoing edges. Working
// with offsets avoids precision loss far from the terrain origin. Fall back
// to an ordinary mean on a degenerate fan or a constrained section edge.
func sculptLaplacian(m *Mesh, v brushVertex) matrix.Vec3 {
	p := m.Positions[v.id]
	var delta matrix.Vec3
	var total matrix.Float
	for _, corner := range v.corners {
		start, index := corner-corner%3, corner%3
		a := m.Positions[m.Indices[start+(index+1)%3]].Subtract(p)
		b := m.Positions[m.Indices[start+(index+2)%3]].Subtract(p)
		area := a.Cross(b).Length()
		if area <= 1e-12 {
			continue
		}
		edge := b.Subtract(a)
		wa := matrix.Clamp(b.Dot(edge)/area, -10, 10)
		wb := matrix.Clamp(-a.Dot(edge)/area, -10, 10)
		delta.AddAssign(a.Scale(wa))
		delta.AddAssign(b.Scale(wb))
		total += wa + wb
	}
	if total > 1e-6 {
		return delta.Scale(1 / total)
	}
	delta = matrix.Vec3{}
	for _, n := range v.neighbors {
		delta.AddAssign(m.Positions[n].Subtract(p))
	}
	return delta.Scale(1 / matrix.Float(max(1, len(v.neighbors))))
}

func smoothSculptStamp(m *Mesh, op Operation, region []brushVertex) {
	slope := matrix.Float(30)
	if op.Brush.Slope != nil {
		slope = *op.Brush.Slope
	}
	grade := matrix.Tan(matrix.Deg2Rad(slope))
	changes := make([]matrix.Vec3, len(region))
	for range max(1, op.Iterations) {
		for i, v := range region {
			if v.weight <= 0 || len(v.neighbors) == 0 {
				continue
			}
			p := m.Positions[v.id]
			_, up := op.HeightReference(p)
			var delta matrix.Vec3
			if op.Tool == "slopeErode" {
				var smooth, excess matrix.Float
				for _, n := range v.neighbors {
					edge := m.Positions[n].Subtract(p)
					rise := up.Dot(edge)
					run := edge.Subtract(up.Scale(rise)).Length()
					// Reduce erosion near the rim by raising its angle of repose.
					limit := grade * run / v.weight
					difference := rise - matrix.Clamp(rise, -limit, limit)
					excess += (difference - op.Brush.ErosionBias*matrix.Abs(difference)) / 2
					smooth += rise
				}
				delta = up.Scale(matrix.Lerp(excess, smooth, op.Brush.SmoothingBlend) / matrix.Float(len(v.neighbors)))
			} else {
				delta = sculptLaplacian(m, v)
				if op.Tool == "heightSmooth" {
					delta = up.Scale(delta.Dot(up))
				}
			}
			changes[i] = delta.Scale(min(1, matrix.Abs(op.Strength)) * v.weight)
		}
		for i, v := range region {
			m.Positions[v.id].AddAssign(changes[i])
		}
	}
}
