package aidriver

import (
	"bytes"
	"encoding/json"
	"errors"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/kui"
)

type uiQuery struct {
	Asset, Path     string
	Instance, After uint64
	Limit           int
}

func (b *batch) inspectUI(raw []byte) (any, error) {
	q := uiQuery{Limit: 100}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&q); err != nil {
		return nil, err
	}
	if q.Limit < 1 || q.Limit > 500 {
		return nil, errors.New("game.ui limit must be 1..500")
	}
	h := b.d.host
	return dispatch(b.ctx, h, func(ch chan session.Args) { ch <- q.snapshot(h) })
}

// Report a candidate input point, never synthesize a successful activation.
// Overlays and game logic may intercept a click. Check the action receipt.
func (q uiQuery) snapshot(h *engine.Host) session.Args {
	screens, history, cursor := kui.GameInspection(h)
	matches := func(id uint64, asset, path string) bool {
		return (q.Asset == "" || q.Asset == asset) && (q.Instance == 0 || q.Instance == id) && (q.Path == "" || q.Path == path)
	}
	actions := []kui.GameAction{}
	for _, a := range history {
		if a.Sequence > q.After && matches(a.Instance, a.Asset, a.Path) {
			actions = append(actions, a)
		}
	}
	controls := []session.Args{}
	truncated := false
	for _, screen := range screens {
		doc := screen.Document.Value()
		if doc == nil {
			continue
		}
		for _, e := range doc.Elements {
			path := e.Attribute("data-kui-path")
			if path == "" || e.UI == nil || !matches(screen.Instance, screen.Asset, path) {
				continue
			}
			if len(controls) >= q.Limit {
				truncated = true
				break
			}
			m := e.UI.PaintModel()
			x, y := float32(h.Window.Width())*.5+float32(m[12]), float32(h.Window.Height())*.5-float32(m[13])
			controls = append(controls, session.Args{"asset": screen.Asset, "instance": screen.Instance, "path": path, "tag": e.Data, "focused": e.UI == doc.FocusedUI(), "active": e.UI.IsActive(), "disabled": e.UI.IsDisabled(), "x": x, "y": y})
		}
		if truncated {
			break
		}
	}
	return session.Args{"controls": controls, "truncated": truncated, "actions": actions, "cursor": cursor, "historyLost": q.After < cursor-uint64(len(history)) || q.After > cursor, "coordinate_space": spaceWindow, "frame": h.Frame()}
}
