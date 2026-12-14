package stage_workspace

import (
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace"
)

type extensionSelectionEditor struct {
	editor_workspace.WorkspaceEditorInterface
	actions *editor_action.Service
}

func (e *extensionSelectionEditor) Actions() *editor_action.Service { return e.actions }
func (e *extensionSelectionEditor) LuaExtensionTools() []session.ToolInfo {
	return []session.ToolInfo{
		{ID: "org.a", Label: "Align", UI: session.ExtensionUI{ContextMenu: true}},
		{ID: "org.b", Label: "Align", UI: session.ExtensionUI{ContextMenu: true}},
		{ID: "org.c", Label: "Align", UI: session.ExtensionUI{Inspector: true}},
	}
}

func TestExtensionContextMenuResolvesCurrentOwner(t *testing.T) {
	actions := editor_action.NewService()
	w := StageWorkspace{ed: &extensionSelectionEditor{actions: actions}}
	options := w.appendExtensionOptions(nil)
	if len(options) != 2 {
		t.Fatalf("expected two context actions, got %d", len(options))
	}
	var calls []editor_action.Request
	for _, id := range []editor_action.ActionID{"lua.extension.org.a", "lua.extension.org.b"} {
		err := actions.Register(editor_action.Definition{ID: id, Label: "Align"},
			func(_ editor_action.Context, request editor_action.Request) editor_action.Result {
				calls = append(calls, request)
				return editor_action.Success("")
			}, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	options[0].Call()
	actions.Unregister("lua.extension.org.a")
	options[0].Call()
	options[1].Call()
	if len(calls) != 2 || calls[0].ID != "lua.extension.org.a" ||
		calls[1].ID != "lua.extension.org.b" || calls[1].Source != editor_action.SourceMenu {
		t.Fatalf("wrong extension requests: %v", calls)
	}
}
