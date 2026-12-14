package rendering

import (
	"slices"
	"testing"

	"kaijuengine.com/rendering/scene_visibility"
)

func TestStaticVisibilityPassMatches(t *testing.T) {
	var p staticVisibilityPass
	var source staticPageSource
	var list staticLeafList
	var depth depthFrame
	a := staticInstanceChunk{pages: &staticPageView{src: &source, list: &list, compact: true}}
	b := staticInstanceChunk{pages: &staticPageView{src: &source, list: &list, compact: true}}
	f := &a.frames[0]
	f.chunk = &a
	f.key = staticInstanceKey{indexCount: 9, late: true}
	f.key.depth.width = 1280
	p.remember(f, &depth, true)
	key := f.key
	key.indexCount = 42
	if v := p.lookup(&b, &depth, key); v.frame != f || !v.dispatched {
		t.Fatal("two sections with distinct meshes did not share a visibility pass")
	}
	if p.lookup(&a, &depth, key).frame != nil || p.lookup(&b, &depthFrame{}, key).frame != nil {
		t.Fatal("shared with self or a different depth image")
	}
	for _, change := range []func(*staticInstanceKey){
		func(k *staticInstanceKey) { k.late = false },
		func(k *staticInstanceKey) { k.depth.width++ },
		func(k *staticInstanceKey) { k.detail.MinPixels++ },
		func(k *staticInstanceKey) { k.frustum.Planes[0].Dot++ },
		func(k *staticInstanceKey) { k.twoStrips = true },
		func(k *staticInstanceKey) { k.otherSides[0]++ },
	} {
		other := key
		change(&other)
		if p.lookup(&b, &depth, other).frame != nil {
			t.Fatalf("shared mismatched visibility key %+v", other)
		}
	}
	b.pages.list = new(staticLeafList)
	if p.lookup(&b, &depth, key).frame != nil {
		t.Fatal("shared with an independent leaf selection")
	}
	b.pages.list = &list
	b.pages.src = new(staticPageSource)
	if p.lookup(&b, &depth, key).frame != nil {
		t.Fatal("shared with an independent placement source")
	}
	b.pages.src = &source
	clear(p)
	if p.lookup(&b, &depth, key).frame != nil {
		t.Fatal("leader from a previous view or cascade was visible")
	}
}

func TestStaticVisibilityFollowers(t *testing.T) {
	base := pageFixture(t, 32)
	if err := base.packStaticSource(); err != nil {
		t.Fatal(err)
	}
	newFrame := func() *staticInstanceFrame {
		ch := &staticInstanceChunk{resident: &geometryBlock{}}
		f := &ch.frames[0]
		ch.latest = f
		f.chunk = ch
		f.batch = scene_visibility.CellBatch{Words: slices.Clone(base.packed[0].Words), GroupsY: 1}
		return f
	}
	leader, a, b := newFrame(), newFrame(), newFrame()
	leader.key.indexCount = 3
	at := a.batch.CommandOffset(0)
	copy(leader.batch.Words[at:], []uint32{3, 7, 0, 0, 0, 25})
	a.batch.WriteStaticTail([]uint32{111})
	b.batch.WriteStaticTail([]uint32{222})
	key := staticInstanceKey{indexCount: 27}
	a.follow(staticVisibility{frame: leader}, key)
	if !slices.Equal(a.batch.Words[at:at+7], []uint32{27, 7, 0, 0, 0, 25, 111}) ||
		a.leader != leader || leader.follower != nil {
		t.Fatal("cached leader did not preserve a follower's material and geometry")
	}
	if a.chunk.latest != nil || !a.update(key, nil) {
		t.Fatal("a returning leader must rebuild its own output")
	}
	a.follow(staticVisibility{frame: leader, dispatched: true}, key)
	key.indexCount = 15
	b.follow(staticVisibility{frame: leader, dispatched: true}, key)
	if leader.follower != b || b.follower != a || a.follower != nil || b.leader != leader ||
		b.batch.Words[at] != 15 || b.batch.Words[at+6] != 222 || a.batch.Words[at] != 27 {
		t.Fatal("missing follower count destination or stale command")
	}
}

func TestStaticVisibilityPassAllocations(t *testing.T) {
	const n = 350
	var p staticVisibilityPass
	chunks := make([]staticInstanceChunk, n)
	for i := range chunks {
		ch := &chunks[i]
		ch.pages = &staticPageView{list: new(staticLeafList), src: new(staticPageSource), compact: true}
		ch.frames[0].chunk = ch
	}
	run := func() {
		for i := range chunks {
			f := &chunks[i].frames[0]
			p.remember(f, nil, true)
			other := staticInstanceChunk{pages: f.chunk.pages}
			if p.lookup(&other, nil, f.key).frame != f {
				t.Fatal("failed to reuse a visibility job")
			}
		}
		clear(p)
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatalf("allocated %g objects per pass after warming", n)
	}
}

func TestStaticVisibilityRefreshesFencedCounts(t *testing.T) {
	base := pageFixture(t, 64)
	if err := base.packStaticSource(); err != nil {
		t.Fatal(err)
	}
	ch := staticInstanceChunk{resident: new(geometryBlock), pages: &staticPageView{version: 1, compact: true}}
	key := staticInstanceKey{indexCount: 3}
	for i := range ch.frames {
		f := &ch.frames[i]
		f.chunk = &ch
		f.batch = scene_visibility.CellBatch{GroupsY: 1, Words: slices.Clone(base.packed[0].Words)}
		f.update(key, nil)
		f.batch.Words[f.batch.CommandOffset(0)+1] = 33
		ch.latest = f
	}
	// Only the candidate list changed. The first slot changed the resident
	// output but all other slots still hold a previously correct count.
	ch.pages.version++
	for i := range ch.frames {
		f := &ch.frames[i]
		if !f.update(key, nil) || f.batch.Words[f.batch.CommandOffset(0)+1] != 0 {
			t.Fatalf("stale slot %d could supply the old count to a follower", i)
		}
		f.batch.Words[f.batch.CommandOffset(0)+1] = 4
		ch.latest = f
	}
	for i := range ch.frames {
		if ch.frames[i].update(key, nil) {
			t.Fatalf("unchanged slot %d scheduled redundant work", i)
		}
	}
}
