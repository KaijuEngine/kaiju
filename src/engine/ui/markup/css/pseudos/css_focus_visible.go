/******************************************************************************/
/* css_focus_visible.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package pseudos

import (
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p FocusVisible) Process(elm *document.Element, value style.SelectorPart) ([]*document.Element, error) {
	if elm.IsFocusVisible() {
		return []*document.Element{elm}, nil
	}
	return nil, nil
}
