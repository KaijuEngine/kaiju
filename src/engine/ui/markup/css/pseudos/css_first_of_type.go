/******************************************************************************/
/* css_first_of_type.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package pseudos

import (
	"golang.org/x/net/html"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p FirstOfType) Process(elm *document.Element, value style.SelectorPart) ([]*document.Element, error) {
	if elm == nil || elm.Type != html.ElementNode {
		return nil, nil
	}
	if parent := elm.Parent.Value(); parent != nil {
		for _, sibling := range parent.Children {
			if sibling == elm {
				break
			}
			if sibling.Type == html.ElementNode && sibling.Data == elm.Data {
				return nil, nil
			}
		}
	}
	return []*document.Element{elm}, nil
}
