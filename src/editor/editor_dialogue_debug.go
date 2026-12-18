//go:build editor && debug

package editor

import (
	"kaijuengine.com/editor/editor_workspace/dialogue_workspace"
	"kaijuengine.com/engine"
)

func IntegrationDialogueEditor(host *engine.Host, root string) (*Editor, *dialogue_workspace.Workspace, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, nil, err
	}
	ed.loadDialoguePlugin()
	if err = ed.SetDialogueEnabled(true); err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	w := ed.dialoguePlugin.(*dialogue_workspace.Workspace)
	if err = w.Initialize(ed); err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	ed.activeWorkspaces[w.ID()] = w
	return ed, w, func() { cleanup(); w.Shutdown() }, nil
}
