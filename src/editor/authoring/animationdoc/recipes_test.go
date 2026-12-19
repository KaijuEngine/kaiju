package animationdoc

import (
	"math"
	"testing"

	"kaijuengine.com/engine/systems/animation"
)

func motionDraft(t *testing.T) *Document {
	t.Helper()
	d, err := NewDraft(animation.Clip{Name: "Motion", Duration: 2, Tracks: []animation.Track{
		{Property: "position", Axis: "x", Keys: []animation.Key{{Value: 1, Interpolation: "in"}, {Time: 2, Value: 11}}},
		{Property: "position", Axis: "y", Keys: []animation.Key{{Value: 0}, {Time: 2, Value: -4}}},
	}, Markers: []animation.Marker{{Time: .5, Name: "Start"}}, Cues: []animation.Cue{
		{Component: "motion", Event: "change", Marker: "Start", Offset: .1},
		{Component: "motion", Event: "done", Time: .75},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestMotionRecipes(t *testing.T) {
	for _, tc := range []struct {
		name        string
		count       int
		time, value float64
	}{
		{"anticipation", 3, .48, -.5}, {"overshoot", 3, 1.52, 12.5}, {"settle", 4, 1.66, 10.55},
		{"bounce", 6, 1.36, 9.5}, {"mirror", 2, 2, -9}, {"reverse", 2, 1, 3.5},
		{"smooth", 2, 1, 6}, {"loop", 3, 2, 1}, {"normalize", 2, 1, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := motionDraft(t)
			r := d.Revision()
			if err := d.Apply(Op{Op: "recipe", Recipe: tc.name, Tracks: []int{0}}); err != nil {
				t.Fatal(err)
			}
			if got := d.Plan().Sample(0, tc.time); math.Abs(got-tc.value) > 1e-10 || len(d.Clip().Tracks[0].Keys) != tc.count {
				t.Fatalf("sampled %g expected %g, keys %+v", got, tc.value, d.Clip().Tracks[0].Keys)
			}
			if len(d.Clip().Tracks[1].Keys) != 2 || d.Plan().Sample(1, 2) != -4 || !d.Undo() || d.Revision() != r || !d.Redo() {
				t.Fatal("recipe was not an isolated undo step")
			}
		})
	}
	d := motionDraft(t)
	if err := d.Apply(Op{Op: "recipe", Recipe: "stagger", Tracks: []int{1, 0}, Amount: .2}); err != nil {
		t.Fatal(err)
	}
	if c := d.Clip(); c.Duration != 2.2 || c.Tracks[1].Keys[0].Time != 0 || c.Tracks[0].Keys[0].Time != .2 {
		t.Fatal(c)
	}
	d.Undo()
	if err := d.Apply(Op{Op: "recipe", Recipe: "reverse"}); err != nil {
		t.Fatal(err)
	}
	if c := d.Clip(); c.Cues[0].Time != 1.6 || c.Cues[1].Time != 1.25 || c.Markers[0].Time != 1.5 {
		t.Fatal(c)
	}
}

func TestNormalizeAcrossAxes(t *testing.T) {
	d := motionDraft(t)
	if err := d.Apply(
		Op{Op: "key", Track: 0, Key: animation.Key{Time: 1, Value: 4}},
		Op{Op: "key", Track: 1, Key: animation.Key{Time: 1, Value: -4}},
		Op{Op: "recipe", Recipe: "normalize"},
	); err != nil {
		t.Fatal(err)
	}
	for _, track := range d.Clip().Tracks {
		if track.Keys[1].Time != 2.0*5/12 || track.Keys[1].Interpolation != "linear" {
			t.Fatal(track)
		}
	}
}

func TestMarkerWarpAndAnchoredCues(t *testing.T) {
	d := motionDraft(t)
	err := d.Apply(
		Op{Op: "marker", Index: -1, Marker: animation.Marker{Name: "Anchor", Time: 1.5, Protected: true}},
		Op{Op: "key", Track: 0, Key: animation.Key{Time: 0, Value: 1, Out: 2, Interpolation: "cubic"}},
		Op{Op: "key", Track: 0, Key: animation.Key{Time: .5, Value: 2, In: 2}},
		Op{Op: "cue", Index: -1, Cue: animation.Cue{Event: "rise", Component: "motion", Crossing: &animation.Crossing{Property: "position", Axis: "x", Value: 1.5}}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Apply(Op{Op: "retime", Index: 0, To: 1}); err != nil {
		t.Fatal(err)
	}
	c := d.Clip()
	if c.Markers[0].Time != 1 || c.Markers[1].Time != 1.5 || c.Cues[0].Time != 1.1 || c.Cues[1].Time != 1.125 || c.Cues[2].Time != .5 ||
		c.Tracks[0].Keys[1].Time != 1 || c.Tracks[0].Keys[1].In != 1 || c.Tracks[0].Keys[0].Out != 1 {
		t.Fatal(c)
	}
	if err := d.Apply(Op{Op: "retime", Index: 0, To: 1.7}); err == nil {
		t.Fatal("crossed protected marker")
	}
	if err := d.Apply(Op{Op: "marker", Index: 0, Marker: animation.Marker{Name: "Trigger", Time: .8}}); err != nil || d.Clip().Cues[0].Marker != "Trigger" {
		t.Fatal(err, d.Clip())
	}
}

func TestPersistentProtection(t *testing.T) {
	d := motionDraft(t)
	initial := d.Clip()
	if err := d.Apply(
		Op{Op: "protect", Kind: "track", Track: 1, Protected: true},
		Op{Op: "protect", Kind: "key", Track: 0, Index: 1, Protected: true},
		Op{Op: "protect", Kind: "marker", Index: 0, Protected: true},
		Op{Op: "check", Index: -1, Check: animation.Check{Name: "Limit", Kind: "max", Property: "position", Axis: "x", Value: 12}},
	); err != nil {
		t.Fatal(err)
	}
	d, err := New(d.Data())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Clip().Checks) != 1 || d.checkProtected(initial) == nil {
		t.Fatal("lost protections on reload")
	}
	for _, op := range []Op{
		{Op: "removeKey", Track: 0, From: 2},
		{Op: "removeTrack", Track: 0},
		{Op: "removeTrack", Track: 1},
		{Op: "track", Track: 0, Channel: initial.Tracks[0]},
		{Op: "delete", From: 0, To: 2},
		{Op: "move", From: .5, To: .5, Offset: .1},
		{Op: "removeMarker", Index: 0},
		{Op: "recipe", Recipe: "mirror", Tracks: []int{0}},
		{Op: "recipe", Recipe: "stagger"},
		{Op: "retime", Index: 0, To: 1},
	} {
		if err := d.Apply(Op{Op: "settings", Name: "Changed"}, op); err == nil || d.Dirty() || d.CanUndo() {
			t.Fatal("expected atomic failure", op, err)
		}
	}
	if err := d.Apply(Op{Op: "protect", Kind: "key", Track: 0, Index: 1}, Op{Op: "removeKey", Track: 0, From: 2}, Op{Op: "removeCheck", Index: 0}); err != nil || len(d.Clip().Checks) > 0 {
		t.Fatal(err)
	}
}
