package rendering

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestShadowBoundsUpdate(t *testing.T) {
	for _, tc := range []struct {
		name string
		b    geometry.AABB
		hit  bool
		want shadowUpdate
	}{
		{"center", geometry.AABBFromWidth(matrix.Vec3{}, .01), false, shadowUpdate{x: 1920, y: 1920, w: 256, h: 256}},
		{"clipped", geometry.AABBFromWidth(matrix.Vec3{1, -1, 0}, .01), false, shadowUpdate{x: 3968, w: 128, h: 128}},
		{"outside", geometry.AABBFromWidth(matrix.Vec3{2, 0, 0}, .1), true, shadowUpdate{}},
		{"full", geometry.AABBFromWidth(matrix.Vec3{}, 2), false, shadowUpdate{}},
		{"guard", geometry.AABBFromWidth(matrix.Vec3{1 + 1.0/2048, 0, 0}, 0), false, shadowUpdate{x: 3968, y: 1920, w: 128, h: 256}},
	} {
		hit, u := shadowBoundsUpdate(matrix.Mat4Identity(), tc.b)
		if hit != tc.hit || u != tc.want {
			t.Errorf("%s: got hit=%v, %+v", tc.name, hit, u)
		}
	}
}

func TestShadowBoundsSnapshot(t *testing.T) {
	v := newRenderView(RenderViewOptions{}, 0)
	mark := func(x matrix.Float) { v.InvalidateShadowBounds(geometry.AABBFromWidth(matrix.Vec3{x, 0, 0}, .01)) }
	mark(-.5)
	mark(.5)
	view := newRenderViewFrame(v)
	mark(.8)
	h := &v.geometry.shadowBounds
	for range MaxCascades {
		var c shadowChanges
		h.collect(0, view.shadowBoundsRevision, &c)
		if !c.valid || c.overflow || c.bounds.Center[0] != 0 || c.bounds.Extent[0] < .5 || c.bounds.Extent[0] > .52 {
			t.Fatalf("captured volume changed across submissions: %+v", c)
		}
	}
	for range len(h.boxes) {
		mark(.9)
	}
	var c shadowChanges
	h.collect(0, view.shadowBoundsRevision, &c)
	if !c.overflow {
		t.Fatal("overwritten history must force full redraw")
	}
}

func TestShadowDamagePredecessor(t *testing.T) {
	sig := func(a, b uint64) DescriptorWriteSignature {
		s := NewDescriptorWriteSignature()
		s.AddUint64(a)
		s.AddUint64(b)
		return s
	}
	original := staticShadowKey{paged: true, matrix: matrix.Mat4Identity(), instances: sig(5, 8)}
	changed := original
	changed.instances = sig(6, 8)
	changes := shadowChanges{from: NewDescriptorWriteSignature()}
	changes.addGroup(&DrawInstanceFrameData{revision: 6, damage: shadowDamage{valid: true, from: 5, bounds: geometry.AABBFromWidth(matrix.Vec3{}, .01)}})
	changes.addGroup(&DrawInstanceFrameData{revision: 8})
	try := func(old, next staticShadowKey, damage shadowChanges) int {
		entry := staticShadowEntry{key: old, frame: 8, stable: maxFramesInFlight}
		hit, patch := entry.updateWithDamage(next, 9, damage)
		if hit || entry.key != next {
			t.Fatal("lost caster change")
		}
		return patch.pages()
	}
	if n := testing.AllocsPerRun(100, func() {
		if got := try(original, changed, changes); got != 4 {
			t.Fatalf("got %d pages", got)
		}
	}); n != 0 {
		t.Fatalf("partial updates allocated %g times", n)
	}
	for i := range 7 {
		old, next, c := original, changed, changes
		switch i {
		case 0:
			old.instances = sig(4, 8)
		case 1:
			old.instances = sig(5, 7)
		case 2:
			next.matrix[12] = .0625
		case 3:
			next.casters.AddUint64(1)
		case 4:
			next.refining = true
		case 5:
			next.revision++
		case 6:
			c.overflow = true
		}
		if try(old, next, c) != 0 {
			t.Errorf("unsafe partial update %d", i)
		}
	}
}

func TestContinuousShadowMotionWarmsCache(t *testing.T) {
	var entry staticShadowEntry
	key := staticShadowKey{paged: true, matrix: matrix.Mat4Identity()}
	for frame := 1; frame <= maxFramesInFlight+3; frame++ {
		changes := shadowChanges{from: key.instances}
		changes.include(geometry.AABBFromWidth(matrix.Vec3{}, .01))
		key.instances.AddInt(frame)
		hit, u := entry.updateWithDamage(key, uint64(frame), changes)
		if hit || (u.pages() == 4) != (frame > maxFramesInFlight) {
			t.Fatalf("frame %d: hit=%v update=%+v", frame, hit, u)
		}
	}
}
