package editor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"testing/synctest"
	"time"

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
	save("default.json", `{"timeoutSeconds":600}`)
	if plan, err := loadPlaytest(root, "default"); err != nil || plan.TimeoutSeconds != 600 {
		t.Fatal(plan, err)
	}
	for _, data := range []string{`{"width":0}`, `{"timeoutSeconds":0}`, `{"timeoutSeconds":601}`, `{"typo":1}`, `{"fixedHz":-1}`, "null", "{} true"} {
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
	for _, seconds := range []int{0, 180, 601} {
		r := ed.actions.CanRun(editor_action.Request{ID: ActionEditorRunPlaytest, Source: editor_action.SourceMCP, Params: buildActionArgs{TimeoutSeconds: &seconds}})
		if r.OK != (seconds == 180) || r.OK && r.Data["timeoutSeconds"] != seconds {
			t.Fatal(seconds, r)
		}
	}
	for _, source := range []editor_action.Source{editor_action.SourceMenu, editor_action.SourceMCP, editor_action.SourcePalette} {
		r := ed.actions.CanRun(editor_action.Request{ID: ActionEditorRunPlaytest, Source: source})
		if !r.OK || r.Data["timeoutSeconds"] != 30 || r.Data["profile"] != "test" || r.Data["stage"] != "saved" || r.Data["aiDriver"] != true || r.Data["startPaused"] != true || ed.buildJobs.active() {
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

func TestAutomationGameAllowsTeardownAfterQuit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		game := &automationGame{cmd: &exec.Cmd{Process: &os.Process{}}, exit: make(chan error, 1)}
		game.Handler = func(ctx context.Context, name string, args json.RawMessage) (mcp.Result, error) {
			if name != "execute" || !strings.Contains(string(args), "game.quit") {
				t.Fatal(name, string(args))
			}
			time.Sleep(time.Second)
			go func() {
				time.Sleep(4 * time.Second)
				game.exit <- nil
			}()
			return mcp.Result{}, ctx.Err()
		}
		if err := game.Close(); err != nil {
			t.Fatal(err)
		}
	})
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
