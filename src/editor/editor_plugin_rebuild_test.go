package editor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/internal/pluginrestart"
	"kaijuengine.com/engine"
)

func TestPluginRestartPermissions(t *testing.T) {
	ed := &Editor{}
	ed.initializeActions()
	cfg := &ed.settings.MCP
	cfg.Enabled, cfg.AllowBuild, cfg.AllowLaunch = true, true, true
	l := liveAdapter{ed: ed, permissions: automation.Permissions{Build: true, Launch: true}}
	check := func(grant string) {
		t.Helper()
		err := l.authorize(ActionEditorRebuildPlugins)
		if grant == "" && err != nil || grant != "" && (err == nil || !strings.Contains(err.Error(), grant)) {
			t.Fatalf("expected %q, got %v", grant, err)
		}
	}
	check("pluginRebuild")
	cfg.AllowPluginRebuild = true
	check("pluginRebuild")
	l.permissions.PluginRebuild = true
	check("")
	cfg.AllowBuild = false
	check("build")
	cfg.AllowBuild = true
	cfg.AllowLaunch = false
	check("launch")
	cfg.AllowLaunch = true
	cfg.AllowPluginRebuild = false
	check("pluginRebuild")
	if ed.actions.CanRun(editor_action.Request{ID: ActionEditorRebuildPlugins, Source: editor_action.SourceLua}).OK {
		t.Fatal("allowed a Lua source")
	}
}

func TestPluginRestartBlockedOnUnsavedWork(t *testing.T) {
	background := &closeTestWorkspace{workspaceActionTestWorkspace{"art", "Art", false}, []editor_workspace.PendingChange{{Name: "Sky"}}}
	ed := Editor{host: &engine.Host{}, mcpServer: &editorMCP{unlock: func() {}}, projectSelected: true,
		currentWorkspace: &workspaceActionTestWorkspace{"plugin", "Probe", true},
		workspaceOrder:   []string{"art"}, initializedWorkspaces: map[string]struct{}{"art": {}},
		activeWorkspaces: map[string]editor_workspace.Workspace{"art": background}}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	ed.ProjectFileSystem().Root = root
	cfg := &ed.settings.MCP
	cfg.Enabled, cfg.AllowBuild, cfg.AllowLaunch, cfg.AllowPluginRebuild = true, true, true, true
	ed.history.Initialize(4)
	req := editor_action.Request{ID: ActionEditorRebuildPlugins, Source: editor_action.SourceMCP}
	check := func(want string) {
		t.Helper()
		r := ed.canRebuildPlugins(editor_action.Context{}, req)
		if r.OK != (want == "") || !strings.Contains(r.Error, want) {
			t.Fatalf("want %q, got %+v", want, r)
		}
	}
	check("Art — Sky")
	background.changes = nil
	if err := ed.checkPluginRestart(); err != nil {
		t.Fatal(err)
	}
	ed.buildJobs.publish(buildJob{State: "building", ID: "plugin-A"})
	check("in progress")
	background.changes = []editor_workspace.PendingChange{{Name: "Late edit"}}
	if err := ed.checkPluginRestart(); err == nil || !strings.Contains(err.Error(), "Late edit") {
		t.Fatal(err)
	}
	if ed.host.Closing {
		t.Fatal("editor closed with pending work")
	}
}

func TestPluginRestartProxy(t *testing.T) {
	for _, test := range []struct {
		tool, raw string
		retry     bool
	}{
		{"inspect", `{"query":"actions.status","params":{"id":"plugin-ABC2"}}`, true},
		{"execute", `{"script":"return actions.status('plugin-ABC2')"}`, true},
		{"execute", `{"script":"actions.run('editor.rebuildPlugins',{})"}`, false},
		{"execute", `{"script":"actions.status('plugin-ABC2'); actions.run('editor.rebuildPlugins',{})"}`, false},
		{"inspect", `{"query":"actions.status","params":{"id":"other"}}`, false},
		{"inspect", `{"query":"session"}`, false},
	} {
		calls := 0
		h := resumePluginStatus(func(_ context.Context, tool string, args json.RawMessage) (mcp.Result, error) {
			calls++
			if calls == 1 {
				return mcp.Result{}, io.EOF
			}
			return mcp.Result{Data: "resumed"}, nil
		})
		res, err := h(t.Context(), test.tool, json.RawMessage(test.raw))
		if test.retry && (err != nil || calls != 2 || res.Data != "resumed") || !test.retry && (calls != 1 || err != io.EOF) {
			t.Fatalf("%s: calls=%d err=%v", test.raw, calls, err)
		}
	}
	denied := errors.New("access denied")
	h := resumePluginStatus(func(context.Context, string, json.RawMessage) (mcp.Result, error) { return mcp.Result{}, denied })
	if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"actions.status","params":{"id":"plugin-ABC2"}}`)); err != denied {
		t.Fatal(err)
	}
}

func TestPluginRestartStatus(t *testing.T) {
	trial := pluginTrial{Request: pluginrestart.Request{ID: "plugin-ABC", Workspace: "art"}}
	if j := trial.job(); j.ID != "plugin-ABC" || j.State != "restarting" || j.action != ActionEditorRebuildPlugins || j.PID != os.Getpid() {
		t.Fatal(j)
	}
	trial.Failure = "startup crashed"
	if j := trial.job(); j.State != "recovering" || j.Error != trial.Failure {
		t.Fatal(j)
	}
}
