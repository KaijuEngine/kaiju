//go:build editor || filedrop

package editor

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/editor/editor_embedded_content"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// Exercise the editor's window event handler and the refresh used by both
// the content poller and builds. Neither requires a window or a GPU.
func TestSVGFileDropAndRefresh(t *testing.T) {
	dir := t.TempDir()
	for _, folder := range []string{"database/stock", "Content/UI"} {
		if err := os.MkdirAll(filepath.Join(dir, folder), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "database/project.json"), "{}")
	ed := &Editor{}
	if err := ed.project.Open(dir); err != nil {
		t.Fatal(err)
	}
	defer ed.ProjectFileSystem().Close()
	ed.host = engine.NewHost("SVG", nil, &editor_embedded_content.EditorContent{Pfs: ed.ProjectFileSystem()})
	if err := ed.Cache().SetFolder("Content/UI"); err != nil {
		t.Fatal(err)
	}
	var added, changed []string
	ed.events.OnContentAdded.Add(func(ids []string) { added = append(added, ids...) })
	ed.events.OnContentRefreshed.Add(func(ids []string) { changed = slices.Clone(ids) })
	ed.fileDropRouter.handleUnclaimedDrop = ed.importUnclaimedFileDropAsContent
	external := t.TempDir()
	source := filepath.Join(external, "Heart.svg")
	bad := filepath.Join(external, "Remote.svg")
	write(source, `<svg width="12"/>`)
	write(bad, `<svg><image href="other.png"/></svg>`)
	ed.fileDropRouter.handleWindowFileDrop(windowing.FileDropEvent{Paths: []string{bad, source}})
	if len(added) != 1 || ed.ProjectFileSystem().Exists("Content/UI/Remote.svg") {
		t.Fatalf("unexpected files accepted on drop: %v", added)
	}
	id := added[0]
	if err := ed.refreshBuildContent(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "Content/UI/Heart.svg")
	tc := ed.host.TextureCache()
	*tc = rendering.NewTextureCache(nil, ed.host.AssetDatabase())
	var handles []*rendering.Texture
	for _, key := range []string{id, "Content/UI/Heart.svg", "UI/Heart.svg"} {
		tex, err := tc.Texture(key, textures.TextureFilterLinear)
		if err != nil || tex.Width != 12 {
			t.Fatalf("initial texture %q: %v, %v", key, tex, err)
		}
		handles = append(handles, tex)
	}
	ed.contentScan.ready = true
	for i, text := range []string{`<svg width="123"/>`, "<svg>", `<svg width="42"/>`} {
		write(path, text)
		changed = nil
		invalid := text == "<svg>"
		// Supply the poller's two filesystem observations without a timer.
		for range 2 {
			stamp, err := db.Stamp(ed.ProjectFileSystem())
			if err != nil {
				t.Fatal(err)
			}
			ed.contentScan.result = make(chan string, 1)
			ed.contentScan.result <- stamp
			ed.pollContent(0)
		}
		if ed.contentScan.stamp == "" || ed.contentScan.pending != "" {
			t.Fatal("poller did not accept stable file change")
		}
		if err := ed.project.PackageDebug(); (err != nil) != invalid {
			t.Fatalf("debug build after %q: %v", text, err)
		}
		cc, err := ed.Cache().Resolve("UI/Heart.svg")
		if err != nil || cc.Id() != id || !slices.Contains(changed, id) || (cc.ImportError() != nil) != invalid {
			t.Fatalf("refresh %q: entry %+v, changed %v, err %v", text, cc, changed, err)
		}
		want := []int{123, 123, 42}[i]
		for _, tex := range handles {
			if tex.Width != want {
				t.Errorf("after %q, %s has width %d, want %d", text, tex.Key, tex.Width, want)
			}
		}
		if meta, ok := cc.SVGMetadata(); ok == invalid || ok && int(meta.Width) != want {
			t.Fatalf("stale metadata after %q: %+v, %v", text, meta, ok)
		}
	}
}
