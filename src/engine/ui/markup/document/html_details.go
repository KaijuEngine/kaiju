package document

import (
	"weak"

	"golang.org/x/net/html"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/rendering"
)

// Only the first summary child controls a details element. Other summaries
// participate in its collapsible content like any other child.
func (e *Element) isDisclosureSummary() bool {
	if e.Type != html.ElementNode || e.Data != "summary" {
		return false
	}
	return e.Parent.Value().firstSummary() == e
}

func (e *Element) firstSummary() *Element {
	if e == nil || e.Type != html.ElementNode || e.Data != "details" {
		return nil
	}
	for _, child := range e.Children {
		if child.Type == html.ElementNode && child.Data == "summary" {
			return child
		}
	}
	return nil
}

// SyncDisclosureVisibility also runs after reparenting or changing the open
// attribute. Author display rules continue to apply to the content when open.
func (e *Element) SyncDisclosureVisibility() {
	parent := e.Parent.Value()
	hidden := parent != nil && parent.Data == "details" && !parent.HasAttribute("open") && !e.isDisclosureSummary()
	e.UI.SetDisclosureHidden(hidden)
	if e.Type == html.ElementNode && e.Data == "details" {
		if d := e.doc.Value(); d != nil {
			d.syncSummary(e)
		}
	}
}

func (d *Document) activateSummary(summary *Element) {
	if !summary.isDisclosureSummary() || !summary.UI.IsActive() {
		return
	}
	details := summary.Parent.Value()
	d.toggleDetails(details, summary)
}

func (d *Document) toggleDetails(details, focus *Element) {
	d.FocusElement(focus)
	if details.HasAttribute("open") {
		details.RemoveAttribute("open")
	} else {
		details.SetAttribute("open", "")
	}
}

func (d *Document) bindDisclosure(e *Element) {
	e.SyncDisclosureVisibility()
	if e.Type == html.ElementNode && e.Data == "summary" {
		e.UI.AddEvent(ui.EventTypeDown, func() {
			if e.isDisclosureSummary() {
				d.FocusElement(e)
			}
		})
		e.UI.AddEvent(ui.EventTypeClick, func() { d.activateSummary(e) })
		// Only acts on the focused element, which every press updates.
		e.UI.AddStateMissEvent(func() {
			if d.FocusedUI() == e.UI {
				d.FocusElement(nil)
			}
		})
	}
}

func (e *Element) detailsAttributeChanged(key string) {
	if key != "open" || e.Type != html.ElementNode || e.Data != "details" {
		return
	}
	d := e.doc.Value()
	if d == nil || !d.StandardsMode {
		return
	}
	d.syncSummary(e)
	for _, child := range e.Children {
		if child.UI != nil {
			child.SyncDisclosureVisibility()
		}
	}
	if focus := d.FocusedUI(); focus != nil && !focus.IsActive() {
		d.FocusElement(nil)
	}
	if d.stylizer != nil {
		// Attribute selectors can affect boxes outside the disclosure too.
		d.ApplyStyles()
	}
}

// The default summary belongs to the user agent, outside the authored DOM.
// Put its pooled panel in the first visual slot, just like an explicit summary.
func (d *Document) syncSummary(details *Element) {
	summary := details.firstSummary()
	fallback := d.defaultSummaries[details]
	slot := 0
	if details.Generated[0] != nil {
		slot++ // Keep the author's ::before ahead of the summary slot.
	}
	if summary != nil {
		if fallback != nil {
			if d.FocusedUI() == details.UI {
				d.FocusElement(nil)
			}
			d.uiMan.Host.DestroyEntity(fallback.UI.Entity())
			delete(d.defaultSummaries, details)
		}
		if summary.UI != nil {
			details.UIPanel.InsertChild(summary.UI, slot)
		}
		return
	}
	if fallback == nil {
		fallback = &Element{Type: html.ElementNode, Data: "summary", Parent: weak.Make(details), doc: weak.Make(d)}
		panel := d.uiMan.Add().ToPanel()
		panel.Init(nil, ui.ElementTypePanel)
		panel.EnableCSSPaint()
		panel.SetCSSDisplay(ui.CSSDisplayBlock)
		fallback.UI, fallback.UIPanel = panel.Base(), panel
		fallback.Stylizer.element = weak.Make(fallback)
		fallback.UI.Layout().Stylizer = &fallback.Stylizer
		label := d.uiMan.Add().ToLabel()
		label.Init("Details")
		label.SetJustify(rendering.FontJustifyLeft)
		label.SetBaseline(rendering.FontBaselineLineBox)
		panel.AddChild(label.Base())
		fallback.Children = []*Element{{Type: html.TextNode, Data: "Details", UI: label.Base(), Parent: weak.Make(fallback), doc: weak.Make(d)}}
		details.UIPanel.InsertChild(fallback.UI, slot)
		fallback.UI.AddEvent(ui.EventTypeDown, func() { d.setPointerFocus(true) })
		fallback.UI.AddEvent(ui.EventTypeClick, func() { d.toggleDetails(details, details) })
		if d.defaultSummaries == nil {
			d.defaultSummaries = make(map[*Element]*Element)
		}
		d.defaultSummaries[details] = fallback
	}
	shape := "disclosure-closed"
	if details.HasAttribute("open") {
		shape = "disclosure-open"
	}
	fallback.Stylizer.ReplaceRules(fallback.InlineDeclarations("display:list-item;list-style-type:" + shape + ";list-style-position:inside;font-size:inherit;font-family:inherit;line-height:inherit;color:inherit"))
}
