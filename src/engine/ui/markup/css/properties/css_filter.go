/******************************************************************************/
/* css_filter.go                                                              */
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

func (p Filter) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	switch values.Keyword() {
	case "inherit":
		if parent := elm.Parent.Value(); parent != nil {
			if parent.UIPanel != nil {
				panel.InheritCSSFilter(parent.UIPanel)
				return nil
			}
			// The html ancestor of the body has computed style but no UI box.
			values = parent.FilterValues()
			if len(values) > 0 {
				return p.Process(panel, parent, values, host)
			}
		}
		return p.Reset(panel, elm, host)
	case "initial", "unset", "revert", "revert-layer":
		return p.Reset(panel, elm, host)
	}
	factor, active, err := values.FilterOpacity()
	if err != nil {
		return err
	}
	panel.SetCSSFilterOpacity(factor, active)
	return nil
}

func (Filter) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	panel.SetCSSFilterOpacity(1, false)
	return nil
}
