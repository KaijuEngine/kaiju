/******************************************************************************/
/* css_height.go                                                              */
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

func (p Height) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return fmt.Errorf("height expects one value")
	}

	switch values.Keyword() {
	case "initial", "auto", "unset", "fit-content":
		panel.FitContentHeight()
		return nil
	}
	_, h := cssContainingSize(panel)
	if panel.Base().Entity().IsRoot() && host != nil && host.Window != nil {
		h = float32(host.Window.GameHeight())
	}

	value, err := values[0].ResolveLength(cssLengthContext(elm, host, h))
	if err != nil {
		return err
	}
	if values[0].IsFunction() {
		value = max(0, value)
	}
	if value < 0 {
		return fmt.Errorf("negative height")
	}
	value = applyHeightConstraints(panel, value)
	panel.DontFitContentHeight()
	panel.SetCSSHeight(value)
	if c := currentSizingConstraints(panel); c.HasAspectRatio() {
		panel.SetCSSWidth(applyWidthConstraints(panel, value*c.AspectRatio))
	}
	return nil
}
