/******************************************************************************/
/* css_gap.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"fmt"
	"kaijuengine.com/matrix"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func setGap(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host, axis int) error {
	if len(values) != 1 {
		return fmt.Errorf("gap longhand requires one value")
	}
	var gap float32
	switch values.Keyword() {
	case "normal", "initial", "unset":
	case "inherit":
		if parent := elm.Parent.Value(); parent != nil && parent.UIPanel != nil {
			gap = float32(parent.UIPanel.GridGap()[axis])
		}
	default:
		n, err := values[0].ResolveLength(cssLengthContext(elm, host, float32(panel.Base().Layout().ContentSize()[axis])))
		if err != nil {
			return err
		}
		gap = max(0, n)
	}
	current := panel.GridGap()
	current[axis] = matrix.Float(gap)
	panel.SetGridGap(float32(current.X()), float32(current.Y()))
	return nil
}

func (p Gap) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	return applyShorthand(p.Key(), panel, elm, values, host)
}
