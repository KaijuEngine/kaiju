package editor

import (
	"log/slog"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/scripting_workspace"
)

// Selecting a tool opens its call with editable defaults. No tool is run
// automatically, and re-registration updates the invocation in place.
func (ed *Editor) registerScriptTool(name, _ string) {
	ed.host.RunOnMainThread(func() {
		id := editor_action.ActionID("lua.tool." + name)
		if _, ok := ed.Actions().Registry().Definition(id); ok {
			return
		}
		err := ed.Actions().Register(editor_action.Definition{
			ID: id, Label: "Lua / " + name, Category: "Scripting", Visible: true,
			Description: "Open tool parameters in Scripting",
		}, func(editor_action.Context, editor_action.Request) editor_action.Result {
			ws, ok := ed.Workspace(scripting_workspace.ID)
			w, available := ws.(*scripting_workspace.Workspace)
			if !ok || !available {
				return editor_action.Failure("enable the Scripting workspace first")
			}
			for _, op := range ed.automationSession().Help("tools." + name) {
				if op.Name == "tools."+name {
					if err := ed.SelectWorkspace(scripting_workspace.ID); err != nil {
						return editor_action.Failure(err.Error())
					}
					w.LoadTool(op.Usage)
					return editor_action.Success("edit parameters and choose Run")
				}
			}
			return editor_action.Failure("tool unavailable")
		}, nil)
		if err != nil {
			slog.Error("Could not add script tool to palette", "error", err)
		}
	})
}
