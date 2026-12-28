package mesh_terrain

import (
	"fmt"

	"kaijuengine.com/matrix"
)

// The engine renders a single UV set. Named copies use ordinary unclamped
// scalar attributes so every existing subdivision and merge carries them
// along with the source, without a second topology-specific propagation path.
func editUVSet(m *Mesh, name, action string) error {
	u, v := "UV."+name+".U", "UV."+name+".V"
	us, uFound := m.Weights[u]
	vs, vFound := m.Weights[v]
	if action == "addUV" || action == "duplicateUV" {
		if uFound || vFound {
			return fmt.Errorf("cannot create UV set %q: %s or %s already exists", name, u, v)
		}
		if action == "duplicateUV" && len(m.UVs) == 0 {
			return fmt.Errorf("no active UVs to duplicate")
		}
		if len(m.Weights) > 126 {
			return fmt.Errorf("a UV set needs two free channels")
		}
		if m.Weights == nil {
			m.Weights = make(map[string][]matrix.Float)
		}
		us = make([]matrix.Float, len(m.Positions))
		vs = make([]matrix.Float, len(m.Positions))
		if action == "duplicateUV" {
			for i, uv := range m.UVs {
				us[i], vs[i] = uv[0], uv[1]
			}
		}
		m.Weights[u], m.Weights[v] = us, vs
		return nil
	}
	if !uFound || !vFound {
		return fmt.Errorf("UV set %q needs both %s and %s", name, u, v)
	}
	if action == "deleteUV" {
		delete(m.Weights, u)
		delete(m.Weights, v)
		return nil
	}
	m.UVs = make([]matrix.Vec2, len(us))
	for i := range us {
		m.UVs[i] = matrix.Vec2{us[i], vs[i]}
	}
	return nil
}

// A face group is discrete. Preserve a copy in a named scalar channel by
// giving each incident section its own corner, retaining smooth normals.
func captureGroups(m *Mesh, name string) error {
	if len(m.Indices) == 0 {
		return fmt.Errorf("groups require a surface")
	}
	type key struct {
		vertex  uint32
		section int
	}
	seen := make(map[key]uint32)
	assigned := make([]bool, len(m.Positions))
	if m.Weights == nil {
		m.Weights = make(map[string][]matrix.Float)
	}
	m.Weights[name] = make([]matrix.Float, len(m.Positions))
	for i, id := range m.Indices {
		group := 0
		if len(m.Sections) > 0 {
			group = m.Sections[i/3]
		}
		k := key{id, group}
		if prev, ok := seen[k]; ok {
			m.Indices[i] = prev
			continue
		}
		if assigned[id] {
			split, err := splitPaintCorner(m, int(id))
			if err != nil {
				return err
			}
			id = split
			m.Indices[i] = id
		} else {
			assigned[id] = true
		}
		seen[k] = id
		m.Weights[name][id] = matrix.Float(group)
	}
	return nil
}

func restoreGroups(m *Mesh, values []matrix.Float) error {
	if len(values) == 0 {
		return fmt.Errorf("choose an existing group channel")
	}
	ids := make([]int, len(m.Indices)/3)
	for i, v := range m.Indices {
		n := values[v]
		if n < 0 || n > MaxTriangles || n != matrix.Float(int(n)) || i%3 != 0 && int(n) != ids[i/3] {
			return fmt.Errorf("face %d needs the same nonnegative integer group on all corners", i/3+1)
		}
		ids[i/3] = int(n)
	}
	m.Sections = ids
	return nil
}
