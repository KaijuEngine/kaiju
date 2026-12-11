/******************************************************************************/
/* css_position.go                                                            */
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

func (p Position) Sort() int { return -1 }

// static|absolute|fixed|relative|sticky|initial|inherit
func (p Position) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("Position requires 1 value")
	}
	switch values.Keyword() {
	case "static", "initial", "unset":
		panel.Base().Layout().SetPositioning(ui.PositioningStatic)
	case "absolute":
		panel.Base().Layout().SetPositioning(ui.PositioningAbsolute)
	case "fixed":
		panel.Base().Layout().SetPositioning(ui.PositioningFixed)
	case "relative":
		panel.Base().Layout().SetPositioning(ui.PositioningRelative)
	case "sticky":
		panel.Base().Layout().SetPositioning(ui.PositioningSticky)
	case "inherit":
		position := ui.PositioningStatic
		if parent := elm.Parent.Value(); parent != nil && parent.UI != nil {
			position = parent.UI.Layout().Positioning()
		}
		panel.Base().Layout().SetPositioning(position)
	default:
		return errors.New("Position invalid position value")
	}
	return nil
}
