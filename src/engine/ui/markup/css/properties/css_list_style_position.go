/******************************************************************************/
/* css_list_style_position.go                                                 */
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

func (p ListStylePosition) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	switch values.Keyword() {
	case "inside", "outside":
		panel.SetListMarkerInside(values.Keyword() == "inside", elm.CSSFontSize())
		return nil
	default:
		return errors.New("expected list-style-position inside or outside")
	}
}
