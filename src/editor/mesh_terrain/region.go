package mesh_terrain

import "kaijuengine.com/matrix"

// RegionPreview compacts the triangles of an evaluated mesh that overlap
// an optional terrain-local box and belong to an optional authored section.
// The second result maps compact face IDs back to the full source. Bounds
// are conservative so crossing faces survive even if no vertex is inside.
// The result is for picking and drawing only. Operations and compilation use
// the complete mesh, including all neighbors of the visible triangles.
func RegionPreview(m *Mesh, bounds *matrix.Vec3MinMax, section *int) (Mesh, []int) {
	var indices []uint32
	var faces, sections []int
	for f := range len(m.Indices) / 3 {
		id := 0
		if len(m.Sections) > 0 {
			id = m.Sections[f]
		}
		if section != nil && *section != id {
			continue
		}
		tri := m.Indices[f*3 : f*3+3]
		if bounds != nil {
			a, b, c := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
			if !touchesBounds(a, b, c, bounds.Min, bounds.Max) {
				continue
			}
		}
		indices = append(indices, tri...)
		faces = append(faces, f)
		if len(m.Sections) > 0 {
			sections = append(sections, id)
		}
	}
	out := compactMesh(m, indices)
	out.Sections = sections
	return out, faces
}
