/******************************************************************************/
/* css_border_image.go                                                        */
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
	"kaijuengine.com/engine/ui/paint"
)

func (p BorderImage) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) == 1 && (values[0].Str == "none" || values[0].Str == "initial") {
		panel.SetBorderImage(paint.DefaultBorderImage())
		return nil
	}
	return errors.New("border-image shorthand currently supports none/initial reset only; use longhands")
}
