/******************************************************************************/
/* css_valid.go                                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package pseudos

import (
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p Valid) Process(elm *document.Element, value style.SelectorPart) ([]*document.Element, error) {
	if isValidationControl(elm) {
		return []*document.Element{elm}, nil
	}
	return []*document.Element{}, nil
}

func (Valid) State() style.RuleInvoke { return style.RuleInvokeValid }
