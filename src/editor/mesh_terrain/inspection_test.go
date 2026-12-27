package mesh_terrain

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestMeshInspection(t *testing.T) {
	if r := InspectMesh(&Mesh{}); r != (MeshInspection{}) {
		t.Fatalf("empty mesh: %+v", r)
	}
	m, err := Grid(6, 8, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	m.Positions[0][1] = 2
	m.Pivot = matrix.Vec3{7, -1, 5}
	want := MeshInspection{Sections: 1, Edges: 5, BoundaryEdges: 4,
		Min: matrix.Vec3{-3, 0, -4}, Max: matrix.Vec3{3, 2, 4}, Size: matrix.Vec3{6, 2, 8}, Pivot: m.Pivot}
	if r := InspectMesh(&m); r != want {
		t.Fatalf("grid: %+v, expected %+v", r, want)
	}
	m.Sections = []int{3, 9}
	want.Sections = 2
	if r := InspectMesh(&m); r != want {
		t.Fatalf("shared section edge counted as a boundary: %+v", r)
	}
}

func TestMeshInspectionNonManifoldEdge(t *testing.T) {
	// Even when an edge has >255 uses it is counted exactly once. All
	// other edges have their own index pairs despite coincident points.
	m := Mesh{Positions: []matrix.Vec3{{0, 0, 0}, {1, 0, 0}}}
	for i := range 257 {
		m.Positions = append(m.Positions, matrix.Vec3{0, 0, 1})
		m.Indices = append(m.Indices, 0, 1, uint32(i+2))
	}
	r := InspectMesh(&m)
	if r.Edges != 515 || r.BoundaryEdges != 514 || r.NonManifoldEdges != 1 {
		t.Fatalf("unexpected incidence counts: %+v", r)
	}
}
