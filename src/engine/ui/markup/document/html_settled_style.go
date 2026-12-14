/******************************************************************************/
/* html_settled_style.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document

import (
	"strings"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
)

// CSSPropertyLayoutIndependent is implemented by processors whose effect on a
// plain panel depends, for some values, on nothing but those values and the
// UI scale: not on layout, fonts, the viewport or other elements. Only
// declarations of the same property, or of the same family (see
// propertyFamily), may write the state they set. A layout pass that applies
// the computed style the element last applied in full skips these
// declarations, since applying them again would set what is set already.
type CSSPropertyLayoutIndependent interface {
	// LayoutIndependent reports whether processing values is independent
	// of layout as described above.
	LayoutIndependent(values style.Values) bool
}

// settledStyle records a full style pass: the computed style it applied, the
// layout it applied it to, and the UI scale lengths resolved with. A layout
// pass that would leave the same record skips the style's layout-independent
// declarations (see layoutIndependentRules).
type settledStyle struct {
	computed *computedStyle
	layout   *ui.Layout
	scale    float32
}

// settledStyleFor returns the record that a full pass applying c to layout
// leaves, or the zero record when every pass must apply every declaration:
// the element is not a plain panel (controls write their own paint and
// padding), it is animated (motion writes declared properties between
// passes), its document traces applied rules, or c has nothing to skip.
func (s *ElementLayoutStylizer) settledStyleFor(elm *Element, c *computedStyle, layout *ui.Layout) settledStyle {
	if c.layoutIndependent == nil || s.motion != nil || !layout.Ui().IsType(ui.ElementTypePanel) {
		return settledStyle{}
	}
	if d := elm.doc.Value(); d != nil && d.StyleTrace != nil {
		return settledStyle{}
	}
	// The scale length processors resolve pixels with (cssLengthContext).
	scale := elm.UIScale()
	if host := elm.UI.Host(); host != nil && host.Window != nil {
		scale = host.UIScale()
	}
	return settledStyle{computed: c, layout: layout, scale: scale}
}

// Property families group the properties that write shared state of a
// panel. Background and border properties share the fill color: a border
// width change clears the fill of a panel without a background drawing
// (ui.Panel.SetBorderSize), and background-image sets it to white.
const (
	familyNone = iota - 1
	familyPaint
	familyPadding
	familyCount
)

func propertyFamily(property string) int {
	switch {
	case strings.HasPrefix(property, "background"), strings.HasPrefix(property, "border"):
		return familyPaint
	case strings.HasPrefix(property, "padding"):
		return familyPadding
	}
	return familyNone
}

// layoutIndependentRules marks the rules whose processor reports their values
// layout independent (see CSSPropertyLayoutIndependent), or returns nil when
// there are none. A family's rules are marked only if all of them qualify:
// otherwise a rule re-applied every pass could overwrite the state of a
// skipped one.
func layoutIndependentRules(rules []style.Rule, processors []CSSProperty) []bool {
	var marks []bool
	var mixed [familyCount]bool
	for i := range rules {
		p, ok := processors[i].(CSSPropertyLayoutIndependent)
		if ok && p.LayoutIndependent(rules[i].Values) {
			if marks == nil {
				marks = make([]bool, len(rules))
			}
			marks[i] = true
		} else if family := propertyFamily(rules[i].Property); family != familyNone {
			mixed[family] = true
		}
	}
	marked := false
	for i := range marks {
		if family := propertyFamily(rules[i].Property); marks[i] && family != familyNone && mixed[family] {
			marks[i] = false
		}
		marked = marked || marks[i]
	}
	if !marked {
		return nil
	}
	return marks
}
