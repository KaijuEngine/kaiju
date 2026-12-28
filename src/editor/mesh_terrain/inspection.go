package mesh_terrain

import "kaijuengine.com/matrix"

// VertexInspection matches a terrain.sample result. A mesh without painted
// colors uses white, just like the rendered surface.
type VertexInspection struct {
	Position, Normal matrix.Vec3
	Color            matrix.Color
	UV               matrix.Vec2
	NormalGroup      uint32
	Weights          map[string]matrix.Float
}

// InspectVertex uses the one-based IDs shown in the inspector and Lua.
func (m *Mesh) InspectVertex(id int) (VertexInspection, bool) {
	if id < 1 || id > len(m.Positions) {
		return VertexInspection{}, false
	}
	i := id - 1
	v := VertexInspection{Position: m.Positions[i], Color: matrix.ColorWhite(), Weights: make(map[string]matrix.Float, len(m.Weights))}
	if len(m.Normals) > 0 {
		v.Normal = m.Normals[i]
	}
	if len(m.NormalGroups) > 0 {
		v.NormalGroup = m.NormalGroups[i]
	}
	if len(m.UVs) > 0 {
		v.UV = m.UVs[i]
	}
	if len(m.Colors) > 0 {
		v.Color = m.Colors[i]
	}
	for key, values := range m.Weights {
		v.Weights[key] = values[i]
	}
	return v, true
}

type FaceInspection struct {
	Corners [3]uint32
	Section int
}

// InspectFace returns one-based vertex IDs in winding order. Sections keep
// their authored IDs, including zero on an unpartitioned mesh.
func (m *Mesh) InspectFace(id int) (FaceInspection, bool) {
	if id < 1 || id > len(m.Indices)/3 {
		return FaceInspection{}, false
	}
	i := id - 1
	tri := m.Indices[i*3 : i*3+3]
	f := FaceInspection{Corners: [3]uint32{tri[0] + 1, tri[1] + 1, tri[2] + 1}}
	if len(m.Sections) > 0 {
		f.Section = m.Sections[i]
	}
	return f, true
}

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
