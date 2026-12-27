package mesh_terrain

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

func brushAxis(n matrix.Vec3) matrix.Vec3 {
	if n.LengthSquared() > 1e-16 {
		return n.Normal()
	}
	return matrix.Vec3Up()
}

// A layer delta only has a meaning while vertex identities still correspond.
// Reject ambiguous restores instead of moving vertices to unrelated positions.
func sameBrushTopology(m, base *Mesh) bool {
	return base != nil && len(m.Positions) == len(base.Positions) && slices.Equal(m.Indices, base.Indices)
}

func sculptBrush(m, base *Mesh, op Operation, region []brushVertex) error {
	switch op.Tool {
	case "erase", "sculptMax":
		if !sameBrushTopology(m, base) {
			return fmt.Errorf("%s requires unchanged layer topology, start a new sculpt layer after topology edits", op.Tool)
		}
	case "smooth", "heightSmooth", "smoothFill", "slopeErode":
		smoothBrush(m, op, region)
		return nil
	}
	axis := op.Normal
	if axis == (matrix.Vec3{}) {
		for _, v := range region {
			axis.AddAssign(v.normal.Scale(v.weight))
		}
	}
	axis = brushAxis(axis)
	origin := op.Center
	if op.Brush.PlaneOrigin != nil {
		origin = *op.Brush.PlaneOrigin
	}
	target := op.Value
	if op.Brush.Snap > 0 {
		target = matrix.Round(target/op.Brush.Snap) * op.Brush.Snap
	}
	if op.Tool == "heightFlatten" && op.Brush.SphereCenter != nil && target < 0 {
		return fmt.Errorf("height flatten requires a nonnegative sphere radius")
	}
	for _, v := range region {
		p := m.Positions[v.id]
		w := op.Strength * v.weight
		alpha := min(1, matrix.Abs(w))
		d := p.Subtract(op.Center)
		var change matrix.Vec3
		switch op.Tool {
		case "heightSculpt":
			_, up := op.HeightReference(p)
			change = up.Scale(w)
		case "offset", "sculptView":
			change = axis.Scale(w)
		case "sculptMax":
			limit := matrix.Abs(op.Value)
			if limit == 0 {
				limit = op.Radius
			}
			h := p.Subtract(base.Positions[v.id]).Dot(axis)
			// Preserve earlier edits beyond the cap and respect zero masks.
			change = axis.Scale(matrix.Clamp(w, min(0, -limit-h), max(0, limit-h)))
		case "inflate":
			change = brushAxis(v.normal).Scale(w)
		case "move":
			change = op.Brush.constrainMotion(op.Delta).Scale(w)
		case "pull", "pullSharp":
			// An inverse-distance core with compact support gives a sharper
			// drag than Move while leaving the footprint edge stationary.
			t := matrix.Clamp(d.Length()/op.Radius, 0, 1)
			core := (1 - t*t) / (1 + 4*t*t)
			if op.Tool == "pullSharp" {
				core *= core
			}
			change = op.Brush.constrainMotion(op.Delta).Scale(w * core)
		case "pinch":
			tangent := d.Subtract(axis.Scale(d.Dot(axis)))
			if op.Brush.PerpDamping && op.Delta.LengthSquared() > 1e-12 && tangent.LengthSquared() > 1e-12 {
				// Suppress along-stroke dragging near the edge of the stamp.
				motion := op.Delta.Normal()
				tangent = tangent.Subtract(motion.Scale(tangent.Dot(motion) * min(1, d.Length()/op.Radius)))
			}
			tangent.AddAssign(axis.Scale(op.Radius * op.Brush.Depth))
			change = tangent.Scale(-matrix.Clamp(w, -1, 1))
		case "scale":
			change = d.Scale(max(-1, w))
		case "twist":
			tangent := d.Subtract(axis.Scale(d.Dot(axis)))
			change = tangent.Scale(matrix.Cos(w) - 1).Add(axis.Cross(tangent).Scale(matrix.Sin(w)))
		case "flatten", "planeBrush":
			distance := origin.Subtract(p).Dot(axis)
			if op.Tool == "planeBrush" {
				distance += target
			}
			change = axis.Scale(planeStep(distance, op.Brush.Side) * alpha)
		case "heightFlatten":
			h, up := op.HeightReference(p)
			change = up.Scale(planeStep(target-h, op.Brush.Side) * alpha)
		case "erase":
			change = base.Positions[v.id].Subtract(p).Scale(alpha)
		default:
			return fmt.Errorf("unknown sculpt tool %q", op.Tool)
		}
		m.Positions[v.id] = p.Add(change)
	}
	return nil
}

func planeStep(delta matrix.Float, side string) matrix.Float {
	switch side {
	case "lower":
		return min(0, delta)
	case "raise":
		return max(0, delta)
	}
	return delta
}

// Compute all changes from the same iteration before applying them. This
// keeps results independent of the order of the selected vertices.
func smoothBrush(m *Mesh, op Operation, region []brushVertex) {
	slope := matrix.Float(30)
	if op.Brush.Slope != nil {
		slope = *op.Brush.Slope
	}
	grade := matrix.Tan(matrix.Deg2Rad(slope))
	changes := make([]matrix.Vec3, len(region))
	for range max(1, op.Iterations) {
		for i, v := range region {
			if len(v.neighbors) == 0 {
				continue
			}
			p := m.Positions[v.id]
			h, up := op.HeightReference(p)
			var delta matrix.Vec3
			var height, erosion, total matrix.Float
			for _, j := range v.neighbors {
				q := m.Positions[j]
				edge := q.Subtract(p)
				weight := matrix.Float(1)
				if op.Brush.PreserveUV && len(m.UVs) > 0 && (op.Tool == "smooth" || op.Tool == "smoothFill") {
					// Inverse UV length keeps a linear surface stationary
					// across unequal texel spacing along an edge chain.
					weight = 1 / max(.00001, m.UVs[j].Subtract(m.UVs[v.id]).Length())
				}
				total += weight
				delta.AddAssign(edge.Scale(weight))
				if op.Tool == "heightSmooth" || op.Tool == "slopeErode" {
					other, _ := op.HeightReference(q)
					dh := other - h
					height += dh
					if op.Tool == "slopeErode" {
						// Only relax the portion exceeding the angle of repose.
						run := edge.Subtract(up.Scale(up.Dot(edge))).Length()
						excess := dh - matrix.Clamp(dh, -grade*run, grade*run)
						erosion += (excess - matrix.Abs(excess)*op.Brush.ErosionBias) * .5
					}
				}
			}
			switch op.Tool {
			case "smoothFill":
				normal := brushAxis(v.normal)
				delta = normal.Scale(max(0, delta.Dot(normal)))
			case "heightSmooth":
				delta = up.Scale(height)
			case "slopeErode":
				delta = up.Scale(matrix.Lerp(erosion, height, op.Brush.SmoothingBlend))
			}
			changes[i] = delta.Scale(min(1, matrix.Abs(op.Strength)*v.weight) / total)
		}
		for i, v := range region {
			m.Positions[v.id].AddAssign(changes[i])
		}
	}
}
