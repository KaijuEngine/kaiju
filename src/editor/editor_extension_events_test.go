package editor

import (
	"errors"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_plugin"
)

func TestExtensionEventSubscriptions(t *testing.T) {
	ed := &Editor{mcpServer: &editorMCP{}, actions: editor_action.NewService()}
	ext := editor_plugin.LuaExtension{ID: "org.example.listener", Enabled: true, Source: `
		return kaiju.editor.tool{name="Listen", execute=function() end,
		    ui={events={"selectionChanged","actionExecuted","contentSaved"}},
		    onEvent=function(e) return {message=e.kind} end}`}
	var old extensionScan
	reload := func() {
		old = prepareExtensions(t.Context(), old, []editor_plugin.LuaExtension{ext}, nil)
		ed.applyExtensions(old)
	}
	reload()
	m := ed.stageView.Manager()
	active := ed.extensions.runtimes[ext.ID]
	if active == nil || m.OnEntitySelected.IsEmpty() || m.OnEntityDeselected.IsEmpty() || ed.Actions().OnExecuted.IsEmpty() || ed.events.OnContentChangesSaved.IsEmpty() {
		t.Fatal("missing callback")
	}
	valid := ext.Source
	ext.Source = strings.Replace(valid, "contentSaved", "unknown", 1)
	reload()
	if ed.extensions.runtimes[ext.ID] != active || active.ctx.Err() != nil {
		t.Fatal("invalid reload interrupted current callbacks")
	}
	ext.Source = valid + "\n"
	reload()
	if active.ctx.Err() == nil {
		t.Fatal("old callback lifetime survived reload")
	}
	ext.Enabled = false
	reload()
	if len(ed.extensions.runtimes) != 0 || !m.OnEntitySelected.IsEmpty() || !m.OnEntityDeselected.IsEmpty() || !ed.Actions().OnExecuted.IsEmpty() || !ed.events.OnContentChangesSaved.IsEmpty() {
		t.Fatal("disabled extension retained subscriptions")
	}
}

func TestExtensionPreferences(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{"APPDATA", "HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(name, base)
	}
	const id = "org.example.settings"
	for _, n := range []int64{2, 5} {
		if err := saveExtensionPreferences(id, "project", session.Args{"height": n, "grid": true}); err != nil {
			t.Fatal(err)
		}
	}
	for _, project := range []string{"", "other"} {
		if _, err := loadExtensionPreferences(id, project); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("settings shared across scopes", err)
		}
	}
	ed := &Editor{}
	ed.extensions.runtimes = map[string]*extensionRuntime{id: {project: "project"}}
	prefs := ed.extensionPreferences(id)
	prefs["grid"] = false
	if got := ed.extensionPreferences(id); got["height"] != float64(5) || got["grid"] != true {
		t.Fatalf("bad persisted preferences: %v", got)
	}
}

func TestMarkerExampleEvents(t *testing.T) {
	ext, err := editor_plugin.ReadLuaExtension("../../docs/examples/extensions/markers")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	p, err := session.PrepareExtension(ctx, ext.ID, ext.Source)
	if err != nil {
		t.Fatal(err)
	}
	offline := &automation.Offline{Current: &automation.Document{Name: "Private"}}
	s := automation.Session("editor", offline, automation.Permissions{})
	s.Tools = &session.Toolbox{}
	s.Tools.InstallExtension(p)
	run := func(e session.Args) session.Args {
		t.Helper()
		result, err := s.RunExtensionEvent(ctx, p, e)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if v := run(session.Args{"kind": "selectionChanged", "ids": []string{"a", "b"}}); v["message"] != "2 selected" {
		t.Fatal(v)
	}
	if v := run(session.Args{"kind": "draw"}); len(v["overlay"].([]any)) != 2 {
		t.Fatal(v)
	}
	saved := run(session.Args{"kind": "panel", "action": "save", "values": session.Args{"height": int64(4)}})
	run(session.Args{"kind": "viewport", "position": []any{1, 2, 3}, "preferences": saved["preferences"]})
	if len(offline.Current.Stage.Entities) != 1 {
		t.Fatal("missing marker")
	}
	if _, err := offline.Invoke(ctx, "history.undo", nil); err != nil || len(offline.Current.Stage.Entities) != 0 {
		t.Fatal("expected a single undoable edit", err)
	}
}
