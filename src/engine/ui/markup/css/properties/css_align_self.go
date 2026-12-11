/******************************************************************************/
/* css_align_self.go                                                          */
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

func (p AlignSelf) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) == 0 {
		return nil
	}
	align, ok := parseFlexAlign(values[0].Str)
	if !ok {
		return fmt.Errorf("invalid align-self value %q", values[0].Str)
	}
	panel.Base().Layout().SetAlignSelf(align)
	return nil
}
