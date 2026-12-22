/******************************************************************************/
/* css_min_height.go                                                          */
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

func (p MinHeight) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return fmt.Errorf("MinHeight requires exactly 1 value")
	}

	if values[0].Str == "initial" || values[0].Str == "unset" || values[0].Str == "auto" {
		disableMinHeight(panel)
		return nil
	}

	_, basis := cssContainingSize(panel)
	if panel.Base().Entity().IsRoot() && host != nil && host.Window != nil {
		basis = float32(host.Window.GameHeight())
	}
	minH, err := values[0].ResolveLength(cssLengthContext(elm, host, basis))
	if err != nil {
		return err
	}
	enableMinHeight(panel, minH)

	// A definite height declaration clamps itself later in this pass.
	if !elm.Stylizer.AppliesDefiniteSize("height") {
		layout := panel.Base().Layout()
		layout.ScaleHeight(applyHeightConstraints(panel, float32(layout.PixelSize().Height())))
	}
	return nil
}
