package project

import (
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/engine/assets"
)

func TestContentInDebugAndPackage(t *testing.T) {
	p := guidProject(t)
	root := p.FileSystem()
	t.Chdir(root.Name())
	for _, dir := range []string{"build", "database/stock", "src", "Content/Maps", "Content/Other"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	guidWrite(t, p, "Content/Maps/Grass.png", "grass")
	guidWrite(t, p, "Content/Other/Grass.png", "unused")
	guidWrite(t, p, "Content/Grass.material", "{}")
	if err := p.cacheDatabase.Build(root); err != nil {
		t.Fatal(err)
	}
	grass, err := p.cacheDatabase.Resolve("Maps/Grass.png")
	if err != nil {
		t.Fatal(err)
	}
	mat, err := p.cacheDatabase.Resolve("Content/Grass.material")
	if err != nil {
		t.Fatal(err)
	}
	guidWrite(t, p, mat.Path, `{"Textures":[{"Texture":"`+grass.Id()+`"}]}`)
	if err := p.cacheDatabase.Expose(root, mat.Id(), "Grass"); err != nil {
		t.Fatal(err)
	}
	p.Settings.EntryPointStage = "test"
	guidAsset(t, p, "Sound", "impact-a", "a", "")
	guidAsset(t, p, "Sound", "impact-b", "b", "")
	guidAsset(t, p, "Stage", "test", `{"Id":"test","sounds":"impact-a,impact-b"}`, "")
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
		for _, key := range []string{grass.Id(), "Maps/Grass.png", "Content/Maps/Grass.png"} {
			data, err := reader.Read(key)
			if err != nil || string(data) != "grass" {
				t.Fatalf("%T %q = %q, %v", reader, key, data, err)
			}
		}
	}
	if !archive.Exists("impact-a") || !archive.Exists("impact-b") {
		t.Fatal("comma-separated asset references missing from archive")
	}
	if archive.Exists("Other/Grass.png") {
		t.Fatal("unused file packaged")
	}
	if err := os.Remove(grass.Path); err != nil {
		t.Fatal(err)
	}
	if err := p.cacheDatabase.Build(root); err != nil {
		t.Fatal(err)
	}
	if err := p.Package(debug); err == nil {
		t.Fatal("packaged missing dependency")
	}
}
