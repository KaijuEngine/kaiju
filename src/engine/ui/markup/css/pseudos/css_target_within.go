/******************************************************************************/
/* css_target_within.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package pseudos

import (
	"errors"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p TargetWithin) Process(elm *document.Element, value style.SelectorPart) ([]*document.Element, error) {
	return []*document.Element{elm}, errors.New("not implemented")
}
