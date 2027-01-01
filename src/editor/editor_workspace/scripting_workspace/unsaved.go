package scripting_workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/filesystem"
)

func (w *Workspace) markScriptSaved(script string) {
	if w.savedScripts == nil {
		w.savedScripts = make(map[string]bool)
	}
	w.savedScripts[script] = true
}

func (w *Workspace) UnsavedChanges() []editor_workspace.PendingChange {
	if w.code == nil {
		return nil
	}
	var recording string
	if w.recording != nil {
		recording = w.recording.script(w.editor.StageView().Manager())
	}
	return w.pendingScripts(w.code.Text(), recording)
}

func (w *Workspace) pendingScripts(current, recording string) []editor_workspace.PendingChange {
	var items []editor_workspace.PendingChange
	var m *localization.Messages
	if w.Host != nil {
		m = w.Host.Messages
	}
	seen := make(map[string]bool)
	add := func(text, name string) {
		if strings.TrimSpace(text) == "" || text == starter || seen[text] || w.savedScripts[text] {
			return
		}
		seen[text] = true
		items = append(items, editor_workspace.PendingChange{Name: name, Save: func(done func(error)) {
			done(w.saveScriptAs(name, text))
		}})
	}
	// Browsing history parks the current draft. A history entry alone
	// isn't a second draft unless the user has edited it.
	draft, recorded := current, w.recorded
	if w.cursor < len(w.history) {
		draft, recorded = w.draft, w.draftRecorded
		if current != w.history[w.cursor] {
			add(current, m.Label("editor.studio.reportEditedHistory", "Edited history.lua"))
		}
	}
	if recorded {
		add(draft, m.Label("editor.studio.reportRecording", "Recording.lua"))
	} else {
		add(draft, m.Label("editor.studio.reportDraftScript", "Script.lua"))
	}
	add(recording, m.Label("editor.studio.reportActiveRecording", "Active recording.lua"))
	return items
}

func (w *Workspace) saveScriptAs(name, script string) error {
	var path string
	err := w.Host.Window.SaveFileDialog(w.editor.ProjectFileSystem().Root.Name(), name,
		[]filesystem.DialogExtension{{Name: w.Host.Messages.Label("editor.studio.reportScript", "Lua script"), Extension: ".lua"}},
		func(selected string) { path = selected }, nil)
	if err != nil {
		return err
	}
	if path == "" {
		return context.Canceled
	}
	if err := writeScript(path, script); err != nil {
		if errors.Is(err, errScriptExtension) {
			return errors.New(w.Host.Messages.Label("editor.studio.reportExtension", "Choose a file with the .lua extension."))
		}
		return err
	}
	w.markScriptSaved(script)
	return nil
}

var errScriptExtension = errors.New("choose a file with the .lua extension")

func writeScript(path, script string) error {
	// The native dialog confirms overwrite only for the selected path.
	// Never replace a different file by silently appending an extension.
	if !strings.EqualFold(filepath.Ext(path), ".lua") {
		return errScriptExtension
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".kaiju-script-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(script)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
