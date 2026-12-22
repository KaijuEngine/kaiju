/******************************************************************************/
/* css_max_width.go                                                           */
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

func (p MaxWidth) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return fmt.Errorf("MaxWidth requires exactly 1 value")
	}
	if values[0].Str == "initial" || values[0].Str == "unset" || values[0].Str == "none" {
		disableMaxWidth(panel)
		return nil
	}
	basis, _ := cssContainingSize(panel)
	if panel.Base().Entity().IsRoot() && host != nil && host.Window != nil {
		basis = float32(host.Window.GameWidth())
	}
	maxW, err := values[0].ResolveLength(cssLengthContext(elm, host, basis))
	if err != nil {
		return err
	}
	enableMaxWidth(panel, maxW)
	// A definite width declaration clamps itself later in this pass.
	if !elm.Stylizer.AppliesDefiniteSize("width") {
		layout := panel.Base().Layout()
		layout.ScaleWidth(applyWidthConstraints(panel, float32(layout.PixelSize().Width())))
	}
	return nil
}
