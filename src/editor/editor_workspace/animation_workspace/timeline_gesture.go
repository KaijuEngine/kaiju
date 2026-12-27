package animation_workspace

import (
	"image"
	"math"
	"slices"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type timelineDrag struct {
	active, moved, duplicate         bool
	mode                             string
	anchor, pointer                  image.Point
	click                            timelineSelection
	start, offset, slope, valueDelta float64
	revision                         string
	anchorTime, viewStart, playhead  float64
	empty                            bool
	preview                          *animation.Plan
	clip                             animation.Clip
	invalid                          error
}

// Drags change values and times but never the order or state of tracks.
type dragView struct {
	*animationdoc.Document
	drag *timelineDrag
}

func (v dragView) Plan() *animation.Plan { return v.drag.preview }
func (v dragView) Clip() animation.Clip  { return v.drag.clip }

func (w *Workspace) timelineView() authoring.AnimationView {
	d := &w.timeline.drag
	if d.preview != nil && d.revision == w.model.Revision() {
		return dragView{w.model, d}
	}
	return w.model
}

func (d *timelineDrag) moving() bool { return d.active && d.moved && d.mode == "move" }

// A group or all-poses range can be picked up via a selected child lane.
func (s timelineSelection) includesKey(index int, at float64) bool {
	return (s.kind == "key" || s.kind == "pose" || s.kind == "range") &&
		at >= s.from-1e-9 && at <= s.to+1e-9 && (s.tracks == nil || slices.Contains(s.tracks, index)) && s.times.Contains(index, at-s.from)
}

func (w *Workspace) timelineZoom(factor, at float64) {
	t := &w.timeline
	if w.model == nil || t.span <= 0 {
		return
	}
	d := w.model.Clip().Duration
	frac := max(0, min(1, (at-t.start)/t.span))
	if factor == 0 {
		t.span = d
	} else {
		t.span = min(d, max(d/1000, t.span*factor))
	}
	t.start = max(0, min(d-t.span, at-frac*t.span))
	t.canvas.dirty = true
}

func (c *timelineCanvas) pointer(e *document.Element) (image.Point, bool) {
	p, ok := e.UI.CursorPositionInBox()
	return image.Pt(int(p[0]*matrix.Float(c.width)), int(p[1]*matrix.Float(c.height))), ok
}

func (w *Workspace) timelineWheel(e *document.Element) {
	t := &w.timeline
	p, ok := t.canvas.pointer(e)
	if !ok || t.drag.active || t.canvas.img == nil {
		return
	}
	if g, ok := w.Host.Window.Navigation.Take(e.UI, true); ok {
		width := max(1, t.canvas.right-t.canvas.left)
		t.start = max(0, min(w.model.Clip().Duration-t.span, t.start-float64(g.Pan[0])*t.span/float64(width)))
		t.scrollFraction -= float64(g.Pan[1]) / float64(max(1, t.canvas.row))
		rows := int(t.scrollFraction)
		t.scroll += rows
		t.scrollFraction -= float64(rows)
		if g.Scale != 1 {
			w.timelineZoom(1/float64(g.Scale), t.seconds(p.X))
		}
		t.canvas.dirty = true
	}
	amount := w.Host.Window.Mouse.Scroll().Y()
	if amount == 0 {
		return
	}
	if p.X < t.canvas.left || w.Host.Window.Keyboard.HasShift() {
		if amount < 0 {
			t.scroll++
		} else {
			t.scroll--
		}
		t.canvas.dirty = true
		return
	}
	factor := .75
	if amount < 0 {
		factor = 1 / .75
	}
	w.timelineZoom(factor, t.seconds(p.X))
}

// Repeated clicks cycle through coincident event markers on the same lane.
func (c *timelineCanvas) hit(p image.Point, selected timelineSelection) (timelineHit, bool) {
	limit := float64(c.row) * .35
	best := -1
	cycle := false
	for i, h := range c.hits {
		d := math.Hypot(float64(p.X-h.point.X), float64(p.Y-h.point.Y))
		if d > limit {
			continue
		}
		if d < limit || best < 0 || cycle {
			limit, best = d, i
			cycle = false
		}
		if (h.sel.kind == "cue" || h.sel.kind == "marker") && selected.kind == h.sel.kind && selected.index == h.sel.index {
			cycle = true
		}
	}
	if best < 0 {
		return timelineHit{}, false
	}
	return c.hits[best], true
}

func (w *Workspace) timelinePress(e *document.Element) {
	t := &w.timeline
	c := &t.canvas
	p, ok := c.pointer(e)
	if !ok || c.img == nil || w.model == nil || t.model != w.model {
		return
	}
	kb := w.Host.Window.Keyboard
	var tracks []int
	if p.Y >= c.top {
		lane := t.scroll + (p.Y-c.top)/c.row
		if t.view == "tlCurves" && p.X >= c.left-c.row/2 {
			if w.selected >= 0 {
				tracks = []int{w.selected}
			}
		} else if lane >= 0 && lane < len(c.lanes) {
			l := c.lanes[lane]
			tracks = l.tracks
			if p.X < c.left-c.row/2 {
				if l.header() {
					if t.collapsed == nil {
						t.collapsed = make(map[timelineGroup]bool)
					}
					t.collapsed[l.group] = !t.collapsed[l.group]
					c.dirty = true
					return
				}
				if t.view != "tlPoses" {
					i := tracks[0]
					if p.X >= c.left-4*c.row && p.X < c.left-c.row {
						s := w.model.State(i)
						switch (p.X - c.left + 4*c.row) / c.row {
						case 0:
							s.Locked = !s.Locked
						case 1:
							s.Muted = !s.Muted
						case 2:
							s.Solo = !s.Solo
						}
						w.edit(animationdoc.Op{Op: "state", Track: i, State: s})
						return
					}
					w.selectTrack(i)
				}
				t.sel = timelineSelection{}
				w.changed()
				return
			}
		}
	}
	if p.X < c.left-c.row/2 {
		return
	}
	at := w.snapTime(t.seconds(p.X))
	drag := timelineDrag{active: true, mode: "scrub", start: at, anchor: p, duplicate: kb.HasCtrlOrMeta(), revision: w.model.Revision(),
		anchorTime: t.seconds(p.X), viewStart: t.start, playhead: w.time}
	h, hit := c.hit(p, t.sel)
	switch {
	case kb.HasShift() && t.sel.kind != "":
		if hit {
			at = h.sel.from
		}
		drag.mode = "range"
		drag.start = t.sel.from
		t.sel = timelineSelection{kind: "range", tracks: tracks, from: min(at, drag.start), to: max(at, drag.start)}
	case hit:
		s := h.sel
		at = s.from
		drag.mode, drag.start = "move", at
		if h.handle != "" {
			drag.mode = h.handle
		}
		if s.kind == "key" {
			w.selectTrack(s.index)
		}
		if s.kind == "cue" {
			w.selectCue(s.index)
		}
		// Pressing a selected diamond moves the complete interval.
		if (t.sel.kind != "range" && t.sel.kind != "pose") || (s.kind != "key" && s.kind != "pose") || !t.sel.includesKey(s.index, at) {
			t.sel = s
		} else {
			// Release without movement narrows a range to one key.
			drag.click = s
		}
	case p.Y >= c.top && len(tracks) > 0:
		drag.mode = "range"
		drag.empty = true
		t.sel = timelineSelection{kind: "range", tracks: tracks, from: at, to: at}
	case p.Y < c.row && kb.HasShift():
		drag.mode = "range"
		t.sel = timelineSelection{kind: "range", from: at, to: at}
	case p.Y >= c.row:
		t.sel = timelineSelection{}
		w.changed()
	}
	t.drag = drag
	w.seek(at)
	if drag.mode != "scrub" {
		w.changed()
	}
}

// Keep the grab point in clip seconds, since the view itself moves during a drag.
func (t *timelineState) edgeScroll(x int, dt, duration float64) {
	c := &t.canvas
	margin := max(1, min(c.row, (c.right-c.left)/4))
	distance := max(0, x-c.right+margin) - max(0, c.left+margin-x)
	speed := max(-1.0, min(1.0, float64(distance)/float64(margin)))
	t.start = max(0, min(duration-t.span, t.start+speed*t.span*min(.05, dt)*.8))
}

func (w *Workspace) timelineDragTo(p image.Point, release bool, dt float64) {
	t := &w.timeline
	c, d := &t.canvas, &t.drag
	kb := &w.Host.Window.Keyboard
	cancel := slices.ContainsFunc(kb.KeyPresses(), func(k hid.KeyPress) bool { return k.Key == hid.KeyboardKeyEscape })
	if d.revision != w.model.Revision() || cancel {
		if d.revision == w.model.Revision() {
			t.start = d.viewStart
			w.seek(d.playhead)
			if d.mode == "range" {
				t.sel = timelineSelection{}
			}
		}
		*d = timelineDrag{}
		c.dirty = true
		w.changed()
		return
	}
	if !d.moved && math.Hypot(float64(p.X-d.anchor.X), float64(p.Y-d.anchor.Y)) > 3 {
		d.moved = true
	}
	if d.moved {
		if !release {
			t.edgeScroll(p.X, dt, w.model.Clip().Duration)
		}
		d.pointer = p
		oldSlope, oldOffset, oldValue, oldCopy := d.slope, d.offset, d.valueDelta, d.duplicate
		at := w.snapTime(t.seconds(p.X))
		switch d.mode {
		case "scrub":
			w.seek(at)
		case "range":
			t.sel.from, t.sel.to = min(d.start, at), max(d.start, at)
			w.seek(at)
		case "in", "out":
			if key, ok := w.timelineKey(); ok {
				dx := t.seconds(p.X) - key.Time
				if d.mode == "in" && dx < 0 || d.mode == "out" && dx > 0 {
					d.slope = (c.value(p.Y) - key.Value) / dx
				}
			}
		case "move":
			d.duplicate = kb.HasCtrlOrMeta()
			requested := w.snapTime(d.start + t.seconds(p.X) - d.anchorTime)
			d.offset = max(-t.sel.from, min(w.model.Clip().Duration-t.sel.to, requested-d.start))
			if t.view == "tlCurves" && t.sel.kind == "key" {
				d.valueDelta = c.value(p.Y) - c.value(d.anchor.Y)
			}
			w.seek(d.start + d.offset)
		}
		if d.mode == "move" || d.mode == "in" || d.mode == "out" {
			if d.preview == nil && d.invalid == nil || d.slope != oldSlope || d.offset != oldOffset || d.valueDelta != oldValue || d.duplicate != oldCopy {
				ops, _ := w.dragEdits()
				d.preview, d.invalid = w.model.Preview(ops...)
				if d.preview != nil {
					d.clip = d.preview.Clip()
				}
			}
		}
		if d.mode != "scrub" {
			c.dirty = true
		}
	}
	if !release {
		return
	}
	defer func() { *d = timelineDrag{}; c.dirty = true }()
	if !d.moved && d.empty {
		t.sel = timelineSelection{}
		w.changed()
	}
	if !d.moved && d.click.kind != "" {
		t.sel = d.click
		w.changed()
	}
	if !d.moved || d.mode == "scrub" {
		return
	}
	w.changed()
	if d.invalid != nil {
		w.message(d.invalid.Error())
		w.seek(d.start)
	} else if d.preview != nil {
		ops, next := w.dragEdits()
		if w.edit(ops...) {
			t.sel = next
		}
	}
}

// Use identical operations for the transient preview and the one undoable release.
func (w *Workspace) dragEdits() ([]animationdoc.Op, timelineSelection) {
	t := &w.timeline
	d := &t.drag
	if d.mode == "in" || d.mode == "out" {
		key, ok := w.timelineKey()
		if !ok {
			return nil, t.sel
		}
		in, out := d.mode == "in" || t.linked, d.mode == "out" || t.linked
		if in {
			key.In = d.slope
		}
		if out {
			key.Out = d.slope
		}
		return w.timelineKeyOps(key, in, out), t.sel
	}
	op := "move"
	if d.duplicate {
		op = "duplicate"
	}
	change, next := w.timelineRangeOp(op, d.offset, 1)
	ops := []animationdoc.Op{change}
	if key, ok := w.timelineKey(); ok && d.valueDelta != 0 {
		key.Time, key.Value = next.from, key.Value+d.valueDelta
		ops = append(ops, animationdoc.Op{Op: "key", Track: next.index, Key: key})
	}
	return ops, next
}

func (w *Workspace) updateTimeline(dt float64) {
	t := &w.timeline
	c := &t.canvas
	view := w.el("tlCanvas")
	size := view.UI.Layout().PixelSize()
	width, height := int(size[0]), int(size[1])
	if width < 100 || height < 30 || t.span <= 0 || w.model == nil {
		return
	}
	c.resize(width, height, max(16, int(w.Host.Window.ScalePixels(23))))
	if t.drag.active {
		p, ok := c.pointer(view)
		mouse := &w.Host.Window.Mouse
		if ok {
			w.timelineDragTo(p, !mouse.Pressed(hid.MouseButtonLeft) && !mouse.Held(hid.MouseButtonLeft), dt)
		}
	}
	if c.dirty {
		w.drawTimeline()
		c.dirty = false
	}
	cursor := w.el("tlCursor")
	x := t.x(w.time)
	cursor.UI.SetVisibility(!t.drag.moving() && x >= c.left && x <= c.right)
	cursor.UIPanel.SetPaintTranslation(matrix.Vec2{matrix.Float(x), 0})
}
