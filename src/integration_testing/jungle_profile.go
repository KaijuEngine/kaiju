//go:build debug && editor && jungleprofile

package integration_testing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/tools/jungle"
)

type jungleProfile struct {
	meshes map[jungleProfileKey]jungleProfileMesh
	frames [][]rendering.JungleGeometry
}

type jungleProfileKey struct {
	mesh  *rendering.Mesh
	first uint32
}

type jungleProfileMesh struct {
	row      jungleGeometryRow
	vertices []rendering.Vertex
	indices  []uint32
}

type jungleGeometryRow struct {
	Pose, Prototype, Section, Band              int
	Name                                        string
	MinPixels, MaxPixels                        matrix.Float
	Late                                        bool
	Placements, Triangles, Vertices             int
	InputPrimitives, Vertex, Clipping, Fragment uint64
	jungleCoverageStats
}

func (p *jungleProfile) register(mesh *rendering.Mesh, id int, name string, part *junglePart) {
	if p.meshes == nil {
		p.meshes = make(map[jungleProfileKey]jungleProfileMesh)
	}
	if len(part.spatial) == 0 {
		p.registerRange(jungleProfileKey{mesh, 0}, id, name, part, part.indices)
		return
	}
	for _, cell := range part.spatial {
		p.registerRange(jungleProfileKey{mesh, cell.First}, id, name, part, part.indices[cell.First:cell.First+cell.Count])
	}
}

func (p *jungleProfile) registerRange(key jungleProfileKey, id int, name string, part *junglePart, indices []uint32) {
	// Compact indices need not reference every supplied vertex. Count
	// distinct references separately from actual GPU invocations.
	used := make([]bool, len(part.vertices))
	row := jungleGeometryRow{Prototype: id, Name: name, Section: part.section, Triangles: len(indices) / 3, MinPixels: part.tier.MinPixels, MaxPixels: part.tier.MaxPixels}
	for _, index := range indices {
		if !used[index] {
			used[index] = true
			row.Vertices++
		}
	}
	for i, t := range jungle.InstanceTiers(jungle.Mesh{}) {
		if t.MinPixels == part.tier.MinPixels && t.MaxPixels == part.tier.MaxPixels {
			row.Band = i
			p.meshes[key] = jungleProfileMesh{row, part.vertices, indices}
			return
		}
	}
	panic("unrecognized Jungle camera detail band")
}

func (p *jungleProfile) begin(g *rendering.GPUDevice, n int) {
	p.frames = make([][]rendering.JungleGeometry, n)
	g.CaptureJungleGeometry(p.frames)
}

func (p *jungleProfile) finish(output string, width, height int, gpu []rendering.GPUFrameTiming) {
	var rows []jungleGeometryRow
	for pose, draws := range p.frames {
		stats := gpu[pose].Statistics
		if stats.Dropped != 0 || stats.Queries == 0 {
			panic(fmt.Sprintf("missing jungleprofile queries at pose %d", pose))
		}
		var total rendering.GPUInvocationCounts
		for _, d := range draws {
			m, ok := p.meshes[jungleProfileKey{d.Mesh, d.FirstIndex}]
			if !ok {
				panic("unregistered masked camera mesh " + d.Mesh.Key())
			}
			row := m.row
			row.Pose, row.Late, row.Placements = pose, d.Late, len(d.IDs)
			row.Triangles *= row.Placements
			row.Vertices *= row.Placements
			c := d.Counts
			if uint64(row.Triangles) != c.InputPrimitives {
				panic(fmt.Sprintf("pose %d mesh %s readback %d triangles, GPU %d", pose, d.Mesh.Key(), row.Triangles, c.InputPrimitives))
			}
			total = total.Add(c)
			row.InputPrimitives, row.Vertex, row.Clipping, row.Fragment = c.InputPrimitives, c.Vertex, c.Clipping, c.Fragment
			row.jungleCoverageStats = jungleCoverage(pose, d.VP, width, height, m.vertices, m.indices, d.Models, d.IDs)
			rows = append(rows, row)
		}
		masked := stats.EarlyMasked.Add(stats.LateMasked)
		masked.SamplesPassed = 0
		if masked != total {
			fmt.Printf("Pose %d masked work outside paged camera draws: total %+v, paged %+v\n", pose, masked, total)
		}
	}
	data, err := json.Marshal(rows)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(output, "camera-geometry.json"), data, 0644); err != nil {
		panic(err)
	}
	*p = jungleProfile{}
}
