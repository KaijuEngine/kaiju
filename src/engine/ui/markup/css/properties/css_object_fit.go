/******************************************************************************/
/* css_object_fit.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"errors"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (ObjectFit) StyleImpact() document.StyleImpact { return document.StyleImpactPaint }

func (ObjectFit) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	if panel.Base().IsType(ui.ElementTypeImage) {
		panel.SetObjectFit("")
	}
	return nil
}

func (p ObjectFit) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	fit := values.Keyword()
	switch fit {
	case "initial", "unset", "fill":
		fit = ""
	case "contain", "cover", "none", "scale-down":
	default:
		return errors.New("invalid object-fit")
	}
	if panel.Base().IsType(ui.ElementTypeImage) {
		panel.SetObjectFit(fit)
	}
	return nil
}
