/******************************************************************************/
/* css_grid_row.go                                                            */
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

func (p GridRow) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	start, end, err := values.GridLines()
	if err != nil {
		return err
	}
	panel.Base().Layout().SetGridRow(start, end)
	return nil
}
