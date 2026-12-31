// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// MorphTarget holds deltas in base vertex order. Missing attributes
// contribute zero. DefaultWeight includes the glTF node override.
type MorphTarget struct {
	Name                         string
	DefaultWeight                matrix.Float
	Positions, Normals, Tangents []matrix.Vec3
	UV0, UV1                     []matrix.Vec2
}

func ValidateMorphTarget(t MorphTarget, count int) error {
	if t.Positions == nil && t.Normals == nil && t.Tangents == nil && t.UV0 == nil && t.UV1 == nil {
		return errors.New("no supported morph attributes")
	}
	for _, deltas := range [][]matrix.Vec3{t.Positions, t.Normals, t.Tangents} {
		if deltas != nil && len(deltas) != count {
			return fmt.Errorf("got %d deltas for %d vertices", len(deltas), count)
		}
	}
	for _, deltas := range [][]matrix.Vec2{t.UV0, t.UV1} {
		if deltas != nil && len(deltas) != count {
			return fmt.Errorf("got %d UV deltas for %d vertices", len(deltas), count)
		}
	}
	return nil
}

// BlendMorphs returns an independent copy of the base vertices with glTF
// deltas applied before skinning. Pass nil for the authored defaults or one
// absolute weight per MorphTargets entry. Weights are not clamped or normalized.
// For customization, rebuild from the original mesh when a slider changes.
func BlendMorphs(base []Vertex, targets []MorphTarget, weights []matrix.Float) ([]Vertex, error) {
	if weights != nil && len(weights) != len(targets) {
		return nil, fmt.Errorf("got %d weights for %d morph targets", len(weights), len(targets))
	}
	verts := slices.Clone(base)
	var normals, tangents bool
	for i, t := range targets {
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
		if err := ValidateMorphTarget(t, len(verts)); err != nil {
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
		for j, d := range t.UV0 {
			verts[j].UV0.AddAssign(d.Scale(weight))
		}
		for j, d := range t.UV1 {
			// Vertex.UV1 uses the first two legacy morph components.
			verts[j].MorphTarget[0] += d[0] * weight
			verts[j].MorphTarget[1] += d[1] * weight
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

type morphSource struct {
	base     []Vertex
	indices  []uint32
	targets  []MorphTarget
	defaults []matrix.Float
	bounds   geometry.AABB
	deltas   []geometry.AABB
}

type morphInstance struct {
	weights []matrix.Float
	queued  bool
}

func newMorphSource(base []Vertex, indices []uint32, targets []MorphTarget) *morphSource {
	src := &morphSource{base: base, indices: indices, targets: targets, bounds: newMesh("", base, indices).bounds}
	for _, t := range targets {
		src.defaults = append(src.defaults, t.DefaultWeight)
		var lo, hi matrix.Vec3
		for _, v := range t.Positions {
			lo = matrix.Vec3Min(lo, v)
			hi = matrix.Vec3Max(hi, v)
		}
		src.deltas = append(src.deltas, geometry.AABBFromMinMax(lo, hi))
	}
	return src
}

func (m *Mesh) HasMorphs() bool { return m != nil && m.morph != nil }

// MorphTargets returns immutable source data, shared between instances.
func (m *Mesh) MorphTargets() []MorphTarget {
	if !m.HasMorphs() {
		return nil
	}
	return m.character.source.targets
}

// UsesGPUMorphs reports the active path after the first upload.
func (m *Mesh) UsesGPUMorphs() bool { return m != nil && m.MeshId.morph != nil }

// MorphWeights returns a snapshot of this instance's absolute weights.
func (c *MeshCache) MorphWeights(m *Mesh) []matrix.Float {
	if !m.HasMorphs() {
		return nil
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return slices.Clone(m.morph.weights)
}

// SetMorphWeights queues a blend on this mesh alone. Nil restores the
// authored defaults. Multiple changes before the next drain coalesce.
func (c *MeshCache) SetMorphWeights(m *Mesh, weights []matrix.Float) error {
	if !m.HasMorphs() {
		return errors.New("mesh is not a morph instance")
	}
	src := m.character.source
	if weights == nil {
		weights = src.defaults
	}
	if len(weights) != len(src.targets) {
		return fmt.Errorf("expected %d morph weights", len(src.targets))
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if slices.Equal(m.morph.weights, weights) {
		return nil
	}
	bounds := src.bounds
	for i, w := range weights {
		if matrix.IsNaN(w) || matrix.IsInf(w, 0) {
			return fmt.Errorf("invalid weight at %d", i)
		}
		bounds.Center.AddAssign(src.deltas[i].Center.Scale(w))
		bounds.Extent.AddAssign(src.deltas[i].Extent.Scale(matrix.Abs(w)))
	}
	m.bounds = bounds
	m.morph.weights = append(m.morph.weights[:0], weights...)
	if !m.morph.queued {
		m.morph.queued = true
		c.pendingMeshes = append(c.pendingMeshes, m)
	}
	return nil
}
