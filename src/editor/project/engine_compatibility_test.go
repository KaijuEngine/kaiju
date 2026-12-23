package project

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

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
