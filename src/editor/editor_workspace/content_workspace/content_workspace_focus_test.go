/******************************************************************************/
/* content_workspace_focus_test.go                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_workspace

import (
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_database/content_previews"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type focusTestEditor struct {
	editor_workspace.WorkspaceEditorInterface
	host      *engine.Host
	pfs       *project_file_system.FileSystem
	cache     *content_database.Cache
	proj      project.Project
	events    editor_events.EditorEvents
	previewer content_previews.ContentPreviewer
}

func (e *focusTestEditor) Host() *engine.Host                                 { return e.host }
func (e *focusTestEditor) ProjectFileSystem() *project_file_system.FileSystem { return e.pfs }
func (e *focusTestEditor) Cache() *content_database.Cache                     { return e.cache }
func (e *focusTestEditor) Project() *project.Project                          { return &e.proj }
func (e *focusTestEditor) Events() *editor_events.EditorEvents                { return &e.events }
func (e *focusTestEditor) ContentPreviewer() *content_previews.ContentPreviewer {
	return &e.previewer
}

func TestFocusContentRevealsFolderFilterAndSubmesh(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"Content/Models", "Content/Other"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	pfs, err := project_file_system.New(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pfs.Close() })
	db, err := assets.NewFileDatabase("../../editor_embedded_content/editor_content")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	host := engine.NewHost("ContentFocus", nil, db)
	*host.TextureCache() = rendering.NewTextureCache(nil, db)
	host.Window = windowing.NewHeadless(1280, 720)
	host.UIUpdater, host.UILateUpdater = engine.NewUpdater(), engine.NewUpdater()
	host.UIThreads().Start()
	host.Threads().Start()
	t.Cleanup(host.UIThreads().Stop)
	t.Cleanup(host.Threads().Stop)

	var cache content_database.Cache
	const meshID = "mesh-focus-1"
	const otherID = "tex-other-1"
	meshCC := content_database.CachedContent{
		Path: "Content/Models/Chair.glb",
		Config: content_database.ContentConfig{
			ID:   meshID,
			Name: "Chair",
			Type: (content_database.Mesh{}).TypeName(),
			Mesh: &content_database.MeshConfig{
				Submeshes: []content_database.MeshSubmeshConfig{
					{Key: "seat", Name: "Seat"},
					{Key: "legs", Name: "Legs"},
				},
			},
		},
	}
	otherCC := content_database.CachedContent{
		Path: "Content/Other/Wood.png",
		Config: content_database.ContentConfig{
			ID:   otherID,
			Name: "Wood",
			Type: (content_database.Texture{}).TypeName(),
		},
	}
	cache.IndexCachedContent(meshCC)
	cache.IndexCachedContent(otherCC)

	ed := &focusTestEditor{host: host, pfs: &pfs, cache: &cache}
	var w ContentWorkspace
	if err := w.Initialize(ed); err != nil {
		t.Fatal(err)
	}
	w.contentLoader.Stop()
	t.Cleanup(w.Shutdown)
	w.Open()

	// Create entries directly so the test avoids launching the GPU previewer goroutine.
	meshEl := w.Doc.DuplicateElementWithoutApplyStyles(w.entryTemplate)
	w.Doc.SetElementIdWithoutApplyStyles(meshEl, meshID)
	meshEl.SetAttribute("data-content-id", meshID)
	meshEl.SetAttribute("data-mesh-key", "")
	meshEl.SetAttribute("data-type", "mesh")
	meshEl.SetAttribute("data-expanded", "false")
	meshEl.SetAttribute("data-has-submeshes", "true")
	meshEl.SetAttribute("data-loaded", "true")

	subEl := w.Doc.DuplicateElementWithoutApplyStyles(w.entryTemplate)
	w.setupSubmeshEntry(subEl, &meshCC, meshCC.Config.Mesh.Submeshes[0])

	otherEl := w.Doc.DuplicateElementWithoutApplyStyles(w.entryTemplate)
	w.Doc.SetElementIdWithoutApplyStyles(otherEl, otherID)
	otherEl.SetAttribute("data-content-id", otherID)
	otherEl.SetAttribute("data-mesh-key", "")
	otherEl.SetAttribute("data-type", "texture")
	otherEl.SetAttribute("data-expanded", "false")
	otherEl.SetAttribute("data-has-submeshes", "false")
	w.Doc.ApplyStyles()

	// Move to a different folder and apply a non-matching search query.
	w.useFolder("Content/Other")
	w.query = "nomatch"
	w.el("contentSearch").UI.ToInput().SetTextWithoutEvent("nomatch")
	w.runFilter()

	// Focusing the mesh switches back to Content/Models, clears the query, and selects it.
	w.focusContent(meshID)
	if got := w.cache.Destination(); got != "Content/Models" {
		t.Fatalf("expected folder Content/Models, got %q", got)
	}
	if w.query != "" {
		t.Fatalf("expected search query cleared, got %q", w.query)
	}
	if len(w.selectedContent) != 1 || w.selectedContent[0] != meshEl {
		t.Fatalf("expected mesh entry selected, got %v", w.selectedContent)
	}
	if !meshEl.UI.IsActive() {
		t.Fatal("expected mesh entry to be visible")
	}

	// Focusing a submesh expands the parent and selects the submesh entry.
	w.focusContent(kaiju_mesh.MeshRefString(meshID, "seat"))
	if meshEl.Attribute("data-expanded") != "true" {
		t.Fatal("expected parent mesh to be expanded")
	}
	if len(w.selectedContent) != 1 || w.selectedContent[0] != subEl {
		t.Fatalf("expected submesh entry selected, got %v", w.selectedContent)
	}
	if !subEl.UI.IsActive() {
		t.Fatal("expected submesh entry to be visible")
	}
}
