package animation_workspace

import (
	"image"
	"math"
	"slices"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type timelineDrag struct {
	active, moved, duplicate         bool
	mode                             string
	anchor                           image.Point
	click                            timelineSelection
	start, offset, slope, valueDelta float64
	revision                         string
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
	drag := timelineDrag{active: true, mode: "scrub", start: at, anchor: p, duplicate: kb.HasCtrlOrMeta(), revision: w.model.Revision()}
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
		if t.sel.kind != "range" || at < t.sel.from || at > t.sel.to || (t.sel.tracks != nil && !slices.Equal(s.tracks, t.sel.tracks)) {
			t.sel = s
		} else {
			// Release without movement narrows a range to one key.
			drag.click = s
		}
	case p.Y >= c.top && len(tracks) > 0:
		drag.mode = "range"
		t.sel = timelineSelection{kind: "range", tracks: tracks, from: at, to: at}
	case p.Y < c.row && kb.HasShift():
		drag.mode = "range"
		t.sel = timelineSelection{kind: "range", from: at, to: at}
	}
	t.drag = drag
	w.seek(at)
	if drag.mode != "scrub" {
		w.changed()
	}
}

func (w *Workspace) timelineDragTo(p image.Point, release bool) {
	t := &w.timeline
	c, d := &t.canvas, &t.drag
	if d.revision != w.model.Revision() || w.Host.Window.Keyboard.KeyDown(hid.KeyboardKeyEscape) {
		*d = timelineDrag{}
		w.changed()
		return
	}
	if !d.moved && math.Hypot(float64(p.X-d.anchor.X), float64(p.Y-d.anchor.Y)) > 3 {
		d.moved = true
	}
	if d.moved {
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
			requested := w.snapTime(d.start + t.seconds(p.X) - t.seconds(d.anchor.X))
			d.offset = max(-t.sel.from, min(w.model.Clip().Duration-t.sel.to, requested-d.start))
			if t.view == "tlCurves" && t.sel.kind == "key" && !d.duplicate {
				d.valueDelta = c.value(p.Y) - c.value(d.anchor.Y)
			}
			w.seek(d.start + d.offset)
		}
		if d.mode != "scrub" {
			c.dirty = true
		}
	}
	if !release {
		return
	}
	defer func() { *d = timelineDrag{} }()
	if !d.moved && d.click.kind != "" {
		t.sel = d.click
		w.changed()
	}
	if !d.moved || d.mode == "scrub" {
		return
	}
	w.changed()
	switch d.mode {
	case "in", "out":
		if key, ok := w.timelineKey(); ok {
			in, out := d.mode == "in" || t.linked, d.mode == "out" || t.linked
			if in {
				key.In = d.slope
			}
			if out {
				key.Out = d.slope
			}
			w.timelineSetKey(key, in, out)
		}
	case "move":
		if d.duplicate {
			w.timelineRange("duplicate", d.offset, 1)
		} else if key, ok := w.timelineKey(); ok && d.valueDelta != 0 {
			key.Time += d.offset
			key.Value += d.valueDelta
			w.timelineSetKey(key, false, false)
		} else {
			w.timelineRange("move", d.offset, 1)
		}
	}
}

func (w *Workspace) updateTimeline() {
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
			w.timelineDragTo(p, !mouse.Pressed(hid.MouseButtonLeft) && !mouse.Held(hid.MouseButtonLeft))
		}
	}
	if c.dirty {
		w.drawTimeline()
		c.dirty = false
	}
	cursor := w.el("tlCursor")
	x := t.x(w.time)
	cursor.UI.SetVisibility(x >= c.left && x <= c.right)
	cursor.UIPanel.SetPaintTranslation(matrix.Vec2{matrix.Float(x), 0})
}
