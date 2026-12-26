package editor

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/automation"
)

func TestProjectDiscoveryCLI(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"Content", "database"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, source string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("database/project.json", `{"Name":"Bank","EditorVersion":0.001,"ArchiveEncryptionKey":"private-archive-key"}`)
	write("engine.json", `{"mode":"managed","version":"fixture-pin"}`)
	call := func(command, input string) map[string]any {
		t.Helper()
		var out bytes.Buffer
		if err := runAutomationCLI(command, []string{input, "--project", root}, nil, &out); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "private-") {
			t.Fatalf("unexpected private field: %s", out.String())
		}
		var result map[string]any
		if err := json.Unmarshal(out.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	raw := call("inspect", "session")
	if nightly, ok := raw["nightly"].(map[string]any); !ok || nightly["enabled"] != false || len(nightly) != 3 {
		t.Fatalf("unexpected source-build diagnostics: %v", raw["nightly"])
	}
	project := raw["project"].(map[string]any)
	if project["renderer"] != "vulkan" {
		t.Fatal(project)
	}
	if project["root"] != root || project["name"] != "Bank" || project["editorVersion"] != .001 || raw["editorVersion"] != EditorVersion || raw["apiVersion"] != float64(1) || raw["stage"] == nil || raw["permissions"].(map[string]any)["save"] != false || raw["sdk"].(map[string]any)["version"] != "fixture-pin" {
		t.Fatal(raw)
	}
	write("engine.json", `{"mode":"custom","path":"private-engine-path"}`)
	write("database/project.json", `{"Name":"Bank","Renderer":"d3d12","ArchiveEncryptionKey":"private-archive-key"}`)
	script := call("eval", "return kaiju.session()")["value"].(map[string]any)
	if script["project"].(map[string]any)["renderer"] != "d3d12" {
		t.Fatal(script)
	}
	if script["project"].(map[string]any)["root"] != nil || script["sdk"].(map[string]any)["mode"] != "custom" {
		t.Fatal(script)
	}
	write("engine.json", `{`)
	if r := call("inspect", "session"); r["sdk"].(map[string]any)["mode"] != "unknown" {
		t.Fatal(r)
	}
}

func TestSessionBeforeProjectOpen(t *testing.T) {
	ed := &Editor{}
	info := identity(ed.ProjectFileSystem(), projectIdentity{}, automation.Permissions{}, true)
	if info["project"] != nil || info["editorVersion"] != EditorVersion {
		t.Fatal(info)
	}
}
