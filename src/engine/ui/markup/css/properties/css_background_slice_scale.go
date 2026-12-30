/******************************************************************************/
/* css_background_slice_scale.go                                             */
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

func (p BackgroundSliceScale) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return fmt.Errorf("expected 1 argument to background-slice-scale but got %d", len(values))
	}
	if k := values.Keyword(); k == "initial" || k == "unset" {
		return p.Reset(panel, elm, host)
	}
	scale, ok := values[0].Number()
	if values[0].Unit == "%" {
		scale = float32(values[0].Num / 100)
	} else if !ok {
		return fmt.Errorf("invalid background-slice-scale %q", values.CSS())
	}
	if scale <= 0 {
		return fmt.Errorf("background-slice-scale must be greater than zero, got %q", values.CSS())
	}
	panel.SetBackgroundSliceScale(scale)
	return nil
}

func (BackgroundSliceScale) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	panel.SetBackgroundSliceScale(1)
	return nil
}
