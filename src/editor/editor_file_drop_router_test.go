//go:build editor || filedrop

package editor

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type fileDropWorkspace struct {
	editor_workspace.Workspace
	drop func(*content_database.CachedContent, int, int)
}

func (w *fileDropWorkspace) DropImportedSVG(cc *content_database.CachedContent, x, y int) {
	w.drop(cc, x, y)
}

func TestFileDropIndexesSingleSVGBeforePlacement(t *testing.T) {
	dir, external := t.TempDir(), t.TempDir()
	write := func(path, data string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write(filepath.Join(dir, "database/project.json"), "{}")
	for _, folder := range []string{"database/stock", "Content"} {
		if err := os.MkdirAll(filepath.Join(dir, folder), 0755); err != nil {
			t.Fatal(err)
		}
	}
	ed := &Editor{}
	if err := ed.project.Open(dir); err != nil {
		t.Fatal(err)
	}
	defer ed.ProjectFileSystem().Close()
	db := &editor_embedded_content.EditorContent{Pfs: ed.ProjectFileSystem()}
	cache := rendering.NewTextureCache(nil, db)
	var added, placed int
	ed.events.OnContentAdded.Add(func(ids []string) {
		added += len(ids)
		db.SetProjectContentIndex(ed.Cache().List())
	})
	ed.currentWorkspace = &fileDropWorkspace{drop: func(cc *content_database.CachedContent, x, y int) {
		placed++
		tex, err := cache.Texture(cc.Id(), textures.TextureFilterLinear)
		if err != nil || tex.Width != 9 || tex.Height != 4 || x != 312 || y != 125 {
			t.Fatalf("drop at (%d,%d) with texture %v, error %v", x, y, tex, err)
		}
	}}
	ed.fileDropRouter.handleUnclaimedDrop = ed.importUnclaimedFileDropAsContent
	drop := func(paths ...string) {
		ed.fileDropRouter.handleWindowFileDrop(windowing.FileDropEvent{Paths: paths, X: 312, Y: 125})
	}
	const svg = `<svg width="9" height="4"><rect width="9" height="4"/></svg>`
	drop(write(filepath.Join(external, "Single.SVG"), svg))
	if placed != 1 || added != 1 {
		t.Fatalf("single drop added %d, placed %d", added, placed)
	}
	drop(write(filepath.Join(external, "Batch.svg"), svg), write(filepath.Join(external, "Invalid.svg"), "<svg>"))
	drop(filepath.Dir(write(filepath.Join(external, "Folder.svg", "Nested.svg"), svg)))
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	drop(write(filepath.Join(external, "Normal.png"), buf.String()))
	ed.blurred = 1
	drop(write(filepath.Join(external, "Modal.svg"), svg))
	ed.blurred = 0
	ed.currentWorkspace = nil
	drop(write(filepath.Join(external, "Inactive.svg"), svg))
	if placed != 1 || added != 6 {
		t.Fatalf("all drops added %d, placed %d", added, placed)
	}
}
