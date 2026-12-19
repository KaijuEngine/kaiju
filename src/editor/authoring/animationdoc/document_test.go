package animationdoc

import (
	"kaijuengine.com/engine/systems/animation"
	"testing"
)

func TestAnimationEdits(t *testing.T) {
	d, err := NewDraft(animation.Clip{Name: "Door", Duration: 4})
	if err != nil {
		t.Fatal(err)
	}
	key := Op{Op: "key", Track: -1, Channel: animation.Track{Property: "position", Axis: "x"}, Key: animation.Key{Interpolation: "cubic", Out: 3}}
	end := key
	end.Key = animation.Key{Time: 1, Value: 1, In: 2}
	if err := d.Apply(key, end, Op{Op: "marker", Index: -1, Marker: animation.Marker{Name: "Open", Time: 1}},
		Op{Op: "cue", Index: -1, Cue: animation.Cue{Component: "door", Event: "open", Time: 1}}); err != nil {
		t.Fatal(err)
	}
	d.MarkSaved()
	orig := d.Revision()
	sampled := d.Plan().Sample(0, .5)
	if err := d.Apply(Op{Op: "stretch", From: 0, To: 1, Factor: 2}); err != nil {
		t.Fatal(err)
	}
	if c := d.Clip(); c.Cues[0].Time != 2 || c.Markers[0].Time != 2 || d.Plan().Sample(0, 1) != sampled {
		t.Fatal(c)
	}
	if err := d.Apply(Op{Op: "ripple", From: 2, Offset: 1}); err != nil {
		t.Fatal(err)
	}
	if c := d.Clip(); c.Markers[0].Time != 3 || c.Cues[0].Time != 3 || c.Tracks[0].Keys[1].Time != 3 {
		t.Fatal(c)
	}
	branch := d.Clone()
	if !branch.Undo() || !branch.Undo() || branch.Dirty() || branch.Revision() != orig || !branch.CanRedo() {
		t.Fatal("unexpected undo state")
	}
	if err := branch.Apply(Op{Op: "state", State: State{Locked: true, Muted: true}}); err != nil {
		t.Fatal(err)
	}
	if branch.Dirty() || branch.Enabled(0) || branch.CanRedo() || !d.Enabled(0) {
		t.Fatal("editor-only state leaked")
	}
	before := branch.Revision()
	if err := branch.Apply(Op{Op: "settings", Name: "Bad"}, end); err == nil || before != branch.Revision() {
		t.Fatal("failed edit wasn't atomic")
	}
	if err := d.Apply(Op{Op: "duplicate", From: 0, To: 0, Offset: 3}); err == nil {
		t.Fatal("overlapping keys accepted")
	}
	if err := d.Apply(Op{Op: "duplicate", From: 0, To: 0, Offset: 1}); err != nil {
		t.Fatal(err)
	}
	if err := d.Apply(Op{Op: "delete", From: 0, To: 3, Tracks: []int{0}}); err != nil || len(d.Clip().Tracks) != 0 || len(d.Clip().Cues) != 1 {
		t.Fatal(err, d.Clip())
	}
	if !d.Undo() || !d.Enabled(0) || !d.Redo() {
		t.Fatal("undo track deletion")
	}
}
