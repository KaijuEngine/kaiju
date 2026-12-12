/******************************************************************************/
/* css_overflow_wrap.go                                                       */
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

func (p OverflowWrap) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	switch values.Keyword() {
	case "normal", "anywhere", "break-word", "inherit", "unset", "initial":
		setChildTextWrap(elm)
		return nil
	default:
		return errors.New("invalid overflow-wrap")
	}
}
