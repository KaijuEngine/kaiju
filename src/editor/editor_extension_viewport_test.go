package editor

import (
	"strings"
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_action"
)

func TestViewportCommandLifetime(t *testing.T) {
	const id = "org.test.viewport"
	ed := &Editor{actions: editor_action.NewService()}
	ed.extensions.active = map[string]*session.PreparedExtension{}
	workspace := "scripting"
	ed.actions.SetContextProvider(func() editor_action.Context { return editor_action.Context{CurrentWorkspace: workspace} })
	const source = `return kaiju.editor.tool{name="Place",ui={viewport=true}, execute=function()end, onEvent=function()end}`
	install := func(label string) {
		t.Helper()
		p, err := session.PrepareExtension(t.Context(), id, strings.Replace(source, "Place", label, 1))
		if err != nil {
			t.Fatal(err)
		}
		ed.extensions.active[id] = p
		ed.refreshExtensionViewportTools()
	}
	install("Place")
	cmd := editor_action.Request{ID: viewportCommand(id)}
	if ed.actions.CanRun(cmd).OK {
		t.Fatal("viewport command enabled outside Stage")
	}
	workspace = "stage"
	if !ed.actions.CanRun(cmd).OK {
		t.Fatal("viewport command disabled in Stage")
	}
	install("Move")
	ed.refreshExtensionViewportTools()
	if defs := ed.actions.Definitions(); len(defs) != 1 || defs[0].Label != "Viewport / Move" {
		t.Fatalf("stale or duplicate commands on reload: %v", defs)
	}
	delete(ed.extensions.active, id)
	ed.refreshExtensionViewportTools()
	if ed.actions.CanRun(cmd).OK || len(ed.actions.Definitions()) != 0 {
		t.Fatal("command outlived extension")
	}
}
