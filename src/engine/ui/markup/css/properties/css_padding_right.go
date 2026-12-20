/******************************************************************************/
/* css_padding_right.go                                                       */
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
	"kaijuengine.com/matrix"
)

// length|initial|inherit
func (PaddingRight) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("PaddingRight: Expecting exactly one value")
	}

	padding, err := paddingSize(elm, values[0], matrix.Vz, host)
	if err != nil {
		return err
	}

	elm.UI.Layout().SetPadding(float32(padding.X()), float32(padding.Y()), float32(padding.Z()), float32(padding.W()))
	return nil
}
