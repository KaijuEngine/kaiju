package editor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_plugin"
)

func TestLuaExtensionLifecycle(t *testing.T) {
	ed := &Editor{mcpServer: &editorMCP{}, actions: editor_action.NewService()}
	const id = "org.example.tools"
	const key = id + ".Blocks"
	const source = `return kaiju.editor.tool{name="Blocks", execute=function() return 3 end}`
	ext := editor_plugin.LuaExtension{ID: id, Enabled: true, Path: "tools", Source: source}
	action := extensionCommand(id)
	ed.settings.ActionBindings = []editor_action.ActionBinding{{Action: action, Enabled: true, Chord: editor_action.KeyChord{Keys: []int{4}}}}
	var previous extensionScan
	reload := func(entries ...editor_plugin.LuaExtension) {
		previous = prepareExtensions(t.Context(), previous, entries, nil)
		ed.applyExtensions(previous)
	}
	check := func(name string, enabled bool) {
		t.Helper()
		_, exists := ed.LookupScriptTool(name)
		_, command := ed.Actions().Registry().Definition(action)
		if exists != enabled || command != enabled || (len(ed.actionBindings()) > 0) != enabled {
			t.Fatalf("tool %q: enabled=%v, registered=%v, palette=%v, bindings=%v", name, enabled, exists, command, ed.actionBindings())
		}
	}
	reload(ext)
	check(key, true)
	old := ed.extensions.active[id]
	reload(ext)
	if old == nil || old != ed.extensions.active[id] {
		t.Fatal("unchanged extension was reloaded")
	}
	ext.Source = "bad syntax!"
	reload(ext)
	check(key, true)
	if ed.extensions.problem == "" || old != ed.extensions.active[id] {
		t.Fatal("invalid update replaced working tool")
	}
	ext.Source = strings.Replace(source, "Blocks", "Renamed", 1)
	reload(ext)
	check(id+".Renamed", true)
	if _, ok := ed.LookupScriptTool(key); ok || ed.extensions.problem != "" || len(ed.Actions().Definitions()) != 1 {
		t.Fatal("rename did not clean up old registration")
	}
	ext.Enabled = false
	reload(ext)
	check(id+".Renamed", false)
	ext.Enabled = true
	reload(ext)
	check(id+".Renamed", true)
	reload()
	check(id+".Renamed", false)
}

// Exercise the documented two-file extension through a real stage transaction.
func TestStairsExtensionPreviewAndUndo(t *testing.T) {
	root := filepath.Join("..", "..", "docs", "examples", "extensions", "stairs")
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	var ext editor_plugin.LuaExtension
	if err := json.Unmarshal(read("plugin.json"), &ext); err != nil {
		t.Fatal(err)
	}
	ext.Source, ext.Enabled = string(read(ext.Entry)), true
	ed := &Editor{mcpServer: &editorMCP{}, actions: editor_action.NewService()}
	offline := &automation.Offline{Current: &automation.Document{Name: "Test"}}
	s := automation.Session("headless", offline, automation.Permissions{})
	s.Tools = &ed.mcpServer.tools
	handler := s.Handler()
	ed.applyExtensions(prepareExtensions(t.Context(), extensionScan{}, []editor_plugin.LuaExtension{ext}, nil))
	info, ok := ed.LookupScriptTool("org.kaiju.stairs.Create Stairs")
	if !ok {
		t.Fatalf("missing tool: %s", ed.extensions.problem)
	}
	run := func(script string, count int) {
		t.Helper()
		raw, _ := json.Marshal(map[string]string{"script": script})
		if _, err := handler(t.Context(), "execute", raw); err != nil {
			t.Fatal(err)
		}
		if got := len(offline.Current.Stage.Entities); got != count {
			t.Fatalf("after %q: %d entities, want %d", script, got, count)
		}
	}
	run("kaiju.history.preview('stairs')\n"+info.Example, 0)
	run("kaiju.history.accept('stairs')", 8)
	run("kaiju.history.undo()", 0)
	run("kaiju.history.redo()", 8)
}
