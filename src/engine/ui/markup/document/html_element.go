/******************************************************************************/
/* html_element.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document

import (
	"slices"
	"strings"
	"weak"

	"golang.org/x/net/html"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
)

type Element struct {
	inlineSource string
	inlineRules  []style.Rule
	Type         html.NodeType
	Data         string
	namespace    string
	inlineSVG    string
	attr         []html.Attribute
	UI           *ui.UI
	UIPanel      *ui.Panel
	Parent       weak.Pointer[Element]
	Children     []*Element
	// Generated boxes are UI children, never authored/queryable DOM children.
	Generated             [2]*Element
	GeneratedOwner        weak.Pointer[Element]
	doc                   weak.Pointer[Document]
	dependents            map[*Element]style.RuleInvoke
	observed, sourceState style.RuleInvoke
	cursor                *windowing.CSSCursor
	cursorBound           bool
	formattedText         string
	hasFormattedText      bool
	progressParts         [2]*Element
	Stylizer              ElementLayoutStylizer
	UIEventIds            [ui.EventTypeEnd][]events.Id
	// classes caches the class attribute split on spaces while classesParsed
	// is set. Every change to the class attribute refreshes it, so selector
	// matching never splits it.
	classes       []string
	classesParsed bool
	// collapsed is collapsedFrom, the Data last formatted, with its
	// whitespace collapsed (see collapsedData).
	collapsed     string
	collapsedFrom string
}

// ClassList returns a copy of the element's class list (see Classes).
func (e *Element) ClassList() []string {
	return slices.Clone(e.Classes())
}

// Classes returns the class attribute split on spaces. The slice is shared
// with the element, so don't modify it; ClassList returns a copy.
func (e *Element) Classes() []string {
	if e.classesParsed {
		return e.classes
	}
	return strings.Split(e.Attribute("class"), " ")
}

func (e *Element) HasClass(class string) bool {
	return slices.Contains(e.Classes(), class)
}

func (e *Element) parseClasses() {
	e.classes, e.classesParsed = strings.Split(e.Attribute("class"), " "), true
}

// SetAttribute sets an attribute on the HTML element. If the attribute key is
// "class", it parses the value as space-separated class names and sets them
// using SetClasses. Otherwise, it updates the existing attribute or adds a new
// one to the element's attribute list.
func (e *Element) SetAttribute(key, value string) {
	if key == "class" {
		e.SetClasses(strings.Split(value, " ")...)
		return
	}
	e.markStylesStale(key)
	e.setAttribute(key, value)
}

// setAttribute sets an attribute other than class, leaving the document's
// styles to the caller.
func (e *Element) setAttribute(key, value string) {
	for i := range e.attr {
		if e.attr[i].Key == key {
			e.attr[i].Val = value
			return
		}
	}
	e.attr = append(e.attr, html.Attribute{
		Key: key,
		Val: value,
	})
	e.detailsAttributeChanged(key)
}

func (e *Element) RemoveAttribute(key string) {
	if e.HasAttribute(key) {
		e.markStylesStale(key)
		e.removeAttribute(key)
	}
}

func (e *Element) removeAttribute(key string) {
	for i := range e.attr {
		if e.attr[i].Key == key {
			e.attr = slices.Delete(e.attr, i, i+1)
			if key == "class" {
				e.parseClasses()
			}
			e.detailsAttributeChanged(key)
			return
		}
	}
}

func (e *Element) SetClasses(classes ...string) {
	e.markStylesStale("class")
	e.setClasses(classes)
}

func (e *Element) setClasses(classes []string) {
	const classKey = "class"
	for i := range e.attr {
		if e.attr[i].Key == classKey {
			e.attr = slices.Delete(e.attr, i, i+1)
			break
		}
	}
	e.attr = append(e.attr, html.Attribute{
		Key: classKey,
		Val: strings.Join(classes, " "),
	})
	e.parseClasses()
}

// markStylesStale tells the element's document that its attribute key is
// changing without styles being applied, if the change can affect styles, so
// the document's next restyle covers every element (see Document.restyle).
func (e *Element) markStylesStale(key string) {
	// Elements duplicated into a document can lack their own document link.
	for p := e; p != nil; p = p.Parent.Value() {
		if d := p.doc.Value(); d != nil {
			if key == "style" || d.style.AttributeChangeScope(key) != style.ScopeNone {
				d.stylesStale = true
			}
			return
		}
	}
}

func (d *Element) IndexOfChild(child *Element) int {
	for i := range d.Children {
		if d.Children[i] == child {
			return i
		}
	}
	return -1
}

func (d Element) InnerLabel() *ui.Label {
	if len(d.Children) > 0 {
		if child := d.Children[0].UI; child != nil && child.IsType(ui.ElementTypeLabel) {
			return child.ToLabel()
		}
	}
	return nil
}

func (d *Element) EnforceColor(color matrix.Color) {
	d.UIPanel.EnforceColor(color)
	setChildTextBackgroundColor(d, color)
}

func (d *Element) UnEnforceColor() {
	d.UIPanel.UnEnforceColor()
	color := d.UIPanel.Base().ShaderData().FgColor
	setChildTextBackgroundColor(d, color)
}

func setChildTextBackgroundColor(elm *Element, color matrix.Color) {
	for _, c := range elm.Children {
		if c.IsText() {
			c.UI.ToLabel().SetBGColor(color)
		}
		setChildTextBackgroundColor(c, color)
	}
}

func (e *Element) IsText() bool {
	parent := e.Parent.Value()
	return e.Type == html.TextNode && (parent == nil || parent.Data != "option" && parent.Data != "textarea")
}

func (e *Element) IsButton() bool {
	return e.Data == "button" ||
		(e.Data == "input" && e.Attribute("type") == "submit")
}

func (e *Element) IsInput() bool {
	return e.Data == "input"
}

func (e *Element) IsTextArea() bool {
	return e.Data == "textarea"
}

func (e *Element) IsImage() bool {
	return e.Data == "img"
}

func (e *Element) IsSelect() bool {
	return e.Data == "select"
}

func (e *Element) IsProgress() bool {
	return e.Data == "progress"
}

func (e *Element) IsSelectOption() bool {
	// Must be an <option> ELEMENT, not a text node whose content happens to be
	// the word "option" (html.Node stores tag name and text in the same .Data
	// field). Misclassifying such text skipped its Label UI — leaving the label
	// blank and nil-dereferencing when the subtree is cloned (e.g. a popover row
	// proto whose label text is "option").
	return e.Type == html.ElementNode && e.Data == "option"
}

func (e *Element) IsScript() bool {
	return e.Type == html.ElementNode && e.Data == "script"
}

func NewHTML(htmlStr string) *Element {
	doc, _ := html.Parse(strings.NewReader(htmlStr))
	return createElement(doc)
}

func createElement(node *html.Node) *Element {
	root := toElement(node)
	root.setParents(nil)
	return root
}

func (e *Element) setParents(parent *Element) {
	e.Parent = weak.Make(parent)
	for i := range e.Children {
		e.Children[i].setParents(e)
	}
}

func toElement(node *html.Node) *Element { return toElementWithWhitespace(node, false) }

func toElementWithWhitespace(node *html.Node, trimIndent bool) *Element {
	if node.Data == "html" {
		for _, attr := range node.Attr {
			if attr.Key == "data-kaiju-trim-indent" {
				trimIndent = true
				break
			}
		}
	}
	switch node.Data {
	case "pre", "textarea", "style", "script":
		trimIndent = false
	}

	elm := &Element{
		Type:      node.Type,
		Data:      node.Data,
		namespace: node.Namespace,
		attr:      node.Attr,
		Children:  make([]*Element, 0),
	}
	elm.parseClasses()
	elm.Stylizer = ElementLayoutStylizer{element: weak.Make(elm)}
	if node.Namespace == "svg" && node.Data == "svg" {
		// CSS and accessibility attributes belong to the authored root. The
		// raster source contains its geometry and the original path subtree.
		svg := *node
		svg.Attr = nil
		for _, a := range node.Attr {
			if a.Key == "id" || a.Key == "class" || a.Key == "style" || a.Key == "role" || a.Key == "tabindex" || strings.HasPrefix(a.Key, "aria-") || strings.HasPrefix(a.Key, "data-") {
				continue
			}
			svg.Attr = append(svg.Attr, a)
		}
		var source strings.Builder
		if html.Render(&source, &svg) == nil {
			elm.inlineSVG = source.String()
		}
	}
	for c := node.FirstChild; c != nil; c = c.NextSibling {
		// Editor templates address authored children by index. Their opt-in
		// removes formatting-only indentation without losing inline spaces.
		if trimIndent && c.Type == html.TextNode && strings.Contains(c.Data, "\n") && strings.TrimSpace(c.Data) == "" {
			continue
		}
		if c.Type == html.TextNode || len(strings.TrimSpace(c.Data)) > 0 {
			elm.Children = append(elm.Children, toElementWithWhitespace(c, trimIndent))
		}
	}
	return elm
}

func (e *Element) Root() *Element {
	if e.Parent.Value() == nil {
		return e
	}
	return e.Parent.Value().Root()
}

func (e *Element) Html() *Element {
	if e.Parent.Value() == nil {
		return e.Children[len(e.Children)-1]
	}
	return e.Parent.Value().Html()
}

func (e *Element) Head() *Element {
	res := e.Html()
	for i, c := range res.Children {
		if c.Data == "head" {
			return res.Children[i]
		}
	}
	return nil
}

func (e *Element) Body() *Element {
	res := e.Html()
	for i, c := range res.Children {
		if c.Data == "body" {
			return res.Children[i]
		}
	}
	return nil
}

func (e *Element) Attribute(key string) string {
	for i := range e.attr {
		if e.attr[i].Key == key {
			return e.attr[i].Val
		}
	}
	return ""
}

func (e *Element) HasAttribute(key string) bool {
	for i := range e.attr {
		if e.attr[i].Key == key {
			return true
		}
	}
	return false
}

func (e *Element) FindElementById(id string) *Element {
	if e.Attribute("id") == id {
		return e
	}
	for _, c := range e.Children {
		if elm := c.FindElementById(id); elm != nil {
			return elm
		}
	}
	return nil
}

func (e *Element) FindElementLabelById(id string) *ui.Label {
	elm := e.FindElementById(id)
	return elm.InnerLabel()
}

func (e *Element) FindElementByTag(tag string) *Element {
	if !e.IsText() && e.Data == tag {
		return e
	}
	for _, c := range e.Children {
		if elm := c.FindElementByTag(tag); elm != nil {
			return elm
		}
	}
	return nil
}

func (e *Element) FindElementsByTag(tag string) []*Element {
	elements := make([]*Element, 0)
	if !e.IsText() && e.Data == tag {
		elements = append(elements, e)
	}
	for _, c := range e.Children {
		elements = append(elements, c.FindElementsByTag(tag)...)
	}
	return elements
}

func (e *Element) Clone(parent *Element) *Element {
	elm := &Element{
		Type:      e.Type,
		Data:      e.Data,
		namespace: e.namespace,
		inlineSVG: e.inlineSVG,
		// The UI clone carries the live label. Preserve its formatting cache
		// so the first restyle doesn't replace bound text with template data.
		formattedText:    e.formattedText,
		hasFormattedText: e.hasFormattedText,
		classes:          e.classes,
		classesParsed:    e.classesParsed,
	}
	elm.attr = append(elm.attr, e.attr...)
	for i := range e.UIEventIds {
		elm.UIEventIds[i] = make([]events.Id, 0, len(e.UIEventIds[i]))
	}
	if parent != nil {
		parent.Children = append(parent.Children, elm)
		elm.Parent = weak.Make(parent)
	}
	var eParent *engine.Entity
	if parent != nil && parent.UI != nil {
		eParent = parent.UI.Entity()
	}
	// Some elements intentionally have no UI (createUIElement returns early for
	// select options), so mirror that here instead of nil-dereferencing e.UI /
	// elm.UI when cloning a subtree that contains one (e.g. the MultiSelect
	// popover rows). Children are still cloned so any UI-bearing descendants are
	// reproduced.
	if e.UI != nil {
		elm.UI = e.UI.Clone(eParent)
		if !elm.UI.IsType(ui.ElementTypeLabel) {
			elm.UIPanel = elm.UI.ToPanel()
		}
	}
	elm.Children = make([]*Element, 0, len(e.Children))
	for i := range e.Children {
		e.Children[i].Clone(elm)
	}
	e.Stylizer.cloneInto(elm)
	if elm.UI != nil {
		elm.UI.Layout().Stylizer = &elm.Stylizer
	}
	return elm
}

func (e *Element) InlineDeclarations(source string) []style.Rule {
	if e.inlineSource != source {
		e.inlineSource = source
		e.inlineRules = style.Inline(source)
	}
	return e.inlineRules
}

// The HTML element can be boxless or attached to a game panel.
func (e *Element) IsStyleRoot() bool {
	if e == nil || e.Type != html.ElementNode {
		return false
	}
	p := e.Parent.Value()
	return e.Data == "html" || p == nil || p.Type == html.DocumentNode
}
