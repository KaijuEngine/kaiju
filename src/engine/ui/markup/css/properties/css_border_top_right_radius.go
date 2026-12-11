/******************************************************************************/
/* css_border_top_right_radius.go                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p BorderTopRightRadius) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	return applyCornerRadius(panel, elm, values, host, ui.CornerTopRight)
}
