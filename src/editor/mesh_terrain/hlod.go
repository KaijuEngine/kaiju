package mesh_terrain

import (
	"fmt"

	"kaijuengine.com/matrix"
)

// HLODRegion is a single far drawing for a set of full-resolution sections.
// Members index the BuildSections result. Their original meshes and weights
// remain available for collision, RVT writers and near-field rendering.
type HLODRegion struct {
	Level    int // One-based distance tier, independent of omitted singleton cuts.
	Distance matrix.Float
	Members  []int
	Mesh     Mesh
}

// BuildHLOD bins entire child regions on each coarser XZ grid. A child that
// straddles a new cell boundary always moves as a unit, even when successive
// cell sizes are not exact multiples. Members always name original sections.
func (p BuildProfile) BuildHLOD(parts []Mesh) ([]HLODRegion, error) {
	if p.HLODDistance == 0 && len(p.HLODLevels) == 0 {
		return nil, nil
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	children := make([]HLODRegion, 0, len(parts))
	for i, part := range parts {
		if len(part.Indices) == 0 {
			continue
		}
		if len(part.Positions) == 0 {
			return nil, fmt.Errorf("section %d has no vertices", i+1)
		}
		children = append(children, HLODRegion{Members: []int{i}, Mesh: part})
	}
	var out []HLODRegion
	for index, level := range p.AllHLODLevels() {
		cell := level.CellSize
		var bins [][]int
		cells := make(map[matrix.Vec2]int)
		for i := range children {
			g := len(bins)
			if cell > 0 {
				lo, hi := shapeBounds(&children[i].Mesh)
				center := lo.Add(hi).Shrink(2 * cell)
				key := matrix.Vec2{matrix.Floor(center.X() + .5), matrix.Floor(center.Z() + .5)}
				if id, ok := cells[key]; ok {
					g = id
				} else {
					cells[key] = g
				}
			}
			if g == len(bins) {
				bins = append(bins, nil)
			}
			bins[g] = append(bins[g], i)
		}
		parents := make([]HLODRegion, 0, len(bins))
		for g, ids := range bins {
			region, err := mergeRegion(children, ids, index+1, level)
			if err != nil {
				return nil, fmt.Errorf("level %d region %d: %w", index+1, g+1, err)
			}
			// Carry an irreducible child into the next grouping. Omitting
			// its duplicate product must not orphan its original sections.
			if len(ids) == 1 && len(region.Mesh.Indices) == len(children[ids[0]].Mesh.Indices) {
				parents = append(parents, children[ids[0]])
				continue
			}
			parents = append(parents, region)
			out = append(out, region)
		}
		children = parents
	}
	return out, nil
}

// Merge the preceding unbaked cut. Retaining separate index islands locks
// section seams. BakeChannels runs later, once for each emitted product.
func mergeRegion(children []HLODRegion, ids []int, index int, level HLODLevel) (HLODRegion, error) {
	group := HLODRegion{Level: index, Distance: level.Distance}
	for _, i := range ids {
		part := &children[i].Mesh
		group.Members = append(group.Members, children[i].Members...)
		if err := appendPart(&group.Mesh, part, 0); err != nil {
			return HLODRegion{}, err
		}
	}
	m := &group.Mesh
	m.Sections = nil
	// The evaluated normals span cell boundaries. Recomputing them per
	// island would create a lighting seam even when geometry matches.
	for _, i := range ids {
		m.Normals = append(m.Normals, children[i].Mesh.Normals...)
	}
	if len(m.Normals) != len(m.Positions) {
		m.Normals = nil
	}
	edge := level.EdgeLength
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
	return group, nil
}
