/******************************************************************************/
/* css_background_repeat.go                                                   */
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

func (p BackgroundRepeat) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	problems := []error{errors.New("BackgroundRepeat not implemented")}

	return problems[0]
}
