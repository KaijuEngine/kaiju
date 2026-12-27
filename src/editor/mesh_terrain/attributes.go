package mesh_terrain

import (
	"fmt"

	"kaijuengine.com/matrix"
)

// Reset hard shading without welding the UV, color or mask seams. Remember
// only the split corners, so a later sculpt can refresh their shading
// without rebuilding a spatial map of the entire terrain on every stamp.
func resetHardNormals(m *Mesh, op Operation) error {
	if len(m.Indices) == 0 {
		return fmt.Errorf("edit attributes requires a mesh")
	}
	group := uint32(1)
	var selected []uint8
	const (
		inside  = 1
		outside = 2
	)
	switch op.Mode {
	case "", "all":
	case "section":
		selected = make([]uint8, len(m.Positions))
		found := false
		for i, v := range m.Indices {
			id := 0
			if len(m.Sections) > 0 {
				id = m.Sections[i/3]
			}
			if id == op.Section {
				selected[v] |= inside
				found = true
			} else {
				selected[v] |= outside
			}
		}
		if !found {
			return fmt.Errorf("section %d does not exist", op.Section)
		}
		group = uint32(op.Section) + 2
	default:
		return fmt.Errorf("invalid edit attributes scope %q", op.Mode)
	}
	first := make(map[matrix.Vec3]int)
	for i, p := range m.Positions {
		// A single shared index cannot change shading on just one side
		// of a section boundary. Preserve that vertex's existing normal.
		if selected != nil && selected[i] != inside {
			continue
		}
		if j, ok := first[p]; ok {
			if len(m.NormalGroups) == 0 {
				m.NormalGroups = make([]uint32, len(m.Positions))
			}
			m.NormalGroups[i], m.NormalGroups[j] = group, group
		} else {
			first[p] = i
		}
	}
	return nil
}

// Accumulate before normalization so the shape of the result is identical
// to a welded, area-weighted mesh. Corners pulled apart by later edits no
// longer influence each other, even when they belonged to the same seam.
func (m *Mesh) smoothSplitNormals() {
	type corner struct {
		position matrix.Vec3
		group    uint32
	}
	sums := make(map[corner]matrix.Vec3)
	for i, group := range m.NormalGroups {
		if group != 0 {
			key := corner{m.Positions[i], group}
			sums[key] = sums[key].Add(m.Normals[i])
		}
	}
	for i, group := range m.NormalGroups {
		if group != 0 {
			sum := sums[corner{m.Positions[i], group}]
			if sum.LengthSquared() > 0 {
				m.Normals[i] = sum
			}
		}
	}
}
