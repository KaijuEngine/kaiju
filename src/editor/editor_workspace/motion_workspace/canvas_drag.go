package motion_workspace

import (
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/engine/motion"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// A pulled entrance is seen against its finished pose. Render that pose just
// once for the entire gesture, at a bounded resolution separate from export.
func (w *Workspace) startGhost(d *canvasDrag) {
	if !w.Host.HasRenderer() || (d.mode != "enter" && d.mode != "exit" && d.mode != "motion") {
		return
	}
	size := w.canvas.size
	k := min(1, 1024/max(size.X(), size.Y()))
	out, err := motion.NewOutput(w.Host, max(1, int(matrix.Round(k*size.X()))), max(1, int(matrix.Round(k*size.Y()))))
	if err == nil {
		pose := d.before.Isolate(d.ids, .62)
		err = out.DrawAt(pose, 0)
		pose.Close()
	}
	if err != nil {
		out.Close()
		w.message(w.errorText(err))
		return
	}
	d.ghost = out
}

func (w *Workspace) closeGhost(d *canvasDrag) {
	if d.ghost != nil {
		img := w.el("mcOrigin").UI
		img.Hide()
		img.ToImage().SetTexture(w.placeholder)
		d.ghost.Close()
		d.ghost = nil
	}
}

// Editing a motion always addresses an actual key. Sampling the current
// pose and replacing the source would discard timing and parameter links.
func (w *Workspace) canvasChooseKey(d *canvasDrag) bool {
	t := mtFind(w.source, "track", w.track)
	if t == nil || len(d.ids) != 1 || t["target"] != d.ids[0] || t["property"] != "position" && t["property"] != "x" && t["property"] != "y" {
		w.message(w.messages().Label("editor.motion.selectThePositionXOrYTrack", "Select the position, X or Y track on one object first"))
		return false
	}
	timing, ok := w.timing.times[w.track]
	if !ok || len(timing.Keys) == 0 {
		return false
	}
	d.track = t
	d.playAt = timing.Start
	for i, v := range timing.Keys {
		if matrix.Abs(timing.Start+v-w.time) < matrix.Abs(d.playAt-w.time) {
			d.playAt = timing.Start + v
			d.key = i
		}
	}
	return true
}

func (w *Workspace) snapDelta(d *canvasDrag, delta matrix.Vec2) matrix.Vec2 {
	c := &w.canvas
	lo, hi, ok := d.before.Bounds(d.ids[0])
	if !ok {
		return delta
	}
	lo, hi = lo.Add(delta), hi.Add(delta)
	threshold := 5 * c.dpi / c.scale
	best := matrix.Vec2{threshold, threshold}
	fix := matrix.Vec2{}
	compare := func(a, b matrix.Vec2) {
		for j := range 2 {
			for _, p := range []matrix.Float{lo[j], (lo[j] + hi[j]) * .5, hi[j]} {
				for _, q := range []matrix.Float{a[j], (a[j] + b[j]) * .5, b[j]} {
					if dist := matrix.Abs(q - p); dist < best[j] {
						best[j], fix[j], d.guides[j] = dist, q-p, q
					}
				}
			}
		}
	}
	compare(matrix.Vec2{}, c.size)
	// Use source order to break ties consistently.
	var siblings any = w.source["shapes"]
	if w.scope != "" {
		siblings = w.shape(w.scope)["children"]
	}
	for _, raw := range list(siblings) {
		id := raw.(fields)["id"].(string)
		if slices.Contains(d.ids, id) {
			continue
		}
		if a, b, ok := d.before.Bounds(id); ok {
			compare(a, b)
		}
	}
	return delta.Add(fix)
}

func (w *Workspace) canvasEdits(d *canvasDrag, p matrix.Vec2, k *hid.Keyboard) ([]edit, error) {
	c := &w.canvas
	delta := p.Subtract(d.start).Scale(1 / c.scale)
	d.guides = matrix.Vec2{-1, -1}
	if d.mode == "design" && c.snap && !k.HasAlt() {
		delta = w.snapDelta(d, delta)
	}
	if k.HasShift() {
		axis := 0
		if matrix.Abs(delta[0]) > matrix.Abs(delta[1]) {
			axis = 1
		}
		delta[axis], d.guides[axis] = 0, -1
	}
	tracks := list(w.source["tracks"])
	var out []edit
	for i, id := range d.ids {
		s := w.shape(id)
		shift, ok := d.before.ParentDelta(id, delta)
		if !ok || s == nil {
			return nil, &displayError{fmt.Errorf("cannot transform %s at this time", id), func(w *Workspace) string {
				return w.messages().FormatLabel("editor.animUI.motionError.CannotTransformObjectAtThisTime", "cannot transform {object} at this time", localization.Args{"object": id})
			}}
		}
		var e edit
		var err error
		if c.autoKey && d.mode != "enter" && d.mode != "exit" {
			property := "position"
			a, _ := d.before.Origin(id)
			a = a.Add(shift)
			var value any = []any{float64(a.X()), float64(a.Y())}
			if d.mode == "rotation" || d.mode == "scale" {
				property = d.mode
				sampled, err := w.sampledValue(id, property)
				if err != nil {
					return nil, err
				}
				e, err = w.transformGesture(d, fields{"id": id, property: sampled}, nil, p, k)
				if err != nil {
					return nil, err
				}
				value = e.Values[property]
			}
			edits, key, err := w.recordKeys(id, property, value, i)
			if err != nil {
				return nil, err
			}
			if i == 0 {
				d.key = key
			}
			out = append(out, edits...)
			continue
		}
		switch d.mode {
		case "scale", "rotation":
			e, err = w.transformGesture(d, s, tracks, p, k)
		case "motion":
			e, err = canvasMoveTrack(d.track, shift, d.key)
		case "enter", "exit":
			end := w.duration()
			n := .45
			if end > 0 {
				n = min(n, end)
				d.playAt = min(d.restore, end-n)
			}
			if d.mode == "exit" {
				for _, raw := range tracks {
					t := raw.(fields)
					if t["target"] == id && t["property"] == "position" && t["unit"] == nil && w.timing.times[str(t["id"])].End() > d.playAt {
						return nil, errors.New("place Exit after the previous movement")
					}
				}
				// A revised final position key supersedes the base shape. Start
				// the exit from that key, including after a timeline edit.
				if tr := w.trackAt(id, "position"); tr != nil {
					keys := mtKeys(tr)
					pos := list(keys[len(keys)-1].(fields)["value"])
					if len(pos) != 2 || keyBound(pos) {
						return nil, errBoundTransform
					}
					s = fields{"id": id, "x": pos[0], "y": pos[1]}
				}
			}
			e, err = canvasPull(s, tracks, w.unique(fmt.Sprintf("%s%d_", d.mode, i+1)), d.mode, shift, d.playAt, n)
		case "design":
			if shift.IsZero() {
				continue
			}
			edits, err := canvasTranslate(s, tracks, shift)
			if err != nil {
				return nil, err
			}
			out = append(out, edits...)
			continue
		default:
			return nil, errors.New("choose a canvas mode")
		}
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

func (w *Workspace) transformGesture(d *canvasDrag, s fields, tracks []any, p matrix.Vec2, k *hid.Keyboard) (edit, error) {
	c := &w.canvas
	id := str(s["id"])
	_, pivot := d.before.Origin(id)
	a, _ := d.before.ParentDelta(id, c.point(d.start).Subtract(pivot))
	b, _ := d.before.ParentDelta(id, c.point(p).Subtract(pivot))
	return canvasTransform(s, tracks, d.mode, a, b, k.HasShift())
}

func (w *Workspace) canvasMove(p matrix.Vec2, k *hid.Keyboard, m *hid.Mouse) {
	c := &w.canvas
	d := c.drag
	held := m.Held(hid.MouseButtonLeft) || m.Held(hid.MouseButtonMiddle)
	if d.mode == "pan" {
		c.pan = d.pan.Add(p.Subtract(d.start))
		c.manual = true
		if !held {
			c.drag = nil
		}
		return
	}
	if d.start.Distance(p) >= 3*c.dpi && p != d.last {
		d.last = p
		edits, err := w.canvasEdits(d, p, k)
		if err == nil && len(edits) > 0 {
			err = w.previewEdits(edits...)
			if err == nil {
				if !d.moved {
					w.startGhost(d)
				}
				d.edits = edits
				d.moved = true
				// Show the pulled endpoint on release from the design position.
				if d.mode == "exit" {
					w.seek(d.playAt + edits[0].Values["duration"].(float64))
				} else if d.mode == "enter" || d.mode == "motion" && !c.autoKey {
					w.seek(d.playAt)
				}
			}
		} else if err == nil {
			w.cancelCanvas()
			return
		}
		if err != nil {
			w.cancelCanvas()
			w.message(w.errorText(err))
			return
		}
	}
	if held {
		return
	}
	if !d.moved || d.start.Distance(p) < 3*c.dpi {
		w.cancelCanvas()
		return
	}
	c.drag = nil
	w.closeGhost(d)
	w.time = d.restore
	if !w.apply(d.edits...) {
		w.seek(d.restore)
		return
	}
	if d.mode == "enter" || d.mode == "exit" {
		w.track = d.edits[0].ID
		w.setMode("design")
		w.seek(d.playAt)
		w.play()
		w.message(w.messages().Label("editor.motion.pullAppliedEditTimingBelowOrChoose", "Pull applied • edit timing below or choose Letters and drag Spread"))
	} else if c.autoKey {
		w.track = d.edits[0].ID
		w.timing.previous, w.timing.key = w.track, d.key
		w.revealTrack()
		w.message(w.messages().FormatLabel("editor.animUI.frameAuto", "Auto Key   •   Frame {frame}   •   Drag at another frame to animate", localization.Args{"frame": fmt.Sprintf("%.0f", w.time*w.comp.FPS)}))
	} else if d.mode == "motion" {
		w.timing.key = d.key
		w.seek(d.playAt)
	}
}
