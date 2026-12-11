/******************************************************************************/
/* css_color.go                                                               */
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
	"kaijuengine.com/matrix"
)

func setChildTextColor(elm *document.Element, color matrix.Color) {
	for _, c := range elm.Children {
		if c.UI == nil || c.Stylizer.HasRule("color") {
			continue
		}
		if c.IsText() {
			c.UI.ToLabel().SetColor(color)
		} else if c.UI.IsType(ui.ElementTypeSelect) {
			c.UI.ToSelect().SetTextColor(color)
		}
		setChildTextColor(c, color)
	}
}

func (p Color) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return fmt.Errorf("expected exactly 1 value but got %d", len(values))
	}

	inherited := panel.ForegroundColor()
	if parent := elm.Parent.Value(); parent != nil && parent.UIPanel != nil {
		inherited = parent.UIPanel.ForegroundColor()
	}
	color := inherited
	switch values.Keyword() {
	case "inherit", "unset", "currentcolor":
	default:
		var err error
		color, err = paintColor(values[0], inherited)
		if err != nil {
			return err
		}
	}
	if !panel.Base().IsType(ui.ElementTypeLabel) {
		panel.SetForegroundColor(color)
	}

	if panel.Base().IsType(ui.ElementTypeInput) {
		panel.Base().ToInput().SetFGColor(color)
		return nil
	}
	if panel.Base().IsType(ui.ElementTypeTextArea) {
		panel.Base().ToTextArea().SetFGColor(color)
		return nil
	}

	if elm.UI.IsType(ui.ElementTypeSelect) {
		elm.UI.ToSelect().SetTextColor(color)
	}
	setChildTextColor(elm, color)
	return nil
}
