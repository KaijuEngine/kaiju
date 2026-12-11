/******************************************************************************/
/* css_font.go                                                                */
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

func (p Font) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	font, err := values.Font()
	if err != nil {
		return err
	}
	// Apply the family first so subsequent style/weight operations select the
	// matching face variant from that family.
	if err := (FontFamily{}).Process(panel, elm, font.Family, host); err != nil {
		return err
	}
	if err := (FontStyle{}).Process(panel, elm, style.Values{{Str: font.Style}}, host); err != nil {
		return err
	}
	if err := (FontWeight{}).Process(panel, elm, style.Values{{Str: font.Weight}}, host); err != nil {
		return err
	}
	if err := (FontSize{}).Process(panel, elm, style.Values{font.Size}, host); err != nil {
		return err
	}
	if font.HasLine {
		if err := (LineHeight{}).Process(panel, elm, style.Values{font.Line}, host); err != nil {
			return err
		}
	}
	return nil
}
