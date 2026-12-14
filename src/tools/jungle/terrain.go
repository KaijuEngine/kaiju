package jungle

import (
	"fmt"
	"time"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type TerrainReport struct {
	Name                              string
	Positions, SplitNormals, SplitUVs int
	Authored, WithoutNormals          CutReport
}

type CutReport struct {
	BuildMS                          float64
	Source, RootsOnly, FullyResident int
	RootPages, TotalPages, Levels    int
}

// TerrainCuts isolates cooking and page refinement from camera culling.
// At each extreme, select the finest cut allowed by the simulated residency.
func (s *Scene) TerrainCuts() (TerrainReport, error) {
	var r TerrainReport
	for id, m := range s.Meshes {
		if m.Name != "T_E_37" {
			continue
		}
		vertices, indices, err := s.Geometry(id)
		if err != nil {
			return r, err
		}
		r.Name = m.Name
		positions := make(map[matrix.Vec3]vg.Vertex)
		normals := make(map[matrix.Vec3]bool)
		uvs := make(map[matrix.Vec3]bool)
		for _, v := range vertices {
			if prev, ok := positions[v.Position]; ok {
				if v.Normal != prev.Normal {
					normals[v.Position] = true
				}
				if v.UV0 != prev.UV0 {
					uvs[v.Position] = true
				}
			}
			positions[v.Position] = v
		}
		r.Positions, r.SplitNormals, r.SplitUVs = len(positions), len(normals), len(uvs)
		r.Authored, err = measureCuts(vertices, indices)
		if err != nil {
			return r, err
		}
		// Change only normals in this in-memory diagnostic control. Keep UVs
		// and topology intact. Never render this cut or modify source files.
		for i := range vertices {
			vertices[i].Normal = matrix.Vec3{}
		}
		r.WithoutNormals, err = measureCuts(vertices, indices)
		return r, err
	}
	return r, fmt.Errorf("missing T_E_37")
}

func measureCuts(vertices []vg.Vertex, indices []uint32) (CutReport, error) {
	var r CutReport
	start := time.Now()
	h, err := vg.Build(vertices, indices, nil)
	if err != nil {
		return r, err
	}
	r.BuildMS = float64(time.Since(start)) / 1e6
	r.TotalPages = len(h.Groups)
	r.Source = len(indices) / 3
	for i, g := range h.Groups {
		if h.Root(i) {
			r.RootPages++
		}
		r.Levels = max(r.Levels, g.Depth+1)
	}
	all := func(int) bool { return true }
	count := func(resident func(int) bool) int {
		n := 0
		h.Cut(make([]bool, len(h.Groups)), all, resident, func(int) {}, func(i, j int) { n += int(h.Groups[i].Clusters[j].Count) / 3 })
		return n
	}
	r.RootsOnly = count(h.Root)
	r.FullyResident = count(all)
	if r.FullyResident != r.Source || r.RootsOnly == 0 {
		return r, fmt.Errorf("invalid terrain cuts %+v", r)
	}
	return r, nil
}
