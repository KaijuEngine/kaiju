package sprite_workspace

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

func TestCanvasCoordinates(t *testing.T) {
	c := canvas{area: matrix.Vec2{680, 360}}
	size := matrix.Vec2i{64, 32}
	c.fit(size)
	p := matrix.Vec2{64, 78}
	want := c.point(p)
	c.zoomAt(p, 20)
	if c.point(p).Distance(want) > .00001 {
		t.Fatal("zoom moved anchor")
	}
	c.start, c.last = c.screen(matrix.Vec2{18.5, 4.25}), c.screen(matrix.Vec2{-3, 42})
	if rect := c.rectangle(size); rect != (matrix.Vec4i{0, 4, 19, 28}) {
		t.Fatal(rect)
	}
	regions := []visual2d.Region{{Frame: visual2d.Frame{Source: matrix.Vec4i{2, 4, 3, 6}, Trim: matrix.Vec2i{1, 2}}}}
	if topLeft(regions[0]) != (matrix.Vec2{1, 2}) || hit(regions, matrix.Vec2{2, 4}) != 0 || hit(regions, matrix.Vec2{5, 4}) != -1 {
		t.Fatal("trim or exclusive edge")
	}
}

type testEditor struct {
	editor_workspace.WorkspaceEditorInterface
	host   *engine.Host
	fs     pfs.FileSystem
	cache  db.Cache
	events editor_events.EditorEvents
}

func (e *testEditor) Host() *engine.Host                  { return e.host }
func (e *testEditor) ProjectFileSystem() *pfs.FileSystem  { return &e.fs }
func (e *testEditor) Cache() *db.Cache                    { return &e.cache }
func (e *testEditor) Events() *editor_events.EditorEvents { return &e.events }

func TestSpriteStudioDraftNavigation(t *testing.T) {
	source, err := assets.NewFileDatabase("../../editor_embedded_content/editor_content")
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	h := engine.NewHost("Sprite", nil, source)
	*h.TextureCache() = rendering.NewTextureCache(nil, source)
	h.Window = windowing.NewHeadless(1280, 720)
	h.UIUpdater, h.UILateUpdater = engine.NewUpdater(), engine.NewUpdater()
	h.UIThreads().Start()
	h.Threads().Start()
	defer h.UIThreads().Stop()
	defer h.Threads().Stop()
	fs, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(fs.MkdirAll("Content", 0755))
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	img.Set(3, 4, color.White)
	img.Set(48, 8, color.White)
	var data bytes.Buffer
	must(png.Encode(&data, img))
	must(fs.WriteFile("Content/Sheet.png", data.Bytes(), 0644))
	ed := &testEditor{host: h, fs: fs, cache: db.New()}
	must(ed.cache.Build(&ed.fs))
	texture, err := ed.cache.Resolve("Content/Sheet.png")
	must(err)
	w := new(Workspace)
	must(w.Initialize(ed))
	defer w.Shutdown()
	w.Open()
	defer w.Close()
	visit := func(cc db.CachedContent, key string) {
		t.Helper()
		install, err := w.PrepareRelatedAsset(cc, key)
		must(err)
		must(install())
	}
	visit(texture, "")
	click := func(id string) { w.el(id).UI.ExecuteEvent(ui.EventTypeClick) }
	click("alpha")
	if w.preview == nil || len(w.preview.Regions) != 2 {
		t.Fatal("auto slice preview")
	}
	if w.Save() == nil {
		t.Fatal("saved unapplied preview")
	}
	click("cancel")
	click("sheet")
	click("apply")
	if len(w.doc.Regions) != 2 {
		t.Fatal("grid lost regions")
	}
	click("duplicate")
	if w.index != 2 {
		t.Fatal("duplicate is not selected")
	}
	click("remove")
	click("rename")
	if w.doc.Regions[1].Name != "Region2" {
		t.Fatal("rename")
	}
	var added, refreshed int
	ed.events.OnContentAdded.Add(func([]string) { added++ })
	ed.events.OnContentRefreshed.Add(func([]string) { refreshed++ })
	must(w.Save())
	sprite, err := ed.cache.Read(w.doc.ContentID)
	must(err)
	if _, err := w.PrepareRelatedAsset(sprite, "removed"); err == nil {
		t.Fatal("accepted stale selection")
	}
	key := w.doc.Regions[1].ID
	visit(sprite, key)
	click("bottomPivot")
	if !w.EditingSprite(sprite.Id()) || w.doc.Regions[1].Pivot[1] != 32 {
		t.Fatal("pivot edit")
	}
	if _, err := w.PrepareRelatedAsset(texture, ""); err == nil {
		t.Fatal("discarded dirty draft")
	}
	w.Close()
	w.Open()
	visit(sprite, w.doc.Regions[0].ID)
	if w.index != 0 || !w.EditingSprite(sprite.Path) {
		t.Fatal("return discarded edits")
	}
	must(w.Save())
	visit(sprite, key)
	if w.HasUnsavedChanges() || w.index != 1 || w.doc.Regions[1].Pivot[1] != 32 || added != 1 || refreshed != 1 {
		t.Fatal("wrong selection, pivot or refresh count")
	}
	click("tileset")
	click("tileAll")
	if len(w.doc.Tiles) != 2 {
		t.Fatal("palette not created")
	}
	tile := w.doc.Tiles[1]
	visit(sprite, "tile:"+tile.ID)
	if w.mode != "tileset" || w.index != 1 || w.tiles.index != 1 || !w.HasUnsavedChanges() {
		t.Fatal("tile target lost selection or unsaved draft")
	}
	if _, err := w.PrepareRelatedAsset(sprite, "tile:missing"); err == nil {
		t.Fatal("accepted missing tile")
	}
	click("tileTurn")
	click("tileMirrorY")
	if w.tiles.turns != 1 || !w.tiles.flipY {
		t.Fatal("preview transform")
	}
	click("tileRotate")
	click("tileFlipY")
	if w.tiles.turns != 0 || w.tiles.flipY {
		t.Fatal("disabled transform stayed in preview")
	}
	w.selectIndex(0)
	click("tileBind")
	if w.doc.Tiles[1].Region != w.doc.Regions[0].ID || w.doc.Tiles[1].ID != tile.ID {
		t.Fatal("tile replacement changed ID")
	}
	click("undo")
	if w.doc.Tiles[1].Region != key {
		t.Fatal("replacement undo")
	}
	click("tileDelete")
	if len(w.doc.Tiles) != 1 {
		t.Fatal("tile delete")
	}
	click("undo")
	if len(w.doc.Tiles) != 2 {
		t.Fatal("delete undo")
	}
	click("tileset")
	click("single")
	if _, err := w.PrepareRelatedAsset(sprite, "tile:"+tile.ID); err == nil || w.preview == nil {
		t.Fatal("navigation discarded a pending slice preview")
	}
}
