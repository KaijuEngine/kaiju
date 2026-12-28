package mesh_terrain

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

func checkModifierSettings(op *Operation) error {
	for _, x := range []matrix.Float{op.ReachUp, op.ReachDown, op.BlendSoftness, op.ClosestLimit, op.CornerRadius, op.SelfMask, op.DetailError, op.MaxEdge, op.FrequencyZ, op.Lacunarity, op.Persistence, op.NoiseGamma, op.NoiseSmooth, op.WeightThreshold, op.DensityScale, op.SharpAngle} {
		if !validNumber(x) || x < 0 {
			return fmt.Errorf("modifier limits must be finite and nonnegative")
		}
	}
	if op.WeightThreshold > 1 || op.SharpAngle > 180 || op.NoiseSmooth > 1 || op.Persistence > 1 || op.Lacunarity > 16 || op.NoiseGamma > 32 {
		return fmt.Errorf("invalid modifier threshold, angle or noise parameters")
	}
	for _, choice := range []struct{ key, value string }{
		{"opHeightBlend", op.HeightBlend}, {"opWeightBlend", op.WeightBlend}, {"opEmbedding", op.Embedding},
		{"opPathShape", op.PathShape}, {"opBoundary", op.Boundary}, {"opSmoothing", op.Smoothing},
	} {
		if choice.value != "" && !slices.Contains(ToolChoices(op.Tool, choice.key), choice.value) {
			return fmt.Errorf("invalid %s choice %q", choice.key, choice.value)
		}
	}
	return nil
}

func (op *Operation) inReach(y matrix.Float) bool {
	return (op.ReachUp <= 0 || y <= op.ReachUp) && (op.ReachDown <= 0 || -y <= op.ReachDown)
}

func (op *Operation) maskFactor(x matrix.Float) matrix.Float {
	x = matrix.Clamp(x, 0, 1)
	if op.Brush.InvertMask {
		x = 1 - x
	}
	if x < op.WeightThreshold {
		return 0
	}
	if op.DensityScale > 0 {
		x *= op.DensityScale
	}
	return x
}

// The softness range eases into a one-sided displacement without crossing
// the original surface or changing the limit outside the transition.
func heightDelta(value matrix.Float, mode string, softness matrix.Float) matrix.Float {
	switch mode {
	case "min", "lower":
		value = min(0, value)
	case "max", "raise":
		value = max(0, value)
	default:
		return value
	}
	if d := matrix.Abs(value); d < softness {
		t := d / softness
		return value * t * (2 - t)
	}
	return value
}

func writeWeight(old, value, amount matrix.Float, blend string) matrix.Float {
	switch blend {
	case "min":
		value = min(old, value)
	case "max":
		value = max(old, value)
	case "add":
		value += old
	}
	return matrix.Clamp(matrix.Lerp(old, value, matrix.Clamp(amount, 0, 1)), 0, 1)
}

// A source scalar is selected once per operation, before clipping or
// interpolating onto the terrain. The source mesh always stays immutable.
func readModifierChannel(op *Operation, src *Mesh) ([]matrix.Float, error) {
	if op.Channel == "" {
		return nil, nil
	}
	switch key := op.WeightSource; key {
	case "":
		return src.Weights[op.Channel], nil
	case "constant":
		out := make([]matrix.Float, len(src.Positions))
		for i := range out {
			out[i] = matrix.Clamp(op.Value, 0, 1)
		}
		return out, nil
	case "red", "green", "blue", "alpha":
		if len(src.Colors) != len(src.Positions) {
			return nil, fmt.Errorf("projection source has no vertex colors")
		}
		idx := slices.Index([]string{"red", "green", "blue", "alpha"}, key)
		out := make([]matrix.Float, len(src.Colors))
		for i, c := range src.Colors {
			out[i] = matrix.Float(c[idx])
		}
		return out, nil
	default:
		values, ok := src.Weights[key]
		if !ok {
			return nil, fmt.Errorf("missing source weight %q", key)
		}
		return values, nil
	}
}

// A zero size component keeps the radius-based extent of older stamps.
func (op *Operation) extent(axis int) matrix.Float {
	if op.Size[axis] > 0 {
		return op.Size[axis] * .5
	}
	return op.Radius
}

func (op *Operation) rectangularWeight(p matrix.Vec3) matrix.Float {
	x, z := op.extent(0), op.extent(2)
	if x <= 0 || z <= 0 {
		return 0
	}
	r := min(op.CornerRadius, x, z)
	qx, qz := matrix.Abs(p.X())-x+r, matrix.Abs(p.Z())-z+r
	depth := r - min(max(qx, qz), 0) - matrix.Vec2{max(0, qx), max(0, qz)}.Length()
	if depth < -8*matrix.FloatEpsilon*max(x, z) {
		return 0
	}
	return brushWeight(1-matrix.Clamp(depth/min(x, z), 0, 1), op.Falloff, op.Brush.Profile)
}

func (op *Operation) boxWeight(p matrix.Vec3) matrix.Float {
	var dist matrix.Float
	for i, v := range p {
		if extent := op.extent(i); extent > 0 {
			dist = max(dist, matrix.Abs(v)/extent)
		}
	}
	return brushWeight(dist, op.Falloff, op.Brush.Profile)
}
