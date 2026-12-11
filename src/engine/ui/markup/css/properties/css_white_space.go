/******************************************************************************/
/* css_white_space.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func setChildTextWrap(elm *document.Element) {
	for _, c := range elm.Children {
		if c.IsText() {
			c.RefreshLayoutText()
		} else {
			setChildTextWrap(c)
		}
	}
}

func (p WhiteSpace) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return fmt.Errorf("expected exactly 1 value but got %d", len(values))
	}

	switch values[0].Str {
	case "normal", "nowrap", "pre", "pre-line", "pre-wrap", "break-spaces", "inherit", "unset", "initial":
		setChildTextWrap(elm)
	default:
		return fmt.Errorf("unsupported white-space %q", values[0].Str)
	}
	return nil
}
