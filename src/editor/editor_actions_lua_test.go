package editor

import (
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
)

func TestRunLuaScriptAction(t *testing.T) {
	db, err := assets.NewFileDatabase(filepath.Join("editor_embedded_content", "editor_content"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ed := &Editor{host: engine.NewHost("lua test", nil, db), actions: editor_action.NewService()}
	projectRoot, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer projectRoot.Close()
	ed.ProjectFileSystem().Root = projectRoot
	register := func(def editor_action.Definition, handler editor_action.Handler, canRun editor_action.CanRunFunc) {
		if err := ed.actions.Register(def, handler, canRun); err != nil {
			t.Fatal(err)
		}
	}
	registerLuaActions(ed, register)
	register(editor_action.Definition{ID: "test.echo", Label: "Echo", Visible: true},
		func(ctx editor_action.Context, req editor_action.Request) editor_action.Result {
			if req.Source != editor_action.SourceLua {
				t.Errorf("unexpected action source %q", req.Source)
			}
			return editor_action.Success("echoed")
		}, nil)
	const script = `
assert(_VERSION == "Lua 5.5")
assert(type(breakpoint) == "table" and type(create_obj) == "function")
assert(actions.list("echo"):find("test.echo", 1, true))
assert(actions.can_run("test.echo"))
local ok, reason = actions.can_run("test.missing")
assert(not ok and #reason > 0)
assert(actions.run("test.echo"):find("echoed", 1, true))
`
	if err := projectRoot.WriteFile("action.lua", []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range []luaRunScriptArgs{{Script: script}, {Path: "action.lua"}} {
		result := ed.actions.Run(editor_action.Request{ID: ActionLuaRunScript, Params: &args})
		if !result.OK {
			t.Fatal(result.Error)
		}
	}
}
