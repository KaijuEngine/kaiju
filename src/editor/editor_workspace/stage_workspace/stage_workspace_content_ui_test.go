package stage_workspace

import (
	"testing"
	"weak"

	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
)

type contentMenuTestEditor struct {
	editor_workspace.WorkspaceEditorInterface
	events editor_events.EditorEvents
	cache  *content_database.Cache
	blurs  int
	views  map[string]*shelfAssetWorkspace
	active string
}

type shelfAssetWorkspace struct {
	editor_workspace.Workspace
	name, opened string
}

func (v *shelfAssetWorkspace) DisplayName() string { return v.name }
func (v *shelfAssetWorkspace) OpenAsset(id string) { v.opened = id }

func (e *contentMenuTestEditor) Host() *engine.Host { return &engine.Host{} }
func (e *contentMenuTestEditor) Workspace(id string) (editor_workspace.Workspace, bool) {
	v, ok := e.views[id]
	return v, ok
}
func (e *contentMenuTestEditor) SelectWorkspace(id string) error     { e.active = id; return nil }
func (e *contentMenuTestEditor) Events() *editor_events.EditorEvents { return &e.events }
func (e *contentMenuTestEditor) Cache() *content_database.Cache      { return e.cache }
func (e *contentMenuTestEditor) BlurInterface()                      { e.blurs++ }
func (e *contentMenuTestEditor) FocusInterface()                     { e.blurs-- }

type terrainShelfEditor struct {
	*contentMenuTestEditor
	terrain terrainShelfWorkspace
}

type terrainShelfWorkspace struct {
	editor_workspace.Workspace
	path  string
	dirty bool
}

func (w *terrainShelfWorkspace) EditingTerrain(path string) bool { return path == w.path }
func (w *terrainShelfWorkspace) UnsavedChanges() []editor_workspace.PendingChange {
	if w.dirty {
		return []editor_workspace.PendingChange{{Name: w.path}}
	}
	return nil
}

func (e *terrainShelfEditor) Workspace(id string) (editor_workspace.Workspace, bool) {
	return &e.terrain, id == "mesh-terrain"
}

func (w *terrainShelfWorkspace) OpenTerrainSource(path string) { w.path = path }

func TestStageTerrainOpensSourceWithoutSpawning(t *testing.T) {
	cache := content_database.New()
	cc := content_database.CachedContent{
		Path:   "Content/Terrains/Plateau.terrain",
		Config: content_database.ContentConfig{ID: "plateau", Name: "Plateau", Type: "Terrain"},
	}
	cache.IndexCachedContent(cc)
	ed := &terrainShelfEditor{contentMenuTestEditor: &contentMenuTestEditor{cache: &cache}}
	w := &StageWorkspace{ed: ed}
	w.spawnContentAtPosition(&cc, matrix.Vec3Zero())
	if ed.active != "mesh-terrain" || ed.terrain.path != cc.Path {
		t.Fatalf("double-click opened %q in %q", ed.terrain.path, ed.active)
	}
	var shelf WorkspaceContentUI
	menu := shelf.contentContextOptions(w, cc.Id(), "")
	if menu[0].Label != "Open Terrain" {
		t.Fatalf("missing Open Terrain action: %+v", menu)
	}
	cc.Path = "Content/World/Plateau.terrain"
	cache.IndexCachedContent(cc)
	menu[0].Call()
	if ed.terrain.path != cc.Path {
		t.Fatal("Open Terrain used the old file path")
	}
	ed.terrain.dirty = true
	if editor_workspace.CheckTerrainDrop(ed, cc.Path) == nil || editor_workspace.CheckTerrainDrop(ed, "Content/Other.terrain") != nil {
		t.Fatal("only the source with unsaved edits should block a terrain drop")
	}
}

func TestStageTerrainDragPreview(t *testing.T) {
	w, _ := newStagePanelWorkspace(t)
	shelf := &w.contentUI
	shelf.workspace = weak.Make(w)
	doc, err := markup.DocumentFromHTMLAssetWithCSS(&w.UiMan,
		"editor/ui/workspace/stage_workspace_content.go.html", "", nil, shelf.setupFuncs(), nil)
	if err != nil {
		t.Fatal(err)
	}
	shelf.dragPreview, _ = doc.GetElementById("dragPreview")
	tile, _ := doc.GetElementById("entryTemplate")
	tile.SetAttribute("data-type", "terrain")
	tile.SetAttribute("data-content-id", "plateau")
	for _, start := range []func(){
		func() { shelf.entryDragStart(tile) },
		func() { w.BeginTerrainDrop("plateau", nil) },
	} {
		start()
		drag, ok := windowing.DragData().(StageDragContent)
		if !ok || drag.id != "plateau" || !drag.terrain || !shelf.dragPreview.UI.IsActive() {
			t.Fatal("Terrain should use the Stage drag preview")
		}
		windowing.SetDragData(nil)
		if shelf.dragPreview.UI.IsActive() || len(w.stageView.Manager().List()) != 0 {
			t.Fatal("release outside Stage should only dismiss the preview")
		}
	}
}

func TestStageContentWorkspaceActions(t *testing.T) {
	cache := content_database.New()
	ed := &contentMenuTestEditor{cache: &cache, views: map[string]*shelfAssetWorkspace{
		"material":  {name: "Materials"},
		"animation": {name: "Animation"},
		"motion":    {name: "Motion FX"},
	}}
	w := &StageWorkspace{ed: ed}
	var opened string
	ed.events.OnRequestOpenEffect.Add(func(id string) { ed.active, opened = "vfx", id })
	ed.events.OnRequestOpenStage.Add(func(id string) { ed.active, opened = "stage", id })
	for _, tc := range []struct{ kind, workspace, label string }{
		{"Material", "material", "Open in Materials Workspace"},
		{"Animation", "animation", "Open in Animation Workspace"},
		{"Motion", "motion", "Open in Motion FX Workspace"},
		{"Effect", "vfx", "Open in VFX Workspace"},
		{"Stage", "stage", "Open in Stage Workspace"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			id := tc.kind + "-id"
			cc := content_database.CachedContent{Config: content_database.ContentConfig{ID: id, Type: tc.kind}}
			cache.IndexCachedContent(cc)
			ed.active, opened = "", ""
			menu := w.contentUI.contentContextOptions(w, id, "")
			if menu[0].Label != tc.label {
				t.Fatalf("first action = %q, want %q", menu[0].Label, tc.label)
			}
			menu[0].Call()
			if v := ed.views[tc.workspace]; v != nil {
				opened = v.opened
			}
			if ed.active != tc.workspace || opened != id {
				t.Fatalf("opened %q in %q", opened, ed.active)
			}
			cc.Missing = true
			cache.IndexCachedContent(cc)
			for _, option := range w.contentUI.contentContextOptions(w, id, "") {
				if option.Label == tc.label {
					t.Fatal("offered workspace for missing asset")
				}
			}
		})
	}
}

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

func TestStageContentTexturePreviewMenuAvailability(t *testing.T) {
	cache := content_database.New()
	items := []content_database.CachedContent{
		{
			Path: "Content/badge.svg",
			Config: content_database.ContentConfig{
				ID: "svg-id", Name: "badge", Type: "SVG",
			},
		},
		{
			Path: "Content/hero.png",
			Config: content_database.ContentConfig{
				ID:   "tex-id",
				Name: "hero",
				Type: (content_database.Texture{}).TypeName(),
			},
		},
		{
			Path: "Content/crate.glb",
			Config: content_database.ContentConfig{
				ID:   "mesh-id",
				Name: "crate",
				Type: (content_database.Mesh{}).TypeName(),
			},
		},
		{
			Path: "Content/rock.material",
			Config: content_database.ContentConfig{
				ID:   "mat-id",
				Name: "rock",
				Type: (content_database.Material{}).TypeName(),
			},
		},
		{
			Path: "Content/click.wav",
			Config: content_database.ContentConfig{
				ID:   "snd-id",
				Name: "click",
				Type: (content_database.Sound{}).TypeName(),
			},
		},
		{
			Path: "Content/hud.kui",
			Config: content_database.ContentConfig{
				ID:   "kui-id",
				Name: "hud",
				Type: (content_database.Kui{}).TypeName(),
			},
		},
		{
			Path: "Content/main.stage",
			Config: content_database.ContentConfig{
				ID:   "stage-id",
				Name: "main",
				Type: (content_database.Stage{}).TypeName(),
			},
		},
	}
	for _, item := range items {
		cache.IndexCachedContent(item)
	}

	ed := &contentMenuTestEditor{cache: &cache}
	w := &StageWorkspace{ed: ed}
	var cui WorkspaceContentUI

	for _, id := range []string{"tex-id", "svg-id"} {
		texOpts := cui.contentContextOptions(w, id, "")
		if len(texOpts) == 0 || texOpts[0].Label != "Preview" {
			t.Fatalf("expected Preview as first option for %s, got %+v", id, texOpts)
		}
	}

	for _, tc := range []struct {
		name string
		id   string
		key  string
	}{
		{name: "texture with submesh key", id: "tex-id", key: "sub"},
		{name: "mesh", id: "mesh-id", key: ""},
		{name: "mesh submesh", id: "mesh-id", key: "part_0"},
		{name: "material", id: "mat-id", key: ""},
		{name: "sound", id: "snd-id", key: ""},
		{name: "kui", id: "kui-id", key: ""},
		{name: "stage", id: "stage-id", key: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, opt := range cui.contentContextOptions(w, tc.id, tc.key) {
				if opt.Label == "Preview" {
					t.Fatalf("unexpected Preview option for %s", tc.name)
				}
			}
		})
	}

	// Rejecting invalid PreviewTexture calls must not suspend editor focus.
	for _, badID := range []string{"", "   ", "missing-id", "mesh-id"} {
		if err := w.PreviewTexture(badID); err == nil {
			t.Fatalf("expected PreviewTexture(%q) to fail", badID)
		}
		if ed.blurs != 0 {
			t.Fatalf("PreviewTexture(%q) leaked blur count: %d", badID, ed.blurs)
		}
	}
}
