/******************************************************************************/
/* css_list_style_type.go                                                     */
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

func (p ListStyleType) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("expected one list-style-type")
	}
	switch values[0].Str {
	case "none", "disc", "circle", "square", "disclosure-open", "disclosure-closed":
		panel.SetListMarker(values[0].Str)
	default:
		return errors.New("unsupported list marker")
	}
	return nil
}
