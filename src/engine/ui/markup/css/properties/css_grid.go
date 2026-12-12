/******************************************************************************/
/* css_grid.go                                                                */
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

func (p Grid) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) == 0 {
		return nil
	}
	if values[0].Str == "initial" || values[0].Str == "none" {
		return nil
	}
	tracks, err := values.GridTracks()
	if err != nil {
		return err
	}
	if len(tracks.AutoFillMin) > 0 {
		return (GridTemplateColumns{}).Process(panel, elm, values, host)
	}
	panel.SetGrid(tracks.Count)
	return nil
}
