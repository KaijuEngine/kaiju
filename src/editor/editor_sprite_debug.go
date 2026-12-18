//go:build editor && debug

package editor

import (
	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/editor_workspace/sprite_workspace"
	"kaijuengine.com/engine"
)

// IntegrationTileEditor opens both workspaces on the saved fixture.
func IntegrationTileEditor(host *engine.Host, root string) (*Editor, *sprite_workspace.Workspace, mcp.Handler, func(), error) {
	ed, w, cleanup, err := IntegrationSpriteEditor(host, root)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	ed.StageWorkspace().OpenStage(ed.project.Settings.EntryPointStage)
	return ed, w, ed.automationSession().Handler(), cleanup, nil
}

// IntegrationSpriteEditor adds Sprite Studio to the temporary Stage fixture.
func IntegrationSpriteEditor(host *engine.Host, root string) (*Editor, *sprite_workspace.Workspace, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, nil, err
	}
	w := new(sprite_workspace.Workspace)
	if err := w.Initialize(ed); err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	ed.activeWorkspaces[w.ID()] = w
	return ed, w, func() { cleanup(); w.Shutdown() }, nil
}
