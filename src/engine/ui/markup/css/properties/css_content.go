/******************************************************************************/
/* css_content.go                                                             */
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

func (p Content) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) == 1 {
		switch values[0].Str {
		case "", `""`, `''`, "none", "normal", "initial":
			return nil
		}
	}
	if elm.GeneratedOwner.Value() != nil && len(values) == 1 {
		return nil
	}
	return errors.New("unsupported generated content")
}
