package motion_workspace

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	"kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type timingDrag struct {
	timingHit
	start, spread, cursor float64
	x, last               int
	item                  fields
	ops                   []edit
	err                   error
	times                 map[string]motiondoc.TrackTiming
}

func (w *Workspace) zoomTiming(factor, at float64) {
	t := &w.timing
	if t.drag != nil || w.comp == nil || t.span <= 0 {
		return
	}
	frac := min(1, max(0, (at-t.start)/t.span))
	maxSpan := max(.001, w.duration())
	if factor == 0 {
		t.span = maxSpan
	} else {
		t.span = min(maxSpan, max(.001, maxSpan/2000, t.span*factor))
	}
	t.start = max(0, min(maxSpan-t.span, at-t.span*frac))
	t.dirty = true
}
func (w *Workspace) timingWheel(e *element) {
	t := &w.timing
	pos, ok := e.UI.CursorPositionInBox()
	if t.drag != nil || !ok || t.img == nil {
		return
	}
	if g, ok := w.Host.Window.Navigation.Take(e.UI, true); ok {
		width := max(1, t.right-t.left)
		t.start = max(0, min(w.duration()-t.span, t.start-float64(g.Pan[0])*t.span/float64(width)))
		t.scrollFraction -= float64(g.Pan[1]) / float64(max(1, t.row))
		rows := int(t.scrollFraction)
		t.scroll += rows
		t.scrollFraction -= float64(rows)
		if g.Scale != 1 {
			w.zoomTiming(1/float64(g.Scale), t.seconds(int(pos.X()*matrix.Float(t.width))))
		}
		t.dirty = true
	}
	delta := w.Host.Window.Mouse.Scroll().Y()
	if delta == 0 {
		return
	}
	x := int(pos.X() * matrix.Float(t.width))
	if x < t.left || w.Host.Window.Keyboard.HasShift() {
		if delta < 0 {
			t.scroll++
		} else {
			t.scroll--
		}
		t.dirty = true
		return
	}
	factor := .75
	if delta < 0 {
		factor = 1 / factor
	}
	w.zoomTiming(factor, t.seconds(x))
}

func (w *Workspace) timingSnap(at float64) float64 {
	if !w.Host.Window.Keyboard.HasAlt() {
		at = math.Round(at*w.comp.FPS) / w.comp.FPS
	}
	return max(0, min(w.duration(), at))
}

func (w *Workspace) timingPress(e *element) {
	t := &w.timing
	if t.img == nil || t.drag != nil || w.canvasBusy() || t.draft != w.comp {
		return
	}
	pt, ok := w.el("mtChart").UI.CursorPositionInBox()
	if !ok {
		return
	}
	x, y := int(pt.X()*matrix.Float(t.width)), int(pt.Y()*matrix.Float(t.height))
	d := &timingDrag{x: x, last: x, cursor: w.time, times: t.times}
	if w.proposal != nil {
		if e.Attribute("id") == "mtChart" {
			d.mode = "scrub"
			t.drag = d
			w.seek(w.timingSnap(t.seconds(x)))
		}
		return
	}
	if e.Attribute("id") == "mtSpreadHandle" {
		d.mode = "spread"
		d.spread = t.times[w.track].Spread
		if len(w.selection) > 1 {
			d.spread = w.selectionSpread()
		}
		t.drag = d
		w.pause()
		return
	}
	d.mode = "scrub"
	for _, h := range slices.Backward(t.hits) {
		if h.Min.X <= x && x < h.Max.X && h.Min.Y <= y && y < h.Max.Y {
			d.timingHit = h
			break
		}
	}
	if d.mode == "fold" {
		w.collapseTracks(d.id, !t.collapsed[d.id])
		return
	}
	if d.kind == "track" && x >= t.left && (d.mode == "scrub" || d.mode == "move") {
		if t.lastLane == d.id && time.Since(t.lastPress) < 350*time.Millisecond && math.Abs(float64(x-t.lastX)) <= float64(t.row)/4 {
			t.lastLane = ""
			w.seek(w.timingSnap(t.seconds(x)))
			if err := w.keyTrackAt(d.id, nil); err != nil {
				w.message(w.errorText(err))
			}
			return
		}
		t.lastLane, t.lastX, t.lastPress = d.id, x, time.Now()
	} else {
		t.lastLane = ""
	}
	if d.mode == "scrub" {
		if d.kind == "track" {
			if tr := mtFind(w.source, "track", d.id); tr != nil {
				id := str(tr["target"])
				if !slices.Contains(w.selection, id) {
					w.selectShapes(id)
				}
				w.track = d.id
				w.refresh()
			}
		}
		t.drag = d
		w.seek(w.timingSnap(t.seconds(x)))
		return
	}
	d.item = mtFind(w.source, d.kind, d.id)
	if d.item == nil {
		return
	}
	d.start = w.timingAt(d.kind, d.item)
	if d.kind == "track" {
		id := str(d.item["target"])
		if !slices.Contains(w.selection, id) {
			w.selectShapes(id)
		}
		w.track, t.previous, t.key = d.id, d.id, d.key
		t.kind, t.mark = "", ""
		if d.mode == "endAt" {
			d.start = d.times[d.id].End()
		} else if d.mode == "key" {
			d.start += d.times[d.id].Keys[d.key]
		}
	} else {
		t.kind, t.mark, w.track = d.kind, d.id, ""
	}
	w.seek(d.start)
	w.refresh()
	if d.mode != "pick" {
		t.drag = d
	}
}

func (w *Workspace) timingDragOps(d *timingDrag, at float64) ([]edit, error) {
	span := d.times[d.id]
	var op edit
	var err error
	switch d.mode {
	case "startAt", "endAt":
		if !w.Host.Window.Keyboard.HasAlt() {
			best, anchor := float64(w.timing.row)/3, ""
			for id, moment := range w.comp.Moments {
				dx := math.Abs((moment - at) * float64(w.timing.right-w.timing.left) / w.timing.span)
				if dx < best || dx == best && id < anchor {
					best, anchor = dx, id
				}
			}
			if anchor != "" {
				if mtBoundStart(d.item) {
					return nil, fmt.Errorf("start is parameter driven")
				}
				return []edit{mtLink("track", d.item, d.mode+"/"+anchor, 0)}, nil
			}
		}
		// Dragging the left diamond translates a track. The right handle
		// stretches every key while retaining the start and any end anchor.
		if d.mode == "endAt" {
			duration := at - span.Start - span.Spread
			if duration <= 0 {
				return nil, fmt.Errorf("end must follow the last unit's start")
			}
			op, err = mtStretch(d.item, span, duration)
			if err == nil && d.item["endAt"] != nil {
				if keyBound(d.item["offset"]) {
					return nil, fmt.Errorf("offset is parameter driven")
				}
				op.Values["offset"] = at - w.comp.Moments[str(d.item["endAt"])]
			}
		} else {
			op, err = mtMove(d.kind, d.item, at, span.Duration+span.Spread, w.comp.Moments)
		}
	case "move":
		op, err = mtMove(d.kind, d.item, at, span.Duration+span.Spread, w.comp.Moments)
	case "key":
		if keyBound(mtKeys(d.item)[d.key].(fields)["time"]) {
			return nil, fmt.Errorf("key time is parameter driven")
		}
		op = mtKeyEdit(d.item, d.key, "time", at-span.Start)
	}
	return []edit{op}, err
}

// Only timing fields change during a drag. Project them onto a private source
// for display, reusing the runtime resolver for dependent anchors and spreads.
func mtPreviewTimes(source fields, ops []edit, params fields) (map[string]motiondoc.TrackTiming, error) {
	doc := maps.Clone(source)
	for _, kind := range []string{"track", "moment"} {
		patch := map[string]edit{}
		for _, op := range ops {
			if op.Op == kind+".update" {
				patch[op.ID] = op
			}
		}
		if len(patch) == 0 {
			continue
		}
		items := slices.Clone(list(source[kind+"s"]))
		for i, raw := range items {
			f := raw.(fields)
			if op, ok := patch[str(f["id"])]; ok {
				f = maps.Clone(f)
				maps.Copy(f, op.Values)
				for _, key := range op.Unset {
					delete(f, key)
				}
				items[i] = f
			}
		}
		doc[kind+"s"] = items
	}
	return motiondoc.Document(doc).TrackTimings(params)
}

func (w *Workspace) cancelTiming() {
	t := &w.timing
	if t.drag == nil {
		return
	}
	d := t.drag
	t.drag, t.times, t.dirty = nil, d.times, true
	if d.mode != "scrub" {
		w.endPreview()
	}
	w.seek(d.cursor)
	w.refresh()
}

func (w *Workspace) moveTiming(x int, release bool) {
	t := &w.timing
	d := t.drag
	if w.Host.Window.Keyboard.KeyDown(hid.KeyboardKeyEscape) {
		w.cancelTiming()
		return
	}
	if d.mode == "scrub" {
		w.seek(w.timingSnap(t.seconds(x)))
		if release {
			t.drag = nil
			w.refresh()
		}
		return
	}
	if x != d.last && (d.ops != nil || math.Abs(float64(x-d.x)) >= 3) {
		d.last = x
		delta := t.seconds(x) - t.seconds(d.x)
		at := w.timingSnap(d.start + delta)
		t.times = d.times
		if d.mode == "spread" {
			total := w.timingSnap(d.spread + delta)
			d.ops, d.err = w.spreadEdits(total)
			w.setInput("mtSpread", fmt.Sprintf("%.3f", total))
		} else {
			d.ops, d.err = w.timingDragOps(d, at)
		}
		if d.err == nil {
			d.err = w.previewEdits(d.ops...)
		}
		if d.err == nil {
			t.times, d.err = mtPreviewTimes(w.source, d.ops, w.comp.Parameters)
		}
		if d.err != nil {
			w.endPreview()
			t.times = d.times
			w.message(w.errorText(d.err))
		} else if d.mode != "spread" {
			w.seek(at)
			w.message(fmt.Sprintf("%.3f s    •    %s", at, w.messages().FormatLabel("editor.animUI.snap", "{count} frames    •    Alt to bypass snapping", localization.Args{"count": fmt.Sprintf("%.0f", at*w.comp.FPS)})))
		}
		t.dirty = true
	}
	if release {
		t.drag, t.dirty, t.times = nil, true, d.times
		w.endPreview()
		if d.err == nil && len(d.ops) > 0 {
			w.apply(d.ops...)
		}
		w.refresh()
	}
}

func (w *Workspace) updateTiming() {
	t := &w.timing
	view := w.el("mtChart")
	p := view.UI.Layout().PixelSize()
	width, height := int(p.X()), int(p.Y())
	if width < 100 || height < 30 || t.span <= 0 {
		if t.drag != nil {
			w.cancelTiming()
		}
		return
	}
	// Keep at least one complete lane below the ruler and both marker rows
	// when the compact layout or a scaled display reduces the strip height.
	t.resize(width, height, min(height/4, max(16, int(w.Host.Window.ScalePixels(22)))))
	if t.drag != nil {
		mouse := &w.Host.Window.Mouse
		if pt, ok := view.UI.CursorPositionInBox(); ok {
			w.moveTiming(int(pt.X()*matrix.Float(t.width)), !mouse.Down(hid.MouseButtonLeft))
		} else {
			w.cancelTiming()
		}
	}
	if t.dirty {
		t.dirty = false
		w.drawTiming()
	}
	cursor := w.el("mtHead")
	x := t.x(w.time)
	cursor.UI.SetVisibility(x >= t.left && x <= t.right)
	cursor.UIPanel.SetPaintTranslation(matrix.Vec2{matrix.Float(x), 0})
}
