/******************************************************************************/
/* html_restyle.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document

import (
	"strings"

	"kaijuengine.com/engine/ui/markup/css/style"
)

// restyle applies styles after a change to elm that can change which
// selectors match as far from elm as scope reaches (see style.Scope).
//
// It restyles elm and its descendants, which also covers what they inherit
// from elm, custom properties included, and for ScopeSiblings elm's later
// siblings and their descendants. ScopeDocument, a stylizer that can't style
// single elements, or an earlier change made without applying styles (see
// stylesStale) restyles the whole document instead, as does an element that
// is not in the document. The restyled elements' rules go through
// ElementLayoutStylizer.ReplaceRules like any restyle, so layout and paint
// pick up the change the same way.
func (d *Document) restyle(elm *Element, scope style.Scope) {
	if scope == style.ScopeNone && !d.stylesStale {
		return
	}
	z, ok := d.stylizer.(elementStylizer)
	if !ok || d.stylesStale || scope == style.ScopeDocument || !d.containsElement(elm) {
		d.ApplyStyles()
		return
	}
	d.applyTreeStyles(z, elm)
	if parent := elm.Parent.Value(); scope == style.ScopeSiblings && parent != nil {
		for _, sibling := range parent.Children[parent.IndexOfChild(elm)+1:] {
			d.applyTreeStyles(z, sibling)
		}
	}
	if d.StandardsMode {
		formatTextNodes(textFormattingRoot(elm))
	}
}

// deferRestyle records a change made without applying styles that can reach
// as far as scope, so the next restyle covers the whole document.
func (d *Document) deferRestyle(scope style.Scope) {
	if scope != style.ScopeNone {
		d.stylesStale = true
	}
}

// attributeChangeScope reports how far from elm setting its attribute name
// to value, or removing it when set is false, can change styles.
func (d *Document) attributeChangeScope(elm *Element, name, value string, set bool) style.Scope {
	if set == elm.HasAttribute(name) && elm.Attribute(name) == value {
		return style.ScopeNone
	}
	switch name {
	case "class":
		return d.style.ClassChangeScope(elm.Classes(), strings.Split(value, " "))
	case "id":
		return d.style.IDChangeScope(elm.Attribute("id"), value)
	}
	return d.ownAttributeChangeScope(name)
}

// ownAttributeChangeScope reports how far from an element a change to its
// attribute name, other than class and id, can change styles. Attributes
// also reach styles outside of selectors, as the element's inline
// declarations or a details element's disclosure state, so the scope is at
// least the element's subtree.
func (d *Document) ownAttributeChangeScope(name string) style.Scope {
	return max(style.ScopeSubtree, d.style.AttributeChangeScope(name))
}

// containsElement reports whether elm is one of the document's elements.
// Elements duplicated into a document can lack their own document link, so
// those are looked up.
func (d *Document) containsElement(elm *Element) bool {
	switch elm.doc.Value() {
	case d:
		return true
	case nil:
		return d.isElementInDocument(elm)
	}
	return false
}

// applyTreeStyles applies styles to elm and its descendants.
func (d *Document) applyTreeStyles(z elementStylizer, elm *Element) {
	z.ApplyElementStyles(d.style, d, elm)
	for _, child := range elm.Children {
		d.applyTreeStyles(z, child)
	}
}

// textFormattingRoot returns the element holding every text node whose
// layout text a style change to elm can change: its nearest ancestor that
// is not inline. A text node trims its edge spaces by looking at the boxes
// beside it and beside its inline ancestors (see Element.LayoutText).
func textFormattingRoot(elm *Element) *Element {
	root := elm
	for p := elm.Parent.Value(); p != nil; p = p.Parent.Value() {
		root = p
		if p.CSSDisplayName() != "inline" {
			break
		}
	}
	return root
}

// formatTextNodes refreshes the layout text of the text nodes under root, as
// Document.FormatTextNodes does for the whole document.
func formatTextNodes(root *Element) {
	if root.IsText() {
		root.RefreshLayoutText()
		return
	}
	for _, child := range root.Children {
		formatTextNodes(child)
	}
}
