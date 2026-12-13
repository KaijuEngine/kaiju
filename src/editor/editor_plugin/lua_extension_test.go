package editor_plugin

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/automation/session"
)

const testManifest = `{
	"type":"lua","apiVersion":1,"id":"org.example.stairs",
	"name":"Stairs","version":"1.2.3","entry":"main.lua"
}`

const testTool = `return kaiju.editor.tool{name="Steps", execute=function() end}`

func writeFixture(t *testing.T, root, dir, manifest string) string {
	t.Helper()
	path := filepath.Join(root, dir)
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, pluginConfigFile), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "main.lua"), []byte(testTool), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLuaDiscoveryAndPersistentToggle(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "native", `{"PackageName":"native","Version":0.1}`)
	if _, err := loadPluginConfig(dir, "native"); err != nil {
		t.Fatal(err)
	}
	path := writeFixture(t, dir, "local", testManifest)
	writeFixture(t, dir, luaStaging+"temp", testManifest)
	if _, err := loadPluginConfig(dir, "local"); err == nil {
		t.Fatal("Lua config accepted as native")
	}
	read := func(enabled bool) LuaExtension {
		t.Helper()
		exts, _, err := scanLuaExtensions(dir, nil)
		if err != nil || len(exts) != 1 || exts[0].Path != path || exts[0].Enabled != enabled {
			t.Fatalf("scan = %+v, %v", exts, err)
		}
		return exts[0]
	}
	ext := read(true)
	if ext.Source != testTool || ext.Version != "1.2.3" {
		t.Fatal(ext)
	}
	for _, enabled := range []bool{false, false, true, true, false} {
		if err := SetLuaEnabled(ext, enabled); err != nil {
			t.Fatal(err)
		}
		read(enabled)
	}
	if err := os.Remove(filepath.Join(path, "main.lua")); err != nil {
		t.Fatal(err)
	}
	read(false)
	if data, err := os.ReadFile(filepath.Join(path, pluginConfigFile)); err != nil || string(data) != testManifest {
		t.Fatal("toggling changed the original manifest")
	}
}

func TestLuaScanIsolatesErrors(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "healthy", strings.Replace(testManifest, "stairs", "other", 1))
	writeFixture(t, dir, "a", testManifest)
	writeFixture(t, dir, "b", testManifest)
	writeFixture(t, dir, "bad", "{")
	exts, _, err := scanLuaExtensions(dir, nil)
	if err == nil || !strings.Contains(err.Error(), "duplicate") || !strings.Contains(err.Error(), "bad") ||
		len(exts) != 1 || exts[0].ID != "org.example.other" {
		t.Fatalf("scan = %+v, %v", exts, err)
	}
}

func TestLuaScanRecoversOnlyBrokenFiles(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, "a", testManifest)
	previous, _, err := scanLuaExtensions(dir, nil)
	if err != nil || len(previous) != 1 {
		t.Fatal(previous, err)
	}
	manifest := filepath.Join(path, pluginConfigFile)
	write := func(text string) {
		if err := os.WriteFile(manifest, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("{")
	found, _, err := scanLuaExtensions(dir, previous)
	if err == nil || len(found) != 1 || found[0] != previous[0] {
		t.Fatal("lost last working manifest")
	}
	if err := SetLuaEnabled(previous[0], false); err != nil {
		t.Fatal(err)
	}
	found, _, err = scanLuaExtensions(dir, previous)
	if err == nil || len(found) != 1 || found[0].Enabled {
		t.Fatal("retained a disabled extension")
	}
	write(testManifest)
	writeFixture(t, dir, "b", testManifest)
	found, _, err = scanLuaExtensions(dir, previous)
	if err == nil || len(found) != 0 {
		t.Fatal("duplicate extension survived reload")
	}
	write(`{"PackageName":"native"}`)
	writeFixture(t, dir, "broken", "{")
	found, _, err = scanLuaExtensions(dir, previous)
	if err == nil || len(found) != 1 || found[0].Path == path {
		t.Fatal("unrelated error retained stale extension")
	}
}

func TestLuaManifestValidation(t *testing.T) {
	for _, invalid := range []string{"../outside.lua", "scripts/file.lua", "C:/tool.lua", "program.exe", "tool.lua?ref=1", "main.lua:other.lua"} {
		if _, err := parseLuaManifest([]byte(strings.Replace(testManifest, "main.lua", invalid, 1))); err == nil {
			t.Errorf("accepted entry %s", invalid)
		}
	}
	for _, invalid := range []string{
		strings.Replace(testManifest, "org.example.stairs", "../stairs", 1),
		strings.Replace(testManifest, `"apiVersion":1`, `"apiVersion":2`, 1),
		strings.Replace(testManifest, `"lua"`, `"go"`, 1),
	} {
		if _, err := parseLuaManifest([]byte(invalid)); err == nil {
			t.Errorf("accepted invalid manifest %s", invalid)
		}
	}
}

type mockGitHub map[string]string

func (files mockGitHub) RoundTrip(r *http.Request) (*http.Response, error) {
	body, ok := files[r.URL.String()]
	if !ok {
		return nil, errors.New("unexpected GitHub request " + r.URL.String())
	}
	if r.URL.Host == "api.github.com" && r.Header.Get("Accept") != "application/vnd.github.sha" {
		return nil, errors.New("missing GitHub SHA header")
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestInstallGitHubLua(t *testing.T) {
	dir := t.TempDir()
	const repo = "https://github.com/org/stairs"
	const commit = "1234567890123456789012345678901234567890"
	const raw = "https://raw.githubusercontent.com/org/stairs/" + commit + "/"
	files := mockGitHub{
		"https://api.github.com/repos/org/stairs/commits/HEAD": commit,
		"https://api.github.com/repos/org/stairs/commits/v1.2": commit,
		raw + pluginConfigFile:                                 testManifest,
	}
	install := func(link string) error {
		return installGitHubLua(t.Context(), &http.Client{Transport: files}, dir, link, func(id, source string) error {
			_, err := session.PrepareExtension(t.Context(), id, source)
			return err
		})
	}
	for _, source := range []string{"invalid!", strings.Repeat(" ", maxLuaFile+1)} {
		files[raw+"main.lua"] = source
		if err := install(repo); err == nil {
			t.Fatal("accepted invalid or oversized tool")
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
			t.Fatalf("failed install left files: %v, %v", entries, err)
		}
	}
	files[raw+"main.lua"] = testTool
	// A developer's existing directory is never the installation target.
	reserved := filepath.Join(dir, "lua_org.example.stairs")
	if err := os.Mkdir(reserved, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := install(repo); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("install over local directory = %v", err)
	}
	if err := os.Remove(reserved); err != nil {
		t.Fatal(err)
	}
	if err := install(repo + ".git@v1.2"); err != nil {
		t.Fatal(err)
	}
	if err := install(repo); err == nil || !strings.Contains(err.Error(), "already installed") {
		t.Fatalf("duplicate install = %v", err)
	}
	exts, _, err := scanLuaExtensions(dir, nil)
	if err != nil || len(exts) != 1 || exts[0].Commit != commit || exts[0].Repository != repo || exts[0].Source != testTool {
		t.Fatalf("installed extensions = %+v, %v", exts, err)
	}
}

func TestMalformedNativeModule(t *testing.T) {
	for _, input := range []string{"", "single", "-flag/path", "github.com/../stairs", "github.com/KaijuEngine/kaiju"} {
		if _, err := AddPluginFromGit(input); err == nil {
			t.Errorf("accepted invalid native plugin %q", input)
		}
	}
}
