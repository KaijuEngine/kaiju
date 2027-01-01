/******************************************************************************/
/* settings_workspace_shortcuts.go                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package settings_workspace

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/editor_overlay/input_prompt"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/klib"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
)

const shortcutProfileVersion = 1

type shortcutSectionData struct {
	ID   string
	Name string
	Rows []shortcutRowData
}

type shortcutRowData struct {
	Action      string
	Workspace   string
	Label       string
	Description string
	Bindings    []shortcutBindingData
	Empty       bool
}

type shortcutBindingData struct {
	Index int
	Chord string
}

type shortcutProfile struct {
	Version  int                           `json:"version"`
	Bindings []editor_action.ActionBinding `json:"bindings"`
}

type shortcutCaptureState struct {
	Action      editor_action.ActionID
	Workspace   string
	BindingIdx  int
	CallbackID  hid.KeyCallbackId
	Description string
	Button      *document.Element
	Original    string
}

func (w *SettingsWorkspace) buildShortcutSections() []shortcutSectionData {
	defaults := w.editor.Actions().DefaultBindings()
	defs := w.editor.Actions().Definitions()
	sections := map[string]*shortcutSectionData{
		"": {ID: "", Name: w.messages().Label("editor.settings.global", "Global")},
	}
	workspaceNames := map[string]string{}
	for _, row := range w.buildWorkspaceRows() {
		workspaceNames[row.ID] = row.DisplayName
		if _, ok := sections[row.ID]; !ok {
			sections[row.ID] = &shortcutSectionData{ID: row.ID, Name: row.DisplayName}
		}
	}
	for _, def := range defs {
		if !shortcutDefinitionVisible(def) {
			continue
		}
		workspace := def.RequiredWorkspace
		section := sections[workspace]
		if section == nil {
			name := workspaceNames[workspace]
			if name == "" {
				name = workspace
			}
			name = common_workspace.WorkspaceLabel(w.messages(), workspace, name)
			section = &shortcutSectionData{ID: workspace, Name: name}
			sections[workspace] = section
		}
		bindings := editor_action.BindingsForAction(defaults, w.editorSettings.ActionBindings, def.ID, workspace)
		row := shortcutRowData{
			Action:      string(def.ID),
			Workspace:   workspace,
			Label:       def.Label,
			Description: def.Description,
			Bindings:    make([]shortcutBindingData, 0, len(bindings)),
			Empty:       len(bindings) == 0,
		}
		for i, binding := range bindings {
			row.Bindings = append(row.Bindings, shortcutBindingData{
				Index: i,
				Chord: editor_action.FormatKeyChord(binding.Chord),
			})
		}
		section.Rows = append(section.Rows, row)
	}
	for _, section := range sections {
		sort.Slice(section.Rows, func(i, j int) bool {
			return section.Rows[i].Label < section.Rows[j].Label
		})
	}
	out := make([]shortcutSectionData, 0, len(sections))
	out = append(out, *sections[""])
	for _, cfg := range w.editorSettings.Workspaces {
		if section := sections[cfg.ID]; section != nil && len(section.Rows) > 0 {
			out = append(out, *section)
			delete(sections, cfg.ID)
		}
	}
	rest := make([]shortcutSectionData, 0, len(sections))
	for id, section := range sections {
		if id == "" || len(section.Rows) == 0 {
			continue
		}
		rest = append(rest, *section)
	}
	sort.Slice(rest, func(i, j int) bool { return rest[i].Name < rest[j].Name })
	out = append(out, rest...)
	return out
}

func shortcutDefinitionVisible(def editor_action.Definition) bool {
	return def.Visible && !def.Unbindable
}

func (w *SettingsWorkspace) captureShortcut(e *document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.captureShortcut").End()
	action := editor_action.ActionID(e.Attribute("data-action"))
	if action == "" {
		return
	}
	workspace := e.Attribute("data-workspace")
	idx, _ := strconv.Atoi(e.Attribute("data-index"))
	w.stopShortcutCapture()
	original := ""
	if label := e.InnerLabel(); label != nil {
		original = label.Text()
		label.SetText(w.messages().Label("editor.settings.press", "Press a key"))
	}
	w.setShortcutCaptureButtonActive(e, true)
	state := shortcutCaptureState{
		Action:      action,
		Workspace:   workspace,
		BindingIdx:  idx,
		Description: actionLabel(w.editor.Actions().Definitions(), action),
		Button:      e,
		Original:    original,
	}
	state.CallbackID = w.Host.Window.Keyboard.AddKeyCallback(func(keyID int, keyState hid.KeyState) {
		w.onShortcutCaptureKey(keyID, keyState)
	})
	w.shortcutCapture = &state
}

func (w *SettingsWorkspace) onShortcutCaptureKey(keyID int, keyState hid.KeyState) {
	if w.shortcutCapture == nil {
		return
	}
	if keyState == hid.KeyStateUp {
		if editor_action.IsModifierKey(keyID) {
			w.updateShortcutCapturePreview(0)
		}
		return
	}
	if keyState != hid.KeyStateDown && keyState != hid.KeyStatePressedAndReleased {
		return
	}
	if hid.KeyboardKey(keyID) == hid.KeyboardKeyEscape {
		w.cancelShortcutCapture()
		return
	}
	if editor_action.IsModifierKey(keyID) {
		w.updateShortcutCapturePreview(0)
		return
	}
	kb := &w.Host.Window.Keyboard
	chord := editor_action.KeyChord{
		Keys:       []int{keyID},
		CtrlOrMeta: kb.HasCtrl() || kb.HasMeta(),
		Shift:      kb.HasShift(),
		Alt:        kb.HasAlt(),
	}
	w.updateShortcutCapturePreview(keyID)
	state := w.acceptShortcutCapture()
	w.applyCapturedShortcut(state, chord)
}

func (w *SettingsWorkspace) applyCapturedShortcut(state shortcutCaptureState, chord editor_action.KeyChord) {
	if !editor_action.ValidChord(chord) {
		w.restoreShortcutCaptureButton(&state)
		w.focusEditorAfterShortcutCaptureKey()
		return
	}
	replacements := w.replacementBindings(state, chord)
	candidate := editor_action.ActionBinding{
		Action:    state.Action,
		Workspace: state.Workspace,
		Enabled:   true,
		Chord:     chord,
	}
	active := w.editor.Actions().ActiveBindings(w.editorSettings.ActionBindings)
	conflicts := editor_action.BindingConflicts(active, candidate, w.actionLabels())
	if len(conflicts) == 0 {
		w.applyShortcutReplacement(state.Action, state.Workspace, replacements, nil)
		w.focusEditorAfterShortcutCaptureKey()
		return
	}
	w.editor.BlurInterface()
	confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title:       w.messages().Label("editor.settings.replaceShortcut", "Replace shortcut"),
		Description: w.shortcutConflictMessage(chord, conflicts),
		ConfirmText: w.messages().Label("editor.settings.replace", "Replace"),
		CancelText:  w.messages().Label("editor.cancel", "Cancel"),
		OnConfirm: func() {
			w.editor.FocusInterface()
			w.applyShortcutReplacement(state.Action, state.Workspace, replacements, conflicts)
		},
		OnCancel: func() {
			w.editor.FocusInterface()
			w.restoreShortcutCaptureButton(&state)
		},
	})
}

func (w *SettingsWorkspace) replacementBindings(state shortcutCaptureState, chord editor_action.KeyChord) []editor_action.ActionBinding {
	current := editor_action.BindingsForAction(w.editor.Actions().DefaultBindings(),
		w.editorSettings.ActionBindings, state.Action, state.Workspace)
	replacements := make([]editor_action.ActionBinding, 0, len(current)+1)
	for i, binding := range current {
		binding.Action = state.Action
		binding.Workspace = state.Workspace
		binding.Enabled = true
		if i == state.BindingIdx {
			binding.Chord = chord
		}
		if !containsChord(replacements, binding.Chord) {
			replacements = append(replacements, binding)
		}
	}
	if state.BindingIdx < 0 || state.BindingIdx >= len(current) {
		binding := editor_action.ActionBinding{
			Action:    state.Action,
			Workspace: state.Workspace,
			Enabled:   true,
			Chord:     chord,
		}
		if !containsChord(replacements, chord) {
			replacements = append(replacements, binding)
		}
	}
	return replacements
}

func (w *SettingsWorkspace) clearShortcut(e *document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.clearShortcut").End()
	action := editor_action.ActionID(e.Attribute("data-action"))
	if action == "" {
		return
	}
	w.applyShortcutReplacement(action, e.Attribute("data-workspace"), nil, nil)
}

func (w *SettingsWorkspace) applyShortcutReplacement(action editor_action.ActionID, workspace string,
	replacements []editor_action.ActionBinding, conflicts []editor_action.BindingConflict) {
	defaults := w.editor.Actions().DefaultBindings()
	settings := editor_action.RemoveBindingConflicts(defaults, w.editorSettings.ActionBindings, conflicts)
	settings = editor_action.ReplaceActionBindings(settings, action, workspace, replacements)
	if len(replacements) == 0 {
		settings = append(settings, editor_action.ActionBinding{
			Action:    action,
			Workspace: workspace,
			Enabled:   false,
		})
	}
	w.editorSettings.ActionBindings = settings
	w.persistShortcutSettings()
	w.refreshKeyboardSettingsRows()
}

func (w *SettingsWorkspace) confirmShortcutChange(title, description, action string, apply func()) {
	w.editor.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title: title, Description: description, ConfirmText: action, CancelText: w.messages().Label("editor.cancel", "Cancel"),
		OnConfirm: func() {
			w.editor.FocusInterface()
			apply()
		},
		OnCancel: w.editor.FocusInterface,
	})
	if err != nil {
		w.editor.FocusInterface()
		slog.Error("Cannot confirm shortcut change", "error", err)
	}
}

func (w *SettingsWorkspace) resetShortcut(e *document.Element) {
	action := editor_action.ActionID(e.Attribute("data-action"))
	workspace := e.Attribute("data-workspace")
	service := w.editor.Actions()
	user := w.editorSettings.ActionBindings
	next, conflicts := restoreShortcut(service.DefaultBindings(), user, service.ActiveBindings(user), action, workspace, w.actionLabels())
	apply := func() {
		w.editorSettings.ActionBindings = next
		w.persistShortcutSettings()
		w.refreshKeyboardSettingsRows()
	}
	if len(conflicts) == 0 {
		apply()
		return
	}
	w.confirmShortcutChange(w.messages().Label("editor.settings.restoreQ", "Restore default shortcuts?"), w.messages().Label("editor.settings.restoreWarn", "Restoring this action will remove these assignments:")+"\n"+strings.Join(conflicts, "\n"), w.messages().Label("editor.settings.restore", "Restore"), apply)
}

// Remove the override so future default changes still apply. If another action
// took a default chord, keep its other shortcuts, including secondary bindings.
func restoreShortcut(defaults, user, active []editor_action.ActionBinding, action editor_action.ActionID, workspace string, labels map[editor_action.ActionID]string) ([]editor_action.ActionBinding, []string) {
	next := editor_action.ReplaceActionBindings(user, action, workspace, nil)
	var conflicts []string
	for _, binding := range editor_action.BindingsForAction(defaults, nil, action, workspace) {
		for _, conflict := range editor_action.BindingConflicts(active, binding, labels) {
			other := conflict.Binding
			conflicts = append(conflicts, editor_action.FormatKeyChord(other.Chord)+" · "+conflict.Label)
			remaining := editor_action.BindingsForAction(defaults, next, other.Action, other.Workspace)
			remaining = slices.DeleteFunc(remaining, func(b editor_action.ActionBinding) bool {
				return editor_action.ChordsEqual(b.Chord, other.Chord)
			})
			if len(remaining) == 0 {
				remaining = []editor_action.ActionBinding{{Action: other.Action, Workspace: other.Workspace, Enabled: false}}
			}
			next = editor_action.ReplaceActionBindings(next, other.Action, other.Workspace, remaining)
		}
	}
	return next, conflicts
}

func (w *SettingsWorkspace) resetShortcuts(*document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.resetShortcuts").End()
	w.confirmShortcutChange(w.messages().Label("editor.settings.resetTitle", "Reset keyboard shortcuts"), w.messages().Label("editor.settings.resetQ", "Reset all keyboard shortcuts to their defaults?"), w.messages().Label("editor.resetKeys", "Reset"), func() {
		w.editorSettings.ActionBindings = nil
		w.persistShortcutSettings()
		w.refreshKeyboardSettingsRows()
	})
}

func (w *SettingsWorkspace) exportShortcuts(*document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.exportShortcuts").End()
	w.editor.BlurInterface()
	start, _ := filesystem.GameDirectory()
	file_browser.Show(w.Host, file_browser.Config{
		Title:        w.messages().Label("editor.settings.exportTitle", "Export keyboard shortcuts"),
		StartingPath: start,
		OnlyFolders:  true,
		OnConfirm: func(paths []string) {
			input_prompt.Show(w.Host, input_prompt.Config{
				Title:       w.messages().Label("editor.settings.exportTitle", "Export keyboard shortcuts"),
				Description: w.messages().Label("editor.settings.exportHelp", "Choose a file name for the shortcut profile."),
				Placeholder: w.messages().Label("editor.settings.fileName", "File name"),
				Value:       "kaiju-shortcuts.json",
				ConfirmText: w.messages().Label("editor.exportKeys", "Export"),
				CancelText:  w.messages().Label("editor.cancel", "Cancel"),
				OnConfirm: func(name string) {
					w.editor.FocusInterface()
					w.writeShortcutProfile(paths[0], name)
				},
				OnCancel: w.editor.FocusInterface,
			})
		},
		OnCancel: w.editor.FocusInterface,
	})
}

func (w *SettingsWorkspace) importShortcuts(*document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.importShortcuts").End()
	w.editor.BlurInterface()
	start, _ := filesystem.GameDirectory()
	file_browser.Show(w.Host, file_browser.Config{
		Title:        w.messages().Label("editor.settings.importTitle", "Import keyboard shortcuts"),
		StartingPath: start,
		ExtFilter:    []string{".json"},
		OnlyFiles:    true,
		OnConfirm: func(paths []string) {
			w.editor.FocusInterface()
			if len(paths) == 0 {
				return
			}
			if err := w.readShortcutProfile(paths[0]); err != nil {
				slog.Error("failed to import keyboard shortcuts", "error", err)
			}
		},
		OnCancel: w.editor.FocusInterface,
	})
}

func (w *SettingsWorkspace) writeShortcutProfile(folder, name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "kaiju-shortcuts.json"
	}
	if filepath.Ext(name) == "" {
		name += ".json"
	}
	profile := shortcutProfile{
		Version:  shortcutProfileVersion,
		Bindings: w.shortcutProfileBindings(),
	}
	data, err := json.MarshalIndent(profile, "", "\t")
	if err != nil {
		slog.Error("failed to encode keyboard shortcuts", "error", err)
		return
	}
	path := filepath.Join(folder, name)
	err = saveShortcutFile(path, data, false)
	if errors.Is(err, os.ErrExist) {
		w.confirmShortcutChange(w.messages().Label("editor.settings.overwriteQ", "Overwrite shortcut profile?"), w.messages().Label("editor.settings.replaceFile", "Replace the existing file?")+"\n"+path, w.messages().Label("editor.settings.overwrite", "Overwrite"), func() {
			if err := saveShortcutFile(path, data, true); err != nil {
				slog.Error("failed to overwrite keyboard shortcuts", "error", err)
			}
		})
	} else if err != nil {
		slog.Error("failed to write keyboard shortcuts", "error", err)
	}
}

func saveShortcutFile(path string, data []byte, overwrite bool) error {
	if overwrite {
		return os.WriteFile(path, data, 0666)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func (w *SettingsWorkspace) shortcutProfileBindings() []editor_action.ActionBinding {
	defaults := w.editor.Actions().DefaultBindings()
	defs := w.editor.Actions().Definitions()
	out := make([]editor_action.ActionBinding, 0, len(defs))
	for _, def := range defs {
		if !shortcutDefinitionVisible(def) {
			continue
		}
		bindings := editor_action.BindingsForAction(defaults, w.editorSettings.ActionBindings,
			def.ID, def.RequiredWorkspace)
		if len(bindings) == 0 {
			out = append(out, editor_action.ActionBinding{
				Action:    def.ID,
				Workspace: def.RequiredWorkspace,
				Enabled:   false,
			})
			continue
		}
		for _, binding := range bindings {
			binding.Action = def.ID
			binding.Workspace = def.RequiredWorkspace
			binding.Enabled = true
			out = append(out, binding)
		}
	}
	return out
}

func (w *SettingsWorkspace) readShortcutProfile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	profile := shortcutProfile{}
	if err = json.Unmarshal(data, &profile); err != nil {
		return err
	}
	if profile.Version != shortcutProfileVersion {
		return errors.New(w.messages().FormatLabel("editor.settings.version", "unsupported shortcut profile version {version}", localization.Args{"version": profile.Version}))
	}
	bindings, err := w.validateShortcutBindings(profile.Bindings)
	if err != nil {
		return err
	}
	apply := func() {
		w.editorSettings.ActionBindings = bindings
		w.persistShortcutSettings()
		w.refreshKeyboardSettingsRows()
	}
	if len(w.editorSettings.ActionBindings) > 0 {
		w.confirmShortcutChange(w.messages().Label("editor.settings.replaceQ", "Replace keyboard shortcuts?"), w.messages().Label("editor.settings.importHelp", "Importing this profile will replace your customized shortcuts.")+"\n"+path, w.messages().Label("editor.importKeys", "Import"), apply)
	} else {
		apply()
	}
	return nil
}

func (w *SettingsWorkspace) validateShortcutBindings(bindings []editor_action.ActionBinding) ([]editor_action.ActionBinding, error) {
	defs := w.actionDefinitions()
	active := make([]editor_action.ActionBinding, 0, len(bindings))
	normalized := make([]editor_action.ActionBinding, 0, len(bindings))
	for _, binding := range bindings {
		def, ok := defs[binding.Action]
		if !ok || !shortcutDefinitionVisible(def) {
			return nil, errors.New(w.messages().FormatLabel("editor.settings.unknown", "unknown bindable action {action}", localization.Args{"action": strconv.Quote(string(binding.Action))}))
		}
		if binding.Workspace == "" {
			binding.Workspace = def.RequiredWorkspace
		}
		if binding.Workspace != def.RequiredWorkspace {
			return nil, errors.New(w.messages().FormatLabel("editor.settings.belongs", "action {action} belongs to workspace {workspace}", localization.Args{"action": strconv.Quote(string(binding.Action)), "workspace": strconv.Quote(def.RequiredWorkspace)}))
		}
		normalized = append(normalized, binding)
		if !binding.Enabled {
			continue
		}
		if !editor_action.ValidChord(binding.Chord) {
			return nil, errors.New(w.messages().FormatLabel("editor.settings.invalidChord", "action {action} has an invalid chord", localization.Args{"action": strconv.Quote(string(binding.Action))}))
		}
		for _, existing := range active {
			if !editor_action.ChordsEqual(existing.Chord, binding.Chord) {
				continue
			}
			if existing.Action == binding.Action && existing.Workspace == binding.Workspace {
				return nil, errors.New(w.messages().FormatLabel("editor.settings.duplicateChord", "action {action} has duplicate chord {keys}", localization.Args{"action": strconv.Quote(string(binding.Action)), "keys": editor_action.FormatKeyChord(binding.Chord)}))
			}
			conflicts := editor_action.BindingConflicts([]editor_action.ActionBinding{existing},
				binding, w.actionLabels())
			if len(conflicts) > 0 {
				return nil, errors.New(w.messages().FormatLabel("editor.settings.keyConflict", "shortcut {keys} conflicts between {first} and {second}", localization.Args{"keys": editor_action.FormatKeyChord(binding.Chord), "first": strconv.Quote(string(existing.Action)), "second": strconv.Quote(string(binding.Action))}))
			}
		}
		active = append(active, binding)
	}
	return normalized, nil
}

func (w *SettingsWorkspace) persistShortcutSettings() {
	if err := w.saveEditorSettings(); err != nil {
		slog.Error("failed to persist keyboard shortcut settings", "error", err)
	}
}

func (w *SettingsWorkspace) stopShortcutCapture() {
	w.stopShortcutCaptureInternal(true, true)
}

func (w *SettingsWorkspace) acceptShortcutCapture() shortcutCaptureState {
	state := *w.shortcutCapture
	w.stopShortcutCaptureInternal(false, false)
	return state
}

func (w *SettingsWorkspace) delaySetIsSettingKeybinding(value bool) {
	// Delay this 1 frame so the hotkey doesn't activate this frame
	w.Host.RunAfterFrames(1, func() { w.isSettingKeybinding = value })
}

func (w *SettingsWorkspace) stopShortcutCaptureInternal(restoreButton, focusEditor bool) {
	w.delaySetIsSettingKeybinding(false)
	if w.shortcutCapture == nil {
		return
	}
	state := w.shortcutCapture
	w.Host.Window.Keyboard.RemoveKeyCallback(state.CallbackID)
	if restoreButton {
		w.restoreShortcutCaptureButton(state)
	}
	w.shortcutCapture = nil
	if focusEditor {
		w.editor.FocusInterface()
	}
}

func (w *SettingsWorkspace) refreshKeyboardSettingsRows() {
	if w.Host == nil {
		return
	}
	w.Host.RunNextFrame(func() {
		if w.Doc == nil {
			return
		}
		w.syncShortcutRows()
		if strings.TrimSpace(w.element("settingsSearch").UI.ToInput().Text()) != "" {
			w.filterSettings(nil)
		}
	})
}

func (w *SettingsWorkspace) syncShortcutRows() {
	if w.Doc == nil {
		return
	}
	defaults := w.editor.Actions().DefaultBindings()
	for _, row := range w.Doc.GetElementsByClass("shortcutRow") {
		action := editor_action.ActionID(row.Attribute("data-action"))
		if action == "" {
			continue
		}
		workspace := row.Attribute("data-workspace")
		bindings := editor_action.BindingsForAction(defaults, w.editorSettings.ActionBindings, action, workspace)
		w.syncShortcutRow(row, bindings)
	}
	w.Doc.ApplyStyles()
}

func (w *SettingsWorkspace) syncShortcutRow(row *document.Element, bindings []editor_action.ActionBinding) {
	bindingBox := shortcutChildByClass(row, "shortcutBindings")
	if bindingBox == nil {
		return
	}
	action := row.Attribute("data-action")
	workspace := row.Attribute("data-workspace")
	buttons := shortcutBindingButtons(bindingBox)
	desiredButtons := len(bindings)
	if desiredButtons == 0 {
		desiredButtons = 1
	}
	addButton := shortcutChildByClass(bindingBox, "shortcutAddButton")
	for len(buttons) < desiredButtons {
		template := addButton
		if len(buttons) > 0 {
			template = buttons[len(buttons)-1]
		}
		if template == nil {
			return
		}
		button := w.Doc.DuplicateElement(template)
		if addButton != nil {
			w.Doc.InsertElementBefore(button, addButton)
		}
		buttons = append(buttons, button)
	}
	for len(buttons) > desiredButtons {
		last := buttons[len(buttons)-1]
		w.Doc.RemoveElement(last)
		buttons = buttons[:len(buttons)-1]
	}
	for i, button := range buttons {
		button.SetAttribute("data-action", action)
		button.SetAttribute("data-workspace", workspace)
		if len(bindings) == 0 {
			button.SetAttribute("data-index", "-1")
			setShortcutButtonLabel(button, w.messages().Label("editor.settings.noShortcut", "No shortcut"))
			w.Doc.SetElementClassesWithoutApply(button,
				"shortcutKeyButton", "shortcutBindingButton", "shortcutUnset")
			continue
		}
		button.SetAttribute("data-index", strconv.Itoa(i))
		setShortcutButtonLabel(button, editor_action.FormatKeyChord(bindings[i].Chord))
		w.Doc.SetElementClassesWithoutApply(button, "shortcutKeyButton", "shortcutBindingButton")
	}
	for _, button := range []*document.Element{
		addButton,
		shortcutChildByClass(bindingBox, "shortcutClearButton"),
	} {
		if button == nil {
			continue
		}
		button.SetAttribute("data-action", action)
		button.SetAttribute("data-workspace", workspace)
	}
}

func (w *SettingsWorkspace) filterShortcutRows(query string) bool {
	anyVisible := false
	for _, section := range w.Doc.GetElementsByClass("shortcutSection") {
		sectionVisible := false
		for _, row := range shortcutElementsByClass(section, "shortcutRow") {
			visible := shortcutRowMatchesFilter(row, query)
			row.UI.SetVisibility(visible)
			sectionVisible = sectionVisible || visible
		}
		section.UI.SetVisibility(sectionVisible)
		anyVisible = anyVisible || sectionVisible
	}
	return query == "" || anyVisible
}

func shortcutBindingButtons(parent *document.Element) []*document.Element {
	if parent == nil {
		return nil
	}
	buttons := make([]*document.Element, 0)
	for _, child := range parent.Children {
		if child.HasClass("shortcutBindingButton") {
			buttons = append(buttons, child)
		}
	}
	return buttons
}

func shortcutChildByClass(parent *document.Element, class string) *document.Element {
	if parent == nil {
		return nil
	}
	for _, child := range parent.Children {
		if child.HasClass(class) {
			return child
		}
	}
	return nil
}

func shortcutElementsByClass(parent *document.Element, class string) []*document.Element {
	if parent == nil {
		return nil
	}
	elements := make([]*document.Element, 0)
	if parent.HasClass(class) {
		elements = append(elements, parent)
	}
	for _, child := range parent.Children {
		elements = append(elements, shortcutElementsByClass(child, class)...)
	}
	return elements
}

func setShortcutButtonLabel(button *document.Element, text string) {
	if label := button.InnerLabel(); label != nil {
		label.SetText(text)
	}
}

func shortcutRowMatchesFilter(row *document.Element, query string) bool {
	return shortcutTextMatchesFilter(shortcutRowSearchText(row), query)
}

func shortcutTextMatchesFilter(haystack, query string) bool {
	return klib.ContainsAllTokens(haystack, query)
}

func shortcutRowSearchText(row *document.Element) string {
	parts := []string{"keyboard shortcuts", row.Attribute("data-search")}
	for _, button := range shortcutBindingButtons(shortcutChildByClass(row, "shortcutBindings")) {
		if label := button.InnerLabel(); label != nil {
			parts = append(parts, label.Text())
		}
	}
	return strings.Join(parts, " ")
}

func (w *SettingsWorkspace) cancelShortcutCapture() {
	w.stopShortcutCaptureInternal(true, false)
	w.focusEditorAfterShortcutCaptureKey()
}

func (w *SettingsWorkspace) focusEditorAfterShortcutCaptureKey() {
	w.Host.RunAfterFrames(1, w.editor.FocusInterface)
}

func (w *SettingsWorkspace) updateShortcutCapturePreview(keyID int) {
	if w.shortcutCapture == nil || w.shortcutCapture.Button == nil {
		return
	}
	if label := w.shortcutCapture.Button.InnerLabel(); label != nil {
		label.SetText(w.shortcutCapturePreview(&w.Host.Window.Keyboard, keyID))
	}
}

func (w *SettingsWorkspace) shortcutCapturePreview(kb *hid.Keyboard, keyID int) string {
	parts := make([]string, 0, 4)
	if kb.HasCtrl() || kb.HasMeta() {
		parts = append(parts, "Ctrl/Cmd")
	}
	if kb.HasShift() {
		parts = append(parts, "Shift")
	}
	if kb.HasAlt() {
		parts = append(parts, "Alt")
	}
	hasPrimaryKey := keyID > int(hid.KeyBoardKeyInvalid) && !editor_action.IsModifierKey(keyID)
	if hasPrimaryKey {
		parts = append(parts, editor_action.KeyName(keyID))
	}
	if len(parts) == 0 {
		return w.messages().Label("editor.settings.press", "Press a key")
	}
	preview := strings.Join(parts, "+")
	if !hasPrimaryKey {
		preview += "+"
	}
	return preview
}

func (w *SettingsWorkspace) restoreShortcutCaptureButton(state *shortcutCaptureState) {
	if state == nil || state.Button == nil {
		return
	}
	if label := state.Button.InnerLabel(); label != nil {
		label.SetText(state.Original)
	}
	w.setShortcutCaptureButtonActive(state.Button, false)
}

func (w *SettingsWorkspace) setShortcutCaptureButtonActive(button *document.Element, active bool) {
	if w.Doc == nil || button == nil {
		return
	}
	w.Doc.SetElementClasses(button, shortcutCaptureClasses(button, active)...)
	w.delaySetIsSettingKeybinding(active)
}

func shortcutCaptureClasses(button *document.Element, active bool) []string {
	classes := make([]string, 0, len(button.ClassList())+1)
	hasActive := false
	for _, class := range button.ClassList() {
		class = strings.TrimSpace(class)
		if class == "" {
			continue
		}
		if class == "shortcutCaptureActive" {
			hasActive = true
			if !active {
				continue
			}
		}
		classes = append(classes, class)
	}
	if active && !hasActive {
		classes = append(classes, "shortcutCaptureActive")
	}
	return classes
}

func (w *SettingsWorkspace) shortcutConflictMessage(chord editor_action.KeyChord, conflicts []editor_action.BindingConflict) string {
	names := make([]string, 0, len(conflicts))
	for _, conflict := range conflicts {
		names = append(names, conflict.Label)
	}
	sort.Strings(names)
	return w.messages().FormatLabel("editor.settings.conflict", "{key} is already bound to {actions}. Replace the existing binding?", localization.Args{"key": editor_action.FormatKeyChord(chord), "actions": strings.Join(names, ", ")})
}

func (w *SettingsWorkspace) actionDefinitions() map[editor_action.ActionID]editor_action.Definition {
	defs := w.editor.Actions().Definitions()
	out := make(map[editor_action.ActionID]editor_action.Definition, len(defs))
	for _, def := range defs {
		out[def.ID] = def
	}
	return out
}

func (w *SettingsWorkspace) actionLabels() map[editor_action.ActionID]string {
	defs := w.editor.Actions().Definitions()
	out := make(map[editor_action.ActionID]string, len(defs))
	for _, def := range defs {
		out[def.ID] = def.Label
	}
	return out
}

func actionLabel(defs []editor_action.Definition, action editor_action.ActionID) string {
	for _, def := range defs {
		if def.ID == action {
			return def.Label
		}
	}
	return string(action)
}

func containsChord(bindings []editor_action.ActionBinding, chord editor_action.KeyChord) bool {
	for _, binding := range bindings {
		if editor_action.ChordsEqual(binding.Chord, chord) {
			return true
		}
	}
	return false
}
