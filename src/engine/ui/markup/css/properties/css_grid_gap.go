/******************************************************************************/
/* css_grid_gap.go                                                            */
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

func (p GridGap) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) == 0 || values[0].Str == "initial" || values[0].Str == "inherit" {
		return nil
	}
	if len(values) > 2 {
		return fmt.Errorf("gap expects one or two values")
	}
	size := panel.Base().Layout().ContentSize()
	row, err := values[0].ResolveLength(cssLengthContext(elm, host, float32(size.Y())))
	if err != nil {
		return err
	}
	column := values[len(values)-1]
	gapX, err := column.ResolveLength(cssLengthContext(elm, host, float32(size.X())))
	if err != nil {
		return err
	}
	gapY := row
	panel.SetGridGap(gapX, gapY)
	return nil
}
