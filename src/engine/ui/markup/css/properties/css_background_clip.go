/******************************************************************************/
/* css_background_clip.go                                                     */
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

func (p BackgroundClip) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) == 1 {
		switch values[0].Str {
		case "padding-box", "content-box", "border-box":
			panel.SetBackgroundClip(values[0].Str)
			return nil
		}
	}
	return errors.New("unsupported background-clip")
}
