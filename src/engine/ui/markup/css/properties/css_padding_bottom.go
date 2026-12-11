/******************************************************************************/
/* css_padding_bottom.go                                                      */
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
func (PaddingBottom) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("PaddingBottom: Expecting exactly one value")
	}

	padding, err := paddingSize(elm, values[0], matrix.Vw, host)
	if err != nil {
		return err
	}

	elm.UI.Layout().SetPadding(padding.X(), padding.Y(), padding.Z(), padding.W())
	return nil

}
