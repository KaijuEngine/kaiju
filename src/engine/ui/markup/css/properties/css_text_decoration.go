/******************************************************************************/
/* css_text_decoration.go                                                     */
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

func (p TextDecoration) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	line, style := "none", "solid"
	var color *matrix.Color
	for _, v := range values {
		switch v.Str {
		case "none", "underline", "overline", "line-through":
			line = v.Str
		case "dotted", "solid":
			style = v.Str
		default:
			c, err := paintColor(v, panel.ForegroundColor())
			if err != nil {
				return fmt.Errorf("unsupported text-decoration %q", v.Str)
			}
			color = &c
		}
	}
	for _, l := range childLabels(elm) {
		l.SetTextDecoration(line, style, color)
	}
	return nil
}
func (TextDecoration) Reset(_ *ui.Panel, e *document.Element, _ *engine.Host) error {
	for _, l := range childLabels(e) {
		l.SetTextDecoration("none", "solid", nil)
	}
	return nil
}
func (TextDecoration) StyleImpact() document.StyleImpact { return document.StyleImpactPaint }
func init()                                              { PropertyMap["-webkit-text-decoration"] = TextDecoration{} }
