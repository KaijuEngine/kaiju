/******************************************************************************/
/* css_nth_child.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package pseudos

import (
	"golang.org/x/net/html"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func nthChild(elm *document.Element, nth *style.Nth, reverse bool) ([]*document.Element, error) {
	parent := elm.Parent.Value()
	if parent == nil || nth == nil {
		return nil, nil
	}
	index := 0
	for i := range parent.Children {
		if reverse {
			i = len(parent.Children) - 1 - i
		}
		child := parent.Children[i]
		if child.Type != html.ElementNode {
			continue
		}
		index++
		if child == elm {
			if nth.Matches(index) {
				return []*document.Element{elm}, nil
			}
			break
		}
	}
	return nil, nil
}

func (p NthChild) Process(elm *document.Element, value style.SelectorPart) ([]*document.Element, error) {
	return nthChild(elm, value.Nth, false)
}
