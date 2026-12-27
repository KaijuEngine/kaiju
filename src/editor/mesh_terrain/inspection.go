package mesh_terrain

import "kaijuengine.com/matrix"

// MeshInspection describes the evaluated, indexed surface in terrain space.
// Coincident vertices on separate UV islands remain separate here.
type MeshInspection struct {
	Sections         int         `json:"sections"`
	Edges            int         `json:"edges"`
	BoundaryEdges    int         `json:"boundaryEdges"`
	NonManifoldEdges int         `json:"nonManifoldEdges"`
	Min              matrix.Vec3 `json:"min"`
	Max              matrix.Vec3 `json:"max"`
	Size             matrix.Vec3 `json:"size"`
	Pivot            matrix.Vec3 `json:"pivot"`
}

// InspectMesh builds edge incidence counts on demand. A shared edge between
// two different sections remains internal, even at a material boundary.
func InspectMesh(m *Mesh) MeshInspection {
	report := MeshInspection{Pivot: m.Pivot}
	if len(m.Positions) == 0 {
		return report
	}
	report.Min, report.Max = m.Positions[0], m.Positions[0]
	for _, p := range m.Positions[1:] {
		report.Min = matrix.Vec3Min(report.Min, p)
		report.Max = matrix.Vec3Max(report.Max, p)
	}
	report.Size = report.Max.Subtract(report.Min)
	parts := make(map[int]bool)
	for _, id := range m.Sections {
		parts[id] = true
	}
	report.Sections = max(1, len(parts))
	edges := make(map[refinementEdge]uint8, len(m.Indices)/2)
	for i := 0; i < len(m.Indices); i += 3 {
		tri := m.Indices[i : i+3]
		for j, id := range tri {
			edge := refinementKey(id, tri[(j+1)%3])
			count := edges[edge]
			switch count {
			case 0:
				report.BoundaryEdges++
			case 1:
				report.BoundaryEdges--
			case 2:
				report.NonManifoldEdges++
			default:
				// More than three uses never changes the classification.
				continue
			}
			edges[edge] = count + 1
		}
	}
	report.Edges = len(edges)
	return report
}
