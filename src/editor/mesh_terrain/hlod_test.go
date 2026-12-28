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

func TestTerrainHLODNestedRegions(t *testing.T) {
	base, err := Grid(16, 16, 64, 64)
	requireEdit(t, err)
	base.Weights = map[string][]matrix.Float{"Moss": make([]matrix.Float, len(base.Positions))}
	for i, v := range base.Positions {
		base.Weights["Moss"][i] = .5 + v.X()/16
	}
	base.RecalculateNormals()
	p := BuildProfile{GridSize: 4, TextureChannels: "Moss", HLODCellSize: 4, HLODDistance: 20, HLODEdgeLength: .45, HLODLevels: []HLODLevel{
		{CellSize: 8, Distance: 40, EdgeLength: .7},
		{CellSize: 12, Distance: 60, EdgeLength: 1.1},
		{CellSize: 24, Distance: 80, EdgeLength: 2},
	}}
	m, err := p.Prepare(base)
	requireEdit(t, err)
	parts, err := BuildSections(&m, 0)
	requireEdit(t, err)
	proxies, err := p.BuildHLOD(parts)
	requireEdit(t, err)
	var counts, triangles [4]int
	owners := [4]map[int]int{}
	for i := range owners {
		owners[i] = make(map[int]int)
	}
	for i, r := range proxies {
		level := r.Level - 1
		counts[level]++
		triangles[level] += len(r.Mesh.Indices) / 3
		if r.Distance != matrix.Float(r.Level*20) {
			t.Fatal("incorrect distance", r.Level, r.Distance)
		}
		for _, member := range r.Members {
			if _, seen := owners[level][member]; seen {
				t.Fatal("section duplicated", level, member)
			}
			owners[level][member] = i
		}
		if len(r.Mesh.Weights["Moss"]) != len(r.Mesh.Positions) {
			t.Fatal("missing weight stream", r.Level)
		}
		for j, v := range r.Mesh.Positions {
			if matrix.Abs(r.Mesh.Weights["Moss"][j]-(.5+v.X()/16)) > .0001 {
				t.Fatal("lost weight", r.Level, j)
			}
		}
	}
	t.Log("region counts", counts, "triangles", triangles)
	if counts != [4]int{16, 9, 4, 1} || len(parts) != 16 {
		t.Fatal("unexpected grouping", len(parts), counts)
	}
	prev := len(m.Indices) / 3
	for level, n := range triangles {
		if len(owners[level]) != len(parts) || n >= prev || n == 0 {
			t.Fatal("missing section or non-decreasing triangle count", level, n, prev)
		}
		prev = n
	}
	for _, region := range proxies {
		if region.Level == 4 {
			continue
		}
		first := owners[region.Level][region.Members[0]]
		for _, i := range region.Members {
			if owners[region.Level][i] != first {
				t.Fatal("coarse cell split a child", region.Level, region.Members)
			}
		}
	}
	again, err := p.BuildHLOD(parts)
	requireEdit(t, err)
	if !reflect.DeepEqual(proxies, again) {
		t.Fatal("non-deterministic hierarchy")
	}
}

func TestTerrainHLODCarryUnreducedSections(t *testing.T) {
	m, err := Grid(16, 16, 2, 2)
	requireEdit(t, err)
	p := BuildProfile{GridSize: 8, HLODDistance: 20, HLODCellSize: 8, HLODEdgeLength: .01, HLODLevels: []HLODLevel{{CellSize: 20, Distance: 40, EdgeLength: 1}}}
	m, err = p.Prepare(m)
	requireEdit(t, err)
	parts, err := BuildSections(&m, 0)
	requireEdit(t, err)
	proxies, err := p.BuildHLOD(parts)
	requireEdit(t, err)
	if len(proxies) != 1 || proxies[0].Level != 2 || len(proxies[0].Members) != 4 || len(proxies[0].Mesh.Indices) != len(m.Indices) {
		t.Fatal("irreducible section lost before merge")
	}
}
