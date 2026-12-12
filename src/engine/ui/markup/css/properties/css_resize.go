/******************************************************************************/
/* css_resize.go                                                              */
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

func (p Resize) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("resize requires one keyword")
	}
	switch values[0].Str {
	case "none", "vertical":
		if panel.Base().IsType(ui.ElementTypeTextArea) {
			panel.Base().ToTextArea().SetVerticalResize(values[0].Str == "vertical")
		}
	default:
		return errors.New("unsupported resize direction")
	}
	return nil
}
