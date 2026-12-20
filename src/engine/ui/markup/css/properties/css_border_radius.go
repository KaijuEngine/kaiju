/******************************************************************************/
/* css_border_radius.go                                                       */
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

func (p BorderRadius) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	return applyShorthand(p.Key(), panel, elm, values, host)
}

func applyCornerRadius(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host, corner ui.BoxCorner) error {
	if len(values) < 1 || len(values) > 2 {
		return fmt.Errorf("corner radius requires one or two lengths")
	}
	ctx := cssLengthContext(elm, host, 0)
	var pixels, fractions matrix.Vec2
	for axis := range 2 {
		v := values[min(axis, len(values)-1)]
		if v.Num < 0 {
			return fmt.Errorf("negative corner radius %s", v.CSS())
		}
		length, err := v.Length()
		if err != nil {
			return err
		}
		px, fraction, err := length.ResolveWithPercentage(ctx)
		pixels[axis], fractions[axis] = matrix.Float(px), matrix.Float(fraction)
		if err != nil {
			return err
		}
	}
	panel.SetCSSCornerRadius(corner, pixels, fractions)
	return nil
}
