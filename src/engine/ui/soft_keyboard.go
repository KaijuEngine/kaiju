package ui

import (
	"runtime"
	"strings"

	"kaijuengine.com/platform/windowing"
)

// SetInputMode hints which keyboard to present without changing validation.
func (input *Input) SetInputMode(mode string) {
	input.InputData().inputMode = strings.ToLower(strings.TrimSpace(mode))
}

func (data *inputData) keyboardMode() string {
	if data.inputMode != "" {
		return data.inputMode
	}
	switch data.inputType {
	case InputTypeNumber:
		return "number"
	case InputTypePhone:
		return "tel"
	case InputTypeEmail:
		return "email"
	}
	return "text"
}

func (ui *UI) showKeyboard() {
	if runtime.GOOS != "ios" || ui.Host() == nil || ui.Host().Window == nil || !ui.IsActive() || ui.IsDisabled() {
		return
	}
	w := ui.Host().Window
	switch ui.Type() {
	case ElementTypeInput:
		data := ui.ToInput().InputData()
		if data.isActive && data.keyboardMode() != "none" {
			w.ShowSoftKeyboard(ui, data.keyboardMode(), false, data.inputType == InputTypePassword)
		}
	case ElementTypeTextArea:
		area := ui.ToTextArea()
		if area.IsFocused() && !area.IsReadOnly() {
			w.ShowSoftKeyboard(ui, "text", true, false)
		}
	}
}

func (ui *UI) hideKeyboard() {
	if runtime.GOOS == "ios" && ui.Host() != nil && ui.Host().Window != nil {
		ui.Host().Window.HideSoftKeyboard(ui)
	}
}

// ApplyTextEdit routes system keyboard commits through the same selection,
// validation and change notifications as physical keyboard edits.
func (ui *UI) ApplyTextEdit(action windowing.TextEdit, text string) {
	man := ui.man.Value()
	if man == nil || man.Group.focus != ui || !ui.IsActive() || ui.IsDisabled() || ui.entity.IsDestroyed() {
		return
	}
	switch ui.Type() {
	case ElementTypeInput:
		input := ui.ToInput()
		if !input.IsFocused() {
			return
		}
		switch action {
		case windowing.TextInsert:
			text = strings.ReplaceAll(strings.ReplaceAll(text, "\r", ""), "\n", "")
			input.InsertText(text)
		case windowing.TextBackspace:
			input.backspace(&man.Host.Window.Keyboard)
		case windowing.TextDone:
			// Return explicitly submits even if submit-on-blur is disabled.
			// Mark it handled before blur so a change isn't submitted twice.
			input.InputData().textOnFocus = input.Text()
			input.submit()
			input.RemoveFocus()
		case windowing.TextDismiss:
			input.RemoveFocus()
		}
	case ElementTypeTextArea:
		area := ui.ToTextArea()
		if !area.IsFocused() || area.IsReadOnly() {
			return
		}
		switch action {
		case windowing.TextInsert:
			area.InsertText(text)
		case windowing.TextBackspace:
			area.backspace(&man.Host.Window.Keyboard)
		case windowing.TextDone, windowing.TextDismiss:
			area.RemoveFocus()
		}
	default:
		return
	}
	if action != windowing.TextDismiss {
		ui.requestEvent(EventTypeKeyDown)
		ui.requestEvent(EventTypeKeyUp)
	}
}
