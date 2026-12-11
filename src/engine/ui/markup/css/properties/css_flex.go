/******************************************************************************/
/* css_flex.go                                                                */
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

func (p Flex) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	f, err := values.Flex()
	if err != nil {
		return err
	}
	if err := setFlexBasis(panel, elm, f.Basis, host); err != nil {
		return err
	}
	layout := panel.Base().Layout()
	layout.SetFlexGrow(f.Grow)
	layout.SetFlexShrink(f.Shrink)
	applyFlexGrowSizing(panel, f.Grow)
	return nil
}
