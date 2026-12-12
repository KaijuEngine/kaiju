/******************************************************************************/
/* css_font_family.go                                                         */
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
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
)

func setChildrenFontFace(elm *document.Element, face rendering.FontFace) {
	defer tracing.NewRegion("properties.setChildrenFontFace").End()
	if elm == nil {
		return
	}
	if elm.UI == nil {
		for _, child := range elm.Children {
			setChildrenFontFace(child, face)
		}
		return
	}
	if elm.IsText() {
		lbl := elm.UI.ToLabel()
		lbl.SetFontFace(face)
	} else if elm.UI.IsType(ui.ElementTypeInput) {
		elm.UI.ToInput().SetFontFace(face)
	} else if elm.UI.IsType(ui.ElementTypeTextArea) {
		elm.UI.ToTextArea().SetFontFace(face)
	} else if elm.UI.IsType(ui.ElementTypeSelect) {
		elm.UI.ToSelect().Caption().SetFontFace(face)
	} else {
		for _, child := range elm.Children {
			setChildrenFontFace(child, face)
		}
	}
}

func (p FontFamily) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	defer tracing.NewRegion("FontFamily.Process").End()
	if len(values) == 0 || values[0].Str == "" {
		return errors.New("font-family requires a nonempty family")
	}
	if values[0].Str == "inherit" || values[0].Str == "unset" {
		for parent := elm.Parent.Value(); parent != nil; parent = parent.Parent.Value() {
			if family := parent.CSSFontFamily(); family != "" {
				setChildrenFontFace(elm, rendering.FontFace(family))
				break
			}
		}
		return nil
	}
	// Generic families are resolved by the font cache.

	names := values.FontFamilies()
	if len(names) == 0 || names[0] == "" {
		return errors.New("the font face supplied to CSS font-family was blank")
	}
	faceName := names[0]
	if host != nil && host.AssetDatabase() != nil {
		if resolved := elm.CSSFontFamily(); resolved != "" {
			faceName = resolved
		}
	}
	setChildrenFontFace(elm, rendering.FontFace(faceName))
	return nil
}
