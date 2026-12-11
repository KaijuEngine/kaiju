/******************************************************************************/
/* css_overflow.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"errors"
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

// overflow: visible|hidden|clip|scroll|auto|initial|inherit;
func (p Overflow) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) == 2 {
		if err := (OverflowX{}).Process(panel, elm, values[:1], host); err != nil {
			return err
		}
		return (OverflowY{}).Process(panel, elm, values[1:], host)
	}
	if len(values) != 1 {
		return errors.New("Overflow expects 1 value")
	}

	s := values[0].Str
	switch s {
	case "clip":
		fallthrough
	case "hidden":
		panel.SetOverflow(ui.OverflowHidden)
		panel.Base().GenerateScissor()
		panel.SetScrollDirection(ui.PanelScrollDirectionNone)
	case "auto":
		fallthrough
	case "scroll":
		panel.SetOverflow(ui.OverflowScroll)
		panel.Base().GenerateScissor()
		panel.SetScrollDirection(ui.PanelScrollDirectionBoth)
		if panel.CSSDisplay() == ui.CSSDisplayLegacy {
			panel.DontFitContent()
		}
	case "inherit":
		if elm.Parent.Value() != nil {
			parentPanel := elm.Parent.Value().UIPanel
			panel.SetOverflow(parentPanel.Overflow())
			panel.Base().GenerateScissor()
			panel.SetScrollDirection(parentPanel.ScrollDirection())
		}
	case "initial":
		fallthrough
	case "visible":
		panel.SetOverflow(ui.OverflowVisible)
	default:
		return fmt.Errorf("Overflow expected a valid value, but got: %s", s)
	}

	for axis := 0; axis < 2; axis++ {
		value := s
		if value == "inherit" {
			if parent := elm.Parent.Value(); parent != nil && parent.UIPanel != nil {
				value = parent.UIPanel.CSSOverflowAxis(axis)
			}
		}
		if value == "initial" || value == "inherit" {
			value = "visible"
		}
		panel.SetCSSOverflowAxis(axis, value)
	}
	return nil
}
