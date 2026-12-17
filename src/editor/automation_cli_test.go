package editor

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/project"
)

func TestOfflineAutomationGuide(t *testing.T) {
	t.Chdir(t.TempDir())
	var out bytes.Buffer
	if err := runAutomationCLI("guide", nil, nil, &out); err != nil || out.String() != project.AgentGuide() {
		t.Fatalf("offline guide unavailable: %v", err)
	}
	out.Reset()
	if err := runAutomationCLI("help", []string{"stage"}, nil, &out); err != nil || !json.Valid(out.Bytes()) {
		t.Fatalf("offline API search failed: %s %v", out.String(), err)
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Fatalf("unexpected files from discovery: %v %v", entries, err)
	}
}

func TestValidateCLI(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, dir := range []string{"database", "Content"} {
		if err := root.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := root.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("database/project.json", "{}")
	var out bytes.Buffer
	args := []string{"--project", root.Name()}
	if err := runAutomationCLI("validate", args, nil, &out); err != nil || !strings.Contains(out.String(), `"valid":true`) {
		t.Fatal(err, out.String())
	}
	write("Content/.kaiju.json", `{"id":"content","files":{"Road.material":{"id":"road"}}}`)
	write("Content/Road.material", `{"Shader":"pbr.shader"}`)
	out.Reset()
	if err := runAutomationCLI("validate", args, nil, &out); err == nil || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), "material.noGraph") {
		t.Fatal(err, out.String())
	}
	if err := runAutomationCLI("validate", append(args, "--launch"), nil, &out); err == nil {
		t.Fatal("validation launched a game")
	}
}

func TestAutomationCLI(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"database", "Content"} {
		if err := os.Mkdir(filepath.Join(root, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "database", "project.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	call := func(cmd string, args ...string) (string, error) {
		t.Helper()
		var out bytes.Buffer
		err := runAutomationCLI(cmd, append(args, "--project", root), nil, &out)
		if err == nil && !json.Valid(out.Bytes()) {
			t.Fatalf("expected JSON: %s", out.String())
		}
		return out.String(), err
	}
	// Run the actual onboarding example so it cannot drift away from the API.
	_, exampleCode, found := strings.Cut(project.AgentGuide(), "```lua")
	script, _, closed := strings.Cut(exampleCode, "```")
	if !found || !closed {
		t.Fatal("missing Lua example in project guide")
	}
	if out, err := call("eval", script); err != nil || !strings.Contains(out, `"count":1`) {
		t.Fatal(out, err)
	}
	if out, err := call("eval", "return kaiju.params().id", "--params", `{"id":"Pilot"}`); err != nil || !strings.Contains(out, `"value":"Pilot"`) {
		t.Fatal(out, err)
	}
	if out, err := call("inspect", "components.list", "--params", `{"query":"Camera*"}`); err != nil || !strings.Contains(out, `"name":"CameraEntityData"`) {
		t.Fatal(out, err)
	}
	if out, err := call("run", filepath.Join("..", "..", "docs", "examples", "automation", "components.lua")); err != nil || !strings.Contains(out, `"name":"FOV"`) {
		t.Fatal(out, err)
	}
	if _, err := call("eval", `kaiju.vfx.create{recipe="builtin/campfire"};kaiju.vfx.save{path="Content/Fire.vfx"}`, "--allow-save"); err != nil {
		t.Fatal(err)
	}
	if out, err := call("render", "--effect", "Content/Fire.vfx", "--time", "0.5", "--out", filepath.Join(root, "fire.png")); err != nil || !strings.Contains(out, `"time":0.5`) {
		t.Fatal(out, err)
	}
	if out, err := call("inspect", "vfx.inspect", "--params", `{"path":"Content/Fire.vfx","layer":"Smoke"}`); err != nil || !strings.Contains(out, `"name":"Smoke"`) {
		t.Fatal(out, err)
	}
	if _, err := call("eval", "kaiju.stage.current():save()"); err == nil || !strings.Contains(err.Error(), "permission") {
		t.Fatal(err)
	}
	example := filepath.Join("..", "..", "docs", "examples", "automation", "courtyard.lua")
	if _, err := call("run", filepath.Join(root, "missing.lua"), "--launch"); !os.IsNotExist(err) {
		t.Fatalf("check script before launch: %v", err)
	}
	if _, err := call("run", example); err != nil {
		t.Fatal(err)
	}
	if out, err := call("inspect"); err != nil || !strings.Contains(out, `"count":0`) {
		t.Fatal(out, err)
	}
	for range 2 {
		if _, err := call("run", example, "--allow-save"); err != nil {
			t.Fatal(err)
		}
		if out, err := call("inspect", "stage.summary", "--stage", "Courtyard"); err != nil || !strings.Contains(out, `"count":15`) {
			t.Fatal(out, err)
		}
	}
	if out, err := call("inspect", "stage.get", "--params", `{"id":"Foundation"}`); err != nil || !strings.Contains(out, `"name":"Foundation"`) {
		t.Fatal(out, err)
	}
	if os.Getenv("KAIJU_TEST_VULKAN") == "1" {
		img := filepath.Join(root, "test.png")
		if _, err := call("eval", "kaiju.render.capture{width=192,height=128}", "--out", img); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(img)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != 192 || cfg.Height != 128 {
			t.Fatal(cfg, err)
		}
	}
}
func TestAutomationGrants(t *testing.T) {
	ed := &Editor{}
	l := &liveAdapter{ed: ed, permissions: automation.Permissions{Save: true, Build: true, Launch: true}}
	if err := l.authorize(ActionStageSpawnCube); err != nil {
		t.Fatal(err)
	}
	if l.authorize(ActionEditorSaveStage) == nil || l.authorize(ActionVFXSave) == nil {
		t.Fatal("save without permission")
	}
	ed.settings.MCP.AllowSave = true
	if err := l.authorize(ActionVFXSave); err != nil {
		t.Fatal(err)
	}
	if l.authorize(ActionEditorBuild) == nil {
		t.Fatal("build without permission")
	}
	ed.settings.MCP.AllowBuild = true
	if l.authorize(ActionEditorBuildAndRun) == nil {
		t.Fatal("launch without permission")
	}
	ed.settings.MCP.AllowLaunch = true
	if err := l.authorize(ActionEditorBuildAndRun); err != nil {
		t.Fatal(err)
	}
	if l.authorize("stage.unregistered") == nil {
		t.Fatal("unlisted action")
	}
}

func TestUIRenderCLI(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"database", "Content"} {
		if err := os.Mkdir(filepath.Join(root, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "database", "project.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	const setup = `kaiju.ui.create{path="Content/Menu.kui",source=[[<kui version="1"><prop name="title" type="string"/><body key="root">{title}</body></kui>]]}
		kaiju.ui.save{data={title="Menu"}}`
	var out bytes.Buffer
	if err := runAutomationCLI("eval", []string{setup, "--project", root, "--allow-save"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	// Stop at preflight, before needing a Vulkan device. The last case must
	// successfully resolve the project ID, compile, and bind the --params data.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--target", "geometry"}, "--ui requires"},
		{[]string{"--scenario", "Normal", "--width", "320"}, "owns its view"},
		{[]string{"--image", "diff"}, "--scenario requires"},
		{[]string{"--scenario", "Unknown", "--image", "actual"}, "unknown UI scenario"},
		{[]string{"--dpr", "0"}, "--dpr requires"},
		{[]string{"--params", "[]"}, "JSON object"},
		{[]string{"--params", `{"title":"Shop"}`, "--width", "321", "--height", "128", "--time", "0.25", "--dpr", "1.25"}, "whole pixels"},
	} {
		args := []string{"--project", root, "--ui", "Content/Menu.kui", "--out", filepath.Join(root, "menu.png")}
		if err := runAutomationCLI("render", append(args, tc.args...), nil, &out); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("expected %q for %v, got %v", tc.want, tc.args, err)
		}
	}
}
