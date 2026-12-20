// Copyright (c) 2015-present Brent Farris. MIT License.
package aidriver

import (
	"bytes"
	"encoding/json"
	"errors"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
)

func (b *batch) inspectHUD(raw []byte) (any, error) {
	q := struct {
		MinContrast float32 `json:"minContrast"`
		Margin      float32 `json:"margin"`
	}{MinContrast: 4.5}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&q); err != nil {
		return nil, err
	}
	if !(q.MinContrast >= 1 && q.MinContrast <= 21 && q.Margin >= 0) {
		return nil, errors.New("game.hud requires minContrast in 1..21 and nonnegative margin")
	}
	h := b.d.host
	return dispatch(b.ctx, h, func(ch chan session.Args) {
		w, height := h.Window.Width(), h.Window.Height()
		m := q.Margin
		c := ui.HUDCheck{Width: w, Height: height, MinContrast: q.MinContrast, Safe: matrix.NewVec4(m, m, m, m)}
		c.AddManagers(h)
		r := c.Report()
		ch <- session.Args{"passed": r.Passed, "checked": r.Checked, "failures": r.Failures, "warnings": r.Warnings, "width": w, "height": height, "frame": h.Frame()}
	})
}
