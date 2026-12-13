package editor

import (
	"fmt"
	"strings"
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/engine/ui/markup/document"
)

func TestExtensionPanelLifecycle(t *testing.T) {
	const id = "org.example.panel"
	const tab = "lua." + id
	stage := &workspaceActionTestWorkspace{id: "stage", name: "Stage"}
	ed := &Editor{
		actions:          editor_action.NewService(),
		activeWorkspaces: map[string]editor_workspace.Workspace{"stage": stage},
		workspaceOrder:   []string{"stage"},
	}
	ed.settings.Workspaces = []editor_settings.WorkspaceConfig{{ID: tab, Enabled: false}, {ID: "stage", Enabled: true}}
	ed.extensions.active = make(map[string]*session.PreparedExtension)
	load := func(title string) {
		const source = `return kaiju.editor.tool{
			name="Row",execute=function() end,onEvent=function(e) end,
			ui={workspace=%q,html=[[<button onclick="run">Run</button>]]}
		}`
		p, err := session.PrepareExtension(t.Context(), id, fmt.Sprintf(source, title))
		if err != nil {
			t.Fatal(err)
		}
		ed.extensions.active[id] = p
		ed.refreshExtensionPanels()
	}
	load("Original")
	if _, ok := ed.Workspace(tab); ok {
		t.Fatal("disabled workspace activated")
	}
	if _, ok := editor_workspace_registry.Get(tab); ok {
		t.Fatal("Lua workspace leaked to global registry")
	}
	panel, ok := ed.RegisteredWorkspace(tab)
	if !ok || panel.DisplayName() != "Original" {
		t.Fatal("missing workspace in settings")
	}
	ed.settings.Workspaces[0].Enabled = true
	ed.reconcileWorkspaces()
	if ed.workspaceOrder[0] != tab {
		t.Fatal("lost configured tab order")
	}
	load("Updated")
	if w, ok := ed.Workspace(tab); !ok || w != panel || w.DisplayName() != "Updated" {
		t.Fatal("workspace failed to reload in place")
	}
	cmd := openWorkspaceActionID(tab)
	if def, ok := ed.Actions().Registry().Definition(cmd); !ok || !strings.Contains(def.Label, "Updated") {
		t.Fatal("workspace action failed to reload")
	}
	ed.workspaceState, ed.currentWorkspace = tab, panel
	delete(ed.extensions.active, id)
	ed.refreshExtensionPanels()
	if _, ok := ed.Actions().Registry().Definition(cmd); ok || ed.currentWorkspace != stage || !stage.opened || len(ed.workspaceOrder) != 1 {
		t.Fatal("unload failed to unregister the action or restore Stage")
	}
}

func TestExtensionPanelDocument(t *testing.T) {
	panel, err := session.ParseExtensionPanel(`<input type="text" id="name"/><button onclick="apply">Apply</button>`, `#name { width: 75%; }`)
	if err != nil {
		t.Fatal(err)
	}
	source, err := document.TransformHTML(fmt.Sprintf(panelDocument, panel.CSS, panel.HTML), nil)
	if err != nil || strings.Contains(source, "%!") || !strings.Contains(source, "width: 75%") {
		t.Fatalf("panel template: %q, %v", source, err)
	}
	root := document.NewHTML(source)
	buttons := root.FindElementsByTag("button")
	if len(buttons) != 1 || buttons[0].Attribute("onclick") != "apply" {
		t.Fatal("missing panel button")
	}
}
