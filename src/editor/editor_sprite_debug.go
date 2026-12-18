//go:build editor && debug

package editor

import (
	"kaijuengine.com/editor/editor_workspace/sprite_workspace"
	"kaijuengine.com/engine"
)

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
