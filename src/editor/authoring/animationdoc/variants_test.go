package animationdoc

import (
	"testing"

	"kaijuengine.com/engine/systems/animation"
)

func TestVariationIdentityAndIsolation(t *testing.T) {
	track := func(axis string, v float64) animation.Track {
		return animation.Track{Property: "position", Axis: axis, Keys: []animation.Key{{Time: 0, Value: v}}}
	}
	makeClip := func(tracks ...animation.Track) *Document {
		m, err := NewDraft(animation.Clip{Name: "Lift", Duration: 1, Tracks: tracks})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := makeClip(track("x", 1), track("y", 2))
	if err := m.Apply(Op{Op: "state", Track: 0, State: State{Locked: true}}); err != nil {
		t.Fatal(err)
	}
	before := m.Revision()
	candidate := makeClip(track("y", 3), track("x", 9), track("z", 4))
	if err := m.Variants.Keep("New", candidate); err != nil {
		t.Fatal(err)
	}
	clone := m.Clone()
	if err := clone.Variants.Discard("New"); err != nil {
		t.Fatal(err)
	}
	if err := candidate.Apply(Op{Op: "removeTrack", Track: 2}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := m.Variants.Open("New")
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Accept(snapshot, nil); err == nil || m.Revision() != before {
		t.Fatal("locked channel was replaced")
	}
	if err = m.Accept(snapshot, []int{0, 2}); err != nil {
		t.Fatal(err)
	}
	for i, want := range []float64{1, 3, 4} {
		if got := m.Plan().Sample(i, 0); got != want {
			t.Fatalf("channel %d got %g want %g", i, got, want)
		}
	}
	if !m.State(0).Locked || !m.Undo() || m.Revision() != before || !m.Redo() {
		t.Fatal("missing lock or atomic undo")
	}
	if err = m.Accept(snapshot, []int{}); err == nil {
		t.Fatal("empty selection must never accept everything")
	}
}
