package animationdoc

import (
	"slices"
	"testing"

	"kaijuengine.com/engine/systems/animation"
)

func clipboardDoc(t *testing.T) *Document {
	t.Helper()
	d, err := NewDraft(animation.Clip{
		Name: "Lift", Duration: 2,
		Tracks: []animation.Track{
			{Property: "position", Axis: "y", Keys: []animation.Key{{Time: .25, Value: 2, Interpolation: "cubic", In: -2, Out: 3}, {Time: .75, Value: 5}}},
			{Target: "arm", Component: "motor", Property: "enabled", Keys: []animation.Key{{Time: .5, Value: 1, Interpolation: "step"}}},
		},
		Markers: []animation.Marker{{Name: "hold", Time: .5}},
		Cues:    []animation.Cue{{Component: "motor", Event: "open", Time: .5}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestCutAndPasteKeys(t *testing.T) {
	d := clipboardDoc(t)
	before := d.Revision()
	b, err := d.CutKeys(nil, 0, 1)
	if err != nil || b.Count() != 3 || b.Span() != .5 {
		t.Fatalf("bad cut: %v, %v", b, err)
	}
	c := d.Clip()
	if len(c.Tracks) != 0 || len(c.Markers) != 1 || len(c.Cues) != 1 {
		t.Fatal("cut removed non-key items or left empty channels")
	}
	cut := d.Revision()
	tracks, err := d.PasteKeys(b, 2)
	if err != nil || !slices.Equal(tracks, []int{0, 1}) {
		t.Fatalf("bad paste tracks: %v, %v", tracks, err)
	}
	c = d.Clip()
	k := c.Tracks[0].Keys[0]
	if c.Duration != 2.5 || k.Time != 2 || k.In != -2 || k.Out != 3 || k.Interpolation != "cubic" || c.Tracks[1].Keys[0].Time != 2.25 {
		t.Fatal("paste lost timing or interpolation", c)
	}
	if !d.Undo() || d.Revision() != cut || !d.Undo() || d.Revision() != before || d.CanUndo() {
		t.Fatal("cut/paste did not undo independently")
	}
	if _, err := d.PasteKeys(b, .75); err != nil {
		t.Fatal(err)
	}
	keys := d.Clip().Tracks[0].Keys
	if len(keys) != 3 || keys[1].Value != 2 || keys[2].Time != 1.25 || b.Tracks[0].Keys[0].Time != 0 {
		t.Fatal("replace or repeat paste failed", keys)
	}
}

func TestClipboardChannelIdentity(t *testing.T) {
	d := clipboardDoc(t)
	b, err := d.CopyKeys(nil, 0, 1)
	if err != nil || d.CanUndo() {
		t.Fatal("copy must be read only", err)
	}
	if err := d.Apply(Op{Op: "removeTrack", Track: 0}); err != nil {
		t.Fatal(err)
	}
	tracks, err := d.PasteKeys(b, 1)
	if err != nil || !slices.Equal(tracks, []int{1, 0}) || d.Clip().Tracks[0].Keys[1].Time != 1.25 {
		t.Fatal("paste used stale track indices", err)
	}
}

func TestClipboardAtomicRefusal(t *testing.T) {
	for _, op := range []Op{
		{Op: "state", Track: 1, State: State{Locked: true}},
		{Op: "protect", Kind: "track", Track: 1, Protected: true},
		{Op: "protect", Kind: "key", Track: 1, Index: 0, Protected: true},
	} {
		d := clipboardDoc(t)
		b, err := d.CopyKeys(nil, 0, 1)
		if err != nil {
			t.Fatal(err)
		}
		b.Tracks[0].Keys[0].Value = 90
		if d.Clip().Tracks[0].Keys[0].Value != 2 {
			t.Fatal("clipboard aliases document keys")
		}
		if err := d.Apply(op); err != nil {
			t.Fatal(err)
		}
		before := d.Revision()
		if _, err := d.CutKeys(nil, 0, 1); err == nil || d.Revision() != before {
			t.Fatal("partial cut through lock")
		}
		if _, err := d.PasteKeys(b, .25); err == nil || d.Revision() != before {
			t.Fatal("partial paste through lock")
		}
	}
}
