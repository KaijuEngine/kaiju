/******************************************************************************/
/* css_caption_side.go                                                        */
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

func (p CaptionSide) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 || (values[0].Str != "bottom" && values[0].Str != "top") {
		return errors.New("invalid caption-side")
	}
	panel.SetCaptionBottom(values[0].Str == "bottom")
	return nil
}
