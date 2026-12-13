//go:build editor && debug

package editor

import (
	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
)

// IntegrationAutomation opens just the Stage workspace against a temporary
// project. It never loads the user's settings, plugins, or recent projects.
func IntegrationAutomation(host *engine.Host, root string) (mcp.Handler, func(), error) {
	ed := &Editor{host: host}
	if err := ed.project.Open(root); err != nil {
		return nil, nil, err
	}
	ed.settings.RefreshRate = 60
	ed.settings.MCP.AllowSave = true
	ed.history.Initialize(512)
	ed.project.ReadSourceCode()
	ed.contentPreviewer.Initialize(ed)
	ed.initializeMCP()
	ed.initializeActions()
	w := &stage_workspace.StageWorkspace{}
	ed.activeWorkspaces = map[string]editor_workspace.Workspace{stage_workspace.ID: w}
	ed.currentWorkspace = w
	if err := w.Initialize(ed); err != nil {
		return nil, nil, err
	}
	w.Open()
	host.Updater.AddUpdate(w.Update)
	return ed.automationSession().Handler(), func() { w.Close(); w.Shutdown(); ed.ProjectFileSystem().Close() }, nil
}
