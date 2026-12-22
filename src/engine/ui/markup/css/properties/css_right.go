/******************************************************************************/
/* css_right.go                                                               */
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
func (p Right) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("right expects 1 value")
	}

	offset := panel.Base().Layout().InnerOffset().Right()
	parent := elm.Parent.Value()
	width := float32(host.Window.GameWidth())
	if parent != nil && parent.UI != nil {
		parentLayout := parent.UI.Layout()
		width = float32(parentLayout.PixelSize().X() - parentLayout.Border().Horizontal())
	}

	s := values[0].Str
	layout := elm.UI.Layout()
	switch s {
	case "auto":
		return errors.New("right Not implemented [auto]")
	case "initial":
		return errors.New("right Not implemented [initial]")
	case "inherit":
		if elm.Parent.Value() != nil {
			offset = elm.Parent.Value().UI.Layout().Offset().X()
		}
	default:
		v, err := values[0].ResolveLength(cssLengthContext(elm, host, width))
		if err != nil {
			return err
		}
		offset = matrix.Float(v)
	}
	selfWidth := layout.PixelSize().X()
	layout.SetInnerOffsetLeft(width - float32(selfWidth) - float32(offset))

	return nil
}
