/******************************************************************************/
/* css_z_index.go                                                             */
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

func (p ZIndex) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("ZIndex requires exactly 1 value")
	}
	val, ok := values[0].Integer()
	if ok {
		panel.SetCSSZIndex(val)
	} else {
		switch values.Keyword() {
		case "auto", "initial", "unset":
			panel.ClearCSSZIndex()
		default:
			return errors.New("z-index requires an integer or auto")
		}
	}
	z := float32(val)
	for ancestor := elm.Parent.Value(); ancestor != nil && ancestor.UI != nil; ancestor = ancestor.Parent.Value() {
		z += ancestor.UI.Layout().Z()
	}
	panel.Base().Layout().SetZ(z)
	return nil
}

func (ZIndex) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	panel.ClearCSSZIndex()
	panel.Base().Layout().SetZ(0)
	return nil
}
