/******************************************************************************/
/* css_grid_auto_columns.go                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p GridAutoColumns) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	size, err := gridAutoTrackSize(p.Key(), values, elm, panel, host)
	if err != nil {
		return err
	}
	panel.SetGridAutoColumns(size)
	return nil
}

func gridAutoTrackSize(property string, values style.Values, elm *document.Element, panel *ui.Panel, host *engine.Host) (float32, error) {
	if len(values) == 0 {
		return 0, nil
	}
	if len(values) != 1 {
		return 0, fmt.Errorf("%s expects exactly one track size", property)
	}
	switch values[0].Str {
	case "auto", "initial", "inherit", "unset":
		return 0, nil
	}
	area := panel.Base().Layout().ContentSize()
	basis := area.X()
	if property == "grid-auto-rows" {
		basis = area.Y()
	}
	size, err := values[0].ResolveLength(cssLengthContext(elm, host, float32(basis)))
	if err != nil {
		return 0, err
	}
	if size <= 0 {
		return 0, fmt.Errorf("%s expects a positive length", property)
	}
	return size, nil
}
