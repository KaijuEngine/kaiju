/******************************************************************************/
/* css_hover.go                                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package pseudos

import (
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p Hover) Process(elm *document.Element, value style.SelectorPart) ([]*document.Element, error) {
	return []*document.Element{elm}, nil
}

func (Hover) State() style.RuleInvoke { return style.RuleInvokeHover }
