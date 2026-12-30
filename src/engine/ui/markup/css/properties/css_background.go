/******************************************************************************/
/* css_background.go                                                          */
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

func (p Background) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	bg, err := values.Background()
	if err != nil {
		return err
	}
	var problems []error
	if len(bg.Image) > 0 {
		problems = append(problems, (BackgroundImage{}).Process(panel, elm, bg.Image, host))
	} else if panel.HasCSSBackgroundImage() {
		panel.ClearCSSBackgroundImage()
	}
	if len(bg.Position) > 0 {
		problems = append(problems, (BackgroundPosition{}).Process(panel, elm, bg.Position, host))
	}
	if len(bg.Size) > 0 {
		problems = append(problems, (BackgroundSize{}).Process(panel, elm, bg.Size, host))
	}
	if len(bg.Color) == 0 && len(bg.Image) == 0 {
		panel.SetGradients("", nil)
		bg.Color = style.Values{{Str: "transparent"}}
	}
	if len(bg.Color) > 0 {
		problems = append(problems, (BackgroundColor{}).Process(panel, elm, bg.Color, host))
	}
	return errors.Join(problems...)
}
