package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestShadowReceiverRepair(t *testing.T) {
	const p = shadowPageSize
	old := shadowUpdate{x: 4 * p, y: 4 * p, w: 6 * p, h: 6 * p}
	key := staticShadowKey{paged: true, matrix: matrix.Mat4Identity()}
	e := staticShadowEntry{key: key, coverage: old, frame: 9, fullCut: true}
	for _, tc := range []struct{ want, strip shadowUpdate }{
		{shadowUpdate{x: 3 * p, y: 4 * p, w: 6 * p, h: 6 * p}, shadowUpdate{x: 3 * p, y: 4 * p, w: p, h: 6 * p}},
		{shadowUpdate{x: 5 * p, y: 4 * p, w: 6 * p, h: 6 * p}, shadowUpdate{x: 10 * p, y: 4 * p, w: p, h: 6 * p}},
		{shadowUpdate{x: 4 * p, y: 3 * p, w: 6 * p, h: 6 * p}, shadowUpdate{x: 4 * p, y: 3 * p, w: 6 * p, h: p}},
		{shadowUpdate{x: 4 * p, y: 5 * p, w: 6 * p, h: 6 * p}, shadowUpdate{x: 4 * p, y: 10 * p, w: 6 * p, h: p}},
		{shadowUpdate{x: 3 * p, y: 3 * p, w: 6 * p, h: 6 * p}, shadowUpdate{}},
		{shadowUpdate{x: 12 * p, y: 4 * p, w: 6 * p, h: 6 * p}, shadowUpdate{}},
	} {
		if e.coversReceivers(tc.want, key) || e.receiverRepair(tc.want, key, 10, false) != tc.strip {
			t.Fatalf("wanted %+v, got %+v for %+v", tc.strip, e.receiverRepair(tc.want, key, 10, false), tc.want)
		}
	}
	next := key
	next.matrix[12] += 2.0 * p / lightDepthMapWidth
	want := shadowUpdate{dx: p, x: old.x, y: old.y, w: p, h: old.h}
	if e.coversReceivers(old, next) || e.receiverRepair(old, next, 10, false) != want {
		t.Fatal("scroll should repair only the exposed left edge")
	}
	if n := testing.AllocsPerRun(100, func() {
		e.coversReceivers(old, next)
		e.receiverRepair(old, next, 10, false)
	}); n != 0 {
		t.Fatalf("receiver repair allocated %g", n)
	}
	for i := range 7 {
		k, b, frame := next, e, uint64(10)
		switch i {
		case 0:
			frame++
		case 1:
			b.fullCut = false
		case 2:
			k.matrix[14] += .01
		case 3:
			k.projection.eye[0]++
		case 4:
			k.matrix[13] += 2.0 * p / lightDepthMapHeight
		case 5:
			k.evictions++
		}
		if b.receiverRepair(old, k, frame, i == 6).w != 0 {
			t.Fatalf("accepted unsafe repair %d", i)
		}
	}
}

func TestShadowScrollCoverage(t *testing.T) {
	const p = shadowPageSize
	// Compare against an explicit validity mask. A scroll populates the
	// entire newly exposed strip and leaves any pre-existing holes intact.
	for _, old := range []shadowUpdate{
		{w: lightDepthMapWidth, h: lightDepthMapHeight},
		{x: p, y: p, w: 4 * p, h: 5 * p},
		{x: 0, y: 3 * p, w: 8 * p, h: lightDepthMapHeight - 3*p},
	} {
		for dx := -3 * p; dx <= 3*p; dx += p {
			for dy := -3 * p; dy <= 3*p; dy += p {
				r := old.scrollCoverage(dx, dy)
				for x := r.x; x < r.x+r.w; x += p {
					for y := r.y; y < r.y+r.h; y += p {
						a, b := x-dx, y-dy
						if a < 0 || b < 0 || a >= lightDepthMapWidth || b >= lightDepthMapHeight {
							continue
						}
						if a < old.x || a >= old.x+old.w || b < old.y || b >= old.y+old.h {
							t.Fatalf("scroll (%d,%d) from %+v promoted stale page at %d,%d", dx, dy, old, x, y)
						}
					}
				}
			}
		}
	}
}

func TestShadowProxyGuard(t *testing.T) {
	var v RenderView
	v.SetShadowReceiverCulling(true)
	v.SetShadowReceiverCulling(true)
	if !v.options.shadowReceivers || v.geometry.shadowRevision != 1 {
		t.Fatal("expected one invalidation on enable")
	}
	v.SetShadowReceiverCulling(false)
	if v.options.shadowReceivers || v.geometry.shadowRevision != 2 {
		t.Fatal("expected invalidation on disable")
	}
	m := matrix.Mat4Identity()
	var k casterFrusta
	k.shadowFrusta(m, shadowUpdate{dx: 128, dy: 128, w: 128, h: lightDepthMapHeight})
	if !k.twoStrips {
		t.Fatal("expected two strips")
	}
	full := shadowCasterFrustum(m, shadowUpdate{})
	old := k
	k.padShadowProxy(m, .01)
	if k.frustum.Planes[1].Dot <= old.frustum.Planes[1].Dot || k.otherSides[3] <= old.otherSides[3] {
		t.Fatal("proxy margin did not expand both strips")
	}
	k.padShadowProxy(m, 100)
	if k.frustum != full || k.otherFrustum() != full {
		t.Fatal("margin exceeded cascade")
	}
}
