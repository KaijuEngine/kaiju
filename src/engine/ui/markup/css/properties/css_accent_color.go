/******************************************************************************/
/* css_accent_color.go                                                        */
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
	"kaijuengine.com/matrix"
)

func (p AccentColor) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return errors.New("accent-color requires one color or auto")
	}
	switch values.Keyword() {
	case "inherit", "unset":
		return p.Reset(panel, elm, host)
	case "auto", "initial":
		panel.SetAccentColor(matrix.Color{}, true)
		return nil
	}
	color, err := paintColor(values[0], panel.ForegroundColor())
	if err == nil {
		panel.SetAccentColor(color, false)
	}
	return err
}

func (AccentColor) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	panel.ResetAccentColor()
	return nil
}
