package settings_workspace

import (
	"strconv"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/engine/ui/markup/document"
)

func (w *SettingsWorkspace) setupUIScale() {
	sel := w.element("UIScalePercent").UI.ToSelect()
	current := w.editorSettings.UIScalePercent
	sel.AddOption(w.messages().Label("editor.settings.automatic", "Automatic"), "0")
	for percent := editor_settings.MinUIScalePercent; percent <= editor_settings.MaxUIScalePercent; percent += 25 {
		value := strconv.Itoa(percent)
		sel.AddOption(value+"%", value)
	}
	sel.AddOption(w.messages().Label("editor.settings.custom", "Custom"), "custom")
	sel.PickOptionByLabelWithoutEvent(strconv.Itoa(current))
	custom := sel.Value() == ""
	if custom {
		sel.PickOptionByLabelWithoutEvent("custom")
		w.element("customScalePercent").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(current))
	}
	w.element("scaleError").UI.Hide()
	w.element("customScale").UI.SetVisibility(custom)
}

func selectedScaleText(percent int) string {
	if percent == 0 {
		return ""
	}
	return strconv.Itoa(percent)
}

func (w *SettingsWorkspace) selectUIScale(e *document.Element) {
	value := e.UI.ToSelect().Value()
	w.element("scaleError").UI.Hide()
	w.element("customScale").UI.SetVisibility(value == "custom")
	if value == "custom" {
		input := w.element("customScalePercent").UI.ToInput()
		input.SetTextWithoutEvent(selectedScaleText(w.editorSettings.UIScalePercent))
		input.Focus()
		input.SelectAll()
		return
	}
	if percent, err := strconv.Atoi(value); err == nil {
		w.applyUIScale(percent)
	}
}

func (w *SettingsWorkspace) submitUIScale(e *document.Element) {
	// A queued blur from the input must not supersede a new preset.
	if w.element("UIScalePercent").UI.ToSelect().Value() != "custom" {
		return
	}
	input := e.UI.ToInput()
	// Enter finishes the edit. Otherwise a later Escape can restore the
	// text from before Enter while the window keeps the committed scale.
	if input.IsFocused() {
		input.SetSubmitOnBlur(false)
		input.RemoveFocus()
		input.SetSubmitOnBlur(true)
	}
	percent, err := strconv.Atoi(input.Text())
	invalid := err != nil || percent < editor_settings.MinUIScalePercent || percent > editor_settings.MaxUIScalePercent
	w.element("scaleError").UI.SetVisibility(invalid)
	if invalid {
		input.SetTextWithoutEvent(selectedScaleText(w.editorSettings.UIScalePercent))
		w.setHelp(w.messages().Label("editor.settings.badScale", "Invalid UI scale"), w.messages().Label("editor.settings.badScaleHelp", "Enter a whole percentage from 100 to 300."))
		return
	}
	input.SetTextWithoutEvent(strconv.Itoa(percent))
	w.fieldHelp(e)
	w.applyUIScale(percent)
}

func (w *SettingsWorkspace) applyUIScale(percent int) {
	if percent == w.editorSettings.UIScalePercent {
		return
	}
	if w.editorBeforeEdit == nil {
		w.editorBeforeEdit = editorGroups(w.editorSettings)
	}
	w.editorSettings.UIScalePercent = percent
	w.tooltips.Hide()
	w.Host.Window.SetUIScaleOverride(float32(percent) / 100)
	// Reflow runs next frame. Reveal the control after layout without moving
	// keyboard focus away from the field the user tabbed to.
	doc := w.Doc
	w.Host.RunAfterFrames(2, func() {
		if w.Doc == doc && doc.IsActive() {
			control := w.element("UIScalePercent").UI
			if control.IsActive() {
				w.element("settingsScroll").UIPanel.ScrollToChild(control)
			}
		}
	})
}
