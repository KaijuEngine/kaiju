/******************************************************************************/
/* css_table_layout.go                                                        */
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

func (p TableLayout) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 || (values[0].Str != "auto" && values[0].Str != "fixed") {
		return errors.New("invalid table-layout")
	}
	panel.SetTableFixed(values[0].Str == "fixed")
	return nil
}
