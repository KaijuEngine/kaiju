package document

import (
	"fmt"
	"strings"
	"weak"

	"golang.org/x/net/html"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/matrix"
)

func (d *Document) invokeDialogCommand(button *Element) {
	target, ok := d.GetElementById(button.Attribute("commandfor"))
	if !ok || target.Data != "dialog" || target.UI == nil {
		return
	}
	switch strings.ToLower(button.Attribute("command")) {
	case "show-modal":
		if !target.HasAttribute("open") {
			d.ShowDialog(target, true)
		}
	case "close", "request-close":
		if target.HasAttribute("open") {
			d.CloseDialog(target)
		}
	}
}

func (d *Document) ShowDialog(e *Element, modal bool) error {
	if e == nil || e.Data != "dialog" || e.UI == nil {
		return fmt.Errorf("target is not a dialog")
	}
	if e.HasAttribute("open") {
		if (d.modal == e) != modal {
			return fmt.Errorf("dialog is already open in a different mode")
		}
		return nil
	}
	e.SetAttribute("open", "")
	e.UI.Show()
	if modal {
		if d.modal != nil {
			d.CloseDialog(d.modal)
		}
		d.restoreFocus = d.uiMan.Group.Focused()
		d.modal = e
		e.UI.Entity().SetParent(nil)
		back := d.uiMan.Add().ToPanel()
		back.Init(nil, ui.ElementTypePanel)
		back.EnableCSSPaint()
		back.DontFitContent()
		d.backdrop = &Element{Type: html.ElementNode, Data: "::backdrop", UI: back.Base(), UIPanel: back, GeneratedOwner: weak.Make(e), doc: weak.Make(d)}
		d.backdrop.Stylizer.element = weak.Make(d.backdrop)
		back.Base().Layout().Stylizer = &d.backdrop.Stylizer
		d.uiMan.SetModalLayer(e.UI, back.Base())
	}
	d.ApplyStyles()
	d.FocusElement(d.dialogFocusTarget(e))
	return nil
}

func (d *Document) dialogFocusTarget(dialog *Element) *Element {
	var first, autofocus *Element
	var visit func(*Element)
	visit = func(e *Element) {
		// Opening a dialog changes selectors immediately, while layout
		// normally applies their display/visibility changes next frame.
		if e.UI == nil {
			return
		}
		if e.Stylizer.HasPendingStyle() {
			e.Stylizer.ProcessPendingStyle(e.UI.Layout())
		}
		if !e.UI.IsActive() {
			return
		}
		if !e.UI.IsDisabled() && e.HasAttribute("autofocus") && (e == dialog || d.focusable(e)) {
			autofocus = e
			return
		}
		if first == nil && e != dialog && d.inTabOrder(e) {
			first = e
		}
		for _, child := range e.Children {
			visit(child)
			if autofocus != nil {
				return
			}
		}
	}
	visit(dialog)
	if autofocus != nil {
		return autofocus
	}
	if first != nil {
		return first
	}
	return dialog
}
func (d *Document) CloseDialog(e *Element) error {
	if e == nil || e.Data != "dialog" {
		return fmt.Errorf("target is not a dialog")
	}
	e.RemoveAttribute("open")
	e.UI.Hide()
	if d.modal == e {
		d.uiMan.SetModalLayer(nil, nil)
		d.backdrop.Stylizer.ReleaseStyle()
		d.uiMan.Host.DestroyEntity(d.backdrop.UI.Entity())
		d.modal, d.backdrop = nil, nil
		p := e.Parent.Value()
		if p != nil && p.UIPanel != nil {
			p.UIPanel.InsertChild(e.UI, p.IndexOfChild(e))
		}
		d.uiMan.Group.Focus(d.restoreFocus)
		d.restoreFocus = nil
	}
	d.ApplyStyles()
	return nil
}
func (d *Document) SetBackdropRules(e *Element, list []style.Rule) {
	if d.modal != e || d.backdrop == nil {
		return
	}
	d.backdrop.Stylizer.ReplaceRules(list)
}

func (e *Element) layoutDialog() {
	d := e.doc.Value()
	if d == nil || e.UI == nil {
		return
	}
	if e.Data != "dialog" && d.backdrop != e {
		return
	}
	w := d.uiMan.Host.Window
	if e.Data == "dialog" {
		e.UIPanel.SetDialogStaticPosition(e != d.modal && e.cssUsedDeclaration("top", "auto", false) == "auto" && e.cssUsedDeclaration("left", "auto", false) == "auto")
	}
	if d.backdrop == e {
		e.UI.Layout().Scale(float32(w.GameWidth()), float32(w.GameHeight()))
	} else if e == d.modal {
		e.UI.Layout().SetPositioning(ui.PositioningFixed)
		size := e.UI.Layout().PixelSize()
		e.UI.Layout().SetRowLayoutOffset(matrix.Vec2{})
		// Top-layer centering replaces the CSS offsets from the original containing block.
		e.UI.Layout().SetInnerOffset(0, 0, 0, 0)
		e.UI.Layout().SetOffset((float32(w.GameWidth())-float32(size.X()))/2, (float32(w.GameHeight())-float32(size.Y()))/2)
	}
}

func (d *Document) HandleKey(key string) error {
	d.setPointerFocus(false)
	focused := d.uiMan.Group.Focused()
	switch key {
	case "Escape":
		if d.modal != nil {
			return d.CloseDialog(d.modal)
		}
	case "Space", "Enter":
		if focused != nil && !focused.IsDisabled() {
			for details := range d.defaultSummaries {
				if focused == details.UI {
					d.toggleDetails(details, details)
					return nil
				}
			}
			// Checkboxes and radios use Space for keyboard activation.
			if key == "Enter" && focused.IsType(ui.ElementTypeCheckbox) {
				return nil
			}
			if key == "Space" && d.StandardsMode {
				for _, e := range d.GetElementsByTagName("a") {
					if e.UI == focused && e.isHyperlink() {
						return nil
					}
				}
			}
			focused.ExecuteEvent(ui.EventTypeClick)
		}
	case "Tab", "Shift+Tab":
		var first, next *Element
		start := d.fragmentStart.Value()
		after := focused == nil && start == nil
		for i := range d.Elements {
			index := i
			if key == "Shift+Tab" {
				index = len(d.Elements) - 1 - i
			}
			e := d.Elements[index]
			if focused == nil && start == e {
				after = true
				continue
			}
			if !d.inTabOrder(e) {
				if e.UI != nil && focused == e.UI {
					after = true
				}
				continue
			}
			if d.modal != nil {
				p := e.Parent.Value()
				for p != nil && p != d.modal {
					p = p.Parent.Value()
				}
				if p == nil {
					continue
				}
			}
			if first == nil {
				first = e
			}
			if after {
				next = e
				break
			}
			after = e.UI == focused
		}
		if next == nil {
			next = first
		}
		d.FocusElement(next)
		if next != nil && next.UI == d.FocusedUI() && next.UI.IsType(ui.ElementTypeInput) {
			next.UI.ToInput().SelectAll()
		}
	default:
		return fmt.Errorf("unsupported document key %q", key)
	}
	return nil
}
