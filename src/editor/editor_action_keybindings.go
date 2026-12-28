/******************************************************************************/
/* editor_action_keybindings.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"slices"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/platform/hid"
)

func (ed *Editor) processActionPaletteShortcut(kb *hid.Keyboard) bool {
	if ed.stageView.IsFlyCameraInputActive() || ed.IsInputFocused() {
		ed.actionPaletteKey.pending = false
		ed.actionPaletteKey.moved = false
		return false
	}
	spacePressed := actionBindingMatches(kb, editor_action.KeyChord{Keys: []int{hid.KeyboardKeySpace}})
	if spacePressed {
		ed.actionPaletteKey.pending = false
		for _, binding := range ed.actionBindings() {
			if isPaletteTap(binding) {
				ed.actionPaletteKey.pending = true
				break
			}
		}
		ed.actionPaletteKey.moved = false
	}
	if ed.actionPaletteKey.pending {
		mouse := &ed.host.Window.Mouse
		if (!spacePressed && mouse.Moved()) || mouse.Held(hid.MouseButtonLeft) ||
			mouse.Held(hid.MouseButtonMiddle) || mouse.Held(hid.MouseButtonRight) {
			ed.actionPaletteKey.moved = true
		}
		if kb.KeyUp(hid.KeyboardKeySpace) {
			open := !ed.actionPaletteKey.moved && !kb.HasModifier()
			ed.actionPaletteKey.pending = false
			ed.actionPaletteKey.moved = false
			if open {
				ed.Actions().Run(editor_action.Request{
					ID:     ActionEditorOpenPalette,
					Source: editor_action.SourceKeybind,
				})
				return true
			}
		}
	}
	return false
}

// Only an unmodified Space is delayed so Space-drag can pan the viewport.
func isPaletteTap(binding editor_action.ActionBinding) bool {
	c := binding.Chord
	return binding.Enabled && binding.Action == ActionEditorOpenPalette &&
		!c.Ctrl && !c.CtrlOrMeta && !c.Meta && !c.Shift && !c.Alt &&
		len(c.Keys) == 1 && c.Keys[0] == int(hid.KeyboardKeySpace)
}

func (ed *Editor) processActionKeyBindings(kb *hid.Keyboard) bool {
	if ed.IsInputFocused() || ed.stageView.IsFlyCameraInputActive() {
		return false
	}
	for _, binding := range ed.actionBindings() {
		if !binding.Enabled || isPaletteTap(binding) {
			continue
		}
		if binding.Workspace != "" {
			if ed.currentWorkspace == nil || ed.currentWorkspace.ID() != binding.Workspace {
				continue
			}
		}
		if !actionBindingMatches(kb, binding.Chord) {
			continue
		}
		result := ed.Actions().Run(editor_action.Request{
			ID:     binding.Action,
			Params: binding.Params,
			Source: editor_action.SourceKeybind,
		})
		return result.OK
	}
	return false
}

func (ed *Editor) actionBindings() []editor_action.ActionBinding {
	return ed.Actions().ActiveBindings(ed.settings.ActionBindings)
}

func actionBindingMatches(kb *hid.Keyboard, chord editor_action.KeyChord) bool {
	return matchesKeyPress(kb, chord.Keys, func(p hid.KeyPress) bool {
		if p.Shift != chord.Shift || p.Alt != chord.Alt {
			return false
		}
		if chord.CtrlOrMeta {
			return p.HasCtrlOrMeta() && (!chord.Ctrl || p.Ctrl) && (!chord.Meta || p.Meta)
		}
		return p.Ctrl == chord.Ctrl && p.Meta == chord.Meta
	})
}

// Single keys can be released before polling. Multiple non-modifier keys
// still require simultaneous holds, since separate taps needn't overlap.
func matchesKeyPress(kb *hid.Keyboard, keys []hid.KeyboardKey, modifiers func(hid.KeyPress) bool) bool {
	if len(keys) > 1 {
		for _, key := range keys {
			if !kb.KeyHeld(key) {
				return false
			}
		}
	}
	for _, p := range kb.KeyPresses() {
		if slices.Contains(keys, p.Key) && modifiers(p) {
			return true
		}
	}
	return false
}
