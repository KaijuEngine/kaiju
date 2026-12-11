/******************************************************************************/
/* css_font_size.go                                                           */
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

func (p FontSize) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("FontSize requires exactly 1 value")
	}
	size := elm.ResolveFontSize(values[0])
	applyComputedFontSize(elm, size, elm.CSSRootFontSize())
	return nil
}

func applyComputedFontSize(elm *document.Element, size, root float32) {
	if elm == nil {
		return
	}
	if elm.UI != nil {
		switch elm.UI.Type() {
		case ui.ElementTypeLabel:
			elm.UI.ToLabel().SetFontSize(size)
		case ui.ElementTypeInput:
			elm.UI.ToInput().SetFontSize(size)
		case ui.ElementTypeTextArea:
			elm.UI.ToTextArea().SetFontSize(size)
		case ui.ElementTypeSelect:
			elm.UI.ToSelect().Caption().SetFontSize(size)
		}
	}
	for _, child := range elm.Children {
		if child != nil {
			applyComputedFontSize(child, child.InheritedFontSize(size, root), root)
		}
	}
	for _, child := range elm.Generated {
		if child != nil {
			applyComputedFontSize(child, child.InheritedFontSize(size, root), root)
		}
	}
}
