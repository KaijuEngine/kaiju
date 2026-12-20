/******************************************************************************/
/* css_margin_left.go                                                         */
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
func (MarginLeft) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("MarginLeft requires exactly 1 value")
	}

	panel.SetCSSMarginAuto(0, values[0].Str == "auto")
	current := panel.Base().Layout().Margin()
	size, err := resolveMarginEdge(panel, elm, values[0], host)
	if err != nil {
		return err
	}
	panel.Base().Layout().SetMargin(size, float32(current.Y()), float32(current.Z()), float32(current.W()))
	return nil
}
