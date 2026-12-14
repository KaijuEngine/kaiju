package rendering

import (
	"slices"
	"testing"

	"kaijuengine.com/rendering/scene_visibility"
)

func TestCasterFollowerReturnsAfterAnotherSlotRebuiltStream(t *testing.T) {
	base := pageFixture(t, 64)
	if err := base.packStaticSource(); err != nil {
		t.Fatal(err)
	}
	for _, dispatched := range []bool{true, false} {
		ch := staticInstanceChunk{
			template: base.packed[0],
			resident: new(geometryBlock),
			pages:    &staticPageView{version: 1, compact: true},
		}
		a, b := &ch.frames[0], &ch.frames[1]
		for _, f := range []*staticInstanceFrame{a, b} {
			f.chunk = &ch
			f.batch = scene_visibility.CellBatch{GroupsY: 1, Words: slices.Clone(ch.template.Words)}
		}
		at := ch.template.CommandOffset(0) + 1
		old := staticInstanceKey{indexCount: 12}
		a.update(old, nil)
		a.batch.Words[at] = 33
		ch.latest = a

		// A borrows another section's cut. Its own header still contains
		// the previous count, even though the candidate list is unchanged.
		next := old
		next.hull[0][0] = 1
		leader := &staticInstanceFrame{key: next}
		a.beginSelection()
		a.followCaster(staticVisibility{frame: leader, dispatched: dispatched}, next, nil)
		if a.commandFrame() != leader || a.batch.Words[at] != 33 {
			t.Fatal("expected a borrowed command and untouched private count")
		}

		// B becomes a leader and replaces the shared output with four
		// entries. A's stale count would now overrun the valid stream.
		b.beginSelection()
		if !b.update(next, nil) {
			t.Fatal("second slot failed to rebuild its own stream")
		}
		b.batch.Words[at] = 4
		ch.latest = b
		a.beginSelection()
		if a.leader != nil || !a.update(next, nil) || a.batch.Words[at] != 0 {
			t.Fatalf("returning leader retained a stale count, dispatched=%t", dispatched)
		}
		a.batch.Words[at] = 4
		ch.latest = a
		a.beginSelection()
		if a.update(next, nil) {
			t.Fatal("unchanged private count should remain reusable")
		}
	}
}
