package animation_workspace

import (
	"math"
	"runtime"
	"testing"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/platform/hid"
)

func TestTimelineShortcutScope(t *testing.T) {
	w := newTimelineTest(t)
	w.selected = 1
	w.timeline.view = "tlCurves"
	w.selectTimelineKeys()
	if keys, tracks := w.timeline.sel.counts(w.model.Clip()); keys != 3 || tracks != 1 {
		t.Fatalf("curve scope: %d keys on %d tracks", keys, tracks)
	}
	var kb hid.Keyboard
	mod := hid.KeyboardKeyLeftCtrl
	if runtime.GOOS == "darwin" {
		mod = hid.KeyboardKeyLeftMeta
	}
	kb.SetKeyDown(mod)
	kb.SetKeyDown(hid.KeyboardKeyLeftShift)
	kb.SetKeyDownUp(hid.KeyboardKeyRight)
	kb.SetKeyUp(hid.KeyboardKeyLeftShift)
	kb.SetKeyUp(mod)
	w.timelineShortcuts(&kb)
	c := w.model.Clip()
	if math.Abs(c.Tracks[1].Keys[0].Time-10/c.FPS) > 1e-9 || c.Tracks[0].Keys[0].Time != 0 || c.Markers[0].Time != .5 {
		t.Fatal("ten-frame nudge lost modifier or changed another channel", c)
	}
	w.timeline.view = "tlTracks"
	w.selectTimelineKeys()
	if keys, tracks := w.timeline.sel.counts(c); keys != 9 || tracks != 3 {
		t.Fatalf("track scope: %d keys on %d tracks", keys, tracks)
	}
	w.timelineRange("delete", 0, 1)
	if c := w.model.Clip(); len(c.Tracks) != 0 || len(c.Markers) != 1 {
		t.Fatal("select all must only delete keys", c)
	}
}

func TestPastedSelectionSkipsExistingKeys(t *testing.T) {
	w := newTimelineTest(t)
	b, err := w.model.CopyKeys([]int{0, 2}, 0, .5)
	if err != nil {
		t.Fatal(err)
	}
	tracks, err := w.model.PasteKeys(b, .25)
	if err != nil {
		t.Fatal(err)
	}
	w.timeline.sel = pastedSelection(w.model.Clip(), b, tracks, .25)
	if keys, _ := w.timeline.sel.counts(w.model.Clip()); keys != 4 || w.timeline.sel.includesKey(0, .5) {
		t.Fatal("paste included intervening keys")
	}
	w.nudgeTimeline(1)
	w.timelineRange("stretch", 0, .75)
	s := w.timeline.sel
	cut, err := w.model.CollectKeys(animationdoc.Op{Tracks: s.tracks, From: s.from, To: s.to, KeyTimes: s.times}, true)
	if err != nil || cut.Count() != 4 {
		t.Fatal("reselect pasted keys", err, cut)
	}
	for _, tr := range w.model.Clip().Tracks {
		if len(tr.Keys) != 3 || tr.Keys[1].Time != .5 {
			t.Fatal("editing pasted keys affected intervening key", tr)
		}
	}
}

func TestTimelineDecimalCollision(t *testing.T) {
	d, err := animationdoc.NewDraft(animation.Clip{Name: "Move", Duration: 1,
		Tracks: []animation.Track{{Property: "scale", Axis: "x", Keys: []animation.Key{{Time: .1}, {Time: .3}}}}})
	if err != nil {
		t.Fatal(err)
	}
	op := animationdoc.Op{Op: "move", Tracks: []int{0}, From: .1, To: .1, Offset: .2}
	if _, err := d.Preview(op); err == nil || d.Apply(op) == nil || d.CanUndo() {
		t.Fatal("overlapping keys accepted")
	}
}
