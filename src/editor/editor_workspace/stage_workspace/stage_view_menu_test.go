package stage_workspace

import (
	"strings"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestViewMenuGeometryModes(t *testing.T) {
	seen := map[string]int{}
	for _, page := range stageViewPages() {
		for _, row := range page.Rows {
			seen[row.Action]++
		}
	}
	for mode := rendering.GeometryShaded; mode <= rendering.GeometryOriginal; mode++ {
		if seen[mode.String()] != 1 {
			t.Errorf("expected one row for %s", mode)
		}
	}
}

func TestStageSlopePreview(t *testing.T) {
	verts, indices := rendering.MeshPlaneData()
	if got := slopeVertices(verts, indices, matrix.Mat4Identity()); len(got) != 6 || got[0].Position.Y() <= 0 {
		t.Fatal("horizontal floor should have a raised overlay")
	}
	if got := slopeVertices(verts, []uint32{0, 1, 2}, matrix.Mat4Identity()); len(got) != 0 {
		t.Fatal("downward face is not a floor")
	}
	for _, tc := range []struct {
		height matrix.Float
		want   int
	}{{1, 3}, {1.01, 0}} {
		verts[1].Position[1] = tc.height
		verts[2].Position[1] = tc.height
		if got := slopeVertices(verts, indices[:3], matrix.Mat4Identity()); len(got) != tc.want {
			t.Errorf("rise %v: got %d vertices", tc.height, len(got))
		}
	}
	basis := matrix.Mat4Identity()
	basis.Scale(matrix.Vec3{1, .5, 1})
	if got := slopeVertices(verts, indices, basis); len(got) != 6 {
		t.Fatal("expected the world-space slope to account for non-uniform scale")
	}
}

func TestGeometryStatsStrip(t *testing.T) {
	stats := rendering.GeometryStats{SourceTriangles: 1000, Triangles: 500, Clusters: 10, PendingPages: 2}
	if text := geometryStatsText(stats, 700, rendering.GeometryClusters); !strings.Contains(text, "Pending  2") || strings.Contains(text, "\n") {
		t.Errorf("unexpected statistics %q", text)
	}
	if text := geometryStatsText(stats, 700, rendering.GeometryOriginal); strings.Contains(text, "Clusters") {
		t.Errorf("original mesh has no clusters: %q", text)
	}
	if text := geometryStatsText(stats, 120, rendering.GeometryDetail); text != "500 tris" {
		t.Errorf("unexpected compact statistics %q", text)
	}
}
