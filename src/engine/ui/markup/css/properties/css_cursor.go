/******************************************************************************/
/* css_cursor.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p Cursor) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	return elm.SetCursorStyle(values)
}
func (Cursor) Reset(_ *ui.Panel, e *document.Element, _ *engine.Host) error {
	return e.SetCursorStyle(style.Values{{Str: "inherit"}})
}
