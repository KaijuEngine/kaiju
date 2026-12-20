/******************************************************************************/
/* css_border.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"fmt"
	"kaijuengine.com/matrix"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

// Panel border vectors use left, top, right, bottom order.
const (
	borderLeft = iota
	borderTop
	borderRight
	borderBottom
)

func borderSize(v style.Value, elm *document.Element, host *engine.Host, fallback float32) float32 {
	l, err := v.BorderWidthLength()
	if err == nil {
		if n, err := l.Resolve(cssLengthContext(elm, host, 0)); err == nil && (n >= 0 || v.IsFunction()) {
			return max(0, n)
		}
	}
	return fallback
}

var borderStyleMap = map[string]ui.BorderStyle{
	"none":   ui.BorderStyleNone,
	"hidden": ui.BorderStyleHidden,
	"dotted": ui.BorderStyleDotted,
	"dashed": ui.BorderStyleDashed,
	"solid":  ui.BorderStyleSolid,
	"double": ui.BorderStyleDouble,
	"groove": ui.BorderStyleGroove,
	"ridge":  ui.BorderStyleRidge,
	"inset":  ui.BorderStyleInset,
	"outset": ui.BorderStyleOutset,
}

func borderStyleFromStr(str string, side int, elm *document.Element) (ui.BorderStyle, bool) {
	switch str {
	case "initial", "unset":
		return ui.BorderStyleNone, true
	case "inherit":
		if parent := elm.Parent.Value(); parent != nil && parent.UIPanel != nil {
			return parent.UIPanel.BorderStyle()[side], true
		}
		return ui.BorderStyleNone, true
	}
	line, ok := borderStyleMap[str]
	return line, ok
}

func setBorderStyle(panel *ui.Panel, elm *document.Element, v style.Values, side int) error {
	line, ok := borderStyleFromStr(v.Keyword(), side, elm)
	if !ok {
		return fmt.Errorf("invalid border style %q", v.CSS())
	}
	sides := panel.BorderStyle()
	sides[side] = line
	panel.SetBorderStyle(sides[0], sides[1], sides[2], sides[3])
	return nil
}

func setBorderWidth(panel *ui.Panel, elm *document.Element, v style.Values, side int, host *engine.Host) error {
	if len(v) != 1 {
		return fmt.Errorf("border width requires one value")
	}
	width := borderSize(style.Value{Str: "medium"}, elm, host, 0)
	switch v.Keyword() {
	case "initial", "unset":
	case "inherit":
		if parent := elm.Parent.Value(); parent != nil && parent.UI != nil {
			width = float32(parent.UI.Layout().Border()[side])
		}
	default:
		width = borderSize(v[0], elm, host, -1)
		if width < 0 {
			return fmt.Errorf("invalid border width %q", v.CSS())
		}
	}
	sides := panel.BorderSize()
	if sides[side] != matrix.Float(width) {
		sides[side] = matrix.Float(width)
		panel.SetBorderSize(float32(sides[0]), float32(sides[1]), float32(sides[2]), float32(sides[3]))
	}
	return nil
}

func setBorderColor(panel *ui.Panel, elm *document.Element, v style.Values, side int) error {
	if len(v) != 1 {
		return fmt.Errorf("border color requires one value")
	}
	color := panel.ForegroundColor()
	switch v.Keyword() {
	case "initial", "unset":
	case "inherit":
		if parent := elm.Parent.Value(); parent != nil && parent.UIPanel != nil {
			color = parent.UIPanel.BorderColor()[side]
		}
	default:
		var err error
		if color, err = paintColor(v[0], color); err != nil {
			return err
		}
	}
	sides := panel.BorderColor()
	sides[side] = color
	panel.SetBorderColor(sides[0], sides[1], sides[2], sides[3])
	return nil
}

func (p Border) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	return applyShorthand(p.Key(), panel, elm, values, host)
}

// The normal cascade has already expanded these properties. Direct calls to
// a shorthand processor use the same expansion and longhand implementations.
func applyShorthand(name string, panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	parts := style.ComputeLonghands([]style.Rule{{Property: name, Values: values}})
	if len(parts) == 0 {
		return fmt.Errorf("invalid %s value %q", name, values.CSS())
	}
	for _, part := range parts {
		if err := document.LinkedPropertyMap[part.Property].Process(panel, elm, part.Values, host); err != nil {
			return err
		}
	}
	return nil
}
