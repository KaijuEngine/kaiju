/******************************************************************************/
/* css_last_child.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package pseudos

import (
	"golang.org/x/net/html"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p LastChild) Process(elm *document.Element, value style.SelectorPart) ([]*document.Element, error) {
	if elm == nil || elm.Type != html.ElementNode {
		return nil, nil
	}
	if parent := elm.Parent.Value(); parent != nil {
		for i := len(parent.Children) - 1; i >= 0; i-- {
			sibling := parent.Children[i]
			if sibling.Type != html.ElementNode {
				continue
			}
			if sibling == elm {
				return []*document.Element{elm}, nil
			}
			return nil, nil
		}
		return nil, nil
	}
	return []*document.Element{elm}, nil
}
