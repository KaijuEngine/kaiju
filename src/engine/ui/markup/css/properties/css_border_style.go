/******************************************************************************/
/* css_border_style.go                                                        */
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

// none|hidden|dotted|dashed|solid|double|groove|ridge|inset|outset|initial|inherit
func (p BorderStyle) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	return applyShorthand(p.Key(), panel, elm, values, host)
}
