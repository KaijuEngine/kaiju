/******************************************************************************/
/* css_checked.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package pseudos

import (
	"strings"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p Checked) Process(elm *document.Element, value style.SelectorPart) ([]*document.Element, error) {
	checked := false
	inputType := elm.Attribute("type")
	if elm.IsInput() && (strings.EqualFold(inputType, "checkbox") || strings.EqualFold(inputType, "radio")) {
		checked = elm.HasAttribute("checked")
		if elm.UI != nil && elm.UI.IsType(ui.ElementTypeCheckbox) {
			checked = elm.UI.ToCheckbox().IsChecked()
		}
	} else if elm.IsSelectOption() {
		checked = elm.HasAttribute("selected")
	}
	if checked {
		return []*document.Element{elm}, nil
	}
	return nil, nil
}
