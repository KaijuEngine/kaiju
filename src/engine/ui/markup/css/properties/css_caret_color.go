/******************************************************************************/
/* css_caret_color.go                                                         */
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

func (p CaretColor) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("CaretColor requires exactly 1 value")
	}

	hex := values[0].Str
	if hex == "auto" || hex == "inherit" {
		return nil
	}
	color, err := paintColor(values[0], panel.ForegroundColor())
	if err != nil {
		return err
	}
	switch panel.Base().Type() {
	case ui.ElementTypeInput:
		panel.Base().ToInput().SetCursorColor(color)
	case ui.ElementTypeTextArea:
		panel.Base().ToTextArea().SetCursorColor(color)
	}
	return nil
}
