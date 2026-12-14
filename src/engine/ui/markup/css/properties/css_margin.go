/******************************************************************************/
/* css_margin.go                                                              */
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

func (p Margin) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	return applyShorthand(p.Key(), panel, elm, values, host)
}

// resolveMarginEdge resolves one margin edge. Auto and the global keywords are
// zero; they are not tried as lengths, which would allocate an error on every
// layout pass.
func resolveMarginEdge(panel *ui.Panel, elm *document.Element, value style.Value, host *engine.Host) (float32, error) {
	switch value.Str {
	case "auto", "initial", "unset":
		return 0, nil
	}
	basis, _ := cssContainingSize(panel)
	return value.ResolveLength(cssLengthContext(elm, host, basis))
}
