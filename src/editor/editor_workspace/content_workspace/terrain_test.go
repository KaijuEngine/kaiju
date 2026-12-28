package content_workspace

import (
	"errors"
	"testing"

	"kaijuengine.com/editor/editor_workspace"
	terrain "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_database/content_previews"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

type terrainTestEditor struct {
	editor_workspace.WorkspaceEditorInterface
	view    terrainTestWorkspace
	stage   terrainTestWorkspace
	content *ContentWorkspace
	fail    bool
}

type terrainTestWorkspace struct {
	editor_workspace.Workspace
	selected bool
	opened   string
}

func (e *terrainTestEditor) Workspace(id string) (editor_workspace.Workspace, bool) {
	if id == "stage" {
		return &e.stage, true
	}
	if id == "mesh-terrain" {
		return &e.view, true
	}
	return nil, false
}

func (e *terrainTestEditor) SelectWorkspace(id string) error {
	if id == "stage" && !e.fail {
		e.content.Close()
		e.stage.selected = true
		return nil
	}
	if e.fail || id != "mesh-terrain" {
		return errors.New("workspace unavailable")
	}
	e.view.selected = true
	return nil
}

func (w *terrainTestWorkspace) BeginTerrainDrop(id string, preview *rendering.Texture) {
	if !w.selected || windowing.HasDragData() {
		panic("Content must release the drag before Stage takes over")
	}
	w.opened = id
}

func TestContentTerrainDragToStage(t *testing.T) {
	t.Run("mouse", func(t *testing.T) { testTerrainDragToStage(t, false) })
	t.Run("touch", func(t *testing.T) { testTerrainDragToStage(t, true) })
}

func testTerrainDragToStage(t *testing.T, touch bool) {
	cache := db.New()
	w := newFocusWorkspace(t, &cache)
	ed := &terrainTestEditor{WorkspaceEditorInterface: w.editor, content: w}
	w.editor = ed
	const name = "MeadowPlants"
	s, err := terrain.New(name, terrain.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	cc, err := db.SaveTerrain(w.pfs, &cache, s, terrain.DefaultPath(name))
	if err != nil {
		t.Fatal(err)
	}
	w.addContentBatch([]string{cc.Id()})
	tile := w.el(cc.Id())
	preview := w.el("terrainDragPreview")
	t.Cleanup(func() { windowing.SetDragData(nil) })
	tile.UI.ExecuteEvent(ui.EventTypeDragStart)
	if windowing.HasDragData() || preview.UI.IsActive() {
		t.Fatal("started a drag with the button released")
	}
	win := w.Host.Window
	if touch {
		win.Touch.SetDown(7, 120, 140, float32(win.Height()))
		win.Touch.EndUpdate()
		win.CaptureTouchDrag()
	} else {
		win.Mouse.ForceHeld(hid.MouseButtonLeft)
	}
	tile.UI.ExecuteEvent(ui.EventTypeDragStart)
	d, ok := windowing.DragData().(*terrainDrag)
	if !ok || !preview.UI.IsActive() {
		t.Fatal("missing Content drag or preview")
	}
	if touch {
		before := preview.UI.Layout().CalcOffset()
		win.Touch.SetMoved(7, 155, 80, float32(win.Height()))
		d.DragUpdate()
		if delta := preview.UI.Layout().CalcOffset().Subtract(before); !matrix.Vec2Approx(delta, matrix.Vec2{35, -60}) {
			t.Fatalf("drag preview did not follow the contact: %v", delta)
		}
	}
	d.DragEnterWorkspace("mesh-terrain")
	if ed.view.selected || ed.stage.selected {
		t.Fatal("changed workspace while crossing an unrelated tab")
	}
	windowing.SetDragData(nil)
	if preview.UI.IsActive() || ed.stage.opened != "" {
		t.Fatal("canceled drag left a preview or placed terrain")
	}
	tile.UI.ExecuteEvent(ui.EventTypeDragStart)
	d = windowing.DragData().(*terrainDrag)
	ed.fail = true
	d.DragEnterWorkspace("stage")
	if ed.stage.opened != "" || !w.el("contentError").UI.IsActive() {
		t.Fatal("failed switch should report an error without placing terrain")
	}
	ed.fail = false
	d.DragEnterWorkspace("stage")
	if ed.stage.opened != cc.Id() || ed.view.opened != "" {
		t.Fatalf("wrong terrain handoff, Stage %q, Terrain %q", ed.stage.opened, ed.view.opened)
	}
	w.Open()
	if preview.UI.IsActive() {
		t.Fatal("stale drag preview after returning to Content")
	}
}

func (w *terrainTestWorkspace) OpenTerrainSource(file string) {
	if !w.selected {
		panic("opening terrain before workspace activation")
	}
	w.opened = file
}

// The headless browser uses the fallback icon instead of a GPU thumbnail.
func (*terrainTestEditor) ContentPreviewer() *content_previews.ContentPreviewer { return nil }

func TestContentTerrainAssets(t *testing.T) {
	cache := db.New()
	w := newFocusWorkspace(t, &cache)
	ed := &terrainTestEditor{WorkspaceEditorInterface: w.editor}
	w.editor = ed
	add := func(name string) string {
		t.Helper()
		s, err := terrain.New(name, terrain.Mesh{})
		if err != nil {
			t.Fatal(err)
		}
		cc, err := db.SaveTerrain(w.pfs, &cache, s, terrain.DefaultPath(name))
		if err != nil {
			t.Fatal(err)
		}
		return cc.Id()
	}
	plants := add("MeadowPlants")
	pass := add("LanternPass")
	w.addContentBatch([]string{plants, pass})
	tile := w.el(plants)
	if tile.Attribute("data-type") != "terrain" || tile.Children[1].InnerLabel().Text() != "MeadowPlants" || !tile.UI.IsActive() {
		t.Fatal("terrain tile missing from Content")
	}
	search := w.el("contentSearch")
	search.UI.ToInput().SetTextWithoutEvent("type:terrain MEADOW")
	w.inputFilter(search)
	if w.el(pass).UI.IsActive() || !tile.UI.IsActive() {
		t.Fatal("terrain tile did not filter by type and name")
	}
	tile.UI.ExecuteEvent(ui.EventTypeDoubleClick)
	if ed.view.opened != terrain.DefaultPath("MeadowPlants") {
		t.Fatalf("unexpected terrain %q", ed.view.opened)
	}
	w.el("showMissing").UI.ExecuteEvent(ui.EventTypeClick)
	if search.UI.ToInput().Text() != "missing:true" || tile.UI.IsActive() {
		t.Fatal("missing files did not replace the current search")
	}
	w.resetFilters(nil)
	ed.fail = true
	w.terrainAction(pass).Call()
	if ed.view.opened != terrain.DefaultPath("MeadowPlants") || !w.el("contentError").UI.IsActive() {
		t.Fatal("replaced the current terrain after a failed tab switch")
	}
	ed.fail = false
	tile.UI.ExecuteEvent(ui.EventTypeClick)
	w.tooltip.Enter(tile)
	w.el("entryName").UI.ToInput().SetTextWithoutEvent("Ferns")
	w.submitName(w.el("entryName"))
	if w.tooltip.owner != nil || tile.Children[1].InnerLabel().Text() != "Ferns" {
		t.Fatal("old terrain name remained on the tile or in its tooltip")
	}
	w.moveTerrain(plants, "Content/Other")
	const moved = "Content/Other/Ferns.terrain"
	if cache.Destination() != "Content/Other" || w.el(pass).UI.IsActive() || !tile.UI.IsActive() || w.el("sourcePath").InnerLabel().Text() != moved {
		t.Fatal("moved terrain should be selected in the destination folder")
	}
	w.clickOpenInEditor(nil)
	if ed.view.opened != moved {
		t.Fatal("Open in editor used stale location", ed.view.opened)
	}
	ed.view.opened = ""
	tile.UI.ExecuteEvent(ui.EventTypeDoubleClick)
	if ed.view.opened != moved {
		t.Fatal("double-click used stale terrain location", ed.view.opened)
	}
	w.moveTerrain(plants, "database")
	if !w.el("contentError").UI.IsActive() || !w.pfs.FileExists(moved) {
		t.Fatal("invalid move did not leave terrain in place")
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
	if w.rvt == nil || w.rvt.src.ID != cc.Id() || ed.view.opened != moved {
		t.Fatal("RVT tile did not open its own asset")
	}
	w.rvt.close(nil)
}
