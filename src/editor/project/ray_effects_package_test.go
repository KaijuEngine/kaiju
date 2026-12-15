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
	modules := make(map[string][]byte)
	fixture := engineFixture(t)
	for _, key := range []string{
		"ray_effects.comp.spv", "ray_skin.comp.spv", "ray_pbr.frag.spv", "ray_pbr_opaque.frag.spv", "ray_pbr_masked.frag.spv",
		"ray_indirect.comp.spv", "ray_indirect.rgen.spv", "ray_indirect.rchit.spv", "ray_indirect.rahit.spv", "ray_indirect.rmiss.spv",
	} {
		source := "editor/editor_embedded_content/editor_content/renderer/spv/" + key
		data, err := os.ReadFile(filepath.Join("../..", source))
		if err != nil {
			t.Fatal(err)
		}
		modules[key] = data
		fixture[source] = &fstest.MapFile{Data: data}
	}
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
		for key, want := range modules {
			got, err := db.Read(key)
			if err != nil || !bytes.Equal(got, want) {
				t.Errorf("%T %s: got %d bytes, want %d (%v)", db, key, len(got), len(want), err)
			}
		}
	}
}
