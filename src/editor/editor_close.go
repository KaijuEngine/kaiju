package editor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
)

// The native event may arrive while polling the window or dispatching a
// menu click. Finish active input and allow queued UI events to run first.
func (ed *Editor) requestClose() {
	if ed.closePending || ed.host.Closing {
		return
	}
	ed.closePending = true
	ed.host.RunNextFrame(func() {
		if w, ok := ed.currentWorkspace.(interface{ PrepareForClose() func() }); ok {
			ed.resumeAfterClose = w.PrepareForClose()
		}
		ed.host.RunAfterUI(ed.checkClose)
	})
}

func (ed *Editor) pendingChanges() []editor_workspace.PendingChange {
	var pending []editor_workspace.PendingChange
	for _, id := range ed.workspaceOrder {
		if _, ready := ed.initializedWorkspaces[id]; !ready {
			continue
		}
		w := ed.activeWorkspaces[id]
		var items []editor_workspace.PendingChange
		// Stage saves include project bookkeeping owned by the editor.
		if id == stage_workspace.ID {
			sm := ed.stageView.Manager()
			if sm.HasUnsavedContent() {
				name := sm.StageName()
				if name == "" {
					name = "Untitled stage"
				}
				items = []editor_workspace.PendingChange{{Name: name, Save: ed.saveStageWithPrompt}}
			}
		} else if provider, ok := w.(editor_workspace.UnsavedWorkspace); ok {
			items = provider.UnsavedChanges()
		}
		for _, item := range items {
			if item.Name == "" {
				item.Name = w.DisplayName()
			} else {
				item.Name = w.DisplayName() + " — " + item.Name
			}
			pending = append(pending, item)
		}
	}
	return pending
}

func (ed *Editor) cancelClose() {
	ed.cancelUpdate()
	ed.closePending = false
	if resume := ed.resumeAfterClose; resume != nil {
		ed.resumeAfterClose = nil
		resume()
	}
	ed.FocusInterface()
}

func (ed *Editor) acceptClose() {
	if !ed.startUpdate() {
		return
	}
	ed.closePending = false
	ed.resumeAfterClose = nil
	ed.host.Close()
}

func (ed *Editor) checkClose() {
	items := ed.pendingChanges()
	if len(items) == 0 {
		ed.acceptClose()
		return
	}
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = item.Name
	}
	ed.BlurInterface()
	_, err := confirm_prompt.Show(ed.host, confirm_prompt.Config{
		Title:       "Unsaved changes",
		Description: "Closing the editor will discard unsaved changes in the following workspaces.",
		Items:       names,
		CancelText:  "Cancel",
		OnCancel:    ed.cancelClose,
		DiscardText: "Discard and Close",
		OnDiscard:   ed.acceptClose,
		ConfirmText: "Save All and Close",
		OnConfirm: func() {
			savePending(items, ed.finishCloseSave)
		},
	})
	if err != nil {
		slog.Error("Unable to show unsaved changes", "error", err)
		ed.host.RunNextFrame(ed.cancelClose)
	}
}

// Each completion advances exactly one item. In particular, starting a
// background build does not authorize shutdown.
func savePending(items []editor_workspace.PendingChange, done func(error)) {
	if len(items) == 0 {
		done(nil)
		return
	}
	item := items[0]
	if item.Save == nil {
		done(fmt.Errorf("%s cannot be saved automatically", item.Name))
		return
	}
	item.Save(func(err error) {
		if err != nil {
			done(fmt.Errorf("%s: %w", item.Name, err))
			return
		}
		savePending(items[1:], done)
	})
}

func (ed *Editor) finishCloseSave(err error) {
	switch {
	case err == nil:
		// A later edit can outlive a snapshot taken by an async save.
		ed.FocusInterface()
		ed.checkClose()
	case errors.Is(err, errSaveCancelled), errors.Is(err, context.Canceled):
		ed.cancelClose()
	default:
		slog.Error("Save All stopped", "error", err)
		_, showErr := confirm_prompt.Show(ed.host, confirm_prompt.Config{
			Title: "Save All stopped", Description: err.Error(),
			CancelText: "Back to editor", OnCancel: ed.cancelClose,
		})
		if showErr != nil {
			ed.cancelClose()
		}
	}
}
