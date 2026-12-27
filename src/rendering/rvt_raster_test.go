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
