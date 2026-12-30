/******************************************************************************/
/* content_workspace_focus_test.go                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kaijuengine.com/editor/editor_embedded_content"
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
	"kaijuengine.com/rendering/textures"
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

func newFocusWorkspace(t *testing.T, cache *content_database.Cache) *ContentWorkspace {
	t.Helper()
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

	ed := &focusTestEditor{host: host, pfs: &pfs, cache: cache}
	var w ContentWorkspace
	if err := w.Initialize(ed); err != nil {
		t.Fatal(err)
	}
	w.contentLoader.Stop()
	t.Cleanup(w.Shutdown)
	w.Open()
	return &w
}

func TestContentPreviewsFollowVisibleTiles(t *testing.T) {
	cache := content_database.New()
	w := newFocusWorkspace(t, &cache)
	var ids []string
	for i := range 80 {
		id := fmt.Sprintf("tile-%02d", i)
		ids = append(ids, id)
		cache.IndexCachedContent(content_database.CachedContent{
			Path:   "Content/" + id + ".glb",
			Config: content_database.ContentConfig{ID: id, Name: id, Type: "Mesh"},
		})
	}
	w.addContentBatch(ids)
	w.Doc.Clean()
	first := w.contentLoader.VisiblePreviews(w.contentList)
	if len(first) == 0 || len(first) == len(ids) {
		t.Fatalf("initial visible tiles %v", first)
	}
	if next := w.contentLoader.VisiblePreviews(w.contentList); len(next) != 0 {
		t.Fatalf("requeued %v", next)
	}
	w.contentList.UIPanel.SetScrollY(10000)
	w.Doc.Clean()
	if next := w.contentLoader.VisiblePreviews(w.contentList); len(next) == 0 {
		t.Fatal("did not request newly visible previews")
	}
	w.contentLoader.Stop()
	if len(w.contentLoader.previews) != 0 {
		t.Fatal("kept tiles after close")
	}
}

func TestLargeSVGTile(t *testing.T) {
	cache := content_database.New()
	w := newFocusWorkspace(t, &cache)
	src := filepath.Join(t.TempDir(), "Banner.svg")
	if err := os.WriteFile(src, []byte(`<svg viewBox="0 0 1200 600"><rect width="1200" height="600"/></svg>`), 0644); err != nil {
		t.Fatal(err)
	}
	ids := ImportPaths([]string{src}, w.pfs, w.cache)
	if len(ids) != 1 {
		t.Fatal(ids)
	}
	cc, err := cache.Read(ids[0])
	if err != nil {
		t.Fatal(err)
	}
	images := &editor_embedded_content.EditorContent{Pfs: w.pfs}
	images.SetProjectContentIndex(cache.List())
	tc := w.Host.TextureCache()
	*tc = rendering.NewTextureCache(nil, images)
	tile, err := LoadTileTexture(tc, &cc)
	if err != nil || tile.Width != 256 || tile.Height != 128 {
		t.Fatal(tile, err)
	}
	if _, ok := tc.Find(cc.Id(), textures.TextureFilterLinear); ok {
		t.Fatal("thumbnail allocated the full texture")
	}
	full, ok := ResolveSpriteAtlasTexture(w.Host, nil, &cc)
	if !ok || full.Width != 1200 || full.Height != 600 {
		t.Fatal("sprite atlas lost its source dimensions")
	}
}

func TestSVGContentInspector(t *testing.T) {
	cache := content_database.New()
	w := newFocusWorkspace(t, &cache)
	src := filepath.Join(t.TempDir(), "Badge.svg")
	if err := os.WriteFile(src, []byte(`<svg width="12mm" height="75%" viewBox="-2 0 20 9"><circle cx="4" cy="4" r="3"/></svg>`), 0644); err != nil {
		t.Fatal(err)
	}
	ids := ImportPaths([]string{src}, w.pfs, w.cache)
	if len(ids) != 1 {
		t.Fatalf("expected one SVG, got %v", ids)
	}
	id := ids[0]
	// Use the project index for texture IDs while leaving the editor UI on
	// the fixture's stock assets. A tile should share the runtime texture.
	images := &editor_embedded_content.EditorContent{Pfs: w.pfs}
	images.SetProjectContentIndex(cache.List())
	*w.Host.TextureCache() = rendering.NewTextureCache(nil, images)
	w.addContentBatch(ids)
	w.focusContent(id)
	checkDetails := func(size, box string) {
		t.Helper()
		if len(w.selectedContent) != 1 || w.contentEntryId(w.selectedContent[0]) != id || !w.el("svgMetadata").UI.IsActive() || w.el("svgError").UI.IsActive() {
			t.Fatal("expected valid SVG to stay selected with details visible")
		}
		if got := w.el("svgDimensions").InnerLabel().Text(); got != size {
			t.Errorf("SVG dimensions %q, want %q", got, size)
		}
		if got := w.el("svgViewBox").InnerLabel().Text(); got != box {
			t.Errorf("SVG viewBox %q, want %q", got, box)
		}
	}
	checkDetails("12mm × 75%", "-2 0 20 9")
	if icon := w.el("detailIcon").InnerLabel().Text(); icon != TypeIcon("SVG") || icon == TypeIcon("") {
		t.Errorf("unexpected SVG glyph %q", icon)
	}
	if !w.el("textureFilterSettings").UI.IsActive() || !w.el("textureSpriteSettings").UI.IsActive() {
		t.Fatal("SVG inspector does not expose texture settings")
	}
	if w.el("virtualTextureSettings").UI.IsActive() {
		t.Fatal("SVG inspector should not expose streaming raster controls")
	}
	for _, query := range []string{"type:Texture", "type:SVG"} {
		if !ShouldShowContent(query, id, nil, nil, &cache) {
			t.Fatalf("SVG not found by %s", query)
		}
	}
	w.Host.SetSimulationPaused(true)
	entry := w.selectedContent[0]
	until := time.Now().Add(3 * time.Second)
	for !entry.Children[0].HasClass("ready") && time.Now().Before(until) {
		w.Host.Update(1.0 / 60)
		time.Sleep(time.Millisecond)
	}
	tex, ok := w.Host.TextureCache().Find(id, textures.TextureFilterLinear)
	// Headless panels have no GPU drawing. Verify both UI consumers received
	// the loaded callback and the texture cache contains the real pixels.
	if !ok || tex.Width == 0 || !entry.Children[0].HasClass("ready") || !w.el("hero").HasClass("ready") {
		t.Fatal("expected SVG tile and detail preview to be ready")
	}
	if data, err := w.Host.TextureCache().TexturePixels(id, textures.TextureFilterLinear); err != nil || len(data.Mem) != tex.Width*tex.Height*4 {
		t.Fatalf("expected RGBA preview pixels, got %d bytes, %v", len(data.Mem), err)
	}
	// An external edit should update the visible inspector without losing focus.
	path := w.pfs.FullPath(w.cache.SourcePath(id))
	if err := os.WriteFile(path, []byte(`<svg viewBox="oops"/>`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := w.cache.Build(w.pfs); err != nil {
		t.Fatal(err)
	}
	w.editor.Events().OnContentRefreshed.Execute(ids)
	if !w.el("svgError").UI.IsActive() || !strings.Contains(w.el("svgError").InnerLabel().Text(), "viewBox") || w.el("svgMetadata").UI.IsActive() {
		t.Fatal("bad edit should replace stale metadata with the parse diagnostic")
	}
	if err := os.WriteFile(path, []byte(`<svg height="80"/>`), 0644); err != nil {
		t.Fatal(err)
	}
	w.clickReimport(nil)
	checkDetails("auto × 80", "Unspecified")
	if tex.Height != 80 {
		t.Fatalf("reimport did not update the preview texture, height = %d", tex.Height)
	}
}

func TestFocusContentRevealsFolderFilterAndSubmesh(t *testing.T) {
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

	w := newFocusWorkspace(t, &cache)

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
