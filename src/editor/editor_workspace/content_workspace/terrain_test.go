package content_workspace

import (
	"errors"
	"testing"

	"kaijuengine.com/editor/editor_workspace"
	terrain "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui"
)

type terrainTestEditor struct {
	editor_workspace.WorkspaceEditorInterface
	view terrainTestWorkspace
	fail bool
}

type terrainTestWorkspace struct {
	editor_workspace.Workspace
	selected bool
	opened   string
}

func (e *terrainTestEditor) Workspace(id string) (editor_workspace.Workspace, bool) {
	if id == "mesh-terrain" {
		return &e.view, true
	}
	return nil, false
}

func (e *terrainTestEditor) SelectWorkspace(id string) error {
	if e.fail || id != "mesh-terrain" {
		return errors.New("workspace unavailable")
	}
	e.view.selected = true
	return nil
}

func (w *terrainTestWorkspace) OpenTerrainSource(file string) {
	if !w.selected {
		panic("opening terrain before workspace activation")
	}
	w.opened = file
}

func TestContentTerrainSources(t *testing.T) {
	cache := db.New()
	w := newFocusWorkspace(t, &cache)
	if w.el("terrainHeading").UI.IsActive() {
		t.Fatal("empty source group is visible")
	}
	ed := &terrainTestEditor{WorkspaceEditorInterface: w.editor}
	w.editor = ed
	w.Close()
	for _, name := range []string{"MeadowPlants", "LanternPass"} {
		s, err := terrain.New(name, terrain.Mesh{})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Save(w.pfs.Root, ""); err != nil {
			t.Fatal(err)
		}
	}
	w.Open()
	rows := w.el("terrainSources").Children[1:]
	if len(rows) != 2 || !w.el("terrainHeading").UI.IsActive() || len(cache.List()) != 0 {
		t.Fatal("missing terrain rows or source leaked into runtime asset cache")
	}
	for i, name := range []string{"LanternPass", "MeadowPlants"} {
		if rows[i].Attribute("data-path") != terrain.DefaultPath(name) || rows[i].Children[1].InnerLabel().Text() != name {
			t.Fatalf("missing source %q", name)
		}
	}
	search := w.el("contentSearch")
	search.UI.ToInput().SetTextWithoutEvent("type:terrain MEADOW")
	w.inputFilter(search)
	if rows[0].UI.IsActive() || !rows[1].UI.IsActive() {
		t.Fatal("source list did not filter by type and name")
	}
	rows[1].UI.ExecuteEvent(ui.EventTypeDoubleClick)
	if ed.view.opened != terrain.DefaultPath("MeadowPlants") {
		t.Fatalf("unexpected terrain %q", ed.view.opened)
	}
	w.resetFilters(nil)
	ed.fail = true
	rows[0].UI.ExecuteEvent(ui.EventTypeDoubleClick)
	if ed.view.opened != terrain.DefaultPath("MeadowPlants") || !w.el("terrainUnavailable").UI.IsActive() {
		t.Fatal("replaced the current terrain after a failed tab switch")
	}

	// A same-named runtime texture is a separate asset with its own dialog.
	w.editRVT("", "Content/LanternPass.rvt")
	if err := w.rvt.save(); err != nil {
		t.Fatal(err)
	}
	cc, err := cache.Resolve("Content/LanternPass.rvt")
	if err != nil {
		t.Fatal(err)
	}
	w.rvtAction(cc.Id()).Call()
	if w.rvt == nil || w.rvt.src.ID != cc.Id() || ed.view.opened != terrain.DefaultPath("MeadowPlants") {
		t.Fatal("RVT tile did not open its own asset")
	}
	w.rvt.close(nil)
}
