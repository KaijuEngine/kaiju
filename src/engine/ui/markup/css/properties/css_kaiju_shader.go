/******************************************************************************/
/* css_kaiju_shader.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p KaijuMaterial) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return fmt.Errorf("Expected exactly 1 value but got %d", len(values))
	}

	path, err := values[0].URL()
	if err != nil {
		return err
	}
	mat, err := host.MaterialCache().Material(elm.AssetPath(path))
	if err != nil {
		return err
	}

	panel.SetMaterial(mat)
	return nil
}
