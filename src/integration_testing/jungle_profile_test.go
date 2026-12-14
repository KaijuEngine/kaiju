//go:build debug && editor && jungleprofile

package integration_testing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/tools/jungle"
)

func TestJungleProfileSectionWork(t *testing.T) {
	var p jungleProfile
	mesh := new(rendering.Mesh)
	part := junglePart{
		section:  4,
		tier:     jungle.InstanceTiers(jungle.Mesh{})[2],
		vertices: make([]rendering.Vertex, 5),
		indices:  []uint32{1, 2, 3, 3, 4, 1},
	}
	p.register(mesh, 23, "tree", &part)
	stats := rendering.GPUInvocationCounts{InputPrimitives: 4, Vertex: 10}
	p.frames = [][]rendering.JungleGeometry{{{
		Mesh: mesh, IDs: []uint32{0, 2}, Models: make([]matrix.Mat4, 3), Counts: stats, Late: true,
	}}}
	out := t.TempDir()
	p.finish(out, 16, 16, []rendering.GPUFrameTiming{{Statistics: rendering.GPUPipelineStatistics{Queries: 1, LateMasked: stats}}})
	raw, err := os.ReadFile(filepath.Join(out, "camera-geometry.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []jungleGeometryRow
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 1 {
		t.Fatalf("invalid geometry file %q: %v", raw, err)
	}
	r := rows[0]
	if !r.Late || r.Prototype != 23 || r.Band != 2 || r.Section != 4 || r.Placements != 2 || r.Triangles != 4 || r.Vertices != 8 || r.Vertex != 10 || r.Sampled != 4 {
		t.Fatalf("wrong mesh attribution %+v", r)
	}
}

func TestJungleProfileSpatialRanges(t *testing.T) {
	var p jungleProfile
	mesh := new(rendering.Mesh)
	part := junglePart{
		section: 2, tier: jungle.InstanceTiers(jungle.Mesh{})[5],
		vertices: make([]rendering.Vertex, 5),
		indices:  []uint32{0, 1, 2, 1, 2, 3, 3, 4, 1},
		spatial:  []jungle.SpatialSection{{Count: 3}, {First: 3, Count: 6}},
	}
	p.register(mesh, 23, "tree", &part)
	a := p.meshes[jungleProfileKey{mesh, 0}]
	b := p.meshes[jungleProfileKey{mesh, 3}]
	if len(p.meshes) != 2 || a.row.Triangles != 1 || a.row.Vertices != 3 ||
		b.row.Triangles != 2 || b.row.Vertices != 4 || b.indices[0] != 1 ||
		a.row.Section != b.row.Section || a.row.Band != b.row.Band {
		t.Fatalf("ranges attributed to the wrong draw: %+v %+v", a.row, b.row)
	}
}
