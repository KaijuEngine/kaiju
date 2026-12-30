/******************************************************************************/
/* css_background_blend_mode.go                                               */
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

func (p BackgroundBlendMode) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	switch values.Keyword() {
	case "multiply":
		panel.SetBackgroundMultiply(true)
	case "normal", "initial", "unset":
		return p.Reset(panel, elm, host)
	default:
		return fmt.Errorf("unsupported background-blend-mode %q", values.CSS())
	}
	return nil
}

func (BackgroundBlendMode) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	panel.SetBackgroundMultiply(false)
	return nil
}
