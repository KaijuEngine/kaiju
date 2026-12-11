/******************************************************************************/
/* css_translate.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p Translate) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	return applyIndividualTransform(ui.CSSIndividualTranslate, p.Key(), panel, elm, values, host)
}

func (Translate) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	panel.SetCSSComponent(ui.CSSIndividualTranslate, style.IdentityAffine, false)
	return nil
}
