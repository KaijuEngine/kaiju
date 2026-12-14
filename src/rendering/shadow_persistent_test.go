package rendering

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestPersistentShadowActivation(t *testing.T) {
	v := newRenderView(RenderViewOptions{}, 0)
	v.SetPersistentShadowPages(true)
	v.SetPersistentShadowPages(true)
	if !v.options.persistentPages || !v.options.shadowReceivers || !v.geometry.staticShadows || !v.options.incrementalShadows || v.geometry.shadowRevision != 1 {
		t.Fatal("missing prerequisites or redundant invalidation")
	}
	v.SetPersistentShadowPages(false)
	if v.options.persistentPages || !v.geometry.staticShadows || v.geometry.shadowRevision != 2 {
		t.Fatal("disable changed existing cache settings")
	}
}

func TestPersistentShadowRepair(t *testing.T) {
	const p = shadowPageSize
	whole := shadowUpdate{w: lightDepthMapWidth, h: lightDepthMapHeight}
	var table shadowPageTable
	m := matrix.Mat4Identity()
	var s shadowReceiverSlice
	full := shadowWriter{depth: shadowDepthVolume{1}}
	table.stamp(whole, full)
	// Simultaneous horizontal and vertical motion, then a local edit.
	if n := table.shift(1, -2); n != shadowPages-(shadowSide-1)*(shadowSide-2) {
		t.Fatalf("evicted %d", n)
	}
	area := shadowUpdate{x: p, y: p, w: 12 * p, h: 14 * p}
	if u, n := table.request(m, &s, area, full); u.w != 0 || n != area.pages() {
		t.Fatalf("interior lost: %v %d", u, n)
	}
	damage := shadowUpdate{x: 2 * p, y: 3 * p, w: p, h: 2 * p}
	if table.invalidate(damage) != 2 {
		t.Fatal("damage missed")
	}
	u, n := table.request(m, &s, area, full)
	u.dx, u.dy = p, -2*p
	if u.second().w != 0 || u.pages() != 2 || n != area.pages()-2 || u.x != damage.x || u.y != damage.y {
		t.Fatalf("spurious diagonal strip: %+v hits=%d", u, n)
	}
	table.stamp(u, full)
	if n := testing.AllocsPerRun(360, func() {
		if draw, _ := table.request(m, &s, area, full); draw.w != 0 {
			panic("unexpected redraw")
		}
	}); n != 0 {
		t.Fatalf("%g allocs", n)
	}
	// The oldest certificate cannot become valid for different texels.
	for range shadowSide {
		table.stamp(damage, full)
	}
	if table.tags[1][1] != 0 || table.tags[3][2] == 0 {
		t.Fatal("reused stale writer")
	}
}

func TestPersistentShadowDepthAndHull(t *testing.T) {
	m := matrix.Mat4Identity()
	w := shadowWriter{depth: shadowDepthVolume{.5}}
	need := shadowWriter{depth: shadowDepthVolume{.75}}
	if w.containsColumn(m, 5, 5, need) {
		t.Fatal("downstream extension accepted")
	}
	need.hull[0] = matrix.Vec4{0, 0, -1, .4}
	if !w.containsColumn(m, 5, 5, need) {
		t.Fatal("upstream column not reused")
	}
	w.hull[0] = matrix.Vec4{1, 0, 0, 0}
	if w.containsColumn(m, 5, 5, need) || !w.containsColumn(m, 20, 5, need) {
		t.Fatal("side constraint ignored")
	}
	m[12] = .5
	if w.containsColumn(m, 20, 5, need) {
		t.Fatal("lost world anchor on scroll")
	}
}

func TestPersistentShadowTransitions(t *testing.T) {
	old := staticShadowKey{paged: true, matrix: matrix.Mat4Identity()}
	e := staticShadowEntry{key: old, frame: 8, pages: &shadowPageTable{}, fullCut: true}
	next := old
	next.matrix[12] = 1.0 / 16
	next.matrix[13] = -1.0 / 16
	next.boundsRevision++
	c := shadowChanges{}
	c.include(geometry.AABBFromWidth(matrix.Vec3{}, .01))
	u, d, ok := e.pageTransition(next, 9, nil, &c)
	if !ok || u.dx != 128 || u.dy != -128 || d.pages() != 4 {
		t.Fatalf("movement %v damage %v ok %v", u, d, ok)
	}
	for _, mutate := range []func(*staticShadowKey){
		func(k *staticShadowKey) { k.matrix[14] += .0001 },
		func(k *staticShadowKey) { k.matrix[0] *= .5 },
		func(k *staticShadowKey) { k.matrix[12] = 2 },
		func(k *staticShadowKey) { k.revision++ },
		func(k *staticShadowKey) { k.evictions++ },
		func(k *staticShadowKey) { k.light++ },
		func(k *staticShadowKey) { k.descriptors++ },
	} {
		k := next
		mutate(&k)
		if _, _, ok := e.pageTransition(k, 9, nil, &c); ok {
			t.Fatal("incompatible page mapping reused")
		}
	}
	c.residency.uploaded = true
	if _, _, ok := e.pageTransition(old, 9, nil, &c); ok {
		t.Fatal("stale after upload")
	}
}

func TestPersistentShadowStreamDamage(t *testing.T) {
	a := selectionFixture(t).virtual
	group := &a.h.Groups[0]
	group.Center, group.Radius, group.Error = matrix.Vec3{}, .01, 1
	m := matrix.Mat4Identity()
	state := DrawInstanceViewState{frameData: DrawInstanceFrameData{visibleCount: 2, models: []matrix.Mat4{m, m}}}
	state.frameData.models[0][12], state.frameData.models[1][12] = -.75, .75
	k := staticShadowKey{paged: true, matrix: m}
	var pool geometryPool
	pool.shadowPages.record(&a.pages[0], false)
	pool.shadowPages.record(&a.pages[0], true)
	var changes shadowChanges
	r := &changes.residency
	r.begin(&pool, k, k)
	r.damage = &shadowPageDamage{matrix: m}
	r.include(a, &state)
	next := k
	r.finish(&next, k)
	var table shadowPageTable
	e := staticShadowEntry{key: k, frame: 8, pages: &table}
	if _, _, ok := e.pageTransition(next, 9, nil, &changes); !ok || !r.evicted || !r.uploaded {
		t.Fatal("local upload and eviction did not preserve a compatible grid")
	}
	table.stamp(shadowUpdate{w: lightDepthMapWidth, h: lightDepthMapHeight}, shadowWriter{depth: shadowDepthVolume{1}})
	if n := r.damage.apply(&table); n != 8 || table.tags[16][4] != 0 || table.tags[16][28] != 0 || table.tags[16][16] == 0 {
		t.Fatalf("disjoint placement damage cleared %d pages", n)
	}
	state.frameData.models = nil
	r.include(a, &state)
	if _, _, ok := e.pageTransition(next, 9, nil, &changes); ok {
		t.Fatal("missing placement bounds allowed reuse")
	}
	pool.shadowPages.overflow = true
	r.begin(&pool, k, k)
	if _, _, ok := e.pageTransition(k, 9, nil, &changes); ok {
		t.Fatal("lost stream events allowed reuse")
	}
}
