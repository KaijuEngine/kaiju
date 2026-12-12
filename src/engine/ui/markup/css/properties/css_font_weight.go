/******************************************************************************/
/* css_font_weight.go                                                         */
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
)

func setChildrenFontWeight(elm *document.Element, weight string) {
	if elm == nil {
		return
	}
	if elm.UI == nil {
		for _, child := range elm.Children {
			setChildrenFontWeight(child, weight)
		}
		return
	}
	if elm.IsText() {
		lbl := elm.UI.ToLabel()
		lbl.SetFontWeight(weight)
	} else if elm.UI.IsType(ui.ElementTypeInput) {
		elm.UI.ToInput().SetFontWeight(weight)
	} else if elm.UI.IsType(ui.ElementTypeTextArea) {
		elm.UI.ToTextArea().SetFontWeight(weight)
	} else if elm.UI.IsType(ui.ElementTypeSelect) {
		elm.UI.ToSelect().Caption().SetFontWeight(weight)
	} else {
		for _, child := range elm.Children {
			setChildrenFontWeight(child, weight)
		}
	}
}

func (FontWeight) Reset(_ *ui.Panel, elm *document.Element, _ *engine.Host) error {
	setChildrenFontWeight(elm, elm.Parent.Value().CSSFontWeight())
	return nil
}

// normal|bold|bolder|lighter|number|initial|inherit
func (p FontWeight) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("FontWeight requires exactly 1 value")
	}

	weight := values[0].Str
	switch weight {
	case "initial":
		weight = "normal"
	case "inherit", "unset":
		weight = elm.Parent.Value().CSSFontWeight()
	}
	setChildrenFontWeight(elm, weight)
	return nil
}
