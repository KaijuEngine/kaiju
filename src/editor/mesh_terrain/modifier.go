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

// UsesInstanceCenters identifies tools whose points are independent placements,
// rather than spline knots or a lattice of offsets.
func (op Operation) UsesInstanceCenters() bool {
	return op.Mode == "instances" && (op.Tool == "patch" || op.Tool == "mesh" || op.Tool == "texture")
}

// DrawProjectionBounds emits terrain-space boxes around the shared projection
// source, transformed once about its authored pivot and placed at each point.
func (op Operation) DrawProjectionBounds(box func(matrix.Vec3, matrix.Vec3)) {
	if op.Tool != "mesh" || !op.UsesInstanceCenters() || len(op.Points) == 0 ||
		(!op.DrawAffectedBox && !op.DrawGlobalBounds) || op.Source == nil || len(op.Source.Positions) == 0 {
		return
	}
	source, err := modifierSource(op)
	if err != nil {
		return
	}
	lo, hi := shapeBounds(source)
	b := matrix.NewVec3MinMax()
	for _, p := range op.Points {
		a, z := p.Add(lo), p.Add(hi)
		if op.DrawAffectedBox {
			box(a, z)
		}
		if op.DrawGlobalBounds {
			b.Min, b.Max = matrix.Vec3Min(b.Min, a), matrix.Vec3Max(b.Max, z)
		}
	}
	if op.DrawGlobalBounds {
		box(b.Min, b.Max)
	}
}

type modifierContext struct {
	path                modifierPath
	projection          *tinybvh.BVH
	sourceWeights, fade []matrix.Float
}

// applyModifier consumes snapshots, never live source meshes. A source can
// therefore be reused by different layers without evaluation order changing it.
func applyModifier(m *Mesh, op Operation) error {
	if err := checkModifierSettings(&op); err != nil {
		return err
	}
	mask := m.Weights[op.Mask]
	if op.Mask != "" && len(mask) != len(m.Positions) {
		return fmt.Errorf("missing modifier mask %q", op.Mask)
	}
	var ctx modifierContext
	var err error
	switch op.Tool {
	case "boolean":
		return booleanModifier(m, op)
	case "spline", "splineRemesh":
		ctx.path, err = newModifierPath(op)
		if err != nil {
			return err
		}
	case "texture":
		if op.Raster == nil || checkRasterSize(op.Raster.Width, op.Raster.Height) != nil || len(op.Raster.Values) != op.Raster.Width*op.Raster.Height {
			return fmt.Errorf("texture modifier needs a valid height raster")
		}
	case "mesh", "brush":
		if op.Source != nil {
			if op.Tool == "brush" {
				ctx.fade = projectionFade(op.Source, op.BoundaryFade)
			}
			op.Source, err = modifierSource(op)
			if err != nil {
				return err
			}
			ctx.projection, err = tinybvh.New(op.Source.Positions, op.Source.Indices, tinybvh.Options{})
			if err != nil {
				return fmt.Errorf("projection source: %w", err)
			}
			ctx.sourceWeights, err = readModifierChannel(&op, op.Source)
			if err != nil {
				return err
			}
		} else if op.Tool == "mesh" {
			return fmt.Errorf("mesh projection needs a source")
		}
	case "lattice":
		if _, err := LatticeResolution(op); err != nil {
			return err
		}
		if op.extent(1) <= 0 {
			return fmt.Errorf("lattice needs a positive height or radius")
		}
	case "patch":
		return applyPatch(m, &op)
	case "remesh", "noise":
	default:
		return fmt.Errorf("unknown modifier %q", op.Tool)
	}
	rectangle := op.Size.X() > 0 && op.Size.Z() > 0 && (op.Tool == "texture" || op.Tool == "lattice" || op.Tool == "brush")
	if op.Radius <= 0 && op.Tool != "remesh" && op.Tool != "mesh" && op.Tool != "noise" && !rectangle {
		return fmt.Errorf("%s needs a positive radius", op.Tool)
	}
	if op.Tool == "remesh" || op.Tool == "splineRemesh" {
		return remeshModifier(m, op, ctx.path)
	}
	if !op.UsesInstanceCenters() {
		return ctx.applyAt(m, op)
	}
	if len(op.Points) == 0 || len(op.Points) > maxPointBatch {
		return fmt.Errorf("place 1 to %d %s instances", maxPointBatch, op.Tool)
	}
	for i, center := range op.Points {
		op.Center = center
		if err := ctx.applyAt(m, op); err != nil {
			return fmt.Errorf("%s instance %d: %w", op.Tool, i+1, err)
		}
	}
	return nil
}

func (ctx *modifierContext) applyAt(m *Mesh, op Operation) error {
	instanced := op.UsesInstanceCenters()
	if instanced {
		op.Mode = op.InstanceMode
	}
	if op.Tool == "texture" && op.Iterations > 0 && op.extent(0) > 0 && op.extent(2) > 0 {
		if err := refineTexturePatch(m, op); err != nil {
			return err
		}
	}
	// Refinement can replace all attribute slices, including the mask.
	mask := m.Weights[op.Mask]
	projection, sourceWeights, fade := ctx.projection, ctx.sourceWeights, ctx.fade
	writers, err := outputWriters(m, op.Source, &op)
	if err != nil {
		return err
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
	if op.RelativeAxis {
		axis = rotation.Rotate(axis)
	}
	inv := rotation
	inv.Conjugate()
	carve := op.Tool == "spline" && op.Value > 0
	for i, p := range m.Positions {
		local := inv.Rotate(p.Subtract(op.Center))
		d := local.XZ().Length()
		target := op.Center.Y()
		switch op.Tool {
		case "spline":
			d, target = ctx.path.sample(p)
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
		y := local.Y()
		switch op.Tool {
		case "spline":
			y = p.Y() - target
		case "texture":
			weight = op.rectangularWeight(local)
		case "mesh", "brush", "noise":
			if op.Size.X() > 0 || op.Size.Z() > 0 {
				weight = op.rectangularWeight(local)
			}
			if op.Size.Y() > 0 && matrix.Abs(local.Y()) > op.Size.Y()*.5 {
				continue
			}
		case "lattice":
			weight = op.boxWeight(local)
		}
		if !op.inReach(y) {
			continue
		}
		if op.Mask != "" {
			weight *= op.maskFactor(mask[i])
		}
		if weight <= 0 {
			continue
		}
		// A non-empty channel redirects displacement into an attribute.
		value := matrix.Float(1)
		var u, v matrix.Float
		var offset matrix.Vec3
		var ids [3]uint32
		var bary matrix.Vec3
		switch op.Tool {
		case "mesh", "brush":
			if projection == nil {
				offset = axis.Scale(heightDelta(op.Strength, op.HeightBlend, op.BlendSoftness))
				break
			}
			direction := axis
			if (op.Tool == "brush" && op.Mode == "" || op.Mode == "normal") && len(m.Normals) > i && !m.Normals[i].IsZero() {
				direction = m.Normals[i]
			}
			// Query the same immutable source and BVH at every placement.
			query := p
			if instanced {
				query = query.Subtract(op.Center)
			}
			var hit tinybvh.Hit
			if op.Mode == "closest" {
				pin, e := nearestPin(op.Source, projection, query, 0)
				if e != nil {
					continue
				}
				q, _ := pin.Anchor(op.Source)
				hit = tinybvh.Hit{Prim: uint32(pin.Face), U: pin.Weights[1], V: pin.Weights[2]}
				delta := q.Subtract(query)
				if op.ClosestLimit > 0 && delta.Length() > op.ClosestLimit {
					continue
				}
				h := delta.Dot(direction)
				if op.HeightBlend == "raise" || op.HeightBlend == "lower" {
					if h == 0 {
						continue
					}
					delta = delta.Scale(heightDelta(h, op.HeightBlend, op.BlendSoftness) / h)
				}
				offset = delta.Scale(op.Strength)
			} else {
				distance, intersection, ok := projectModifier(projection, query, direction)
				if !ok {
					continue
				}
				hit = intersection
				offset = direction.Scale(heightDelta(distance, op.HeightBlend, op.BlendSoftness) * op.Strength)
			}
			if len(writers) > 0 || fade != nil {
				ids = [3]uint32(op.Source.Indices[3*hit.Prim : 3*hit.Prim+3])
				bary = matrix.Vec3{1 - hit.U - hit.V, hit.U, hit.V}
				if fade != nil {
					weight *= fade[ids[0]]*bary[0] + fade[ids[1]]*bary[1] + fade[ids[2]]*bary[2]
				}
			}
			if input := sourceWeights; weights != nil && input != nil {
				f := op.Source.Indices[3*hit.Prim:]
				value = input[f[0]]*(1-hit.U-hit.V) + input[f[1]]*hit.U + input[f[2]]*hit.V
			}
		case "texture":
			u, v = .5+.5*local.X()/op.extent(0), .5+.5*local.Z()/op.extent(2)
			weight *= op.TextureCoverage(u, v)
			if weight <= 0 {
				continue
			}
			value = op.SampleTexture(u, v)
			if op.SelfMask > 0 && matrix.Abs(value-op.Value) <= op.SelfMask {
				continue
			}
			h := (value - op.Value) * op.Strength
			switch op.Mode {
			case "min", "max":
				h = heightDelta(h-local.Y(), op.Mode, op.BlendSoftness)
			case "replace":
				h -= local.Y()
			}
			offset = rotation.Rotate(matrix.Vec3{0, h, 0})
		case "noise":
			if op.WorldNoise {
				local = inv.Rotate(p)
			}
			local = local.Add(op.Delta)
			n := modifierNoise(local.XZ(), op)
			value = (n + 1) * .5
			offset = axis.Scale(n * op.Strength)
		case "lattice":
			offset = rotation.Rotate(latticeOffset(local, axis, op)).Scale(op.Strength)
		case "spline":
			delta := target - p.Y()
			if carve {
				// The path is the waterline. Preserve deeper beds and only
				// paint terrain actually below the line after the cut.
				delta = min(0, delta-op.Value)
				value = matrix.Clamp((target-p.Y()-delta*op.Strength*weight)/op.Value, 0, 1)
			}
			offset = matrix.Vec3{0, heightDelta(delta, op.HeightBlend, op.BlendSoftness) * op.Strength, 0}
		}
		for j := range writers {
			sample := value
			if output := &writers[j]; output.raster != nil {
				sample = output.raster.sampleComponent(u, v, output.textureChannel)
			}
			writers[j].write(m, i, sample, weight, ids, bary)
		}
		if weights != nil {
			weights[i] = writeWeight(weights[i], value, weight*op.Strength, op.WeightBlend)
		}
		if weights == nil || carve || op.WriteSurface {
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
	return brushWeight(distance/op.Radius, op.Falloff, op.Brush.Profile)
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

func modifierNoise(p matrix.Vec2, op Operation) matrix.Float {
	frequency := op.Frequency
	if frequency <= 0 {
		frequency = 2 / max(op.Radius, 1)
	}
	zFrequency := op.FrequencyZ
	if zFrequency == 0 {
		zFrequency = frequency
	}
	if op.Mode == "sine" {
		return matrix.Sin((p.X()*frequency + p.Y()*zFrequency) * matrix.Deg2Rad(matrix.Float(360)))
	}
	lacunarity, gain := op.Lacunarity, op.Persistence
	if lacunarity == 0 {
		lacunarity = 2
	}
	if gain == 0 {
		gain = .5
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
		q := matrix.Vec2{p.X() * frequency, p.Y() * zFrequency}
		if matrix.Abs(q.X()) > 2e9 || matrix.Abs(q.Y()) > 2e9 {
			break
		}
		x, y := int32(matrix.Floor(q.X())), int32(matrix.Floor(q.Y()))
		fx, fy := blend(q.X()-matrix.Float(x)), blend(q.Y()-matrix.Float(y))
		n := matrix.Lerp(matrix.Lerp(noise(x, y), noise(x+1, y), fx), matrix.Lerp(noise(x, y+1), noise(x+1, y+1), fx), fy)
		magnitude := matrix.Abs(n)
		if width := op.NoiseSmooth; width > 0 && magnitude < width {
			magnitude *= magnitude / width * (2 - magnitude/width)
		}
		switch op.Mode {
		case "ridged":
			n = 1 - 2*magnitude
		case "billow":
			n = 2*magnitude - 1
		}
		sum += amp * n
		total += amp
		amp *= gain
		frequency *= lacunarity
		zFrequency *= lacunarity
	}
	if total == 0 {
		return 0
	}
	n := sum / total
	if op.NoiseGamma > 0 {
		mag := matrix.Pow(matrix.Abs(n), op.NoiseGamma)
		if n < 0 {
			return -mag
		}
		return mag
	}
	return n
}
