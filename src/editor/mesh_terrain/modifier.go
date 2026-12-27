package mesh_terrain

import (
	"fmt"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

func modifierSource(op Operation) (*Mesh, error) {
	// Center controls the footprint. Move, rotate and scale the source
	// independently, relative to its authored pivot and without editing it.
	if op.Source != nil {
		if !op.Delta.IsZero() || !op.Rotation.IsZero() || (op.Scale != (matrix.Vec3{}) && op.Scale != matrix.Vec3One()) {
			source := op.Source.Clone()
			if err := transformMesh(&source, op); err != nil {
				return nil, err
			}
			op.Source = &source
		}
	}
	return op.Source, nil
}

// Transforming the corners of a shape into terrain space and back can
// move a boundary by a few ULPs. Snap only that narrow outer strip, so
// a rotated hard stamp still affects its edges and all eight cage corners.
func snapModifierBoundary(local matrix.Vec3, op *Operation) matrix.Vec3 {
	r := op.Radius
	epsilon := min(r*1e-4, 8*matrix.FloatEpsilon*max(r, op.Center.Abs().LargestAxis()))
	for axis, x := range local {
		if axis == 1 && op.Tool == "texture" {
			continue
		}
		if matrix.Abs(x) <= r+epsilon {
			local[axis] = matrix.Clamp(x, -r, r)
		}
	}
	return local
}

// applyModifier consumes snapshots, never live source meshes. A source can
// therefore be reused by different layers without evaluation order changing it.
func applyModifier(m *Mesh, op Operation) error {
	mask := m.Weights[op.Mask]
	if op.Mask != "" && len(mask) != len(m.Positions) {
		return fmt.Errorf("missing modifier mask %q", op.Mask)
	}
	var path modifierPath
	var projection *tinybvh.BVH
	var err error
	switch op.Tool {
	case "boolean":
		return booleanModifier(m, op)
	case "spline", "splineRemesh":
		path, err = newModifierPath(op)
		if err != nil {
			return err
		}
	case "texture":
		if op.Raster == nil || checkRasterSize(op.Raster.Width, op.Raster.Height) != nil || len(op.Raster.Values) != op.Raster.Width*op.Raster.Height {
			return fmt.Errorf("texture modifier needs a valid height raster")
		}
		if op.Iterations > 0 && op.Radius > 0 {
			if err := refineTexturePatch(m, op); err != nil {
				return err
			}
			// Midpoints have interpolated every attribute, including this mask.
			mask = m.Weights[op.Mask]
		}
	case "mesh", "brush":
		if op.Source != nil {
			op.Source, err = modifierSource(op)
			if err != nil {
				return err
			}
			projection, err = tinybvh.New(op.Source.Positions, op.Source.Indices, tinybvh.Options{})
			if err != nil {
				return fmt.Errorf("projection source: %w", err)
			}
		} else if op.Tool == "mesh" {
			return fmt.Errorf("mesh projection needs a source")
		}
	case "lattice":
		if len(op.Points) != 0 && len(op.Points) != 8 {
			return fmt.Errorf("lattice needs eight corner offsets")
		}
	case "remesh", "noise", "patch":
	default:
		return fmt.Errorf("unknown modifier %q", op.Tool)
	}
	if op.Radius <= 0 && op.Tool != "remesh" && op.Tool != "mesh" && op.Tool != "noise" {
		return fmt.Errorf("%s needs a positive radius", op.Tool)
	}
	if op.Tool == "remesh" || op.Tool == "splineRemesh" {
		return remeshModifier(m, op, path)
	}
	var weights []matrix.Float
	if op.Channel != "" && op.Tool != "lattice" {
		if m.Weights == nil {
			m.Weights = make(map[string][]matrix.Float)
		}
		weights = m.Weights[op.Channel]
		if weights == nil {
			weights = make([]matrix.Float, len(m.Positions))
			m.Weights[op.Channel] = weights
		}
	}
	axis := op.Normal
	if axis.IsZero() {
		axis = matrix.Vec3Up()
	} else {
		axis.Normalize()
	}
	rotation := matrix.QuaternionFromEuler(op.Rotation)
	inv := rotation
	inv.Conjugate()
	carve := op.Tool == "spline" && op.Value > 0
	for i, p := range m.Positions {
		local := inv.Rotate(p.Subtract(op.Center))
		d := local.XZ().Length()
		target := op.Center.Y()
		switch op.Tool {
		case "spline":
			d, target = path.sample(p)
		case "texture":
			local = snapModifierBoundary(local, &op)
			d = max(matrix.Abs(local.X()), matrix.Abs(local.Z()))
		case "lattice":
			local = snapModifierBoundary(local, &op)
			d = local.Abs().LargestAxis()
		case "brush":
			d = local.Length()
		}
		weight := modifierFalloff(d, op)
		if op.Mask != "" {
			weight *= matrix.Clamp(mask[i], 0, 1)
		}
		if weight <= 0 {
			continue
		}
		// A non-empty channel redirects displacement into an attribute.
		value := matrix.Float(1)
		var offset matrix.Vec3
		switch op.Tool {
		case "mesh", "brush":
			if projection == nil {
				offset = axis.Scale(op.Strength)
				break
			}
			direction := axis
			if op.Tool == "brush" && len(m.Normals) > i && !m.Normals[i].IsZero() {
				direction = m.Normals[i]
			}
			distance, hit, ok := projectModifier(projection, p, direction)
			if !ok {
				continue
			}
			if input := op.Source.Weights[op.Channel]; weights != nil && input != nil {
				f := op.Source.Indices[3*hit.Prim:]
				value = input[f[0]]*(1-hit.U-hit.V) + input[f[1]]*hit.U + input[f[2]]*hit.V
			}
			offset = direction.Scale(distance * op.Strength)
		case "texture":
			value = op.Raster.Sample(.5+.5*local.X()/op.Radius, .5+.5*local.Z()/op.Radius)
			h := (value - op.Value) * op.Strength
			switch op.Mode {
			case "min":
				h = min(0, h-local.Y())
			case "max":
				h = max(0, h-local.Y())
			case "replace":
				h -= local.Y()
			}
			offset = rotation.Rotate(matrix.Vec3{0, h, 0})
		case "noise":
			n := modifierNoise(local.XZ(), op)
			value = (n + 1) * .5
			offset = axis.Scale(n * op.Strength)
		case "lattice":
			offset = rotation.Rotate(latticeOffset(local, axis, op)).Scale(op.Strength)
		case "patch", "spline":
			delta := target - p.Y()
			if carve {
				// The path is the waterline. Preserve deeper beds and only
				// paint terrain actually below the line after the cut.
				delta = min(0, delta-op.Value)
				value = matrix.Clamp((target-p.Y()-delta*op.Strength*weight)/op.Value, 0, 1)
			}
			offset = matrix.Vec3{0, delta * op.Strength, 0}
		}
		if weights != nil {
			weights[i] = matrix.Clamp(matrix.Lerp(weights[i], value, matrix.Clamp(weight*op.Strength, 0, 1)), 0, 1)
		}
		if weights == nil || carve {
			m.Positions[i] = p.Add(offset.Scale(weight))
		}
	}
	return nil
}

func modifierFalloff(distance matrix.Float, op Operation) matrix.Float {
	if op.Radius <= 0 {
		return 1
	}
	if distance > op.Radius {
		return 0
	}
	if op.Falloff <= 0 {
		return 1
	}
	t := matrix.Clamp((op.Radius-distance)/(op.Radius*min(1, op.Falloff)), 0, 1)
	return t * t * (3 - 2*t)
}

// Query both directions so a single projecting surface can raise valleys
// and lower peaks, including on a wall with a horizontal projection axis.
func projectModifier(tree *tinybvh.BVH, p, axis matrix.Vec3) (matrix.Float, tinybvh.Hit, bool) {
	hit, ok := tree.Intersect(tinybvh.Ray{Origin: p, Direction: axis, Limit: matrix.FloatMax})
	limit := matrix.Float(matrix.FloatMax)
	if ok {
		limit = hit.T
	}
	if neg, yes := tree.Intersect(tinybvh.Ray{Origin: p, Direction: axis.Negative(), Limit: limit}); yes {
		return -neg.T, neg, true
	}
	return hit.T, hit, ok
}

// Trilinear free-form deformation. Corner offsets are ordered X then Y then Z.
func latticeOffset(local, axis matrix.Vec3, op Operation) matrix.Vec3 {
	uvw := local.Scale(.5 / op.Radius).Add(matrix.Vec3Half())
	if len(op.Points) == 0 {
		return axis.Scale(uvw.Y())
	}
	var result matrix.Vec3
	for i, offset := range op.Points {
		w := matrix.Float(1)
		for j, u := range uvw {
			if i&(1<<j) == 0 {
				u = 1 - u
			}
			w *= u
		}
		result.AddAssign(offset.Scale(w))
	}
	return result
}

func modifierNoise(p matrix.Vec2, op Operation) matrix.Float {
	frequency := op.Frequency
	if frequency <= 0 {
		frequency = 2 / max(op.Radius, 1)
	}
	octaves := op.Iterations
	if octaves == 0 {
		octaves = 4
	}
	// Integer hashing avoids a global random stream and keeps neighboring
	// tiles on the same noise field, including at negative coordinates.
	noise := func(x, y int32) matrix.Float {
		z := uint32(x)*0x9e3779b9 + uint32(y)*0x85ebca6b + uint32(op.Seed)
		z = (z ^ (z >> 16)) * 0x7feb352d
		z = (z ^ (z >> 15)) * 0x846ca68b
		return matrix.Float((z^(z>>16))>>8)/(1<<23) - 1
	}
	blend := func(t matrix.Float) matrix.Float { return t * t * t * (10 + t*(6*t-15)) }
	amp, sum, total := matrix.Float(1), matrix.Float(0), matrix.Float(0)
	for range max(1, min(12, octaves)) {
		q := p.Scale(frequency)
		x, y := int32(matrix.Floor(q.X())), int32(matrix.Floor(q.Y()))
		fx, fy := blend(q.X()-matrix.Float(x)), blend(q.Y()-matrix.Float(y))
		n := matrix.Lerp(matrix.Lerp(noise(x, y), noise(x+1, y), fx), matrix.Lerp(noise(x, y+1), noise(x+1, y+1), fx), fy)
		switch op.Mode {
		case "ridged":
			n = 1 - 2*matrix.Abs(n)
		case "billow":
			n = 2*matrix.Abs(n) - 1
		}
		sum += amp * n
		total += amp
		amp *= .5
		frequency *= 2
	}
	return sum / total
}
