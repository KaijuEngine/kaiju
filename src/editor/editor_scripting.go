package editor

import (
	"log/slog"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/scripting_workspace"
)

func (ed *Editor) LookupScriptTool(name string) (session.ToolInfo, bool) {
	return ed.mcpServer.tools.Lookup(name)
}

// Select a tool without executing it. Re-read its schema at invocation time
// so re-registering a session tool updates the form in place.
func (ed *Editor) registerScriptTool(name, _ string) {
	ed.host.RunOnMainThread(func() {
		id := editor_action.ActionID("lua.tool." + name)
		if _, ok := ed.Actions().Registry().Definition(id); ok {
			return
		}
		err := ed.addToolCommand(id, name, name, "Open tool parameters in Scripting")
		if err != nil {
			slog.Error("Could not add script tool to palette", "error", err)
		}
	})
}

func (ed *Editor) addToolCommand(id editor_action.ActionID, name, label, description string) error {
	return ed.Actions().Register(editor_action.Definition{
		ID: id, Label: "Lua / " + label, Category: "Scripting", Visible: true,
		Description: description,
	}, func(editor_action.Context, editor_action.Request) editor_action.Result {
		ws, _ := ed.Workspace(scripting_workspace.ID)
		w, ok := ws.(*scripting_workspace.Workspace)
		if !ok {
			return editor_action.Failure("enable the Scripting workspace first")
		}
		if w.Busy() {
			return editor_action.Failure("finish the current script or recording first")
		}
		info, ok := ed.LookupScriptTool(name)
		if !ok {
			return editor_action.Failure("tool unavailable")
		}
		if err := ed.SelectWorkspace(scripting_workspace.ID); err != nil {
			return editor_action.Failure(err.Error())
		}
		w.LoadToolForm(info)
		return editor_action.Success("edit parameters and choose Run or Preview")
	}, nil)
}
