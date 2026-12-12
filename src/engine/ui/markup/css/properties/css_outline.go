/******************************************************************************/
/* css_outline.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"errors"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

func (p Outline) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) == 0 || len(values) > 3 {
		return errors.New("Outline requires 1-3 values")
	}

	if len(values) == 1 && values[0].Str == "0" {
		panel.SetCSSAutoOutline(false)
		panel.SetOutline(0, panel.OutlineOffset(), matrix.Color{})
		return nil
	}
	width := float32(2)
	offset := panel.OutlineOffset()
	color := panel.ForegroundColor()
	style := ui.BorderStyle(ui.BorderStyleSolid)
	hasDrawableValue := false
	auto := false
	for _, value := range values {
		str := value.Str
		if str == "initial" || str == "none" || str == "hidden" {
			panel.SetCSSAutoOutline(false)
			panel.SetOutline(0, offset, matrix.ColorTransparent())
			return nil
		}
		if str == "auto" {
			auto = true
			hasDrawableValue = true
			continue
		}
		if parsedStyle, ok := borderStyleFromStr(str, 0, elm); ok {
			style = parsedStyle
			hasDrawableValue = true
			continue
		}
		parsedWidth := borderSize(value, elm, host, -1)
		if parsedWidth >= 0 {
			width = parsedWidth
			hasDrawableValue = true
			continue
		}
		if parsedColor, err := outlineColor(value, panel.ForegroundColor()); err == nil {
			color = parsedColor
			hasDrawableValue = true
			continue
		}
		return errors.New("Invalid outline value")
	}
	if !hasDrawableValue || style == ui.BorderStyleNone || style == ui.BorderStyleHidden || width <= 0 {
		panel.SetCSSAutoOutline(false)
		panel.SetOutline(0, offset, matrix.ColorTransparent())
		return nil
	}
	panel.SetCSSAutoOutline(auto)
	panel.SetOutline(width, offset, color)
	return nil
}

func (Outline) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	panel.SetCSSAutoOutline(false)
	panel.SetOutline(0, panel.OutlineOffset(), matrix.Color{})
	return nil
}

func outlineColor(v style.Value, current matrix.Color) (matrix.Color, error) {
	switch v.Str {
	case "-webkit-focus-ring-color":
		return matrix.ColorFromColor8(matrix.NewColor8(16, 16, 16, 255)), nil
	case "invert":
		return matrix.ColorBlack(), nil
	}
	return paintColor(v, current)
}
