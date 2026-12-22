/******************************************************************************/
/* css_top.go                                                                 */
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

// auto|length|initial|inherit
func (p Top) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("top expects 1 value")
	}

	if values.Keyword() == "auto" || values.Keyword() == "initial" || values.Keyword() == "unset" {
		panel.Base().Layout().SetInnerOffsetTop(0)
		return nil
	}
	_, basis := cssContainingSize(panel)
	if panel.Base().Entity().IsRoot() {
		basis = float32(host.Window.GameHeight())
	}
	if values.Keyword() == "inherit" {
		if p := elm.Parent.Value(); p != nil && p.UI != nil {
			panel.Base().Layout().SetInnerOffsetTop(float32(p.UI.Layout().InnerOffset().Top()))
		}
		return nil
	}
	value, err := values[0].ResolveLength(cssLengthContext(elm, host, basis))
	if err != nil {
		return err
	}
	panel.Base().Layout().SetInnerOffsetTop(-value)
	return nil
}
