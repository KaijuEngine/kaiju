/******************************************************************************/
/* css_width.go                                                               */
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

func (p Width) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return fmt.Errorf("width expects one value")
	}

	switch values.Keyword() {
	case "initial", "auto", "unset", "fit-content":
		panel.FitContentWidth()
		return nil
	}
	w, _ := cssContainingSize(panel)
	if panel.Base().Entity().IsRoot() && host != nil && host.Window != nil {
		w = float32(host.Window.GameWidth())
	}
	if !panel.UsesCSSPaint() && panel.Base().Entity().Parent != nil {
		if parent := ui.FirstPanelOnEntity(panel.Base().Entity().Parent); parent != nil && parent.IsGrid() {
			w = parent.GridCellWidth()
		}
	}
	value, err := values[0].ResolveLength(cssLengthContext(elm, host, w))
	if err != nil {
		return err
	}
	if values[0].IsFunction() && values[0].Str == "calc" {
		value = max(0, value)
	}
	if value < 0 {
		return fmt.Errorf("negative width")
	}
	value = applyWidthConstraints(panel, value)
	panel.DontFitContentWidth()
	panel.SetCSSWidth(value)
	if c := currentSizingConstraints(panel); c.HasAspectRatio() {
		panel.SetCSSHeight(applyHeightConstraints(panel, value/c.AspectRatio))
	}
	return nil
}
