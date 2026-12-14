/******************************************************************************/
/* css_property_layout_independence.go                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import "kaijuengine.com/engine/ui/markup/css/style"

// These processors implement document.CSSPropertyLayoutIndependent. For the
// values accepted here each one sets a plain panel's state from the values
// and the UI scale alone: the background color, border colors, line styles
// and widths, circular corner radii and padding, which only background,
// border and padding declarations write. Other values keep being applied on
// every layout pass: keywords that read the parent (inherit), the text color
// (currentcolor) or reset state (initial, unset), and percentages, font and
// viewport units and calc().

func (BackgroundColor) LayoutIndependent(v style.Values) bool { return isFixedColor(v) }

func (BorderTopColor) LayoutIndependent(v style.Values) bool    { return isFixedColor(v) }
func (BorderRightColor) LayoutIndependent(v style.Values) bool  { return isFixedColor(v) }
func (BorderBottomColor) LayoutIndependent(v style.Values) bool { return isFixedColor(v) }
func (BorderLeftColor) LayoutIndependent(v style.Values) bool   { return isFixedColor(v) }

func (BorderTopStyle) LayoutIndependent(v style.Values) bool    { return isLineStyle(v) }
func (BorderRightStyle) LayoutIndependent(v style.Values) bool  { return isLineStyle(v) }
func (BorderBottomStyle) LayoutIndependent(v style.Values) bool { return isLineStyle(v) }
func (BorderLeftStyle) LayoutIndependent(v style.Values) bool   { return isLineStyle(v) }

func (BorderTopWidth) LayoutIndependent(v style.Values) bool    { return isFixedBorderWidth(v) }
func (BorderRightWidth) LayoutIndependent(v style.Values) bool  { return isFixedBorderWidth(v) }
func (BorderBottomWidth) LayoutIndependent(v style.Values) bool { return isFixedBorderWidth(v) }
func (BorderLeftWidth) LayoutIndependent(v style.Values) bool   { return isFixedBorderWidth(v) }

// Elliptical (two value) radii are left out: with paint state, a radius is
// kept in state that a later declaration can create after it was applied.
func (BorderTopLeftRadius) LayoutIndependent(v style.Values) bool     { return isFixedSize(v) }
func (BorderTopRightRadius) LayoutIndependent(v style.Values) bool    { return isFixedSize(v) }
func (BorderBottomRightRadius) LayoutIndependent(v style.Values) bool { return isFixedSize(v) }
func (BorderBottomLeftRadius) LayoutIndependent(v style.Values) bool  { return isFixedSize(v) }

func (PaddingTop) LayoutIndependent(v style.Values) bool    { return isFixedLength(v) }
func (PaddingRight) LayoutIndependent(v style.Values) bool  { return isFixedLength(v) }
func (PaddingBottom) LayoutIndependent(v style.Values) bool { return isFixedLength(v) }
func (PaddingLeft) LayoutIndependent(v style.Values) bool   { return isFixedLength(v) }

// isFixedColor reports whether values is one color other than currentcolor.
func isFixedColor(values style.Values) bool {
	if len(values) != 1 {
		return false
	}
	c, err := values[0].Color()
	return err == nil && !c.Current
}

// isLineStyle reports whether values is one border line style keyword.
func isLineStyle(values style.Values) bool {
	_, ok := borderStyleMap[values.Keyword()]
	return ok
}

// isFixedBorderWidth reports whether values is one border width keyword or
// non-negative absolute length.
func isFixedBorderWidth(values style.Values) bool {
	switch values.Keyword() {
	case "thin", "medium", "thick":
		return true
	}
	return isFixedSize(values)
}

// isFixedSize reports whether values is one non-negative absolute length.
func isFixedSize(values style.Values) bool {
	return isFixedLength(values) && values[0].Num >= 0
}

// isFixedLength reports whether values is one absolute length.
func isFixedLength(values style.Values) bool {
	return len(values) == 1 && values[0].IsAbsoluteLength()
}
