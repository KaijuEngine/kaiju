package editor_plugin

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func localConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"APPDATA", "HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(name, dir)
	}
}

func TestProjectLuaApprovalAndIntegrity(t *testing.T) {
	localConfig(t)
	project := t.TempDir()
	source := writeFixture(t, t.TempDir(), "tool", testManifest)
	ctx := t.Context()
	ext, err := InstallProjectLua(ctx, project, source)
	if err != nil {
		t.Fatal(err)
	}
	if ext.Project != project || len(ext.Digest) != 64 || !ext.Enabled {
		t.Fatal(ext)
	}
	lock, err := os.ReadFile(filepath.Join(project, extensionLock))
	if err != nil || !strings.Contains(string(lock), ext.Digest) || strings.Contains(string(lock), source) {
		t.Fatalf("lock = %s, %v", lock, err)
	}
	global := LuaExtension{ID: ext.ID, Enabled: true, Source: "global"}
	other := LuaExtension{ID: "org.example.global", Enabled: true}
	check := func(enabled bool) LuaExtension {
		t.Helper()
		found, err := ProjectLuaExtensions(project, global, other)
		if err != nil || len(found) != 2 || found[0] != other || found[1].Project != project ||
			found[1].Enabled != enabled || (found[1].Source != "") != enabled {
			t.Fatalf("enabled=%v: %+v, %v", enabled, found, err)
		}
		return found[1]
	}
	check(true)
	// Another user who checks out the same project hasn't approved this revision.
	localConfig(t)
	disabled := check(false)
	if err := SetLuaEnabled(disabled, true); err != nil {
		t.Fatal(err)
	}
	check(true)
	if err := SetLuaEnabled(disabled, false); err != nil {
		t.Fatal(err)
	}
	check(false)
	if err := SetLuaEnabled(disabled, true); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(ext.Path, ext.Entry)
	if err := os.WriteFile(file, []byte(testTool+"\n-- changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	found, err := ProjectLuaExtensions(project, global, other)
	if err == nil || len(found) != 1 || found[0] != other {
		t.Fatalf("unverified installation fell back to global: %+v, %v", found, err)
	}
	if _, err := InstallProjectLua(ctx, project, source); err == nil {
		t.Fatal("overwrote local edits")
	}
	updated, err := InstallProjectLua(ctx, project, ext.Path)
	if err != nil || updated.Digest == ext.Digest {
		t.Fatal(updated, err)
	}
	check(true)
	if err := SetLuaEnabled(disabled, true); err != nil {
		t.Fatal(err)
	}
	check(false) // A checkbox from the old scan cannot approve changed code.
}

func TestProjectLuaGitHubRevision(t *testing.T) {
	localConfig(t)
	const repo = "https://github.com/org/stairs"
	const commit = "1234567890123456789012345678901234567890"
	const base = "https://raw.githubusercontent.com/org/stairs/" + commit + "/"
	files := mockGitHub{
		"https://api.github.com/repos/org/stairs/commits/main": commit,
		base + pluginConfigFile:                                testManifest,
		base + "main.lua":                                      testTool + "\n",
	}
	ext, err := fetchGitHubLua(t.Context(), &http.Client{Transport: files}, repo+"@main")
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	root, err := os.OpenRoot(project)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	installed, err := installProjectLua(root, ext)
	if err != nil {
		t.Fatal(err)
	}
	pins, err := readLock(root)
	if err != nil || pins[ext.ID].Repository != repo || pins[ext.ID].Commit != commit || pins[ext.ID].Version != "1.2.3" {
		t.Fatal(pins, err)
	}
	// A Windows checkout may have changed line endings.
	if err := os.WriteFile(filepath.Join(installed.Path, ext.Entry), []byte(testTool+"\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if found, err := ProjectLuaExtensions(project); err != nil || len(found) != 1 || !found[0].Enabled {
		t.Fatal(found, err)
	}
}

func TestProjectLuaInstallFailureAndLock(t *testing.T) {
	localConfig(t)
	project := t.TempDir()
	source := writeFixture(t, t.TempDir(), "tool", testManifest)
	if err := os.WriteFile(filepath.Join(source, "main.lua"), []byte("broken!"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallProjectLua(t.Context(), project, source); err == nil {
		t.Fatal("accepted malformed Lua")
	}
	if entries, err := os.ReadDir(project); err != nil || len(entries) != 0 {
		t.Fatalf("unexpected install side effects: %v %v", entries, err)
	}
	one := writeFixture(t, t.TempDir(), "one", testManifest)
	two := writeFixture(t, t.TempDir(), "two", strings.Replace(testManifest, "stairs", "two", 1))
	for _, dir := range []string{one, two} {
		if _, err := InstallProjectLua(t.Context(), project, dir); err != nil {
			t.Fatal(err)
		}
	}
	if entries, err := ProjectLuaExtensions(project); err != nil || len(entries) != 2 {
		t.Fatalf("missing pin: %v %v", entries, err)
	}
	lock := filepath.Join(project, extensionLock)
	if err := os.WriteFile(lock, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallProjectLua(t.Context(), project, one); err == nil {
		t.Fatal("silently replaced a broken lock")
	}
	if data, err := os.ReadFile(lock); err != nil || string(data) != "{" {
		t.Fatal("modified broken lock")
	}
}

func TestReadLuaExtensionIncludesDisabled(t *testing.T) {
	root := t.TempDir()
	tool := writeFixture(t, root, "disabled", testManifest)
	if err := SetLuaEnabled(LuaExtension{Path: tool}, false); err != nil {
		t.Fatal(err)
	}
	if ext, err := ReadLuaExtension(tool); err != nil || ext.Source != testTool {
		t.Fatal(ext, err)
	}
	for _, path := range []string{root, writeFixture(t, root, "native", `{"Name":"test"}`)} {
		if _, err := ReadLuaExtension(path); err == nil {
			t.Fatal("accepted absent or native manifest")
		}
	}
}
