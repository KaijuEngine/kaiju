/******************************************************************************/
/* css_margin_bottom.go                                                       */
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

// length|auto|initial|inherit
func (MarginBottom) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("MarginBottom requires exactly 1 value")
	}

	panel.SetCSSMarginAuto(3, values[0].Str == "auto")
	current := panel.Base().Layout().Margin()
	size, err := resolveMarginEdge(panel, elm, values[0], host)
	if err != nil {
		return err
	}
	panel.Base().Layout().SetMargin(float32(current.X()), float32(current.Y()), float32(current.Z()), size)
	return nil
}
