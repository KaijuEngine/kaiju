package project

import (
	"bytes"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets"
)

// Reserve the document suffixes without registering Phase 1 importers.
// As each category lands, it must remain the sole owner of its suffix.
func TestVisual2DContentExtensions(t *testing.T) {
	planned := map[string]string{
		".sprite": "Sprite", ".tileset": "Tileset", ".anim": "Animation",
		".sequence": "Sequence", ".atlas": "Atlas", ".rig": "Rig",
	}
	claimed := map[string]string{}
	for _, cat := range db.ContentCategories {
		for _, ext := range cat.ExtNames() {
			ext = strings.ToLower(ext)
			if want, ok := planned[ext]; ok {
				if have := claimed[ext]; have != "" || cat.TypeName() != want {
					t.Fatalf("%s reserved for %s, claimed by %q and %q", ext, want, have, cat.TypeName())
				}
				claimed[ext] = cat.TypeName()
			}
		}
	}
}

// Verify the texture identity that a 2D definition will hold, across a
// Content rename, folder move with source edit, cache rebuild and packaging.
func TestVisual2DSourceIdentity(t *testing.T) {
	p := guidProject(t)
	root := p.FileSystem()
	t.Chdir(root.Name())
	for _, dir := range []string{"build", "database/stock", "src"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	writeTexture := func(path string, size int) []byte {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, size, size))); err != nil {
			t.Fatal(err)
		}
		guidWrite(t, p, path, b.String())
		return b.Bytes()
	}
	writeTexture("Content/Art/Face.png", 1)
	c := p.cacheDatabase
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	cc, err := c.Resolve("Art/Face.png")
	if err != nil {
		t.Fatal(err)
	}
	id := cc.Id()
	if err := c.Expose(root, id, "FaceSheet"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Rename(id, "Smile", root); err != nil {
		t.Fatal(err)
	}
	if err := root.Rename("Content/Art", "Content/Actors"); err != nil {
		t.Fatal(err)
	}
	const moved = "Content/Actors/Smile.png"
	data := writeTexture(moved, 2)
	if err := root.RemoveAll(".kaiju"); err != nil {
		t.Fatal(err)
	}
	p.cacheDatabase = db.New()
	if err := p.cacheDatabase.Build(root); err != nil {
		t.Fatal(err)
	}
	if got := p.cacheDatabase.SourcePath(id); got != moved {
		t.Fatalf("ID %q now resolves to %q", id, got)
	}
	if code := guidRead(t, p, "src/gamecontent/content_gen.go"); !strings.Contains(code, `const FaceSheet = "`+id+`"`) {
		t.Fatalf("export changed: %s", code)
	}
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
	if err := p.Package(debug); err != nil {
		t.Fatal(err)
	}
	archive, err := assets.NewArchiveDatabase(filepath.Join(root.Name(), "build", "game.dat"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	for _, reader := range []assets.Database{debug, archive} {
		for _, key := range []string{id, moved, "Actors/Smile.png"} {
			if got, err := reader.Read(key); err != nil || !bytes.Equal(got, data) {
				t.Errorf("%T incorrect data for %q: %v", reader, key, err)
			}
		}
		if reader.Exists("Art/Face.png") {
			t.Errorf("%T retained stale path", reader)
		}
	}
}
