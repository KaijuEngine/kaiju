package mesh_terrain

import (
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

const (
	MaxVertices  = 4_000_000
	MaxTriangles = 8_000_000
)

func (m Mesh) Clone() Mesh {
	m.Water = slices.Clone(m.Water)
	for i := range m.Water {
		m.Water[i].Mesh = m.Water[i].Mesh.Clone()
	}
	m.Positions = slices.Clone(m.Positions)
	m.Normals = slices.Clone(m.Normals)
	m.NormalGroups = slices.Clone(m.NormalGroups)
	m.Indices = slices.Clone(m.Indices)
	m.UVs = slices.Clone(m.UVs)
	m.Colors = slices.Clone(m.Colors)
	m.Sections = slices.Clone(m.Sections)
	m.Weights = cloneWeights(m.Weights)
	return m
}

func cloneWeights(src map[string][]matrix.Float) map[string][]matrix.Float {
	weights := make(map[string][]matrix.Float, len(src))
	for key, v := range src {
		weights[key] = slices.Clone(v)
	}
	return weights
}

// RecalculateNormals accumulates area-weighted face normals on the unsplit
// surface. Section boundaries must inherit these normals when cooking.
func (m *Mesh) RecalculateNormals() {
	if cap(m.Normals) < len(m.Positions) {
		m.Normals = make([]matrix.Vec3, len(m.Positions))
	} else {
		m.Normals = m.Normals[:len(m.Positions)]
		clear(m.Normals)
	}
	for i := 0; i < len(m.Indices); i += 3 {
		a, b, c := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		n := m.Positions[b].Subtract(m.Positions[a]).Cross(m.Positions[c].Subtract(m.Positions[a]))
		m.Normals[a].AddAssign(n)
		m.Normals[b].AddAssign(n)
		m.Normals[c].AddAssign(n)
	}
	if len(m.NormalGroups) != 0 {
		m.smoothSplitNormals()
	}
	for i, n := range m.Normals {
		if l := n.Length(); l > 0 && !matrix.IsInf(l, 0) {
			m.Normals[i] = n.Scale(1 / l)
		} else {
			m.Normals[i] = matrix.Vec3Up()
		}
	}
}

func validNumber[T ~float32 | ~float64](x T) bool {
	return !matrix.IsNaN(float64(x)) && !matrix.IsInf(float64(x), 0)
}

func validVector(v matrix.Vec3) bool { return !v.IsNaN() && !v.IsInf(0) }

func ValidateMesh(m *Mesh) error {
	if m == nil {
		return errors.New("missing mesh")
	}
	n := len(m.Positions)
	if n > MaxVertices || len(m.Indices) > MaxTriangles*3 || len(m.Indices)%3 != 0 || (n > 0 && len(m.Indices) == 0) {
		return fmt.Errorf("invalid mesh size (%d vertices, %d indices)", n, len(m.Indices))
	}
	for _, i := range m.Indices {
		if int(i) >= n {
			return fmt.Errorf("vertex index %d out of range", i)
		}
	}
	if len(m.Sections) != 0 && len(m.Sections) != len(m.Indices)/3 {
		return errors.New("expected one section ID per triangle")
	}
	var sparse bool
	for _, id := range m.Sections {
		if id < 0 || id > MaxTriangles {
			return errors.New("invalid section ID")
		}
		sparse = sparse || id >= MaxSections
	}
	if sparse {
		seen := make(map[int]bool)
		for _, id := range m.Sections {
			seen[id] = true
			if len(seen) > MaxSections {
				return fmt.Errorf("terrain exceeds %d sections", MaxSections)
			}
		}
	}
	for _, count := range []int{len(m.Normals), len(m.NormalGroups), len(m.Colors), len(m.UVs)} {
		if count != 0 && count != n {
			return errors.New("attribute length does not match vertices")
		}
	}
	if !validVector(m.Pivot) {
		return errors.New("invalid mesh pivot")
	}
	for _, vs := range [][]matrix.Vec3{m.Positions, m.Normals} {
		for _, v := range vs {
			if !validVector(v) {
				return errors.New("invalid mesh vector")
			}
		}
	}
	for _, uv := range m.UVs {
		if !validNumber(uv[0]) || !validNumber(uv[1]) {
			return errors.New("invalid UV")
		}
	}
	for _, color := range m.Colors {
		for _, v := range color {
			if !validNumber(v) {
				return errors.New("invalid vertex color")
			}
		}
	}
	if len(m.Weights) > 128 {
		return errors.New("too many weight channels")
	}
	for key, weights := range m.Weights {
		if key == "" || len(weights) != n {
			return fmt.Errorf("invalid weight channel %q", key)
		}
		for _, v := range weights {
			if !validNumber(v) {
				return fmt.Errorf("invalid weight in %q", key)
			}
		}
	}
	return nil
}
