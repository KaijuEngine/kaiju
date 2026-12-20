/******************************************************************************/
/* css_aspect_ratio.go                                                        */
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

func (p AspectRatio) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) == 0 {
		return fmt.Errorf("AspectRatio requires at least 1 value")
	}

	ratio, ok := values.Ratio()
	if !ok {
		disableAspectRatio(panel)
		return nil
	}
	enableAspectRatio(panel, ratio)

	layout := panel.Base().Layout()
	width := applyWidthConstraints(panel, float32(layout.PixelSize().Width()))
	height := applyHeightConstraints(panel, width/ratio)
	layout.Scale(width, height)
	return nil
}
