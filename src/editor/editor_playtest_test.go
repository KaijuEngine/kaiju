package editor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_action"
)

func TestPlaytestProfile(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.Mkdir("Playtest", 0700); err != nil {
		t.Fatal(err)
	}
	save := func(file, data string) {
		t.Helper()
		if err := root.WriteFile("Playtest/"+file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	save("heist.lua", "return true")
	p, err := loadPlaytest(root, "")
	if err != nil || p.name != "heist" || p.Width != 1280 || p.Stage != "current" {
		t.Fatal(p, err)
	}
	if err := root.Mkdir("database", 0700); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("database/project.json", []byte("{\"Display\":{\"Aspect\":\"4:3\",\"Locked\":true},\"PreviewPresets\":\"Phone=9:20\"}"), 0600); err != nil {
		t.Fatal(err)
	}
	p, err = loadPlaytest(root, "heist")
	if err != nil || p.Width != 1280 || p.Height != 960 || p.devicePreview {
		t.Fatal(p, err)
	}
	save("heist.json", "{\"preset\":\"Phone\"}")
	p, err = loadPlaytest(root, "heist")
	if err != nil || p.Width != 576 || p.Height != 1280 || !p.devicePreview {
		t.Fatal(p, err)
	}
	save("other.lua", "return false")
	if _, err := loadPlaytest(root, ""); err == nil {
		t.Fatal("ambiguous routes")
	}
	save("default.lua", "assert(true)")
	save("default.json", `{"width":960,"stage":"entry","fixedHz":60,"params":{"level":1}}`)
	p, err = loadPlaytest(root, "")
	if err != nil || p.name != "default" || p.Width != 960 || p.Height != 720 || p.FixedHz != 60 || p.Stage != "entry" {
		t.Fatal(p, err)
	}
	for _, name := range []string{"../heist", "heist.lua", "unknown", "C:/file"} {
		if _, err := loadPlaytest(root, name); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	for _, data := range []string{`{"width":0}`, `{"timeoutSeconds":45}`, `{"typo":1}`, `{"fixedHz":-1}`, "null", "{} true"} {
		save("default.json", data)
		if _, err := loadPlaytest(root, "default"); err == nil {
			t.Errorf("accepted %q", data)
		}
	}
}
func TestPlaytestActionPermissions(t *testing.T) {
	ed := &Editor{mcpServer: &editorMCP{unlock: func() {}}, actions: editor_action.NewService()}
	ed.settings.MCP.AllowSave = true
	ed.settings.MCP.AllowBuild = true
	ed.settings.MCP.AllowLaunch = true
	registerBuildActions(ed, ed.mustRegisterAction)
	ed.project.Settings.EntryPointStage = "saved"
	ed.history.Initialize(8)
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	ed.ProjectFileSystem().Root = root
	if err := root.Mkdir("Playtest", 0700); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("Playtest/test.lua", []byte("return true"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("Playtest/test.json", []byte(`{"stage":"entry"}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, source := range []editor_action.Source{editor_action.SourceMenu, editor_action.SourceMCP, editor_action.SourcePalette} {
		r := ed.actions.CanRun(editor_action.Request{ID: ActionEditorRunPlaytest, Source: source})
		if !r.OK || r.Data["profile"] != "test" || r.Data["stage"] != "saved" || r.Data["aiDriver"] != true || r.Data["startPaused"] != true || ed.buildJobs.active() {
			t.Fatal(r)
		}
	}
	live := &liveAdapter{ed: ed}
	for _, want := range []string{"launch", "build", "save", ""} {
		err := live.authorize(ActionEditorRunPlaytest)
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Fatalf("grant %s: %v", want, err)
		}
		switch want {
		case "launch":
			live.permissions.Launch = true
		case "build":
			live.permissions.Build = true
		case "save":
			live.permissions.Save = true
		}
	}
}

func TestPlaytestFailureKeepsFrame(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	plan := playtestPlan{script: "error('caught')", TimeoutSeconds: 1, Width: 960, Height: 720}
	n := 0
	call := func(_ context.Context, tool string, args json.RawMessage) (mcp.Result, error) {
		n++
		switch n {
		case 1:
			if tool != "execute" || !strings.Contains(string(args), "width=960") {
				t.Fatal(string(args))
			}
		case 2:
			if strings.Contains(string(args), `"params":null`) {
				t.Fatal("optional parameters must be omitted")
			}
			return mcp.Result{}, errors.New("caught")
		case 3:
			if tool != "capture" {
				t.Fatal(tool)
			}
			return mcp.Result{PNG: []byte("frame")}, nil
		}
		return mcp.Result{Data: session.Args{}}, nil
	}
	if _, err := plan.execute(call, root, &playtestArtifacts{}); err == nil || !strings.Contains(err.Error(), "caught") {
		t.Fatal(err)
	}
	if raw, err := root.ReadFile("final.png"); err != nil || string(raw) != "frame" {
		t.Fatal(err)
	}
}
