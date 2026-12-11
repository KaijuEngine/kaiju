/******************************************************************************/
/* css_outline_offset.go                                                      */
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

func (p OutlineOffset) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("outline-offset expects one length")
	}
	raw := values[0].Str
	offset := float32(0)
	switch raw {
	case "initial", "unset":
	case "inherit":
		if parent := elm.Parent.Value(); parent != nil && parent.UIPanel != nil {
			offset = parent.UIPanel.OutlineOffset()
		}
	default:
		var err error
		offset, err = values[0].ResolveLength(cssLengthContext(elm, host, 0))
		if err != nil {
			return err
		}
	}
	panel.SetOutline(panel.OutlineWidth(), offset, panel.OutlineColor())
	return nil
}
