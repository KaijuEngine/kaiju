/******************************************************************************/
/* css_bottom.go                                                              */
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
func (p Bottom) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("bottom expects 1 value")
	}

	offset := panel.Base().Layout().InnerOffset().Bottom()
	parent := elm.Parent.Value()
	height := float32(host.Window.GameHeight())
	if parent != nil && parent.UI != nil {
		parentLayout := parent.UI.Layout()
		height = float32(parentLayout.PixelSize().Y() - parentLayout.Border().Vertical())
	}

	s := values[0].Str
	layout := elm.UI.Layout()
	switch s {
	case "auto":
	case "initial":
	case "inherit":
		if elm.Parent.Value() != nil {
			offset = elm.Parent.Value().UI.Layout().Offset().Y()
		}
	default:
		v, err := values[0].ResolveLength(cssLengthContext(elm, host, height))
		if err != nil {
			return err
		}
		offset = matrix.Float(v)
	}

	selfHeight := layout.PixelSize().Y()
	layout.SetInnerOffsetTop(-height + float32(selfHeight) + float32(offset))

	return nil
}
