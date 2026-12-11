/******************************************************************************/
/* css_opacity.go                                                             */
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

func (p Opacity) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return fmt.Errorf("expected 1 argument to opacity but got %d", len(values))
	}
	if k := values.Keyword(); k == "initial" || k == "unset" {
		return p.Reset(panel, elm, host)
	}
	opacity, ok := values[0].Number()
	if values[0].Unit == "%" {
		opacity = float32(values[0].Num / 100)
	} else if !ok {
		return fmt.Errorf("invalid opacity %q", values.CSS())
	}
	panel.SetCSSOpacity(max(0, min(1, opacity)))
	return nil
}
