package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/assets/svg"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func TestSVGAssetLifecycle(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, path := range []string{"build", "database/stock", "Content/Icons", "src"} {
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile("database/project.json", []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	open := func() *Project {
		t.Helper()
		p := new(Project)
		if err := p.Open(dir); err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := open()
	root := p.FileSystem()
	const original = `<svg width="10"/>`
	const edited = "<?xml version=\"1.0\"?>\r\n" + `<svg viewBox="0 0 50 25"><title>unused.svg</title><path fill="#abcdef" d="M0 0H50V25H0Z"/></svg>`
	guidWrite(t, p, "Content/Icons/Heart.svg", original)
	rebuild := func() {
		t.Helper()
		if err := p.cacheDatabase.Build(root); err != nil {
			t.Fatal(err)
		}
	}
	rebuild()
	entry, err := p.cacheDatabase.Resolve("Icons/Heart.svg")
	if err != nil || entry.Config.Type != "SVG" || entry.Virtual || entry.Product != "" {
		t.Fatal(entry, err)
	}
	id := entry.Id()
	guidWrite(t, p, entry.Path, edited)
	if result, err := db.Reimport(id, root, &p.cacheDatabase); err != nil || result.Id != id {
		t.Fatal(result, err)
	}
	renamed, err := p.cacheDatabase.Rename(id, "Health", root)
	if err != nil {
		t.Fatal(err)
	}
	rebuild()
	const moved = "Content/Health.svg"
	if err := root.Rename(renamed.Path, moved); err != nil {
		t.Fatal(err)
	}
	rebuild()
	if cc, err := p.cacheDatabase.Resolve(moved); err != nil || cc.Id() != id {
		t.Fatalf("move changed identity: %+v, %v", cc, err)
	}
	guidWrite(t, p, "Content/copy.svg", edited)
	rebuild()
	copyAsset, err := p.cacheDatabase.Resolve("copy.svg")
	if err != nil || copyAsset.Id() == id {
		t.Fatal(copyAsset, err)
	}
	if err := db.Delete(copyAsset.Id(), root, &p.cacheDatabase); err != nil || root.Exists(copyAsset.Path) {
		t.Fatal("deleting copy", err)
	}
	if err := p.cacheDatabase.Expose(root, id, "HealthIcon"); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	// Simulate a fresh checkout with no local index, previews or products.
	if err := os.RemoveAll(filepath.Join(dir, ".kaiju")); err != nil {
		t.Fatal(err)
	}
	p = open()
	root = p.FileSystem()
	defer root.Close()
	cc, err := p.cacheDatabase.Read(id)
	if err != nil || cc.ContentPath() != moved || cc.Config.Export != "HealthIcon" || guidRead(t, p, moved) != edited {
		t.Fatal(cc, err)
	}
	guidWrite(t, p, "Content/unused.svg", original)
	guidWrite(t, p, "Content/Icons/Other.svg", original)
	guidWrite(t, p, "src/game.go", "package main\nconst other = \"Icons/Other.svg\"\n")
	rebuild()
	p.Settings.EntryPointStage = "test"
	guidAsset(t, p, "Stage", "test", `{"Id":"test"}`, "")
	if err := p.PackageDebug(); err != nil {
		t.Fatal(err)
	}
	debug, err := assets.NewDebugContentDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer debug.Close()
	// Replace the file between the scan and packaging. Never ship invalid bytes.
	guidWrite(t, p, moved, `<svg><image href="file.png"/></svg>`)
	if err := p.Package(debug); err == nil || !strings.Contains(err.Error(), moved) {
		t.Fatalf("expected packaging error naming %s, got %v", moved, err)
	}
	guidWrite(t, p, moved, edited)
	if err := p.Package(debug); err != nil {
		t.Fatal(err)
	}
	archive, err := assets.NewArchiveDatabase(p.packagePath(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if archive.Exists("unused.svg") {
		t.Fatal("SVG title created an unintended package dependency")
	}
	for _, reader := range []assets.Database{debug, archive} {
		cache := rendering.NewTextureCache(nil, reader)
		for _, key := range []string{id, moved, "Health.svg"} {
			data, err := reader.Read(key)
			if err != nil || string(data) != edited {
				t.Fatalf("%T %q = %q, %v", reader, key, data, err)
			}
			doc, err := svg.Parse(data)
			if err != nil || doc.Metadata().ViewBox[2] != 50 {
				t.Fatalf("%T %q did not load edited SVG: %v", reader, key, err)
			}
			tex, err := cache.Texture(key, textures.TextureFilterLinear)
			if err != nil || tex.Width != 50 || tex.Height != 25 {
				t.Fatalf("%T %q texture: %v, %v", reader, key, tex, err)
			}
			pixels, err := cache.TexturePixels(key, textures.TextureFilterLinear)
			if err != nil || len(pixels.Mem) != 50*25*4 || pixels.Mem[0] != 0xab || pixels.Mem[3] != 255 {
				t.Fatalf("%T %q incorrect SVG pixels: %v", reader, key, err)
			}
		}
		if text, err := reader.ReadText("Icons/Other.svg"); err != nil || text != original {
			t.Fatalf("%T missing source referenced by game code: %q, %v", reader, text, err)
		}
	}
}
