package mesh_terrain

import (
	"kaijuengine.com/matrix"
	"reflect"
	"testing"
)

func TestTerrainHLODSectionSeams(t *testing.T) {
	base, err := Grid(16, 16, 32, 32)
	requireEdit(t, err)
	for i, p := range base.Positions {
		base.Positions[i][1] = matrix.Abs(p.X()) * .5
	}
	base.RecalculateNormals()
	p := BuildProfile{GridSize: 8, HLODDistance: 100}
	m, err := p.Prepare(base)
	requireEdit(t, err)
	parts, err := BuildSections(&m, 0)
	requireEdit(t, err)
	group, err := p.BuildHLOD(parts)
	requireEdit(t, err)
	if len(group) != 1 || len(group[0].Members) != 4 || len(group[0].Mesh.Indices) >= len(m.Indices) {
		t.Fatal("automatic grouping or reduction failed")
	}
	seams := map[matrix.Vec3]matrix.Vec3{}
	for i, v := range base.Positions {
		if v.X() == 0 || v.Z() == 0 {
			seams[v] = base.Normals[i]
		}
	}
	p.HLODCellSize = 8
	group, err = p.BuildHLOD(parts)
	requireEdit(t, err)
	if len(group) != 4 {
		t.Fatal("expected individual cells", len(group))
	}
	for _, g := range group {
		seen := map[matrix.Vec3]bool{}
		for i, v := range g.Mesh.Positions {
			if n, ok := seams[v]; ok {
				if n != g.Mesh.Normals[i] {
					t.Fatal("normal seam at", v)
				}
				seen[v] = true
			}
		}
		for _, v := range parts[g.Members[0]].Positions {
			if _, ok := seams[v]; ok && !seen[v] {
				t.Fatal("missing boundary at", v)
			}
		}
	}
	again, err := BuildSections(&m, 0)
	requireEdit(t, err)
	if !reflect.DeepEqual(parts, again) {
		t.Fatal("proxy cook modified detailed sections")
	}
	p.HLODEdgeLength = .001
	if g, err := p.BuildHLOD(parts); err != nil || len(g) != 0 {
		t.Fatal("irreducible singletons should skip the redundant draw", err)
	}
}
