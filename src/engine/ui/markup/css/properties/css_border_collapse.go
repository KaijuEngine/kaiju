/******************************************************************************/
/* css_border_collapse.go                                                     */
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

func (p BorderCollapse) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 || (values[0].Str != "collapse" && values[0].Str != "separate") {
		return errors.New("invalid border-collapse")
	}
	panel.SetTableCollapse(values[0].Str == "collapse")
	return nil
}
