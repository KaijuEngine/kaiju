/******************************************************************************/
/* css_left.go                                                                */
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

// auto|length|initial|inherit
func (p Left) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("left expects 1 value")
	}
	offsetX := panel.Base().Layout().InnerOffset().Left()
	s := values[0].Str
	layout := elm.UI.Layout()
	switch s {
	case "auto":
		return errors.New("Left Not implemented [auto]")
	case "initial":
		return errors.New("Left Not implemented [initial]")
	case "inherit":
		if elm.Parent.Value() != nil {
			offsetX += elm.Parent.Value().UI.Layout().Offset().X()
		}
	default:
		width, _ := cssContainingSize(panel)
		if panel.Base().Entity().IsRoot() && host != nil && host.Window != nil {
			width = float32(host.Window.GameWidth())
		}
		v, err := values[0].ResolveLength(cssLengthContext(elm, host, width))
		if err != nil {
			return err
		}
		offsetX = matrix.Float(v)
	}
	layout.SetInnerOffsetLeft(float32(offsetX))
	return nil
}
