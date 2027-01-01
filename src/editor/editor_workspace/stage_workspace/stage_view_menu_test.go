package stage_workspace

import (
	"os"
	"strings"
	"testing"

	"kaijuengine.com/engine/navdebug"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestViewMenuGeometryModes(t *testing.T) {
	seen := map[string]int{}
	for _, page := range stageViewPages(nil) {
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
	if text := geometryStatsText(nil, stats, 700, rendering.GeometryClusters); !strings.Contains(text, "Pending  2") || strings.Contains(text, "\n") {
		t.Errorf("unexpected statistics %q", text)
	}
	if text := geometryStatsText(nil, stats, 700, rendering.GeometryOriginal); strings.Contains(text, "Clusters") {
		t.Errorf("original mesh has no clusters: %q", text)
	}
	if text := geometryStatsText(nil, stats, 120, rendering.GeometryDetail); text != "500 tris" {
		t.Errorf("unexpected compact statistics %q", text)
	}
}

// Menu actions, tab names and navigation keys also drive automation.
func TestStageTranslatedMenuIdentifiers(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	original := stageViewPages(nil)
	var options navdebug.Options
	nav := navigationPages(&options, nil)
	for _, tag := range []string{"en", "pt-BR", "fr", "it", "de", "es"} {
		if err := m.SetLocale(tag); err != nil {
			t.Fatal(err)
		}
		pages := stageViewPages(m)
		for i, page := range pages {
			for j, row := range page.Rows {
				base := original[i].Rows[j]
				if page.ID != original[i].ID || base.Action != row.Action || row.Help == "" || row.Title == "" || strings.HasPrefix(row.Title, "editor.") {
					t.Errorf("%s: invalid menu item %+v", tag, row)
				}
			}
		}
		if tag != "en" && pages[0].Rows[0].Heading == original[0].Rows[0].Heading {
			t.Errorf("%s: untranslated heading", tag)
		}
		for i, page := range navigationPages(&options, m) {
			if page.Name != nav[i].Name || page.Title == "" || strings.HasPrefix(page.Title, "editor.") {
				t.Errorf("%s: invalid tab %s", tag, page.Name)
			}
			for j, row := range page.Rows {
				for k, opt := range row {
					base := nav[i].Rows[j][k]
					if opt.Key != base.Key || opt.value != base.value || opt.Help == "" || strings.HasPrefix(opt.Help, "editor.") {
						t.Errorf("%s: invalid navigation option %s", tag, opt.Key)
					}
				}
			}
		}
	}
}
