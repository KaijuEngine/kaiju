/******************************************************************************/
/* css_pointer_events.go                                                      */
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

func (p PointerEvents) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("pointer-events requires one keyword")
	}
	switch values[0].Str {
	case "none":
		panel.SetPointerEvents(-1)
	case "auto", "initial":
		panel.SetPointerEvents(1)
	case "inherit", "unset":
		panel.SetPointerEvents(0)
	default:
		return errors.New("unsupported pointer-events keyword")
	}
	return nil
}

func (PointerEvents) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	panel.SetPointerEvents(0)
	return nil
}
