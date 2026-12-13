//go:build editor && debug

package editor

import (
	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/editor_workspace/ui_workspace"
	"kaijuengine.com/engine"
)

// IntegrationAutomation opens the Stage and UI workspaces against a temporary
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
	if err := ed.lockProject(); err != nil {
		return nil, nil, err
	}
	if db, ok := host.AssetDatabase().(*editor_embedded_content.EditorContent); ok {
		db.Pfs = ed.ProjectFileSystem()
		ed.events.OnContentAdded.Add(func([]string) { db.SetProjectContentIndex(ed.Cache().List()) })
	}
	ed.initializeActions()
	w := &stage_workspace.StageWorkspace{}
	uw := &ui_workspace.UIWorkspace{}
	ed.activeWorkspaces = map[string]editor_workspace.Workspace{stage_workspace.ID: w, ui_workspace.ID: uw}
	ed.workspaceState = stage_workspace.ID
	if err := uw.Initialize(ed); err != nil {
		return nil, nil, err
	}
	ed.currentWorkspace = w
	if err := w.Initialize(ed); err != nil {
		return nil, nil, err
	}
	w.Open()
	host.Updater.AddUpdate(func(dt float64) { ed.currentWorkspace.Update(dt) })
	return ed.automationSession().Handler(), func() {
		ed.currentWorkspace.Close()
		uw.Shutdown()
		w.Shutdown()
		ed.mcpServer.unlock()
		ed.mcpServer.unlock = nil
		ed.ProjectFileSystem().Close()
	}, nil
}
