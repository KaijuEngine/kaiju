package project_file_system

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func sdkFixture(t *testing.T) fstest.MapFS {
	t.Helper()
	t.Setenv("KAIJU_SDK_ROOT", filepath.Join(t.TempDir(), "shared SDKs"))
	original := EngineFS
	t.Cleanup(func() { EngineFS = original })
	src := fstest.MapFS{
		"go.mod":           {Data: []byte("module kaijuengine.com\n")},
		"engine/entity.go": {Data: []byte("package engine")},
	}
	EngineFS.EngineFileSystemInterface = src
	return src
}

func TestManagedSDKRuntimeExport(t *testing.T) {
	src := sdkFixture(t)
	included := []string{
		"vfx/campfire.vfx", "vfx/effect.schema.json", "vfx/library/helix-conduit.vfx", "vfx/textures/flame_turbulent.png",
		"go.mod", "engine/entity.go", "build/raw_game.go", "main.go", "main.std.go", "main.darwin.go", "main.android.go",
		"platform/dynlib/pthread_linux.go", "platform/dynlib/threads_linux_arm64.s", "platform/dynlib/abi_darwin_amd64.s",
		"platform/windowing/android.h", "automation/session/api.lua", "file_templates/entity_data_file_template.go.txt",
	}
	excluded := []string{"build/title.go", "build/generator.go", "main.ed.go", "main.ed.dbg.go", "main.test.go",
		"editor_plugin_registry.go", "editor/editor.go", "kaijuengine.com.exe", "kaijuengine.com", "go.work", "go.work.sum", ".git/config"}
	for _, name := range append(included, excluded...) {
		if src[name] == nil {
			src[name] = &fstest.MapFile{Data: []byte(name)}
		}
	}
	root, version, err := ManagedSDK("")
	if err != nil {
		t.Fatal(err)
	}
	if version == "" || root != filepath.Join(os.Getenv("KAIJU_SDK_ROOT"), version) {
		t.Fatalf("unexpected managed SDK %q at %q", version, root)
	}
	for _, name := range included {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(data) != string(src[name].Data) {
			t.Fatalf("runtime file %s: got %q, err %v", name, data, err)
		}
	}
	for _, name := range excluded {
		if _, err := os.Stat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected SDK file %s: %v", name, err)
		}
	}
	src["editor/editor.go"].Data = []byte("editor-only change")
	if other, pin, err := ManagedSDK(""); err != nil || other != root || pin != version {
		t.Fatalf("editor-only change invalidated cache: %q %q %v", other, pin, err)
	}
}

func TestManagedSDKConcurrentInstallation(t *testing.T) {
	sdkFixture(t)
	results := make(chan error, 4)
	for range cap(results) {
		go func() {
			_, _, err := ManagedSDK("")
			results <- err
		}()
	}
	for range cap(results) {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	entries, err := os.ReadDir(os.Getenv("KAIJU_SDK_ROOT"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected a single installation without temporary files: %v, %v", entries, err)
	}
}

func TestSDKFailedInstallLeavesNoPartialTree(t *testing.T) {
	base := t.TempDir()
	files := []sdkFile{{"go.mod", []byte("module kaijuengine.com")}, {"../outside.go", nil}}
	if err := installSDK(filepath.Join(base, KaijuSrcFolder), files); err == nil {
		t.Fatal("accepted file outside the SDK")
	}
	if entries, err := os.ReadDir(base); err != nil || len(entries) != 0 {
		t.Fatalf("incomplete SDK left behind: %v, %v", entries, err)
	}
}

func TestManagedSDKPinnedResolution(t *testing.T) {
	src := sdkFixture(t)
	root, version, err := ManagedSDK("")
	if err != nil {
		t.Fatal(err)
	}
	original := src["engine/entity.go"].Data
	src["engine/entity.go"].Data = []byte("new runtime")
	if other, next, err := ManagedSDK(""); err != nil || other == root || next == version {
		t.Fatalf("runtime change did not produce a new SDK: %q %q %v", other, next, err)
	}
	EngineFS = EngineFileSystem{}
	if existing, pin, err := ManagedSDK(version); err != nil || existing != root || pin != version {
		t.Fatalf("offline pin lookup failed: %q %q %v", existing, pin, err)
	}
	EngineFS.EngineFileSystemInterface = src
	t.Setenv("KAIJU_SDK_ROOT", t.TempDir())
	if _, _, err := ManagedSDK(version); err == nil {
		t.Fatal("silently upgraded missing pin to this editor's version")
	}
	src["engine/entity.go"].Data = original
	restored, pin, err := ManagedSDK(version)
	if err != nil || pin != version || restored == root {
		t.Fatalf("failed to restore pin: %q %q %v", restored, pin, err)
	}
	if err := os.WriteFile(filepath.Join(restored, "engine/entity.go"), []byte("local change"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, requested := range []string{version, "", "../elsewhere"} {
		if _, _, err := ManagedSDK(requested); err == nil {
			t.Fatalf("accepted modified SDK or invalid pin %q", requested)
		}
	}
}

func TestEmbedSDKDoesNotOverwrite(t *testing.T) {
	sdkFixture(t)
	sdk, version, err := ManagedSDK("")
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	if err := EmbedSDK(project, sdk); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(project, KaijuSrcFolder, "engine/entity.go")
	if err := os.WriteFile(path, []byte("project fork"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := EmbedSDK(project, sdk); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected destination conflict, got %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "project fork" {
		t.Fatalf("embedded modifications lost: %q, %v", data, err)
	}
	if _, _, err := ManagedSDK(version); err != nil {
		t.Fatalf("embedded edit changed the managed SDK: %v", err)
	}
}
