package mesh_terrain_workspace

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_workspace"
)

// The inspector's test editor has no Stage or history. Any attempt to
// open a Stage transaction or read selection during compilation fails.
type terrainCompileEditor struct {
	editor_workspace.WorkspaceEditorInterface
	events editor_events.EditorEvents
}

func (e *terrainCompileEditor) Events() *editor_events.EditorEvents { return &e.events }

func TestTerrainCompileSections(t *testing.T) {
	w, click, submit := inspectorControls(t)
	ed := &terrainCompileEditor{WorkspaceEditorInterface: w.ed}
	w.ed = ed
	files := ed.ProjectFileSystem()
	if err := files.MkdirAll("Content", 0755); err != nil {
		t.Fatal(err)
	}
	var added [][]string
	ed.events.OnContentAdded.Add(func(ids []string) { added = append(added, slices.Clone(ids)) })
	status := func() string { return w.el("status").InnerLabel().Text() }
	rejected := func() {
		t.Helper()
		before := len(added)
		if w.CheckCompile() == nil {
			t.Fatal("compile should be unavailable")
		}
		click("compile")
		if len(added) != before || strings.HasPrefix(status(), "Compiled") {
			t.Fatalf("unexpected import: %s", status())
		}
	}
	rejected()
	submit("opSegments", "8")
	submit("opSectionsX", "2")
	click("apply")
	rejected()
	click("save")
	if len(added) != 1 || !slices.Equal(added[0], []string{w.assetID}) || w.assetID == "" {
		t.Fatalf("missing terrain asset notification: %v, %s", added, status())
	}
	added = nil
	if err := w.CheckCompile(); err != nil {
		t.Fatal(err)
	}
	before := w.TerrainSourceState()
	click("compile")
	if len(added) != 1 || len(added[0]) != 2 {
		t.Fatalf("missing section notifications: %v, %s", added, status())
	}
	for _, id := range added[0] {
		entry, err := ed.Cache().Read(id)
		if err != nil || entry.Config.Mesh == nil || entry.Config.Mesh.VirtualizedGeometry != "Enabled" ||
			!strings.HasPrefix(entry.Path, "Content/MeshTerrain/Section-") || !files.FileExists(entry.Path) {
			t.Fatalf("missing virtualized section %s: %s, %v", id, entry.Path, err)
		}
	}
	again, err := w.Compile()
	if err != nil || again.Sections != 2 || !slices.Equal(again.Assets, added[0]) || len(added) != 2 {
		t.Fatalf("unexpected repeated compile: %+v, %v", again, err)
	}
	if !reflect.DeepEqual(w.TerrainSourceState(), before) {
		t.Fatal("compilation changed the source")
	}
	click("preview")
	rejected()
	click("cancel")
	w.session.BeginStroke()
	rejected()
	w.session.CancelStroke()
	data, err := files.ReadFile(w.session.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := files.WriteFile(w.session.Path, append(data, ' '), 0644); err != nil {
		t.Fatal(err)
	}
	click("compile")
	if len(added) != 2 || !strings.Contains(status(), "changed on disk") {
		t.Fatalf("expected stale source rejection, got %q", status())
	}
}
