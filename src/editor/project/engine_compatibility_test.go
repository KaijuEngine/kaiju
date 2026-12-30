package project

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

func TestNativeUIStockCompatibility(t *testing.T) {
	src := engineFixture(t)
	const runtimeFile = "rendering/render_pass.go"
	const oldRuntime = "package rendering\ntype RenderPassData struct { Name string }\n"
	const stock = "editor/editor_embedded_content/editor_content/renderer/"
	const pass = pfs.StockFolder + "/ui_opaque.renderpass"
	const pipeline = pfs.StockFolder + "/ui.shaderpipeline"
	const oldPass = `{"Name":"ui_opaque"}`
	src[runtimeFile] = &fstest.MapFile{Data: []byte(oldRuntime)}
	src[stock+"passes/ui_opaque.renderpass"] = &fstest.MapFile{Data: []byte(oldPass)}
	src[stock+"pipelines/ui.shaderpipeline"] = &fstest.MapFile{Data: []byte("{}")}
	p := testEngineProject(t)
	pin, err := p.EngineConfig()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.configureEngine(EngineConfig{Mode: "embedded"}, true); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{runtimeFile, stock + "passes/ui_opaque.renderpass", stock + "pipelines/ui.shaderpipeline"} {
		data, err := os.ReadFile("../../" + path)
		if err != nil {
			t.Fatal(err)
		}
		src[path] = &fstest.MapFile{Data: data}
	}
	for _, cfg := range []EngineConfig{{Mode: "embedded"}, {Mode: "custom", Path: "kaiju"}} {
		if err := p.configureEngine(cfg, true); err != nil {
			t.Fatal(err)
		}
		if err := p.CheckEngineCompatibility(); err != nil {
			t.Fatalf("legacy pass should remain usable: %v", err)
		}
		for _, refresh := range []func() error{p.TryUpgrade, p.FileSystem().RefreshStock} {
			if err := refresh(); err == nil || !strings.Contains(err.Error(), cfg.Mode) || !strings.Contains(err.Error(), "ui_opaque.renderpass") {
				t.Fatalf("expected %s UI compatibility warning, got %v", cfg.Mode, err)
			}
		}
		if readProjectFile(t, p, pass) != oldPass || readProjectFile(t, p, pipeline) != "{}" ||
			readProjectFile(t, p, "kaiju/"+runtimeFile) != oldRuntime {
			t.Fatal("failed upgrade changed the UI pair or engine sources")
		}
	}

	// Creating a project with an older pin must fail before writing stock.
	var fresh Project
	dir := t.TempDir()
	err = fresh.InitializeWithEngine(dir, "", 1, pin)
	defer fresh.FileSystem().Close()
	if err == nil || !strings.Contains(err.Error(), pin.Version) || fresh.FileSystem().Exists(pass) {
		t.Fatalf("expected the old pin to be rejected before initialization, got %v", err)
	}

	// Managed upgrades must check the incoming SDK, not the old pin.
	if err := p.configureEngine(pin, true); err != nil {
		t.Fatal(err)
	}
	if err := p.TryUpgrade(); err != nil {
		t.Fatal(err)
	}
	if readProjectFile(t, p, pass) != string(src[stock+"passes/ui_opaque.renderpass"].Data) ||
		readProjectFile(t, p, pipeline) != string(src[stock+"pipelines/ui.shaderpipeline"].Data) {
		t.Fatal("managed upgrade did not refresh both UI assets")
	}
	if err := p.CheckEngineCompatibility(); err != nil {
		t.Fatal(err)
	}
	if err := p.configureEngine(pin, true); err != nil {
		t.Fatal(err)
	}
	for _, check := range []func() error{p.CheckEngineCompatibility, p.PackageDebug, func() error { return p.Package(nil) }} {
		if err := check(); err == nil || !strings.Contains(err.Error(), pin.Version) || !strings.Contains(err.Error(), "-upgradeproject=") {
			t.Fatalf("expected upgrade guidance after reverting the SDK, got %v", err)
		}
	}
}

func TestLightingRuntimeAndStockUpgrade(t *testing.T) {
	src := engineFixture(t)
	const runtimeFile = "rendering/material_program.go"
	const stock = "editor/editor_embedded_content/editor_content/renderer/shaders/"
	const depth = pfs.StockFolder + "/light_depth.shader"
	const previous = `{"LayoutGroups":[{"Layouts":[{"Binding":0,"Set":0}]}]}`
	src[runtimeFile] = &fstest.MapFile{Data: []byte("package rendering\nconst MaterialProgramVersion = 1\nconst MaterialLightingVersion = 2\n")}
	src[stock+"light_depth.shader"] = &fstest.MapFile{Data: []byte(previous)}
	p := testEngineProject(t)
	pin, err := p.EngineConfig()
	if err != nil {
		t.Fatal(err)
	}
	// Opening an old project must not replace the index used by its game.
	const index = pfs.DebugFolder + "/paths.json"
	if err := p.FileSystem().WriteFile(index, []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, check := range []func() error{p.CheckEngineCompatibility, p.PackageDebug, func() error { return p.Package(nil) }} {
		if err := check(); err == nil || !strings.Contains(err.Error(), pin.Version) || !strings.Contains(err.Error(), "-upgradeproject=") {
			t.Fatalf("expected upgrade guidance for old managed SDK, got %v", err)
		}
	}
	if readProjectFile(t, p, index) != "{}" {
		t.Fatal("old game's debug index was overwritten")
	}

	// An explicit SDK switch refreshes only the generated lighting assets.
	const module = "editor/editor_embedded_content/editor_content/renderer/spv/depth.vert.spv"
	const unrelated = "depth_pyramid.comp.spv"
	src["editor/editor_embedded_content/editor_content/renderer/spv/"+unrelated] = &fstest.MapFile{Data: []byte("unrelated")}
	for _, path := range []string{runtimeFile, stock + "light_depth.shader", stock + "pbr.shader", module} {
		data, err := os.ReadFile("../../" + path)
		if err != nil {
			t.Fatal(err)
		}
		src[path] = &fstest.MapFile{Data: data}
	}
	if err := p.configureEngine(EngineConfig{Mode: "managed"}, true); err != nil {
		t.Fatal(err)
	}
	if readProjectFile(t, p, depth) != string(src[stock+"light_depth.shader"].Data) ||
		readProjectFile(t, p, pfs.StockFolder+"/depth.vert.spv") != string(src[module].Data) ||
		p.FileSystem().Exists(pfs.StockFolder+"/"+unrelated) {
		t.Fatal("SDK change left old lighting shaders in the project")
	}
	if err := p.CheckEngineCompatibility(); err != nil {
		t.Fatal(err)
	}
	// A checkout can also change under an existing project without a switch.
	const pbr = pfs.StockFolder + "/pbr.shader"
	const oldPBR = `{"LayoutGroups":[{"Type":"Fragment","Layouts":[{"Binding":12,"Set":0},{"Binding":13,"Set":0},{"Binding":14,"Set":0}]}]}`
	if err := p.FileSystem().WriteFile(pbr, []byte(oldPBR), 0644); err != nil {
		t.Fatal(err)
	}
	if err := p.CheckEngineCompatibility(); err == nil || !strings.Contains(err.Error(), pbr) {
		t.Fatalf("accepted stock PBR without vertex probe binding: %v", err)
	}
	if err := p.FileSystem().WriteFile(depth, []byte(previous), 0644); err != nil {
		t.Fatal(err)
	}
	if err := p.CheckEngineCompatibility(); err == nil || !strings.Contains(err.Error(), depth) {
		t.Fatalf("accepted outdated stock shader: %v", err)
	}
	current, err := p.EngineConfig()
	if err != nil {
		t.Fatal(err)
	}
	var reopened Project
	if err := reopened.Open(p.fileSystem.Name()); err != nil {
		t.Fatal(err)
	}
	defer reopened.FileSystem().Close()
	if got, err := reopened.EngineConfig(); err != nil || got != current ||
		readProjectFile(t, &reopened, depth) != string(src[stock+"light_depth.shader"].Data) ||
		readProjectFile(t, &reopened, pbr) != string(src[stock+"pbr.shader"].Data) {
		t.Fatal("opening should repair stale lighting shaders without changing the SDK")
	}
	if err := p.FileSystem().WriteFile(depth, []byte(previous), 0644); err != nil {
		t.Fatal(err)
	}
	if err := p.TryUpgrade(); err != nil {
		t.Fatal(err)
	}
	if err := p.CheckEngineCompatibility(); err != nil {
		t.Fatal(err)
	}
	if err := p.PackageDebug(); err != nil {
		t.Fatal(err)
	}
	if readProjectFile(t, p, index) == "{}" {
		t.Fatal("upgrade did not unblock publishing the debug index")
	}
	// Re-selecting the older runtime must not silently change the requested pin.
	if err := p.configureEngine(pin, true); err != nil {
		t.Fatal(err)
	}
	if err := p.CheckEngineCompatibility(); err == nil || !strings.Contains(err.Error(), pin.Version) {
		t.Fatal(err)
	}
}

func TestLightingUpgradeProtectsUserOwnedRuntime(t *testing.T) {
	src := engineFixture(t)
	const runtimeFile = "rendering/material_program.go"
	const previous = "package rendering\nconst MaterialProgramVersion = 1\n"
	src[runtimeFile] = &fstest.MapFile{Data: []byte(previous)}
	p := testEngineProject(t)
	if err := p.configureEngine(EngineConfig{Mode: "embedded"}, true); err != nil {
		t.Fatal(err)
	}
	const stock = pfs.StockFolder + "/light_depth.shader"
	if err := p.FileSystem().WriteFile(stock, []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	src["editor/editor_embedded_content/editor_content/renderer/shaders/light_depth.shader"] = &fstest.MapFile{Data: []byte("current")}
	for _, cfg := range []EngineConfig{{Mode: "embedded"}, {Mode: "custom", Path: "kaiju"}} {
		if err := p.configureEngine(cfg, true); err != nil {
			t.Fatal(err)
		}
		if err := p.TryUpgrade(); err == nil || !strings.Contains(err.Error(), cfg.Mode) {
			t.Fatalf("expected %s runtime warning, got %v", cfg.Mode, err)
		}
		if got, err := p.EngineConfig(); err != nil || got != cfg ||
			readProjectFile(t, p, stock) != "{}" || readProjectFile(t, p, "kaiju/"+runtimeFile) != previous {
			t.Fatal("upgrade changed the selected engine, its sources or its stock shaders")
		}
	}
}

func TestLightingUpgradeLegacyEmbeddedOpen(t *testing.T) {
	src := engineFixture(t)
	const runtimeFile = "rendering/material_program.go"
	const stock = "editor/editor_embedded_content/editor_content/renderer/shaders/light_depth.shader"
	const depth = pfs.StockFolder + "/light_depth.shader"
	for _, path := range []string{runtimeFile, stock} {
		data, err := os.ReadFile("../../" + path)
		if err != nil {
			t.Fatal(err)
		}
		src[path] = &fstest.MapFile{Data: data}
	}
	src["editor/editor_embedded_content/editor_content/renderer/spv/depth.vert.spv"] = &fstest.MapFile{Data: []byte("module")}
	p := testEngineProject(t)
	if err := p.configureEngine(EngineConfig{Mode: "embedded"}, true); err != nil {
		t.Fatal(err)
	}
	if err := p.fileSystem.Remove(pfs.EngineConfigFile); err != nil {
		t.Fatal(err)
	}
	if err := p.fileSystem.WriteFile(depth, []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	var reopened Project
	if err := reopened.Open(p.fileSystem.Name()); err != nil {
		t.Fatal(err)
	}
	defer reopened.FileSystem().Close()
	if reopened.fileSystem.Exists(pfs.EngineConfigFile) || readProjectFile(t, &reopened, depth) != string(src[stock].Data) {
		t.Fatal("legacy open should repair generated shaders and retain the embedded layout")
	}
}

func TestEngineCompatibilityRequiresExplicitUpgrade(t *testing.T) {
	src := engineFixture(t)
	profile, err := os.ReadFile("../../rendering/lighting/profile.go")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate the last SDK before the addition of Profile.RayTracing.
	old := bytes.Replace(profile, []byte(`json:"rayTracing"`), []byte(`json:"-"`), 1)
	src["rendering/lighting/profile.go"] = &fstest.MapFile{Data: old}
	p := testEngineProject(t)
	pin, err := p.EngineConfig()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.fileSystem.WriteFile("src/game.go", []byte("package main\n// user code\n"), 0644); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{}
	for _, name := range []string{pfs.EngineConfigFile, pfs.ProjectConfigFile, "go.work", "src/game.go"} {
		before[name] = readProjectFile(t, p, name)
	}
	// Even without a saved profile, packaging writes the full default.
	err = p.CheckEngineCompatibility()
	for _, want := range []string{pin.Version, "lighting.json", "default.rayTracing", "-upgradeproject="} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected error containing %q, got %v", want, err)
		}
	}
	for name, old := range before {
		if readProjectFile(t, p, name) != old {
			t.Errorf("preflight rewrote %s", name)
		}
	}
	src["rendering/lighting/profile.go"].Data = profile
	if err := p.TryUpgrade(); err != nil {
		t.Fatal(err)
	}
	if err := p.CheckEngineCompatibility(); err != nil {
		t.Fatal(err)
	}
}

func TestEngineCompatibilityChecksEmittedNestedFields(t *testing.T) {
	src := engineFixture(t)
	for _, name := range []string{"profile.go", "post.go"} {
		f, err := os.ReadFile("../../rendering/lighting/" + name)
		if err != nil {
			t.Fatal(err)
		}
		src["rendering/lighting/"+name] = &fstest.MapFile{Data: f}
	}
	post := src["rendering/lighting/post.go"]
	post.Data = bytes.Replace(post.Data, []byte(`json:"lut,omitempty"`), []byte(`json:"-"`), 1)
	p := testEngineProject(t)
	if err := p.CheckEngineCompatibility(); err != nil {
		t.Fatal("unused LUT should not require an upgrade", err)
	}
	post.Data = bytes.Replace(post.Data, []byte(`json:"autoExposure"`), []byte(`json:"-"`), 1)
	if err := p.TryUpgrade(); err != nil {
		t.Fatal(err)
	}
	if err := p.CheckEngineCompatibility(); err == nil || !strings.Contains(err.Error(), "default.post.autoExposure") {
		t.Fatalf("missing nested field: %v", err)
	}
}

func TestDisplayRequiresCompatibleRuntime(t *testing.T) {
	src := engineFixture(t)
	p := testEngineProject(t)
	p.Settings.PreviewPresets = "Phone=9:16"
	if err := p.CheckEngineCompatibility(); err != nil {
		t.Fatal("preview-only presets should work with older runtimes", err)
	}
	p.Settings.Display.Aspect = "9:16"
	if err := p.CheckEngineCompatibility(); err == nil || !strings.Contains(err.Error(), "-upgradeproject=") {
		t.Fatal(err)
	}
	if err := p.configureEngine(EngineConfig{Mode: "embedded"}, true); err != nil {
		t.Fatal(err)
	}
	if err := p.CheckEngineCompatibility(); err == nil || !strings.Contains(err.Error(), "embedded engine") {
		t.Fatal(err)
	}
	src["engine/display/display.go"] = &fstest.MapFile{Data: []byte("package display")}
	if err := p.configureEngine(EngineConfig{Mode: "managed"}, true); err != nil {
		t.Fatal(err)
	}
	if err := p.CheckEngineCompatibility(); err != nil {
		t.Fatal(err)
	}
}

func TestPPURequiresCompatibleRuntime(t *testing.T) {
	src := engineFixture(t)
	p := testEngineProject(t)
	p.Settings.PixelsPerUnit = 100
	if err := p.CheckEngineCompatibility(); err != nil {
		t.Fatal(err)
	}
	p.Settings.PixelsPerUnit = 32
	if err := p.CheckEngineCompatibility(); err == nil || !strings.Contains(err.Error(), "pixels per unit") {
		t.Fatal(err)
	}
	src["engine/pixels.go"] = &fstest.MapFile{Data: []byte("package engine")}
	if err := p.configureEngine(EngineConfig{Mode: "managed"}, true); err != nil {
		t.Fatal(err)
	}
	if err := p.CheckEngineCompatibility(); err != nil {
		t.Fatal(err)
	}
}

func TestPixelCameraCompatibility(t *testing.T) {
	for _, enabled := range []string{"true", "false"} {
		binding := `{"RegistraionKey":"engine_entity_data_camera.CameraEntityData","Fields":{"PixelPerfect":` + enabled + `}}`
		for _, template := range []bool{true, false} {
			raw := `{"Entities":[{"Kids":[{"Data":[` + binding + `]}]}]}`
			if template {
				raw = `{"DataBinding":[` + binding + `]}`
			}
			if usesPixelCamera([]byte(raw), template) != (enabled == "true") {
				t.Fatal(raw)
			}
		}
	}
}
