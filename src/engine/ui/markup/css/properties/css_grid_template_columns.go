/******************************************************************************/
/* css_grid_template_columns.go                                               */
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

func (p GridTemplateColumns) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) == 0 {
		return nil
	}
	display := elm.CSSDisplayName()
	if display != "grid" && display != "inline-grid" {
		return nil
	}

	if values[0].Str == "initial" || values[0].Str == "none" {
		panel.SetGrid(1)
		panel.SetGridTemplateColumns(nil)
		return nil
	}

	tracks, err := values.GridTracks()
	if err != nil {
		return err
	}
	ctx := cssLengthContext(elm, host, float32(panel.Base().Layout().ContentSize().X()))
	if len(tracks.AutoFillMin) != 0 {
		minimum, err := tracks.AutoFillMin[0].ResolveLength(ctx)
		if err != nil || minimum < 0 {
			return fmt.Errorf("invalid auto-fill minimum %s", tracks.AutoFillMin.CSS())
		}
		panel.SetGridAutoFill(max(1, minimum))
		return nil
	}
	if len(tracks.Tracks) == 0 {
		panel.SetGrid(tracks.Count)
		panel.SetGridTemplateColumns(nil)
		return nil
	}
	cols := make([]float32, 0, len(tracks.Tracks))
	for _, t := range tracks.Tracks {
		if t.Unit == "fr" && t.Num > 0 {
			cols = append(cols, -float32(t.Num))
			continue
		}
		n, err := t.ResolveLength(ctx)
		if err != nil {
			return err
		}
		cols = append(cols, n)
	}
	panel.SetGridTemplateColumns(cols)
	return nil
}
