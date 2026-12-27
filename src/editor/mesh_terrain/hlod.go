package mesh_terrain

import "kaijuengine.com/matrix"

// HLODRegion is a single far drawing for a set of full-resolution sections.
// Members index the BuildSections result. Their original meshes and weights
// remain available for collision, RVT writers and near-field rendering.
type HLODRegion struct {
	Members []int
	Mesh    Mesh
}

// BuildHLOD groups section centers on an XZ grid. Retaining separate index
// islands locks both sides of section seams during interior edge collapse.
func (p BuildProfile) BuildHLOD(parts []Mesh) ([]HLODRegion, error) {
	if p.HLODDistance == 0 {
		return nil, nil
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	cell := p.HLODCellSize
	if cell == 0 {
		cell = 2 * p.GridSize
	}
	var groups []HLODRegion
	cells := make(map[matrix.Vec2]int)
	for i := range parts {
		part := &parts[i]
		if len(part.Indices) == 0 {
			continue
		}
		g := len(groups)
		if cell > 0 {
			lo, hi := shapeBounds(part)
			c := lo.Add(hi).Shrink(2 * cell)
			key := matrix.Vec2{matrix.Floor(c.X() + .5), matrix.Floor(c.Z() + .5)}
			if id, ok := cells[key]; ok {
				g = id
			} else {
				cells[key] = g
			}
		}
		if g == len(groups) {
			groups = append(groups, HLODRegion{})
		}
		groups[g].Members = append(groups[g].Members, i)
	}
	out := groups[:0]
	for _, group := range groups {
		before := 0
		for _, i := range group.Members {
			part := &parts[i]
			before += len(part.Indices)
			if err := appendPart(&group.Mesh, part, 0); err != nil {
				return nil, err
			}
		}
		m := &group.Mesh
		m.Sections = nil
		// The evaluated normals span cell boundaries. Recomputing them per
		// island would create a lighting seam even when geometry matches.
		for _, i := range group.Members {
			m.Normals = append(m.Normals, parts[i].Normals...)
		}
		if len(m.Normals) != len(m.Positions) {
			m.Normals = nil
		}
		edge := p.HLODEdgeLength
		if edge == 0 {
			// Target about three source edges, including vertical surfaces.
			var sum float64
			for i, a := range m.Indices {
				b := m.Indices[i/3*3+(i+1)%3]
				sum += float64(m.Positions[a].Distance(m.Positions[b]))
			}
			edge = matrix.Float(3 * sum / float64(len(m.Indices)))
		}
		simplifySection(m, edge, true)
		if len(group.Members) == 1 && len(m.Indices) == before {
			continue // A single irreducible section already is its cheapest cut.
		}
		out = append(out, group)
	}
	return out, nil
}
