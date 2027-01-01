package animation_workspace

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
)

// Selection is a time interval on a channel, a group of channels or the
// entire clip. A single key is the degenerate interval [time,time].
type timelineSelection struct {
	kind     string
	index    int
	from, to float64
	tracks   []int
	times    animationdoc.KeyTimes
}

type timelineState struct {
	scrollFraction float64
	model          *animationdoc.Document
	view           string
	free, linked   bool
	start, span    float64
	duration       float64
	collapsed      map[timelineGroup]bool
	scroll         int
	sel            timelineSelection
	drag           timelineDrag
	canvas         timelineCanvas
}

func (w *Workspace) closeTimeline() {
	if face := w.timeline.canvas.face; face != nil {
		face.Close()
	}
	w.timeline = timelineState{}
}

func (w *Workspace) snapTime(t float64) float64 {
	if w.model == nil {
		return 0
	}
	c := w.model.Clip()
	if !w.timeline.free && !w.Host.Window.Keyboard.HasAlt() && t > 0 && t < c.Duration {
		t = math.Round(t*c.FPS) / c.FPS
	}
	return max(0, min(t, c.Duration))
}

func (w *Workspace) timelineFuncs() map[string]func(*document.Element) {
	t := &w.timeline
	return map[string]func(*document.Element){
		"tlView": func(e *document.Element) {
			switch e.Attribute("id") {
			case "tlSnap":
				t.free = !t.free
			default:
				t.view = e.Attribute("id")
				t.scroll = 0
			}
			w.changed()
		},
		"tlPress": w.timelinePress,
		"tlWheel": w.timelineWheel,
		"tlZoom": func(e *document.Element) {
			factor := map[string]float64{"tlMinus": 2, "tlPlus": .5}[e.Attribute("id")]
			w.timelineZoom(factor, w.time)
		},
		"tlAddMarker": func(*document.Element) {
			if w.model == nil {
				return
			}
			c := w.model.Clip()
			name := "Marker"
			for i := 2; slices.ContainsFunc(c.Markers, func(m animation.Marker) bool { return m.Name == name }); i++ {
				name = fmt.Sprintf("Marker %d", i)
			}
			m := animation.Marker{Name: name, Time: w.snapTime(w.time)}
			if w.edit(animationdoc.Op{Op: "marker", Index: -1, Marker: m}) {
				t.sel = timelineSelection{kind: "marker", index: len(c.Markers), from: m.Time, to: m.Time}
			}
		},
		"tlDelete": func(*document.Element) { w.deleteTimelineSelection() },
		"tlRun": func(*document.Element) {
			op := w.el("tlOperation").UI.ToSelect().Value()
			if op == "" {
				op = "move"
			}
			factor := 1.0
			if op == "stretch" {
				var err error
				factor, err = w.timelineNumber("tlFactor")
				if err != nil || factor <= 0 {
					w.message(w.messages().Label("editor.anim.enterAPositiveStretchFactor", "Enter a positive stretch factor"))
					return
				}
			}
			w.timelineRange(op, w.time-t.sel.from, factor)
		},
		"tlLink": func(*document.Element) { t.linked = !t.linked; w.changed() },
		"tlFlat": func(*document.Element) {
			if k, ok := w.timelineKey(); ok {
				k.In, k.Out = 0, 0
				w.timelineSetKey(k, true, true)
			}
		},
		"tlEase": func(e *document.Element) {
			if k, ok := w.timelineKey(); ok {
				k.Interpolation = e.UI.ToSelect().Value()
				w.timelineSetKey(k, false, false)
			}
		},
		"tlCommit": w.timelineCommit,
	}
}

func (w *Workspace) timelineNumber(id string) (float64, error) {
	return animParse(w.el(id).UI.ToInput().Text())
}

func (w *Workspace) timelineKey() (animation.Key, bool) {
	s := w.timeline.sel
	if w.model != nil && s.kind == "key" && s.from == s.to && s.index >= 0 && s.index < len(w.model.Clip().Tracks) {
		for _, k := range w.model.Clip().Tracks[s.index].Keys {
			if k.Time == s.from {
				return k, true
			}
		}
	}
	return animation.Key{}, false
}

// Tangents are slopes per second. The outgoing mode on the previous key
// controls the incoming handle of the selected key.
func (w *Workspace) timelineSetKey(k animation.Key, in, out bool) {
	s := &w.timeline.sel
	if _, ok := w.timelineKey(); !ok {
		return
	}
	if w.edit(w.timelineKeyOps(k, in, out)...) {
		s.from, s.to = k.Time, k.Time
		w.seek(k.Time)
	}
}

func (w *Workspace) timelineKeyOps(k animation.Key, in, out bool) []animationdoc.Op {
	s := w.timeline.sel
	ops := []animationdoc.Op{}
	if in {
		keys := w.model.Clip().Tracks[s.index].Keys
		for i := 1; i < len(keys); i++ {
			if keys[i].Time == s.from {
				prev := keys[i-1]
				prev.Interpolation = "cubic"
				ops = append(ops, animationdoc.Op{Op: "key", Track: s.index, Key: prev})
				break
			}
		}
	}
	if out {
		k.Interpolation = "cubic"
	}
	if k.Time != s.from {
		ops = append(ops, animationdoc.Op{Op: "move", Tracks: s.tracks, From: s.from, To: s.from, Offset: k.Time - s.from})
	}
	return append(ops, animationdoc.Op{Op: "key", Track: s.index, Key: k})
}

func (w *Workspace) timelineCommit(e *document.Element) {
	if w.model == nil {
		return
	}
	t := &w.timeline
	at, err := w.timelineNumber("tlTime")
	if err != nil {
		w.message(w.messages().Label("editor.anim.enterATimeInSeconds", "Enter a time in seconds"))
		return
	}
	if k, ok := w.timelineKey(); ok {
		v, err1 := w.timelineNumber("tlValue")
		in, err2 := w.timelineNumber("tlIn")
		out, err3 := w.timelineNumber("tlOut")
		if err1 != nil || err2 != nil || err3 != nil {
			w.message(w.messages().Label("editor.anim.enterANumericValueAndSlopes", "Enter a numeric value and slopes"))
			return
		}
		k.Time, k.Value = at, v
		changeIn, changeOut := k.In != in, k.Out != out
		if t.linked && (changeIn || changeOut) {
			if e.Attribute("id") == "tlOut" || !changeIn {
				in = out
			} else {
				out = in
			}
			changeIn, changeOut = true, true
		}
		k.In, k.Out = in, out
		w.timelineSetKey(k, changeIn, changeOut)
	} else if s := &t.sel; s.kind == "marker" {
		m := animation.Marker{Time: at, Name: strings.TrimSpace(w.el("tlValue").UI.ToInput().Text())}
		if w.edit(animationdoc.Op{Op: "marker", Index: s.index, Marker: m}) {
			s.from, s.to = at, at
			w.seek(at)
		}
	} else {
		w.timelineRange("move", at-t.sel.from, 1)
	}
}

func (w *Workspace) timelineRange(op string, offset, factor float64) bool {
	if w.model == nil {
		return false
	}
	s := w.timeline.sel
	if op == "removeTrack" {
		if w.selected < 0 || w.selected >= len(w.model.Clip().Tracks) {
			w.message(w.messages().Label("editor.anim.chooseATrackToRemove", "Choose a track to remove"))
			return false
		}
		if w.edit(animationdoc.Op{Op: op, Track: w.selected}) {
			w.timeline.sel = timelineSelection{}
			return true
		}
		return false
	}
	if s.kind == "" {
		w.message(w.messages().Label("editor.anim.clickAKeyOrDragAcrossA", "Click a key or drag across a lane to select a range"))
		return false
	}
	if op == "stretch" && (s.kind == "cue" || s.kind == "marker") {
		w.message(w.messages().Label("editor.anim.selectAnIntervalToStretch", "Select an interval to stretch"))
		return false
	}
	change, next := w.timelineRangeOp(op, offset, factor)
	if !w.edit(change) {
		return false
	}
	w.timeline.sel = next
	if op != "delete" && op != "stretch" {
		w.seek(next.from)
	}
	return true
}

func (w *Workspace) timelineRangeOp(op string, offset, factor float64) (animationdoc.Op, timelineSelection) {
	s := w.timeline.sel
	change := animationdoc.Op{Op: op, Tracks: s.tracks, From: s.from, To: s.to, Offset: offset, Factor: factor}
	if op != "ripple" {
		change.KeyTimes = s.times
	}
	if op == "stretch" {
		change.Offset = 0
	}
	if (s.kind == "cue" || s.kind == "marker") && op != "ripple" {
		change = animationdoc.Op{Op: s.kind, Index: s.index}
		if s.kind == "cue" {
			change.Cue = w.model.Clip().Cues[s.index]
			if change.Cue.Marker != "" || change.Cue.Crossing != nil {
				change.Cue.Offset += offset
			}
			change.Cue.Time += offset
		} else {
			change.Marker = w.model.Clip().Markers[s.index]
			change.Marker.Time += offset
		}
		switch op {
		case "delete":
			if s.kind == "cue" {
				change.Op = "removeCue"
			} else {
				change.Op = "removeMarker"
			}
		case "duplicate":
			change.Index = -1
			if s.kind == "marker" {
				change.Marker.Name += " copy"
				s.index = len(w.model.Clip().Markers)
			} else {
				s.index = len(w.model.Clip().Cues)
			}
		}
	}
	switch op {
	case "delete":
		s = timelineSelection{}
	case "stretch":
		s.to = s.from + (s.to-s.from)*factor
		if s.times != nil {
			scaled := make(animationdoc.KeyTimes, len(s.times))
			for track, times := range s.times {
				for _, at := range times {
					scaled[track] = append(scaled[track], at*factor)
				}
			}
			s.times = scaled
		}
	default:
		s.from += offset
		s.to += offset
	}
	return change, s
}

func (w *Workspace) refreshTimeline() {
	if w.model == nil {
		return
	}
	c := w.model.Clip()
	t := &w.timeline
	if t.model != w.model {
		t.model = w.model
		t.sel = timelineSelection{}
		t.collapsed = nil
		t.drag = timelineDrag{}
		t.start, t.span, t.scroll = 0, c.Duration, 0
	}
	if t.view == "" {
		t.view = "tlTracks"
	}
	if t.span == t.duration {
		t.span = c.Duration
	}
	t.duration = c.Duration
	t.span = min(c.Duration, t.span)
	t.start = min(t.start, c.Duration-t.span)
	t.canvas.dirty = true
	s := &t.sel
	key, isKey := w.timelineKey()
	name := w.messages().FormatLabel("editor.animUI.drag", "Drag to select a range  ·  Shift-click to extend  ·  {modifier}-drag to copy", localization.Args{"modifier": timelineModifier()})
	if msg := w.messages(); msg.Locale() != "" {
		name = msg.Format("editor.timeline.rangeHint", localization.Args{"modifier": timelineModifier()})
	}
	switch s.kind {
	case "marker":
		if s.index < len(c.Markers) {
			m := c.Markers[s.index]
			s.from, s.to = m.Time, m.Time
			name = w.messages().Label("editor.anim.marker", "Marker")
			w.el("tlValue").UI.ToInput().SetTextWithoutEvent(m.Name)
		} else {
			*s = timelineSelection{}
		}
	case "cue":
		if s.index < len(c.Cues) {
			q := c.Cues[s.index]
			s.from, s.to = q.Time, q.Time
			name = q.Component + " / " + q.Event
		} else {
			*s = timelineSelection{}
		}
	case "key":
		if !isKey {
			*s = timelineSelection{}
			break
		}
		name = w.timelineTrackLabel(c.Tracks[s.index])
		for id, v := range map[string]float64{"tlValue": key.Value, "tlIn": key.In, "tlOut": key.Out} {
			w.setInput(id, animNumber(v))
		}
		w.el("tlEase").UI.ToSelect().PickOptionByLabelWithoutEvent(key.Interpolation)
	case "range", "pose":
		name = w.selectionSummary(*s, c)
	}
	w.el("tlSelection").InnerLabel().SetText(name)
	w.setInput("tlTime", animNumber(s.from))
	for _, id := range []string{"tlTime", "tlTimeLabel", "tlSet"} {
		w.el(id).UI.SetVisibility(s.kind != "")
	}
	for _, id := range []string{"tlValueLabel", "tlValue"} {
		w.el(id).UI.SetVisibility(isKey || s.kind == "marker")
	}
	label := w.messages().Label("editor.anim.value", "Value")
	if s.kind == "marker" {
		label = w.messages().Label("editor.anim.name", "Name")
	}
	w.el("tlValueLabel").InnerLabel().SetText(label)
	for _, id := range []string{"tlEase", "tlIn", "tlInLabel", "tlOut", "tlOutLabel", "tlLink", "tlFlat"} {
		w.el(id).UI.SetVisibility(isKey)
	}
	for _, id := range []string{"tlTracks", "tlCurves", "tlPoses", "tlSnap", "tlLink"} {
		if t.view == id || id == "tlSnap" && !t.free || id == "tlLink" && t.linked {
			w.Doc.SetElementClassesWithoutApply(w.el(id), "active", "hint")
		} else {
			w.Doc.SetElementClassesWithoutApply(w.el(id), "hint")
		}
	}
}
