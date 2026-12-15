package project

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"kaijuengine.com/engine/assets"
)

// Renderer-owned modules have no material reference to pull them into a game.
// Exercise stock refresh, the debug resolver and the release archive together.
func TestRayEffectsInGamePackages(t *testing.T) {
	const key = "ray_effects.comp.spv"
	const source = "editor/editor_embedded_content/editor_content/renderer/spv/" + key
	want, err := os.ReadFile(filepath.Join("../..", source))
	if err != nil {
		t.Fatal(err)
	}
	engineFixture(t)[source] = &fstest.MapFile{Data: want}
	p := guidProject(t)
	root := p.FileSystem()
	t.Chdir(root.Name())
	for _, dir := range []string{"build", "database/stock", "src"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := root.RefreshStock(); err != nil {
		t.Fatal(err)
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
	release, err := assets.NewArchiveDatabase(p.packagePath(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer release.Close()
	for _, db := range []assets.Database{debug, release} {
		got, err := db.Read(key)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%T: got %d bytes, want %d (%v)", db, len(got), len(want), err)
		}
	}
}
