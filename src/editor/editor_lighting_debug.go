//go:build debug && editor

package editor

import (
	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/editor_workspace/lighting_workspace"
	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/engine"
)

func IntegrationEffectEditor(host *engine.Host, root string) (*Editor, *vfx_workspace.Workspace, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, nil, err
	}
	w := new(vfx_workspace.Workspace)
	if err = w.Initialize(ed); err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	ed.activeWorkspaces[w.ID()] = w
	return ed, w, func() { cleanup(); w.Shutdown() }, nil
}

// IntegrationLightingEditor shares the same Stage between both workspaces.
func IntegrationLightingEditor(host *engine.Host, root string) (*Editor, *lighting_workspace.Workspace, mcp.Handler, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	w := new(lighting_workspace.Workspace)
	if err = w.Initialize(ed); err != nil {
		cleanup()
		return nil, nil, nil, nil, err
	}
	ed.activeWorkspaces[w.ID()] = w
	ed.StageWorkspace().OpenStage(ed.project.Settings.EntryPointStage)
	return ed, w, ed.automationSession().Handler(), func() { cleanup(); w.Shutdown() }, nil
}
