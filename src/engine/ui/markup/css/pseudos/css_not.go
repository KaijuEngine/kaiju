/******************************************************************************/
/* css_not.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package pseudos

import (
	"errors"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p Not) Process(elm *document.Element, value style.SelectorPart) ([]*document.Element, error) {
	if len(value.Selectors) == 0 {
		return nil, errors.New(":not requires a selector argument")
	}
	if nestedMatches(elm, elm, value.Selectors) {
		return nil, nil
	}
	return []*document.Element{elm}, nil
}
