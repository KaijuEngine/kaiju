package rendering

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/scene_visibility"
)

func TestCascadeMatching(t *testing.T) {
	var list staticLeafList
	var src staticPageSource
	var group [3]*staticInstanceFrame
	for i := range group {
		ch := &staticInstanceChunk{pages: &staticPageView{list: &list, src: &src, compact: true}}
		f := &ch.frames[0]
		f.chunk = ch
		f.batch.GroupsX = 7
		f.key.frustum.Planes[0].Dot = matrix.Float(i)
		f.key.indexCount = uint32(3 * (i + 1))
		group[i] = f
	}
	c := shadowClassification{matches: make(map[*staticLeafList][3]*staticInstanceFrame)}
	run := func() {
		clear(c.matches)
		c.jobs = c.jobs[:0]
		for i := range group {
			c.collect(group[i:i+1], i, true)
		}
	}
	if n := testing.AllocsPerRun(100, run); n != 0 || !compatibleCasters(c.matches[&list]) || !slices.Equal(c.jobs, group[:]) {
		t.Fatalf("incompatible streams or %v warm allocations", n)
	}
	for _, change := range []func(*staticInstanceFrame){
		func(f *staticInstanceFrame) { f.chunk.pages.retry = true },
		func(f *staticInstanceFrame) { f.chunk.pages.compact = false },
		func(f *staticInstanceFrame) { f.chunk.pages.src = new(staticPageSource) },
		func(f *staticInstanceFrame) { f.chunk.pages.list = new(staticLeafList) },
		func(f *staticInstanceFrame) { f.key.twoStrips = true },
		func(f *staticInstanceFrame) { f.key.detail.Eye[0]++ },
		func(f *staticInstanceFrame) { f.batch.GroupsX++ },
		func(f *staticInstanceFrame) { f.pageVersion++ },
	} {
		f := group[2]
		before, pages := *f, *f.chunk.pages
		change(f)
		run()
		if compatibleCasters(c.matches[&list]) || len(c.jobs) != 3 {
			t.Fatal("lost fallback or joined mismatched streams")
		}
		*f = before
		*f.chunk.pages = pages
	}
	clear(c.matches)
	c.collect(group[:1], 0, true)
	c.collect(group[1:2], 1, false)
	c.collect(group[2:], 2, true)
	if compatibleCasters(c.matches[&list]) {
		t.Fatal("joined a partial repair")
	}
}

func TestCascadeStreamCounts(t *testing.T) {
	base := pageFixture(t, 64)
	if err := base.packStaticSource(); err != nil {
		t.Fatal(err)
	}
	ch := staticInstanceChunk{resident: new(geometryBlock), pages: &staticPageView{version: 1, compact: true}}
	full := staticInstanceKey{indexCount: 6}
	cropped := full
	cropped.hull[0][0] = 1
	for i, key := range []staticInstanceKey{full, cropped} {
		f := &ch.frames[i]
		f.chunk = &ch
		f.batch = scene_visibility.CellBatch{GroupsY: 1, Words: slices.Clone(base.packed[0].Words)}
		f.update(key, nil)
		ch.latest = f
	}
	// A count from a wider fallback must not index a shorter fused stream.
	if !ch.frames[0].update(full, nil) {
		t.Fatal("reused a count after a tighter cut")
	}
	ch.latest = &ch.frames[0]
	if !ch.frames[1].update(cropped, nil) {
		t.Fatal("reused a count after a wider cut")
	}
}
