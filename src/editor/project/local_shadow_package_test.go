// Copyright (c) 2015-present Brent Farris. MIT License.

package project

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/lighting"
)

// A game with no directional maps can still create point and spot lights
// at runtime. The atlas borrows the first cascade's caster programs.
func TestLocalShadowStockWithoutDirectionalCascades(t *testing.T) {
	fixture := engineFixture(t)
	stock := map[string][]byte{}
	for _, file := range []string{
		"materials/" + assets.MaterialDefinitionLightDepth,
		"materials/" + assets.MaterialDefinitionMaskedDepth,
		"materials/" + assets.MaterialDefinitionSkinnedDepth,
		"passes/light_depth.renderpass",
		"pipelines/light_depth.shaderpipeline", "pipelines/light_depth_masked.shaderpipeline",
		"shaders/light_depth.shader", "shaders/light_depth_masked.shader", "shaders/light_depth_skinned.shader",
		"spv/depth.vert.spv", "spv/depth.frag.spv", "spv/depth_skinned.vert.spv",
		"spv/depth_masked.vert.spv", "spv/depth_masked.frag.spv",
	} {
		src := "editor/editor_embedded_content/editor_content/renderer/" + file
		data, err := os.ReadFile(filepath.Join("../..", src))
		if err != nil {
			t.Fatal(err)
		}
		fixture[src] = &fstest.MapFile{Data: data}
		stock[filepath.Base(file)] = data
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
	cfg := lighting.Default()
	cfg.Default.Enabled = false
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	guidWrite(t, p, lighting.ProjectPath, string(data))
	p.Settings.EntryPointStage = "room"
	guidAsset(t, p, "Stage", "room", `{"Id":"room"}`, "")
	check := func(t *testing.T, db assets.Database, web bool) {
		t.Helper()
		raw, err := db.Read(lighting.AssetKey)
		if err != nil {
			t.Fatal(err)
		}
		actual, err := lighting.Decode(raw)
		if err != nil || actual.CapacityFor("windows") != 0 {
			t.Fatalf("expected zero directional cascades, got %d (%v)", actual.CapacityFor("windows"), err)
		}
		for name, want := range stock {
			// WebGPU uses the reflected shader layout and built-in WGSL.
			if web && strings.HasSuffix(name, ".spv") {
				if db.Exists(name) {
					t.Errorf("unexpected native module in web build: %s", name)
				}
				continue
			}
			got, err := db.Read(name)
			if err != nil || !bytes.Equal(got, want) {
				t.Errorf("missing or stale local shadow asset %s (%v)", name, err)
			}
		}
	}
	if err := p.PackageDebug(); err != nil {
		t.Fatal(err)
	}
	debug, err := assets.NewDebugContentDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer debug.Close()
	check(t, debug, false)
	for _, web := range []bool{false, true} {
		t.Run(map[bool]string{false: "native", true: "web"}[web], func(t *testing.T) {
			path := p.packagePath()
			if err := p.packageTarget(debug, nil, path, archiveTarget{web: web}); err != nil {
				t.Fatal(err)
			}
			db, err := assets.NewArchiveDatabase(path, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			check(t, db, web)
		})
	}
}
