/******************************************************************************/
/* css_user_select.go                                                         */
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

// setUserSelect applies user-select to the element's own label (text
// elements carry their label on the element itself) or, for container
// elements, to every text child. Inputs and text areas manage their own
// selection and are left alone.
func setUserSelect(elm *document.Element, selectable bool) {
	if elm.UI != nil {
		switch {
		case elm.UI.IsType(ui.ElementTypeLabel):
			elm.UI.ToLabel().SetSelectable(selectable)
			return
		case elm.UI.IsType(ui.ElementTypeInput), elm.UI.IsType(ui.ElementTypeTextArea):
			return
		}
	}
	for _, c := range elm.Children {
		if c.IsText() {
			if c.UI != nil {
				c.UI.ToLabel().SetSelectable(selectable)
			}
		} else {
			setUserSelect(c, selectable)
		}
	}
}

// userSelectEnabled parses the user-select value into the selectable flag.
// The engine default is unselectable text, so auto/initial/unset all resolve
// to off (auto inheritance is not implemented).
func userSelectEnabled(values style.Values) (bool, error) {
	if len(values) != 1 {
		return false, errors.New("UserSelect requires a single value")
	}
	switch values[0].Str {
	case "text", "all":
		return true, nil
	case "none", "auto", "initial", "unset":
		return false, nil
	default:
		return false, errors.New("UserSelect does not currently support " + values[0].Str)
	}
}

func (p UserSelect) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	selectable, err := userSelectEnabled(values)
	if err != nil {
		return err
	}
	setUserSelect(elm, selectable)
	return nil
}

func init() {
	for _, key := range []string{"-webkit-user-select", "-moz-user-select", "-ms-user-select"} {
		PropertyMap[key] = UserSelect{}
	}
}
