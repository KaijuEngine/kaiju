package editor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_overlay/build_dialog"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
)

func TestBuildJobPreflight(t *testing.T) {
	ed := &Editor{mcpServer: &editorMCP{}, actions: editor_action.NewService()}
	registerBuildActions(ed, ed.mustRegisterAction)
	ed.project.Settings.EntryPointStage = "entry"
	ed.settings.MCP.APIKey = "test-key"
	ed.history.Initialize(8)
	req := editor_action.Request{ID: ActionEditorBuildAndRun, Source: editor_action.SourceMCP}
	check := func(want string) editor_action.Result {
		t.Helper()
		r := ed.actions.CanRun(req)
		if r.OK != (want == "") || !strings.Contains(r.Error, want) {
			t.Fatalf("request %+v: got %+v, want %q", req, r, want)
		}
		return r
	}
	check("write lock")
	ed.mcpServer.unlock = func() {}
	if data := check("").Data; data["stage"] != "entry" || data["mode"] != "debug" || data["willSave"] != false {
		t.Fatal(data)
	}
	req.Params = map[string]any{"mode": "invalid"}
	check("mode")
	req.Params = map[string]any{"mode": "release", "aiDriver": true}
	check("debug")
	req.Params = map[string]any{"startPaused": true}
	check("aiDriver")
	req.ID, req.Params = ActionEditorBuildRelease, nil
	if data := check("").Data; data["play"] != false || data["mode"] != "release" {
		t.Fatal(data)
	}
	req.ID = ActionEditorBuildWeb
	if data := check("").Data; data["play"] != false || data["mode"] != "release" {
		t.Fatal(data)
	}
	if access, ok := actionAccess(ActionEditorBuildWeb); !ok || !access.Build || !access.Save || access.Launch {
		t.Fatal(access)
	}
	req.ID = ActionEditorRunCurrentStage
	check("save a stage")
	ed.history.Add(&memento.HistoryTransaction{})
	check("save the new stage")
	if err := ed.saveStage(""); err == nil || !ed.history.HasPendingChanges() || !ed.stageView.Manager().IsNew() {
		t.Fatal("a failed stage save must leave edits pending")
	}
	sm := ed.stageView.Manager()
	if err := sm.SetStageId("Alternate", ed.Cache()); err != nil {
		t.Fatal(err)
	}
	req.Params = map[string]any{"aiDriver": true, "startPaused": true}
	if data := check("").Data; data["stage"] != sm.StageId() || data["willSave"] != true || data["startPaused"] != true || data["aiDriver"] != true {
		t.Fatal(data)
	}
	if !ed.history.HasPendingChanges() || ed.buildJobs.active() {
		t.Fatal("preflight should neither save nor start work")
	}
	ed.history.BeginTransaction()
	check("operation")
	ed.history.CancelTransaction()
	ed.buildJobs.publish(buildJob{ID: "work", State: "building"})
	check("in progress")
}

func TestIOSBuildActions(t *testing.T) {
	ed := &Editor{mcpServer: &editorMCP{unlock: func() {}}}
	ed.history.Initialize(8)
	ed.project.Settings.EntryPointStage = "entry"
	ed.settings.BuildTools.IOSDevice = "Test iPad"
	for id, action := range map[editor_action.ActionID]build_dialog.Action{
		ActionEditorBuild:        build_dialog.Build,
		ActionEditorBuildAndOpen: build_dialog.Open,
		ActionEditorBuildAndRun:  build_dialog.Run,
	} {
		access, ok := actionAccess(id)
		if !ok || !access.Build || !access.Save || access.Launch != (action != build_dialog.Build) {
			t.Fatal(id, access)
		}
		req := editor_action.Request{ID: id, Source: editor_action.SourceMCP, Params: buildActionArgs{Platform: "ios", Mode: "release"}}
		job, err := ed.planBuild(req)
		if runtime.GOOS != "darwin" {
			if err == nil || !strings.Contains(err.Error(), "macOS") {
				t.Fatal(id, err)
			}
			continue
		}
		if err != nil || job.dialog.Action != action || job.dialog.Platform != "ios" || job.tools.IOSDevice != "Test iPad" || job.Play != (action == build_dialog.Run) {
			t.Fatal(id, job, err)
		}
	}
}

func TestDialogBuildResults(t *testing.T) {
	ed := &Editor{}
	dir := t.TempDir()
	job := buildJob{ID: "plain", dialog: build_dialog.Request{Platform: runtime.GOOS, Mode: "debug", Action: build_dialog.Build}}
	ed.completeBuild(job, dir, nil)
	if got, _ := ed.buildJobs.lookup(job.ID); got.State != "succeeded" || got.outputFolder != "" {
		t.Fatalf("plain build performed a follow-up: %+v", got)
	}
	job.ID, job.dialog.Action = "broken", build_dialog.Open
	ed.completeBuild(job, dir, errors.New("compile failed"))
	if got, _ := ed.buildJobs.lookup(job.ID); got.State != "failed" || got.outputFolder != "" || got.Error != "compile failed" {
		t.Fatalf("compile error should skip folder opening: %+v", got)
	}
	ed.buildJobs.finish(buildJob{ID: "cancel"}, errSaveCancelled)
	if got, _ := ed.buildJobs.lookup("cancel"); !got.cancelled || ed.buildJobs.active() {
		t.Fatal(got)
	}
}

func TestDialogRetriesOnlyLatestOutput(t *testing.T) {
	ed := &Editor{mcpServer: &editorMCP{unlock: func() {}}}
	ed.history.Initialize(8)
	ed.project.Settings.EntryPointStage = "entry"
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	ed.ProjectFileSystem().Root = root
	req := build_dialog.Request{Platform: runtime.GOOS, Mode: "debug", Action: build_dialog.Run}
	job := buildJob{ID: "launch", Play: true, dialog: req, Executable: filepath.Join(dir, "missing"), outputFolder: dir}
	ed.buildJobs.finish(job, errors.New("launch failed"))
	req.RetryID = job.ID
	id, err := ed.submitBuild(req)
	if err != nil || id == "" || id == job.ID {
		t.Fatal(id, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for ed.buildJobs.active() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	got, _ := ed.buildJobs.lookup(id)
	if got.State != "failed" || got.outputFolder != dir || got.Executable != job.Executable || got.Error == "" {
		t.Fatalf("expected launch failure without rebuilding: %+v", got)
	}
	if _, err = ed.submitBuild(req); err == nil {
		t.Fatal("allowed stale retry")
	}
}

func TestRunStageProgress(t *testing.T) {
	var jobs buildJobs
	check := func(want string) {
		t.Helper()
		if got := jobs.runStageProgress(); got != want {
			t.Fatalf("Run stage progress = %q, want %q", got, want)
		}
	}
	check("")
	job := buildJob{ID: "menu", action: ActionEditorBuildAndRun, currentStage: true, State: "saving", WillSave: true}
	jobs.publish(job)
	check("Saving...")
	jobs.finish(job, errSaveCancelled)
	check("")

	job.ID, job.action, job.WillSave = "shortcut", ActionEditorRunCurrentStage, false
	jobs.publish(job)
	check("Building...")
	job.State = "building"
	jobs.publish(job)
	check("Building...")
	job.State = "launching"
	jobs.publish(job)
	check("Launching...")
	jobs.finish(job, nil)
	check("")

	job.ID, job.State = "retry", "building"
	jobs.publish(job)
	check("Building...")
	jobs.finish(job, errors.New("compile failed"))
	check("")
	jobs.publish(buildJob{ID: "other", action: ActionEditorBuildAndRun, State: "building"})
	check("")
	jobs.publish(buildJob{ID: "test", action: ActionEditorRunPlaytest, currentStage: true, State: "building"})
	check("")
}

func TestBuildJobProgressAndRetention(t *testing.T) {
	var jobs buildJobs
	job := buildJob{ID: "first", State: "building"}
	jobs.publish(job)
	job.State = "launching"
	jobs.publish(job)
	if got, ok := jobs.lookup(job.ID); !ok || got.State != "launching" || !jobs.active() {
		t.Fatal(got)
	}
	jobs.finish(job, errors.New("failed to start"))
	if got, ok := jobs.lookup(job.ID); !ok || got.State != "failed" || got.Error != "failed to start" || jobs.active() {
		t.Fatal(got)
	}
	for i := 0; i < 32; i++ {
		jobs.finish(buildJob{ID: fmt.Sprint(i), Revision: "rev", Executable: "path"}, nil)
	}
	if _, ok := jobs.lookup("first"); ok {
		t.Fatal("expired job remained accessible")
	}
	if got, ok := jobs.lookup("31"); !ok || got.State != "succeeded" || got.Revision != "rev" || got.Executable != "path" {
		t.Fatal(got)
	}
}

type buildJobAdapter struct{ automation.Adapter }

func (buildJobAdapter) Invoke(_ context.Context, name string, args automation.Args) (any, error) {
	switch name {
	case "actions.run":
		return editor_action.Result{OK: true, Data: map[string]any{"jobId": "123"}}, nil
	case "actions.status":
		return buildJob{ID: args["id"].(string), State: "succeeded", Port: 1338}, nil
	}
	return nil, errors.New("unexpected invocation")
}

func TestBuildJobLuaAndInspect(t *testing.T) {
	h := automation.Session("editor", buildJobAdapter{}, automation.Permissions{Save: true, Build: true, Launch: true}).Handler()
	for _, tc := range []struct{ tool, raw, want string }{
		{"execute", `{"script":"actions.run('editor.buildAndRun',{aiDriver=true})"}`, `"jobId":"123"`},
		{"inspect", `{"query":"actions.status","params":{"id":"123"}}`, `"id":"123"`},
		{"execute", `{"script":"local s=actions.status('123'); assert(s.id=='123' and s.state=='succeeded'); return s.port"}`, "1338"},
	} {
		r, err := h(t.Context(), tc.tool, json.RawMessage(tc.raw))
		data, _ := json.Marshal(r.Data)
		if err != nil || !bytes.Contains(data, []byte(tc.want)) {
			t.Fatalf("%s: %s, %v", tc.raw, data, err)
		}
	}
}

func TestBuildJobAttachment(t *testing.T) {
	const key = "editor-key"
	t.Setenv("KAIJU_MCP_TOKEN", key)
	token := gameJobToken(key, "one")
	if token == key || token == gameJobToken(key, "two") {
		t.Fatal("expected an independent credential per job")
	}
	srv := httptest.NewServer(mcp.HTTPHandler(token, func(_ context.Context, _ string, _ json.RawMessage) (mcp.Result, error) {
		return mcp.Result{Data: map[string]any{"frame": 17}}, nil
	}))
	defer srv.Close()
	port := strconv.Itoa(srv.Listener.Addr().(*net.TCPAddr).Port)
	for _, args := range [][]string{{"game.state", "--job", "one", "--attach"}, {"game.state", "--job", "one", "--port", port}} {
		if err := runAutomationCLI("inspect", args, nil, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "--job requires") {
			t.Fatalf("accepted incomplete game attachment %v: %v", args, err)
		}
	}
	for _, job := range []string{"one", "two", ""} {
		var out bytes.Buffer
		err := runAutomationCLI("inspect", []string{"game.state", "--attach", "--port", port, "--job", job}, nil, &out)
		if job == "one" {
			if err != nil || !strings.Contains(out.String(), `"frame":17`) {
				t.Fatalf("attachment failed: %s, %v", out.String(), err)
			}
		} else if err == nil {
			t.Fatalf("accepted wrong credentials for job %q", job)
		}
		if strings.Contains(out.String(), key) || strings.Contains(out.String(), token) {
			t.Fatal("credentials leaked into output")
		}
	}
}

func TestLocalizedBuildPreflight(t *testing.T) {
	m, err := loadEditorMessages(os.DirFS(".."), "", "fr-CA")
	if err != nil {
		t.Fatal(err)
	}
	ed := &Editor{host: &engine.Host{Messages: m}}
	ed.history.Initialize(8)
	req := editor_action.Request{ID: ActionEditorBuild, Source: editor_action.SourceMenu}
	if _, err := ed.planBuild(req); err == nil || !strings.Contains(err.Error(), "verrou") {
		t.Fatalf("expected French feedback, got %v", err)
	}
	req.Source = editor_action.SourceMCP
	if _, err := ed.planBuild(req); err == nil || err.Error() != "open a project with the editor write lock first" {
		t.Fatalf("automation error must remain stable, got %v", err)
	}
	if got := buildFailureMessage(m, "stage changed before building"); !strings.Contains(got, "scène") {
		t.Fatalf("expected French build failure, got %q", got)
	}
	const native = "build/tool: error 123 {name}"
	if got := buildFailureMessage(m, native); got != native {
		t.Fatalf("toolchain output changed to %q", got)
	}
}
