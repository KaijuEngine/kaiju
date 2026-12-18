package editor

import (
	"errors"

	"kaijuengine.com/editor/authoring/dialoguestudio"
	"kaijuengine.com/editor/editor_workspace/dialogue_workspace"
)

// The bundled plugin belongs to one project. A package-level registration
// would expose its tab and palette command to every project in the process.
func (ed *Editor) loadDialoguePlugin() {
	if dialoguestudio.Enabled(ed.ProjectFileSystem()) {
		ed.dialoguePlugin = &dialogue_workspace.Workspace{}
	} else {
		ed.dialoguePlugin = nil
	}
}

func (ed *Editor) DialogueEnabled() bool { return ed.dialoguePlugin != nil }

// Settings reconciles all tabs once the change has been accepted.
func (ed *Editor) SetDialogueEnabled(enabled bool) error {
	if enabled == ed.DialogueEnabled() {
		return nil
	}
	if !enabled {
		if draft, ok := ed.dialoguePlugin.(interface{ HasUnsavedChanges() bool }); ok && draft.HasUnsavedChanges() {
			return errors.New("save or revert your Dialogue edits before disabling the plugin")
		}
	}
	if err := dialoguestudio.SetEnabled(ed.ProjectFileSystem(), enabled); err != nil {
		return err
	}
	ed.loadDialoguePlugin()
	if !enabled && ed.actions != nil {
		ed.actions.Unregister(openWorkspaceActionID(dialogue_workspace.ID))
	}
	return nil
}

func (l *liveAdapter) CheckDialogueWrite(name string) error {
	if w, ok := l.ed.dialoguePlugin.(*dialogue_workspace.Workspace); ok && w.Path() == name && w.HasUnsavedChanges() {
		return errors.New("finish unsaved edits in Dialogue before updating this script")
	}
	return nil
}
