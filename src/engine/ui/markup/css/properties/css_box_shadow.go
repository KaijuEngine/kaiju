/******************************************************************************/
/* css_box_shadow.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine/ui/paint"
)

func (p BoxShadow) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	shadows, err := paintShadows(values, cssLengthContext(elm, host, 0), panel.ForegroundColor())
	if err != nil {
		return err
	}
	panel.SetBoxShadows(shadows)
	return nil
}

// PrepareMotion keeps the NES stepped shadow lists compiled across frames.
func (BoxShadow) PrepareMotion(panel *ui.Panel, elm *document.Element, v style.Values, host *engine.Host) func() {
	shadows, err := v.Shadows()
	if err != nil {
		return nil
	}
	scratch := make([]paint.Shadow, 0, len(shadows))
	return func() {
		out, err := resolveShadows(shadows, cssLengthContext(elm, host, 0), panel.ForegroundColor(), scratch[:0])
		if err == nil {
			panel.SetBoxShadows(out)
		}
	}
}
func (BoxShadow) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	panel.SetBoxShadows(nil)
	return nil
}
