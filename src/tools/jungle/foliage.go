package jungle

import (
	"fmt"
	"maps"
	"time"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type FoliageReport struct {
	Name, Material                                           string
	Placements                                               int
	Expanded                                                 int64
	TwoSided                                                 bool
	Cuts                                                     CutReport
	BoundaryEdges, FinestClusters, SharedEdgesAcrossClusters int
	SourceUVArea, RootsUVArea                                float64
}

// FoliageCuts cooks a static geometry snapshot of the alpha-linked,
// two-sided section with the largest instanced triangle count. Alpha links
// alone do not classify a Blender material as masked for runtime rendering.
func (s *Scene) FoliageCuts() (FoliageReport, error) {
	var r FoliageReport
	id, start, end := -1, 0, 0
	for i, m := range s.Meshes {
		first := 0
		for _, sec := range m.Sections {
			last := first + 3*sec.Triangles
			if sec.Material >= 0 && sec.Material < len(s.Materials) {
				mat := s.Materials[sec.Material]
				expanded := int64(m.Placements) * int64(sec.Triangles)
				if mat.AlphaLinked && !mat.BackfaceCulling && expanded > r.Expanded {
					id, start, end = i, first, last
					r.Name, r.Material, r.TwoSided = m.Name, mat.Name, true
					r.Placements, r.Expanded = m.Placements, expanded
				}
			}
			first = last
		}
	}
	if id < 0 {
		return r, fmt.Errorf("no two-sided alpha-linked section")
	}
	verts, indices, err := s.Geometry(id)
	if err != nil {
		return r, err
	}
	locked := make(map[matrix.Vec3]bool)
	for i, v := range indices {
		if i < start || i >= end {
			locked[verts[v].Position] = true
		}
	}
	src := indices[start:end]
	begin := time.Now()
	h, err := vg.BuildFoliage(verts, src, locked)
	if err != nil {
		return r, err
	}
	r.Cuts = CutReport{BuildMS: float64(time.Since(begin)) / 1e6, Source: len(src) / 3, TotalPages: len(h.Groups)}
	for i, g := range h.Groups {
		if h.Root(i) {
			r.Cuts.RootPages++
		}
		r.Cuts.Levels = max(r.Cuts.Levels, g.Depth+1)
	}
	// Count unmatched directed edges by source index, including UV seams
	// and coincident card borders. Interior edges cancel in opposite pairs.
	type edge [2]uint32
	outline := func(indices []uint32) (map[edge]int, float64) {
		edges := make(map[edge]int)
		var area float64
		for i := 0; i < len(indices); i += 3 {
			t := indices[i : i+3]
			u := verts[t[1]].UV0.Subtract(verts[t[0]].UV0)
			v := verts[t[2]].UV0.Subtract(verts[t[0]].UV0)
			area += .5 * float64(matrix.Abs(u[0]*v[1]-u[1]*v[0]))
			for k := range 3 {
				a, b := t[k], t[(k+1)%3]
				rev := edge{b, a}
				if edges[rev] > 0 {
					edges[rev]--
					if edges[rev] == 0 {
						delete(edges, rev)
					}
				} else {
					edges[edge{a, b}]++
				}
			}
		}
		return edges, area
	}
	all := func(int) bool { return true }
	var roots []uint32
	h.Cut(make([]bool, len(h.Groups)), all, h.Root, func(int) {}, func(i, j int) {
		c := h.Groups[i].Clusters[j]
		roots = append(roots, h.Indices[c.First:c.First+c.Count]...)
	})
	r.Cuts.RootsOnly = len(roots) / 3
	sourceBoundary, sourceArea := outline(src)
	rootBoundary, rootArea := outline(roots)
	r.SourceUVArea, r.RootsUVArea = sourceArea, rootArea
	for _, n := range sourceBoundary {
		r.BoundaryEdges += n
	}
	if !maps.Equal(sourceBoundary, rootBoundary) || matrix.Abs(sourceArea-rootArea) > 1e-5*max(1, sourceArea) {
		return r, fmt.Errorf("foliage outline or UV coverage changed")
	}
	triangles := make(map[[3]uint32]int, len(src)/3)
	for i := 0; i < len(src); i += 3 {
		triangles[[3]uint32(src[i:i+3])]++
	}
	cluster := make(map[edge]int)
	h.Cut(make([]bool, len(h.Groups)), all, all, func(int) {}, func(i, j int) {
		c := h.Groups[i].Clusters[j]
		r.FinestClusters++
		r.Cuts.FullyResident += int(c.Count) / 3
		for at := c.First; at < c.First+c.Count; at += 3 {
			t := [3]uint32(h.Indices[at : at+3])
			triangles[t]--
			for k := range 3 {
				a, b := t[k], t[(k+1)%3]
				e := edge{min(a, b), max(a, b)}
				if prev, ok := cluster[e]; ok && prev != r.FinestClusters {
					if prev != 0 {
						r.SharedEdgesAcrossClusters++
					}
					cluster[e] = 0
				} else {
					cluster[e] = r.FinestClusters
				}
			}
		}
	})
	for _, n := range triangles {
		if n != 0 {
			return r, fmt.Errorf("foliage finest cut changed source triangles")
		}
	}
	return r, nil
}
