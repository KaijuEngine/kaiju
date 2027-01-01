package editor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/editor_action"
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
	if ed.savingAll {
		ed.closeAfterSave = true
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
					name = ed.dialogMessages().Label("editor.dialog.untitledStage", "Untitled stage")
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
		Title:       ed.dialogMessages().Label("editor.dialog.unsaved", "Unsaved changes"),
		Description: ed.dialogMessages().Label("editor.dialog.unsavedDescription", "Closing the editor will discard unsaved changes in the following workspaces."),
		Items:       names,
		CancelText:  ed.dialogMessages().Label("editor.cancel", "Cancel"),
		OnCancel:    ed.cancelClose,
		DiscardText: ed.dialogMessages().Label("editor.dialog.discardClose", "Discard and Close"),
		OnDiscard:   ed.acceptClose,
		ConfirmText: ed.dialogMessages().Label("editor.dialog.saveClose", "Save All and Close"),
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
		ed.showSaveError(err, ed.cancelClose)
	}
}

func (ed *Editor) showSaveError(err error, back func()) {
	slog.Error("Save All stopped", "error", err)
	if _, showErr := confirm_prompt.Show(ed.host, confirm_prompt.Config{
		Title: ed.dialogMessages().Label("editor.dialog.saveStopped", "Save All stopped"), Description: err.Error(),
		CancelText: ed.dialogMessages().Label("editor.dialog.backEditor", "Back to editor"), OnCancel: back,
	}); showErr != nil {
		back()
	}
}

// Only the tab hint uses cached Stage state. Always take a fresh snapshot
// when saving or closing. Selection changes also enter undo history, so
// the history position by itself cannot identify unsaved Stage content.
func (ed *Editor) refreshUnsavedTabs() {
	for _, id := range ed.workspaceOrder {
		if _, ok := ed.initializedWorkspaces[id]; !ok {
			continue
		}
		dirty := false
		if id == stage_workspace.ID {
			sm := ed.stageView.Manager()
			if sm.CheckStageReady() != nil {
				ed.stageTabChecked = false
			} else if !ed.history.IsInTransaction() && (!ed.stageTabChecked || ed.stageTabRevision != ed.history.Revision()) {
				ed.stageTabDirty = sm.HasUnsavedContent()
				ed.stageTabRevision = ed.history.Revision()
				ed.stageTabChecked = true
			}
			dirty = ed.stageTabChecked && ed.stageTabDirty
		} else if provider, ok := ed.activeWorkspaces[id].(editor_workspace.UnsavedWorkspace); ok {
			dirty = len(provider.UnsavedChanges()) != 0
		}
		ed.globalInterfaces.menuBar.SetTabUnsaved(id, dirty)
	}
}

func (ed *Editor) canSaveAll(editor_action.Context, editor_action.Request) editor_action.Result {
	if ed.savingAll || ed.closePending || ed.host == nil || ed.host.Closing {
		return editor_action.Failure("Save All is unavailable while saving or closing")
	}
	if err := ed.stageView.Manager().CheckStageReady(); err != nil {
		return editor_action.Failure(err.Error())
	}
	return editor_action.Success("")
}

func (ed *Editor) actionSaveAll(editor_action.Context, editor_action.Request) editor_action.Result {
	ed.savingAll = true
	ed.host.RunNextFrame(func() {
		var resume func()
		if w, ok := ed.currentWorkspace.(interface{ PrepareForClose() func() }); ok {
			resume = w.PrepareForClose()
		}
		ed.host.RunAfterUI(func() {
			items := ed.pendingChanges()
			ed.BlurInterface()
			savePending(items, func(err error) {
				if resume != nil {
					resume()
				}
				ed.finishSaveAll(len(items), err)
			})
		})
	})
	return editor_action.Success("Save All requested")
}

func (ed *Editor) finishSaveAll(count int, err error) {
	ed.savingAll = false
	ed.stageTabChecked = false
	ed.refreshUnsavedTabs()
	closeAfter := ed.closeAfterSave
	ed.closeAfterSave = false
	switch {
	case errors.Is(err, errSaveCancelled), errors.Is(err, context.Canceled):
		ed.FocusInterface()
		slog.Info("Save All canceled")
	case err != nil:
		ed.showSaveError(err, ed.FocusInterface)
	default:
		ed.FocusInterface()
		if count == 0 {
			slog.Info("No unsaved changes")
		} else {
			slog.Info("Save All finished", "documents", count)
		}
		if closeAfter {
			ed.requestClose()
		}
	}
}
