package editor_plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/automation"
)

// Run the generated test through the same sandbox and transaction as the CLI.
func runScaffoldTest(t *testing.T, ext LuaExtension) *automation.Document {
	t.Helper()
	loaded, err := ReadLuaExtension(ext.Path)
	if err != nil || loaded != ext {
		t.Fatalf("scaffold does not match installed files: %+v, %v", loaded, err)
	}
	p, err := session.PrepareExtension(t.Context(), loaded.ID, loaded.Source)
	if err != nil {
		t.Fatal(err)
	}
	offline := &automation.Offline{Current: &automation.Document{Name: "Test"}}
	s := automation.Session("headless", offline, automation.Permissions{})
	s.Tools = &session.Toolbox{}
	s.Tools.InstallExtension(p)
	script, err := os.ReadFile(filepath.Join(ext.Path, "tests", "smoke.lua"))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(session.Args{"script": string(script)})
	if _, err := s.Handler()(t.Context(), "execute", raw); err != nil {
		t.Fatal(err)
	}
	return offline.Current
}

func TestScaffoldLuaExtension(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tools", "my-blocks")
	ext, err := ScaffoldLuaExtension(t.Context(), dir, "", "", "")
	if err != nil || ext.ID != "local.my-blocks" || ext.Name != "My Blocks" {
		t.Fatalf("starter: %+v, %v", ext, err)
	}
	for _, name := range []string{"kaiju.d.lua", "kaiju-api.md", "kaiju-api.json"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || len(data) == 0 {
			t.Fatalf("missing API file %s: %v", name, err)
		}
	}
	if _, err := ScaffoldLuaExtension(t.Context(), dir, "example.replacement", "Replace", ""); err == nil {
		t.Fatal("overwrote starter")
	}
	if doc := runScaffoldTest(t, ext); len(doc.Stage.Entities) != 3 {
		t.Fatal("starter did not generate three entities")
	}
}

func TestSaveLuaRecording(t *testing.T) {
	dir := t.TempDir()
	const body = `local stage = kaiju.stage.current()
stage:create("cube", {name = "First Block", position = vec3(1, 2, 3)})`
	ext, err := saveLuaRecording(t.Context(), dir, "My Recording", body)
	if err != nil || ext.ID != "local.my-recording" || !strings.Contains(ext.Source, body) {
		t.Fatalf("recording: %+v, %v", ext, err)
	}
	doc := runScaffoldTest(t, ext)
	if len(doc.Stage.Entities) != 1 || doc.Stage.Entities[0].Name != "First Block" {
		t.Fatalf("recording lost entity: %+v", doc.Stage)
	}
	// Detect ID conflicts even if a developer has renamed the directory.
	if err := os.Rename(ext.Path, filepath.Join(dir, "renamed")); err != nil {
		t.Fatal(err)
	}
	if _, err := saveLuaRecording(t.Context(), dir, "my_recording", body); err == nil {
		t.Fatal("duplicate extension ID accepted")
	}
}

func TestScaffoldRejectsBrokenRecording(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ name, script string }{
		{"", "return 1"},
		{"../escaped", "return 1"},
		{"Empty", "   "},
		{"Syntax", "local ="},
		{"Too big", strings.Repeat(" ", maxLuaFile) + "return 1"},
	} {
		if _, err := saveLuaRecording(t.Context(), dir, tc.name, tc.script); err == nil {
			t.Errorf("accepted invalid recording %q", tc.name)
		}
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("unexpected files after rejected recordings: %v, %v", files, err)
	}
}
