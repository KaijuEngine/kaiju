package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func TestShadowResidencyTracksChangedGroups(t *testing.T) {
	a, unrelated := selectionFixture(t).virtual, selectionFixture(t).virtual
	model := matrix.Mat4Identity()
	state := DrawInstanceViewState{frameData: DrawInstanceFrameData{visibleCount: 1, models: []matrix.Mat4{model}}}
	k := staticShadowKey{paged: true, evictions: 17, matrix: model, settings: vg.DefaultSettings()}
	pool := geometryPool{evictions: 41, uploaded: 1}
	c := &pool.shadowPages
	check := func(wantUpload, wantEviction, wantMiss bool) {
		next := k
		next.evictions = pool.evictions
		var r shadowResidency
		r.begin(&pool, next, k)
		r.include(a, &state)
		r.finish(&next, k)
		if r.uploaded != wantUpload || r.evicted != wantEviction || (next != k) != wantMiss {
			t.Fatalf("upload=%t eviction=%t generation=%d, wanted upload=%t eviction=%t miss=%t", r.uploaded, r.evicted, next.evictions, wantUpload, wantEviction, wantMiss)
		}
	}
	c.record(&unrelated.pages[0], true)
	c.record(&unrelated.pages[0], false)
	check(false, false, false)
	c.record(&a.pages[0], true)
	check(true, false, true) // feedback has not yet reached this frame
	k.refining = true
	check(true, false, false) // the pending selector owns the repair
	c.record(&a.pages[0], false)
	check(true, true, true)
	state.frameData.models[0][12] = 100
	check(false, false, false) // off-cascade
	state.frameData.models[0] = model
	a.h.Groups[0].Error = .00001
	check(false, false, false) // below this cascade's error threshold
	state.frameData.models[0][0] = 1000
	check(true, true, true) // same page on a larger placement
	state.frameData.models = nil
	check(true, true, true) // missing model data must fail closed
	state.frameData.visibleCount = 0
	check(false, false, false)
	c.reset()
	pool.uploaded = 0
	check(false, false, false)
}

func TestShadowResidencyScrollAndOverflow(t *testing.T) {
	a := selectionFixture(t).virtual
	model := matrix.Mat4Identity()
	state := DrawInstanceViewState{frameData: DrawInstanceFrameData{visibleCount: 1, models: []matrix.Mat4{model}}}
	state.frameData.models[0][12] = .99
	prev := staticShadowKey{paged: true, matrix: model, settings: vg.DefaultSettings()}
	pool := geometryPool{}
	c := &pool.shadowPages
	check := func() {
		next := prev
		next.matrix[12] += .0625
		var r shadowResidency
		r.begin(&pool, next, prev)
		r.include(a, &state)
		r.finish(&next, prev)
		if !r.evicted || next.evictions == prev.evictions {
			t.Fatal("a previously visible evicted page allowed partial reuse")
		}
	}
	c.record(&a.pages[0], false)
	if n := testing.AllocsPerRun(100, check); n != 0 {
		t.Fatalf("shadow page dependency check allocated %g times", n)
	}
	state.frameData.models[0][12] = 100
	pool.streaming.EvictedPages = 1
	for range len(c.events) {
		c.record(&a.pages[0], false)
	}
	check()
	c.reset()
	if c.count != 0 || c.overflow || c.events[0].page != nil {
		t.Fatal("stale residency history")
	}
}
