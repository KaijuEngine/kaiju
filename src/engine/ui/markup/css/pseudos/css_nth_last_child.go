/******************************************************************************/
/* css_nth_last_child.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package pseudos

import (
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p NthLastChild) Process(elm *document.Element, value style.SelectorPart) ([]*document.Element, error) {
	return nthChild(elm, value.Nth, true)
}
