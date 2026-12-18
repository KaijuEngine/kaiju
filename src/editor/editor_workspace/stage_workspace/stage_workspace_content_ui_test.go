package stage_workspace

import (
	"testing"

	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/matrix"
)

type contentMenuTestEditor struct {
	editor_workspace.WorkspaceEditorInterface
	events editor_events.EditorEvents
	cache  *content_database.Cache
}

func (e *contentMenuTestEditor) Events() *editor_events.EditorEvents { return &e.events }
func (e *contentMenuTestEditor) Cache() *content_database.Cache      { return e.cache }

func TestStageContentKuiOpensInUIStudio(t *testing.T) {
	cache := content_database.New()
	cache.IndexCachedContent(content_database.CachedContent{
		Path: "Content/hud.kui",
		Config: content_database.ContentConfig{
			ID:   "hud-id",
			Name: "hud",
			Type: (content_database.Kui{}).TypeName(),
		},
	})
	cache.IndexCachedContent(content_database.CachedContent{
		Path: "Content/panel.html",
		Config: content_database.ContentConfig{
			ID:   "panel-id",
			Name: "panel",
			Type: (content_database.Html{}).TypeName(),
		},
	})

	ed := &contentMenuTestEditor{cache: &cache}
	var opened []string
	ed.events.OnRequestOpenUI.Add(func(id string) {
		opened = append(opened, id)
	})
	w := &StageWorkspace{ed: ed}
	cc, err := cache.Read("hud-id")
	if err != nil {
		t.Fatal(err)
	}

	w.spawnContentAtPosition(&cc, matrix.Vec3Zero())
	if len(opened) != 1 || opened[0] != "hud-id" {
		t.Fatalf("double-click opened = %v, want [hud-id]", opened)
	}

	var cui WorkspaceContentUI
	kuiOpts := cui.contentContextOptions(w, "hud-id", "")
	found := false
	for _, opt := range kuiOpts {
		if opt.Label == "Open in UI Studio" {
			found = true
			opt.Call()
		}
	}
	if !found {
		t.Fatalf("expected Open in UI Studio option for .kui asset, got %+v", kuiOpts)
	}
	if len(opened) != 2 || opened[1] != "hud-id" {
		t.Fatalf("context menu opened = %v, want [hud-id hud-id]", opened)
	}

	for _, opt := range cui.contentContextOptions(w, "panel-id", "") {
		if opt.Label == "Open in UI Studio" {
			t.Fatalf("unexpected Open in UI Studio option for non-.kui asset")
		}
	}
	for _, opt := range cui.contentContextOptions(w, "hud-id", "sub") {
		if opt.Label == "Open in UI Studio" {
			t.Fatalf("unexpected Open in UI Studio option for submesh key")
		}
	}
}
