/******************************************************************************/
/* css_line_height.go                                                         */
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

func (LineHeight) Sort() int { return 1 }

func (p LineHeight) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("LineHeight requires exactly 1 value")
	}
	applyComputedLineHeight(elm)
	return nil
}
func applyComputedLineHeight(elm *document.Element) {
	if elm == nil {
		return
	}
	if elm.UI != nil {
		h := elm.CSSLineHeight()
		switch elm.UI.Type() {
		case ui.ElementTypeLabel:
			elm.UI.ToLabel().SetLineHeight(h)
		case ui.ElementTypeInput:
			elm.UI.ToInput().SetLineHeight(h)
		case ui.ElementTypeTextArea:
			elm.UI.ToTextArea().SetLineHeight(h)
		}
	}
	for _, child := range elm.Children {
		applyComputedLineHeight(child)
	}
}
