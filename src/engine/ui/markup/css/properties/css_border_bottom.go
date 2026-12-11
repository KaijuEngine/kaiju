/******************************************************************************/
/* css_border_bottom.go                                                       */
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

// border-width border-style border-color|initial|inherit
func (p BorderBottom) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	return applyShorthand(p.Key(), panel, elm, values, host)
}
