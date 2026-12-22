package editor

import (
	"errors"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_workspace/motion_workspace"
)

// Called on the editor thread. Never pass a native widget, player or history
// reference to the automation worker.
func (l *liveAdapter) invokeMotion(name string, args session.Args) (any, error) {
	ed := l.ed
	w, ok := workspaceAs[*motion_workspace.Workspace](ed, motion_workspace.ID)
	if !ok {
		return nil, errors.New("enable Motion FX first")
	}
	if doc, ok := args["project"].(*authoring.Document); ok && (doc.Files != ed.ProjectFileSystem() || doc.Cache != ed.Cache()) {
		return nil, errors.New("Motion draft belongs to another project")
	}
	if name == "motion.current" {
		return w.AutomationState()
	}
	if ed.history.IsInTransaction() {
		return nil, errors.New("finish the current editor operation first")
	}
	if ed.currentWorkspace != w {
		if name == "motion.workspace" {
			return nil, errors.New("open Motion FX before changing workspace controls")
		}
		// Other workspaces may save settings on close.
		if ed.workspaceState != "stage" && ed.workspaceState != "scripting" && (!l.permissions.Save || !ed.settings.MCP.AllowSave) {
			return nil, errors.New("switch to Stage, Scripting or Motion FX before previewing")
		}
	}
	src, _ := args["source"].(authoring.MotionSource)
	data, _ := args["data"].([]byte)
	rev, _ := args["editorRevision"].(string)
	opts, _ := args["opts"].(session.Args)
	if err := w.Publish(src, data, rev, opts, nil); err != nil {
		return nil, err
	}
	if ed.currentWorkspace != w {
		if err := ed.SelectWorkspace(w.ID()); err != nil {
			return nil, err
		}
	}
	out, err := w.AutomationState()
	delete(out, "data")
	return out, err
}

func (l *liveAdapter) MotionWorkspace() automation.MotionWorkspace {
	w, ok := workspaceAs[*motion_workspace.Workspace](l.ed, motion_workspace.ID)
	if !ok {
		return nil
	}
	return w
}
