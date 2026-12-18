package settings_workspace

import "kaijuengine.com/engine/ui/markup/document"

type dialogueController interface {
	DialogueEnabled() bool
	SetDialogueEnabled(bool) error
}

func (w *SettingsWorkspace) toggleDialogue(e *document.Element) {
	c, ok := w.editor.(dialogueController)
	if !ok {
		return
	}
	if err := c.SetDialogueEnabled(!c.DialogueEnabled()); err != nil {
		e.UI.ToCheckbox().SetCheckedWithoutEvent(c.DialogueEnabled())
		w.setHelp("Dialogue", err.Error())
		return
	}
	w.applyWorkspaceChanges(true)
}
