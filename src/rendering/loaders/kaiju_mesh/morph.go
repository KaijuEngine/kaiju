/******************************************************************************/
/* morph.go                                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package kaiju_mesh

import (
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func validateMorphTarget(t MorphTarget, count int) error {
	if t.Positions == nil && t.Normals == nil && t.Tangents == nil {
		return errors.New("no supported morph attributes")
	}
	for _, deltas := range [][]matrix.Vec3{t.Positions, t.Normals, t.Tangents} {
		if deltas != nil && len(deltas) != count {
			return fmt.Errorf("got %d deltas for %d vertices", len(deltas), count)
		}
	}
	return nil
}

// MorphedVertices returns an independent copy of the base vertices with glTF
// deltas applied before skinning. Pass nil for the authored defaults or one
// absolute weight per MorphTargets entry. Weights are not clamped or normalized.
// For customization, rebuild from the original mesh when a slider changes.
func (k *KaijuMesh) MorphedVertices(weights []matrix.Float) ([]rendering.Vertex, error) {
	if weights != nil && len(weights) != len(k.MorphTargets) {
		return nil, fmt.Errorf("got %d weights for %d morph targets", len(weights), len(k.MorphTargets))
	}
	verts := slices.Clone(k.Verts)
	var normals, tangents bool
	for i, t := range k.MorphTargets {
		weight := t.DefaultWeight
		if weights != nil {
			weight = weights[i]
		}
		if matrix.IsNaN(weight) || matrix.IsInf(weight, 0) {
			return nil, fmt.Errorf("morph target %d has a non-finite weight", i)
		}
		if weight == 0 {
			continue
		}
		if err := validateMorphTarget(t, len(verts)); err != nil {
			return nil, fmt.Errorf("morph target %d: %w", i, err)
		}
		for j, d := range t.Positions {
			verts[j].Position.AddAssign(d.Scale(weight))
		}
		for j, d := range t.Normals {
			verts[j].Normal.AddAssign(d.Scale(weight))
		}
		for j, d := range t.Tangents {
			v := &verts[j].Tangent
			*v = v.AsVec3().Add(d.Scale(weight)).AsVec4WithW(v[3])
		}
		normals = normals || t.Normals != nil
		tangents = tangents || t.Tangents != nil
	}
	// Normalize only after summing all deltas. Tangent W is handedness.
	if normals || tangents {
		for i := range verts {
			v := &verts[i]
			if normals && v.Normal.LengthSquared() > 0 {
				v.Normal.Normalize()
			}
			if tangents && v.Tangent.AsVec3().LengthSquared() > 0 {
				v.Tangent = v.Tangent.AsVec3().Normal().AsVec4WithW(v.Tangent[3])
			}
		}
	}
	return verts, nil
}
