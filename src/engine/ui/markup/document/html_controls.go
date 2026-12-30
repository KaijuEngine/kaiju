package document

import (
	"fmt"
	"strings"
	"weak"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
)

func selectOptions(e *Element) ([]ui.SelectOption, int) {
	var options []ui.SelectOption
	selected, first := -1, -1
	for _, child := range e.Children {
		if !child.IsSelectOption() {
			continue
		}
		name := strings.TrimSpace(child.textContent())
		value := name
		if child.HasAttribute("value") {
			value = child.Attribute("value")
		}
		disabled := child.HasAttribute("disabled")
		if !disabled && first < 0 {
			first = len(options)
		}
		if child.HasAttribute("selected") || e.HasAttribute("value") && value == e.Attribute("value") {
			selected = len(options)
		}
		options = append(options, ui.SelectOption{Name: name, Value: value, Disabled: disabled})
	}
	if selected < 0 {
		selected = first
	}
	return options, selected
}

// A combinator can depend on another element's state. Keep the observers on
// that source so a check or focus change rematches only its affected subjects.
func (e *Element) ObserveControlState(subject *Element) {
	if e.doc.Value() == nil {
		return
	}
	if e.dependents == nil {
		e.dependents = make(map[*Element]style.RuleInvoke)
	}
	e.dependents[subject] |= 0
}

func (e *Element) ObserveSelectorState(subject *Element, mask style.RuleInvoke) bool {
	if mask == 0 {
		return true
	}
	if e.UI == nil || e.doc.Value() == nil {
		return false
	}
	e.ObserveControlState(subject)
	e.dependents[subject] |= mask
	for _, binding := range []struct {
		bit     style.RuleInvoke
		on, off ui.EventType
	}{
		{style.RuleInvokeHover, ui.EventTypeEnter, ui.EventTypeExit},
		{style.RuleInvokeFocus, ui.EventTypeFocus, ui.EventTypeBlur},
		{style.RuleInvokeActive, ui.EventTypeDown, ui.EventTypeUp},
	} {
		if mask&binding.bit == 0 || e.observed&binding.bit != 0 {
			continue
		}
		e.observed |= binding.bit
		e.UI.AddEvent(binding.on, func() { e.updateSourceState(binding.bit, true) })
		e.UI.AddEvent(binding.off, func() { e.updateSourceState(binding.bit, false) })
	}
	return mask.Matches(e.sourceState)
}

func (e *Element) updateSourceState(bit style.RuleInvoke, on bool) {
	before := e.sourceState
	if on {
		e.sourceState |= bit
	} else {
		e.sourceState &^= bit
	}
	if e.sourceState != before {
		e.rematchDependents(bit)
	}
}

func (e *Element) rematchDependents(bit style.RuleInvoke) {
	d := e.doc.Value()
	if d == nil || d.stylizer == nil {
		return
	}
	z, ok := d.stylizer.(elementStylizer)
	if !ok {
		d.ApplyStyles()
		return
	}
	for subject, mask := range e.dependents {
		if subject.doc.Value() == d && (bit == 0 || mask&bit != 0) {
			z.ApplyElementStyles(d.style, d, subject)
		}
	}
}

func (d *Document) formOwner(e *Element) *Element {
	if e.HasAttribute("form") {
		form, _ := d.GetElementById(e.Attribute("form"))
		if form != nil && form.Data == "form" {
			return form
		}
		return nil
	}
	for p := e.Parent.Value(); p != nil; p = p.Parent.Value() {
		if p.Data == "form" {
			return p
		}
	}
	return nil
}

func (d *Document) resetForm(form *Element) {
	for _, e := range d.Elements {
		if e.UI == nil || !(e.IsInput() || e.IsSelect() || e.IsTextArea()) || d.formOwner(e) != form {
			continue
		}
		switch e.UI.Type() {
		case ui.ElementTypeCheckbox:
			e.UI.ToCheckbox().SetCheckedWithoutEvent(e.HasAttribute("checked"))
			d.checkedChanged(e)
		case ui.ElementTypeInput:
			e.UI.ToInput().SetTextWithoutEvent(e.Attribute("value"))
		case ui.ElementTypeTextArea:
			e.UI.ToTextArea().SetTextWithoutEvent(e.textAreaInitialValue())
		case ui.ElementTypeSelect:
			_, selected := selectOptions(e)
			e.UI.ToSelect().PickOptionWithoutEvent(selected)
			e.rematchDependents(0)
		case ui.ElementTypeSlider:
			e.UI.ToSlider().SetValueWithoutEvent(e.sliderInitialValue())
		}
	}
}

func (d *Document) checkedChanged(e *Element) {
	if e.UI.ToCheckbox().IsChecked() && strings.EqualFold(e.Attribute("type"), "radio") && e.Attribute("name") != "" {
		form := d.formOwner(e)
		for _, peer := range d.GetElementsByTagName("input") {
			if peer != e && peer.doc.Value() == d && strings.EqualFold(peer.Attribute("type"), "radio") && peer.Attribute("name") == e.Attribute("name") && d.formOwner(peer) == form && peer.UI.ToCheckbox().IsChecked() {
				peer.UI.ToCheckbox().SetCheckedWithoutEvent(false)
				peer.rematchDependents(0)
			}
		}
	}
	e.rematchDependents(0)
}

func (d *Document) labelControl(e *Element) *Element {
	if e.HasAttribute("for") {
		target, _ := d.GetElementById(e.Attribute("for"))
		return target
	}
	for _, c := range e.Children {
		if c.IsInput() || c.IsSelect() || c.IsTextArea() {
			return c
		}
		if t := d.labelControl(c); t != nil {
			return t
		}
	}
	return nil
}

func (d *Document) bindControl(e *Element) {
	if e.UI == nil || e.doc.Value() == d {
		return
	}
	e.doc = weak.Make(d)
	if d.StandardsMode {
		d.bindDisclosure(e)
		if d.focusable(e) || e.Data == "label" || e.Data == "summary" {
			e.UI.AddEvent(ui.EventTypeDown, func() { d.setPointerFocus(true) })
		}
	}
	if e.UI.IsType(ui.ElementTypeCheckbox) {
		// During initialization the last checked radio in source order wins.
		if e.UI.ToCheckbox().IsChecked() {
			d.checkedChanged(e)
		}
		e.UI.AddEvent(ui.EventTypeChange, func() { d.checkedChanged(e) })
	}
	if e.IsSelect() {
		e.UI.AddEvent(ui.EventTypeChange, func() { e.rematchDependents(0); e.UI.SetDirty(ui.DirtyTypeLayout) })
	}
	if e.IsButton() || e.IsSelect() || e.UI.IsType(ui.ElementTypeCheckbox) || e.HasAttribute("tabindex") || d.StandardsMode && e.isHyperlink() {
		e.UI.AddEvent(ui.EventTypeDown, func() { d.FocusElement(e) })
		e.UI.AddEvent(ui.EventTypeClick, func() { d.FocusElement(e) })
		// Only acts on the focused element, which every press updates.
		e.UI.AddStateMissEvent(func() {
			if d.FocusedUI() == e.UI {
				d.FocusElement(nil)
			}
		})
	}
	if d.StandardsMode && e.Data == "a" {
		e.UI.AddEvent(ui.EventTypeClick, func() { d.followLink(e) })
	}
	if e.IsButton() {
		e.UI.AddEvent(ui.EventTypeClick, func() {
			if d.uiMan == nil || e.UI.IsDisabled() {
				return
			}
			form := d.formOwner(e)
			buttonType := strings.ToLower(e.Attribute("type"))
			if d.StandardsMode && e.Data == "button" && (e.HasAttribute("commandfor") || e.HasAttribute("command")) {
				if form == nil || buttonType == "button" {
					d.invokeDialogCommand(e)
					return
				}
				// A form-owned command button in the auto state neither
				// submits its form nor invokes the command.
				if buttonType != "submit" && buttonType != "reset" {
					return
				}
			}
			if form == nil {
				return
			}
			if buttonType == "reset" {
				d.resetForm(form)
			} else if strings.EqualFold(form.Attribute("method"), "dialog") && buttonType != "button" {
				for p := form.Parent.Value(); p != nil; p = p.Parent.Value() {
					if p.Data == "dialog" {
						d.CloseDialog(p)
						break
					}
				}
			}
		})
	}
	if e.Data == "label" {
		e.UI.AddEvent(ui.EventTypeClick, func() {
			target := d.labelControl(e)
			if target != nil && target.UI != nil && !target.UI.IsDisabled() {
				d.FocusElement(target)
				if target.UI.IsType(ui.ElementTypeCheckbox) {
					target.UI.ExecuteEvent(ui.EventTypeClick)
				}
			}
		})
	}
	if e.Data == "dialog" && !e.HasAttribute("open") {
		e.UI.Hide()
	}
}

func (d *Document) SetChecked(e *Element, value bool) error {
	if e == nil || e.UI == nil || !e.UI.IsType(ui.ElementTypeCheckbox) {
		return fmt.Errorf("target is not a checkbox or radio")
	}
	e.UI.ToCheckbox().SetCheckedWithoutEvent(value)
	d.checkedChanged(e)
	return nil
}

func (d *Document) FocusedUI() *ui.UI {
	if d.uiMan == nil {
		return nil
	}
	return d.uiMan.Group.Focused()
}

// Text editors need keyboard feedback even when first activated by a pointer.
func (e *Element) IsFocusVisible() bool {
	d := e.doc.Value()
	return d != nil && e.UI != nil && d.FocusedUI() == e.UI &&
		(!d.pointerFocus || e.UI.IsType(ui.ElementTypeInput) || e.UI.IsType(ui.ElementTypeTextArea))
}

func (d *Document) setPointerFocus(pointer bool) {
	if d.pointerFocus == pointer {
		return
	}
	d.pointerFocus = pointer
	// A modality change can change :focus-visible on the already-focused
	// control, without a focus or blur event.
	if focus := d.FocusedUI(); focus != nil {
		for _, e := range d.Elements {
			if e.UI == focus {
				e.rematchDependents(style.RuleInvokeFocus)
				break
			}
		}
	}
}

func (d *Document) FocusElement(e *Element) {
	if d.uiMan == nil {
		return
	}
	d.fragmentStart = weak.Pointer[Element]{}
	if e == nil {
		d.uiMan.Group.Focus(nil)
		return
	}
	if d.modal != nil {
		p := e
		for p != nil && p != d.modal {
			p = p.Parent.Value()
		}
		if p == nil {
			return
		}
	}
	d.uiMan.Group.Focus(e.UI)
}

var textCursor = windowing.CSSCursor{CSS: "text", Fallback: "text"}

func (e *Element) inheritedCursor() *windowing.CSSCursor {
	var cursor *windowing.CSSCursor
	for p := e; p != nil; p = p.Parent.Value() {
		if p.cursor != nil {
			cursor = p.cursor
			break
		}
	}
	// The markup enter handler runs after the widget's own hover handler.
	// Resolve auto on the hovered control so it keeps its editing cursor.
	if cursor == nil || cursor.Fallback == "auto" && cursor.Pixels == nil {
		if e != nil && e.UI != nil && !e.UI.IsDisabled() &&
			(e.UI.IsType(ui.ElementTypeInput) || e.UI.IsType(ui.ElementTypeTextArea)) {
			return &textCursor
		}
	}
	return cursor
}

func (e *Element) SetCursorStyle(values style.Values) error {
	d := e.doc.Value()
	if d == nil || d.uiMan == nil {
		return nil
	}
	raw := values.CSS()
	if values.Keyword() == "inherit" || values.Keyword() == "unset" {
		e.cursor = nil
	} else {
		if d.cursorCache == nil {
			d.cursorCache = make(map[string]*windowing.CSSCursor)
		}
		c := d.cursorCache[raw]
		if c == nil {
			v, err := values.Cursor()
			if err != nil {
				return err
			}
			c, err = windowing.LoadCSSCursor(raw, v)
			if err != nil {
				return err
			}
			d.cursorCache[raw] = c
		}
		e.cursor = c
	}
	e.BindCursor()
	return nil
}

func (e *Element) BindCursor() {
	d := e.doc.Value()
	if !e.cursorBound && e.UI != nil && d != nil && d.uiMan != nil && d.uiMan.Host != nil && d.uiMan.Host.Window != nil {
		e.cursorBound = true
		window := d.uiMan.Host.Window
		e.UI.AddEvent(ui.EventTypeEnter, func() { window.ApplyCSSCursor(e.inheritedCursor()) })
		e.UI.AddEvent(ui.EventTypeExit, func() { window.ApplyCSSCursor(e.Parent.Value().inheritedCursor()) })
	}
}

// PauseKeyboardNavigation lets a nested interactive surface own navigation
// keys without disabling the surrounding document's pointer controls.
func (d *Document) PauseKeyboardNavigation(paused bool) { d.navigationPaused = paused }

// Use the document's tab order for standards-mode markup. Native editing and
// text input continue through the widget's existing keyboard handler.
func (d *Document) EnableKeyboardNavigation() {
	if d.keyboardBound || d.uiMan == nil {
		return
	}
	d.keyboardBound = true
	for _, e := range d.Elements {
		if e.UI != nil {
			setNextFocusableElement(e.UI, nil)
		}
	}
	d.bindKeyboard(d.uiMan.Host.Window)
}

func (d *Document) bindKeyboard(w *windowing.Window) {
	if old := d.keyboardWindow.Value(); old != nil {
		old.Keyboard.RemoveKeyCallback(d.keyboardCallback)
	}
	owner := weak.Make(d)
	d.keyboardWindow = weak.Make(w)
	d.keyboardCallback = w.Keyboard.AddKeyCallback(func(key int, state hid.KeyState) {
		if state != hid.KeyStateDown && state != hid.KeyStatePressedAndReleased {
			return
		}
		d := owner.Value()
		if d == nil || d.navigationPaused || d.uiMan == nil || d.uiMan.IsUpdateDisabled() || !d.IsActive() {
			return
		}
		if d.uiMan.Host == nil || d.uiMan.Host.Window != w {
			return
		}
		focused := d.uiMan.Group.Focused()
		if focused != nil {
			belongs := false
			for _, e := range d.Elements {
				if e.UI == focused {
					belongs = true
					break
				}
			}
			if !belongs {
				return
			}
		}
		name := ""
		switch key {
		case hid.KeyboardKeyTab:
			name = "Tab"
			if w.Keyboard.HasShift() {
				name = "Shift+Tab"
			}
		case hid.KeyboardKeyEscape:
			name = "Escape"
		case hid.KeyboardKeyEnter, hid.KeyboardKeyReturn:
			name = "Enter"
		case hid.KeyboardKeySpace:
			name = "Space"
		default:
			return
		}
		if (name == "Space" || name == "Enter") && focused != nil && (focused.IsType(ui.ElementTypeInput) || focused.IsType(ui.ElementTypeTextArea)) {
			return
		}
		d.uiMan.Host.RunNextFrame(func() {
			if !d.navigationPaused && d.uiMan != nil && !d.uiMan.IsUpdateDisabled() &&
				d.uiMan.Host != nil && d.uiMan.Host.Window == w {
				d.HandleKey(name)
			}
		})
	})
}
