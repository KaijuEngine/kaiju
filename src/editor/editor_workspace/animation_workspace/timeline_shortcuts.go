package animation_workspace

import (
	"fmt"
	"runtime"
	"slices"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/hid"
)

func timelineModifier() string {
	if runtime.GOOS == "darwin" {
		return "Cmd"
	}
	return "Ctrl"
}

func (w *Workspace) timelineShortcuts(k *hid.Keyboard) {
	// Use the modifiers at press time. A complete tap may have arrived
	// between updates, including the release of Ctrl or Command.
	for _, p := range k.KeyPresses() {
		mod := p.Ctrl
		if runtime.GOOS == "darwin" {
			mod = p.Meta
		}
		if mod {
			switch p.Key {
			case hid.KeyboardKeyA:
				w.selectTimelineKeys()
			case hid.KeyboardKeyC, hid.KeyboardKeyX:
				w.copyTimelineKeys(p.Key == hid.KeyboardKeyX)
			case hid.KeyboardKeyV:
				w.pasteTimelineKeys()
			case hid.KeyboardKeyLeft, hid.KeyboardKeyRight:
				frames := 1
				if p.Shift {
					frames = 10
				}
				if p.Key == hid.KeyboardKeyLeft {
					frames = -frames
				}
				w.nudgeTimeline(frames)
			}
			continue
		}
		switch p.Key {
		case hid.KeyboardKeySpace:
			// Plain Space belongs to the editor's action palette.
			if !p.Shift || p.Ctrl || p.Alt || p.Meta {
				continue
			}
			w.togglePlay()
		case hid.KeyboardKeyLeft:
			w.step(-1)
		case hid.KeyboardKeyRight:
			w.step(1)
		case hid.KeyboardKeyHome:
			w.seek(0)
		case hid.KeyboardKeyEnd:
			w.seek(w.model.Clip().Duration)
		case hid.KeyboardKeyComma, hid.KeyboardKeyPeriod:
			w.jumpToKey(p.Key == hid.KeyboardKeyPeriod)
		case hid.KeyboardKeyDelete, hid.KeyboardKeyBackspace:
			w.deleteTimelineSelection()
		case hid.KeyboardKeyEscape:
			w.timeline.sel = timelineSelection{}
			w.changed()
		default:
			continue
		}
		w.revealPlayhead()
	}
}

func (w *Workspace) revealPlayhead() {
	t := &w.timeline
	if t.span > 0 && (w.time < t.start || w.time > t.start+t.span) {
		t.start = max(0, min(w.model.Clip().Duration-t.span, w.time-t.span/2))
		t.canvas.dirty = true
	}
}

func (w *Workspace) jumpToKey(forward bool) {
	if at, found := w.model.AdjacentKey(w.time, w.selected, forward); found {
		w.seek(at)
	}
}

func (w *Workspace) nudgeTimeline(frames int) {
	s, c := w.timeline.sel, w.model.Clip()
	delta := float64(frames) / c.FPS
	if s.kind != "" && (s.from+delta < -1e-9 || s.to+delta > c.Duration+1e-9) {
		w.message(w.messages().Label("editor.anim.moveWouldLeaveTheClip", "Move would leave the clip"))
		return
	}
	if w.timelineRange("move", max(-s.from, min(c.Duration-s.to, delta)), 1) {
		w.revealPlayhead()
	}
}

// Explicit tracks keep Select All scoped to keys. A nil track list in
// the document protocol also includes the clip's markers and events.
func (w *Workspace) selectTimelineKeys() {
	c := w.model.Clip()
	s := timelineSelection{kind: "range", from: c.Duration}
	for i, tr := range c.Tracks {
		if w.timeline.view == "tlCurves" && w.selected != i {
			continue
		}
		s.tracks = append(s.tracks, i)
		s.from = min(s.from, tr.Keys[0].Time)
		s.to = max(s.to, tr.Keys[len(tr.Keys)-1].Time)
	}
	if len(s.tracks) == 0 {
		w.message(w.messages().Label("editor.anim.noKeysToSelectInThisView", "No keys to select in this view"))
		return
	}
	w.timeline.sel = s
	w.changed()
}

func (s timelineSelection) counts(c animation.Clip) (keys, tracks int) {
	if s.kind != "key" && s.kind != "pose" && s.kind != "range" {
		return
	}
	for i, tr := range c.Tracks {
		if s.tracks != nil && !slices.Contains(s.tracks, i) {
			continue
		}
		before := keys
		for _, k := range tr.Keys {
			if k.Time >= s.from-1e-9 && k.Time <= s.to+1e-9 && s.times.Contains(i, k.Time-s.from) {
				keys++
			}
		}
		if keys > before {
			tracks++
		}
	}
	return
}

func (w *Workspace) keyCount(n int) string {
	if n == 1 {
		return w.messages().Label("editor.animUI.key", "1 key")
	}
	return w.messages().FormatLabel("editor.animUI.keys", "{count} keys", localization.Args{"count": n})
}

func (w *Workspace) selectionSummary(s timelineSelection, c animation.Clip) string {
	n, tracks := s.counts(c)
	m := w.messages()
	return fmt.Sprintf("%s %d · %s %d · %s %.6g – %.6g · %.3g s", m.Label("editor.timeline.keys", "Keys"), n, m.Label("editor.anim.tracks", "Tracks"), tracks, m.Label("editor.motion.frames", "Frames"), s.from*c.FPS, s.to*c.FPS, s.to-s.from)
}

func (w *Workspace) deleteTimelineSelection() {
	s := w.timeline.sel
	count, _ := s.counts(w.model.Clip())
	if count == 0 && s.tracks != nil && s.kind == "range" {
		w.message(w.messages().Label("editor.anim.noKeysInTheSelectedRange", "No keys in the selected range"))
		return
	}
	if !w.timelineRange("delete", 0, 1) {
		return
	}
	switch {
	case s.kind == "marker":
		w.message(w.messages().Label("editor.anim.deletedMarker", "Deleted marker"))
	case s.kind == "cue":
		w.message(w.messages().Label("editor.anim.deletedEvent", "Deleted event"))
	case s.tracks == nil:
		w.message(w.messages().Label("editor.anim.deletedSelectedInterval", "Deleted selected interval"))
	default:
		w.message(w.messages().FormatLabel("editor.animUI.deleted", "Deleted {keys}", localization.Args{"keys": w.keyCount(count)}))
	}
}

func (w *Workspace) copyTimelineKeys(cut bool) {
	s := w.timeline.sel
	if s.kind != "key" && s.kind != "range" && s.kind != "pose" {
		w.message(w.messages().Label("editor.anim.selectKeysOrAPoseFirst", "Select keys or a pose first"))
		return
	}
	clip, err := w.model.CollectKeys(animationdoc.Op{Tracks: s.tracks, From: s.from, To: s.to, KeyTimes: s.times}, cut)

	if err != nil {
		w.fail(err)
		return
	}
	w.clipboard = clip
	if cut {
		w.timeline.sel = timelineSelection{}
		w.playing = false
		w.changed()
	}
	keys := w.keyCount(clip.Count())
	if cut {
		w.message(w.messages().FormatLabel("editor.animUI.cut", "Cut {keys}", localization.Args{"keys": keys}))
	} else {
		w.message(w.messages().FormatLabel("editor.animUI.copied", "Copied {keys}", localization.Args{"keys": keys}))
	}
}

func (w *Workspace) pasteTimelineKeys() {
	clip := w.clipboard
	if clip.Count() == 0 {
		w.message(w.messages().Label("editor.anim.copyOrCutAnimationKeysFirst", "Copy or cut animation keys first"))
		return
	}
	tracks, err := w.model.PasteKeys(clip, w.time)
	if err != nil {
		w.fail(err)
		return
	}
	s := pastedSelection(w.model.Clip(), clip, tracks, w.time)
	w.timeline.sel = s
	w.selectTrack(s.index)
	w.playing = false
	w.changed()
	w.revealPlayhead()
	w.message(w.messages().FormatLabel("editor.animUI.pasted", "Pasted {keys} at frame {frame}", localization.Args{"keys": w.keyCount(clip.Count()), "frame": fmt.Sprintf("%.6g", w.time*w.model.Clip().FPS)}))
}

func pastedSelection(c animation.Clip, clip animationdoc.Clipboard, tracks []int, at float64) timelineSelection {
	s := timelineSelection{kind: "range", index: tracks[0], tracks: tracks, from: at, to: at + clip.Span()}
	if n, _ := s.counts(c); n > clip.Count() {
		s.times = make(animationdoc.KeyTimes, len(tracks))
		for j, i := range tracks {
			for _, k := range clip.Tracks[j].Keys {
				s.times[i] = append(s.times[i], k.Time)
			}
		}
	}
	if s.from == s.to {
		s.kind = "pose"
		if len(tracks) == 1 {
			s.kind = "key"
		}
	}
	return s
}
