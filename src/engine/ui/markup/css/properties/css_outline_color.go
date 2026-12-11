/******************************************************************************/
/* css_outline_color.go                                                       */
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

func (p OutlineColor) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("outline-color requires a color")
	}
	c, err := outlineColor(values[0], panel.ForegroundColor())
	if err != nil {
		return err
	}
	panel.SetOutline(panel.OutlineWidth(), panel.OutlineOffset(), c)
	return nil
}
