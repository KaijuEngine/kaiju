/******************************************************************************/
/* css_clip.go                                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"errors"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p Clip) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("clip requires a rectangle or auto")
	}
	v := values[0]
	if v.Str == "auto" || v.Str == "initial" {
		panel.SetLegacyClipEmpty(false)
		return nil
	}
	args, err := v.Children.Arguments()
	if v.Str == "rect" && err == nil && len(args) == 4 {
		for _, a := range args {
			if !a.IsLength() || a.Num != 0 || a.IsFunction() {
				return errors.New("unsupported clip rectangle")
			}
		}
		panel.SetLegacyClipEmpty(true)
		return nil
	}
	return errors.New("unsupported clip shape")
}
func (Clip) Reset(p *ui.Panel, _ *document.Element, _ *engine.Host) error {
	p.SetLegacyClipEmpty(false)
	return nil
}
