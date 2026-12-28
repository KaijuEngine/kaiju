// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"image"
	"slices"
	"testing"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/terrainvt"
)

func TestRVTComputeDestinations(t *testing.T) {
	// No CPU output allocation is required. Each layer has the same slot
	// origin, translated vertically by the physical atlas layer height.
	tile := &image.NRGBA{Rect: image.Rect(0, 0, 8, 8)}
	p := terrainvt.RenderPage{Hi: matrix.Vec3{1, 1, 1}, Tile: tile, Surface: tile, LayerHeight: 16}
	pages := []terrainvt.RenderPage{p, p}
	b, err := packRVTPages(pages, rvtMaxStorage)
	if err != nil {
		t.Fatal(err)
	}
	atlas := &Texture{}
	atlas.Width, atlas.Height = 16, 32
	job := &rvtDispatch{atlas: atlas}
	if job.destinations(pages, b, nil) == nil {
		t.Fatal("accepted duplicate GPU destinations")
	}
	pages[1].AtlasOffset = image.Pt(8, 9)
	if job.destinations(pages, b, nil) == nil {
		t.Fatal("accepted out-of-range surface layer")
	}
	pages[1].AtlasOffset = image.Pt(8, 8)
	if err := job.destinations(pages, b, nil); err != nil {
		t.Fatal(err)
	}
	if len(job.regions) != 4 || job.regions[3].BufferOffset != 3*8*8*4 ||
		rvtRegion(job.regions[3]) != image.Rect(8, 24, 16, 32) {
		t.Fatal(job.regions)
	}
	k := rvtRasterGPU{pending: []*rvtDispatch{job}}
	k.supersede(atlas, []stagedImageWrite{{GPUImageWriteRequest: GPUImageWriteRequest{Region: matrix.Vec4i{0, 16, 16, 16}}}})
	if len(job.regions) != 2 || job.regions[1].BufferOffset != 2*8*8*4 {
		t.Fatal("CPU overwrite removed the wrong layers", job.regions)
	}
}

func TestRVTComputeBatchLimits(t *testing.T) {
	tri := &terrainvt.Triangle{P: [3]matrix.Vec3{{0, 0, 0}, {0, 0, 1}, {1, 0, 0}}}
	page := terrainvt.RenderPage{
		Lo: matrix.Vec3{0, -1, 0}, Hi: matrix.Vec3{1, 1, 1},
		Triangles: []*terrainvt.Triangle{tri}, Tile: image.NewNRGBA(image.Rect(0, 0, 272, 272)),
	}
	b, err := packRVTPages([]terrainvt.RenderPage{page, page}, rvtMaxStorage)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.triangles) != 1 || b.groups != [3]uint32{34, 34, 2} || b.outputWords != 2*272*272 || b.binRefs != 2*34*34 {
		t.Fatalf("unexpected packing: %d triangles, %v groups, %d words, %d refs", len(b.triangles), b.groups, b.outputWords, b.binRefs)
	}
	checkLimit := func(pages ...terrainvt.RenderPage) {
		t.Helper()
		if _, err := packRVTPages(pages, rvtMaxStorage); !errors.Is(err, errRVTBatchSize) {
			t.Fatalf("expected batch limit, got %v", err)
		}
	}
	dense := page
	dense.Triangles = slices.Repeat(page.Triangles, rvtBinReferences/(34*34)+1)
	checkLimit(dense)
	dense.Tile = image.NewNRGBA(image.Rect(0, 0, 8, 8))
	dense.Triangles = slices.Repeat(page.Triangles, rvtBinDepth+1)
	checkLimit(dense)
	for _, bad := range []*terrainvt.GPUWriter{{Words: []uint32{1}}, {Unsupported: "CPU texture only"}} {
		tri.GPUWriter = bad
		if _, err := packRVTPages([]terrainvt.RenderPage{page}, rvtMaxStorage); err == nil || errors.Is(err, errRVTBatchSize) {
			t.Fatalf("expected writer rejection, got %v", err)
		}
	}
	// Under both geometry limits, but exceeding the aggregate graph budget.
	program := m.RVTProgram{Module: m.Module{Stage: m.Fragment, Instructions: []m.Instruction{
		{Op: "const", Type: m.Color, Value: []matrix.Float{.2, .4, .6}},
		{Op: "const", Type: m.Float, Value: []matrix.Float{.25}},
		{Op: "const", Type: m.Float, Value: []matrix.Float{.75}},
	}, Outputs: map[string]int{"rvt_color": 0, "rvt_roughness": 1, "rvt_specular": 2}}}
	_, tri.GPUWriter, err = terrainvt.CompileWriters(&program, nil, nil, []terrainvt.GPUWriterTexture{})
	if err != nil {
		t.Fatal(err)
	}
	page.Triangles = slices.Repeat(page.Triangles, 80)
	b, err = packRVTPages([]terrainvt.RenderPage{page}, rvtMaxStorage)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.programs) != 1 || 2*b.graphOps <= rvtGraphOps || 2*b.binRefs >= rvtBinReferences {
		t.Fatalf("invalid fixture: %d programs, %d ops, %d refs", len(b.programs), b.graphOps, b.binRefs)
	}
	checkLimit(page, page)
}
