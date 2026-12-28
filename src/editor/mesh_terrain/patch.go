package mesh_terrain

import (
	"cmp"
	"fmt"
	"slices"
	"sort"

	"kaijuengine.com/matrix"
)

// Ordered instances share a single set of outputs and a terrain-space
// index. Patch displacement only changes Y, so the index stays valid as
// overlapping instances accumulate changes.
func applyPatch(m *Mesh, op *Operation) error {
	if op.Radius <= 0 {
		return fmt.Errorf("patch needs a positive radius")
	}
	centers := []matrix.Vec3{op.Center}
	switch op.Mode {
	case "weight":
		if op.Channel == "" && len(op.Outputs) == 0 {
			return fmt.Errorf("weight patch needs a destination channel")
		}
	case "instances":
		if len(op.Points) == 0 {
			return fmt.Errorf("place at least one patch instance")
		}
		centers = op.Points
	case "", "height":
	default:
		return fmt.Errorf("unknown patch mode %q", op.Mode)
	}
	writers, err := outputWriters(m, nil, op)
	if err != nil {
		return err
	}
	mask := m.Weights[op.Mask]
	var channel []matrix.Float
	if op.Channel != "" {
		if m.Weights == nil {
			m.Weights = make(map[string][]matrix.Float)
		}
		channel = m.Weights[op.Channel]
		if channel == nil {
			channel = make([]matrix.Float, len(m.Positions))
			m.Weights[op.Channel] = channel
		}
	}
	inv := matrix.QuaternionFromEuler(op.Rotation)
	inv.Conjugate()
	var order []int
	if len(centers) > 1 && inv.Rotate(matrix.Vec3Up()) == matrix.Vec3Up() {
		order = make([]int, len(m.Positions))
		for i := range order {
			order[i] = i
		}
		slices.SortFunc(order, func(a, b int) int { return cmp.Compare(m.Positions[a].X(), m.Positions[b].X()) })
	}
	for _, center := range centers {
		start, end := 0, len(m.Positions)
		if order != nil {
			start = sort.Search(end, func(i int) bool { return m.Positions[order[i]].X() >= center.X()-op.Radius })
			end = sort.Search(end, func(i int) bool { return m.Positions[order[i]].X() > center.X()+op.Radius })
		}
		for j := start; j < end; j++ {
			i := j
			if order != nil {
				i = order[j]
			}
			p := m.Positions[i]
			local := inv.Rotate(p.Subtract(center))
			d := local.XZ().Length()
			if d > op.Radius || !op.inReach(local.Y()) {
				continue
			}
			weight := modifierFalloff(d, *op)
			sample := matrix.Float(1)
			if op.Mode == "weight" {
				// Weight Utility uses a smooth profile even if the height
				// stamp uses a linear ramp. Its outer value is absolute.
				profile := brushWeight(d/op.Radius, op.Falloff, "smooth")
				sample = matrix.Lerp(op.OuterValue, op.Value, profile)
				if op.CosineWeight && i < len(m.Normals) {
					sample *= max(0, inv.Rotate(m.Normals[i]).Y())
				}
				weight = 1
			}
			if op.Mask != "" {
				weight *= op.maskFactor(mask[i])
			}
			if weight <= 0 {
				continue
			}
			for k := range writers {
				writers[k].write(m, i, sample, weight, [3]uint32{}, matrix.Vec3{})
			}
			if channel != nil {
				if op.Mode != "" && op.WeightBlend == "max" {
					channel[i] = max(channel[i], matrix.Clamp(sample*weight*op.Strength, 0, 1))
				} else {
					channel[i] = writeWeight(channel[i], sample, weight*op.Strength, op.WeightBlend)
				}
			}
			if op.Mode != "weight" && (channel == nil || op.WriteSurface) {
				delta := heightDelta(center.Y()-p.Y(), op.HeightBlend, op.BlendSoftness)
				m.Positions[i][1] += delta * op.Strength * weight
			}
		}
	}
	return nil
}
