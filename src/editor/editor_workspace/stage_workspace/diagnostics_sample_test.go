package stage_workspace

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestDiagnosticCoverageSharedEdges(t *testing.T) {
	var g coverageGrid
	a, b, c, d := matrix.Vec2{}, matrix.Vec2{4, 0}, matrix.Vec2{4, 4}, matrix.Vec2{0, 4}
	g.add(a, b, c, 0)
	g.add(a, d, c, 0) // reverse winding after reflection
	for y := range 4 {
		for x := range 4 {
			if g.pixels[y][x].hits != 1 {
				t.Fatal("double coverage on shared edge", x, y)
			}
		}
	}
	g.add(a, b, c, 1)
	g.add(a, c, d, 1)
	rows := []rendering.WorldBatch{{Binding: 1, Texture: "atlas", Instances: 1, Vertices: 4, Triangles: 2}, {Binding: 2, Texture: "atlas", Instances: 1, Transparent: true, Vertices: 4, Triangles: 2}}
	r := g.report(rows)
	if r.MeanCoverage != 2 || r.PeakCoverage != 2 || r.CoveredSamples != 16 || r.BindingChanges != 1 || r.TextureChanges != 0 || r.Textures != 1 || r.Vertices != 8 || r.Triangles != 4 || r.Transparent != 1 {
		t.Fatal(r)
	}
	if len(r.CursorBatches) != 2 || r.CursorBatches[0] != 1 || r.CursorBatches[1] != 2 {
		t.Fatal(r.CursorBatches)
	}
	if g.pixels[1][1].last != 1 {
		t.Fatal("later primitive was hidden")
	}
}

func TestDiagnosticModesContext(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range stageViewPages() {
		if p.ID != "view2D" {
			continue
		}
		for _, row := range p.Rows {
			seen[row.Action] = true
		}
	}
	for _, key := range []string{"order", "overdraw", "batches", "atlas", "geometry", "collision", "lights", "off"} {
		if !seen[key] {
			t.Fatalf("missing %s diagnostic", key)
		}
	}
}
