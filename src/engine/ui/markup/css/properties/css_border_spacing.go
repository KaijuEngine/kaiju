/******************************************************************************/
/* css_border_spacing.go                                                      */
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

func (p BorderSpacing) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) < 1 || len(values) > 2 {
		return errors.New("expected one or two border spacing lengths")
	}
	x, err := values[0].ResolveLength(cssLengthContext(elm, host, 0))
	if err != nil || x < 0 {
		return errors.New("invalid horizontal table spacing")
	}
	y := x
	if len(values) == 2 {
		y, err = values[1].ResolveLength(cssLengthContext(elm, host, 0))
		if err != nil || y < 0 {
			return errors.New("invalid vertical table spacing")
		}
	}
	panel.SetTableSpacing(x, y)
	return nil
}
