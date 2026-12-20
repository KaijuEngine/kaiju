/******************************************************************************/
/* css_padding.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

func paddingSize(elm *document.Element, v style.Value, idx matrix.VectorComponent, host *engine.Host) (matrix.Vec4, error) {
	current := elm.UI.Layout().Padding()
	size := current[idx]
	switch v.Str {
	case "initial", "unset":
		size = 0
	case "inherit":
		if elm.Parent.Value() == nil || elm.Parent.Value().UI == nil {
			size = 0
		} else {
			size = elm.Parent.Value().UI.Layout().Padding()[idx]
		}
	default:
		basis, _ := cssContainingSize(elm.UI.ToPanel())
		px, err := v.ResolveLength(cssLengthContext(elm, host, basis))
		size = matrix.Float(px)
		if err != nil {
			return current, err
		}
	}
	current[idx] = max(0, size)
	return current, nil
}

// length|initial|inherit
func (p Padding) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	return applyShorthand(p.Key(), panel, elm, values, host)
}
