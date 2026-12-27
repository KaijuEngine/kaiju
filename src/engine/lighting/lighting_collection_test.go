// Copyright (c) 2015-present Brent Farris. MIT License.

package lighting

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestLightCollectionCapturesEveryPool(t *testing.T) {
	const n = 4096
	scene := NewLightingInformation(20)
	c := &scene.Lights
	g := new(rendering.GPUDevice)
	point := rendering.NewLight(g, nil, nil, rendering.LightTypePoint)
	sun := rendering.NewLight(g, nil, nil, rendering.LightTypeDirectional)
	for i := range n {
		point.SetPosition(matrix.Vec3{matrix.Float(i), 1, 0})
		c.Add(nil, point)
	}
	a, b := c.Add(nil, sun), c.Add(nil, sun)
	old := c.Capture(nil)
	if !old.HasChanges || len(old.Lights) != n+2 {
		t.Fatalf("first capture: changed=%v, count=%d", old.HasChanges, len(old.Lights))
	}
	if old.Lights[0].StableID() != b.StableID() || old.Lights[1].StableID() != a.StableID() {
		t.Fatal("directional ownership no longer follows existing pool order")
	}
	seen := make(map[uint64]bool, n+2)
	for i := range old.Lights {
		id := old.Lights[i].StableID()
		if id == 0 || seen[id] {
			t.Fatalf("invalid light identity %d", id)
		}
		seen[id] = true
	}
	for _, x := range []matrix.Float{-1000, 10000} {
		lights := c.UpdateCache(matrix.Vec3{x, 0, 0})
		if len(lights) != len(old.Lights) {
			t.Fatalf("camera at %g lost lights", x)
		}
		for i := range lights {
			if lights[i].StableID() != old.Lights[i].StableID() {
				t.Fatalf("camera at %g reordered light %d", x, i)
			}
		}
	}
	frame := c.Capture(nil)
	if frame.HasChanges {
		t.Fatal("cache inspection dirtied stationary lights")
	}
	if allocs := testing.AllocsPerRun(50, func() {
		frame = c.Capture(frame.Lights)
	}); allocs != 0 {
		t.Fatalf("warmed capture allocated %g times", allocs)
	}
}

func TestLightCollectionSnapshotLifecycle(t *testing.T) {
	scene := NewLightingInformation(4)
	c := &scene.Lights
	g := new(rendering.GPUDevice)
	point := rendering.NewLight(g, nil, nil, rendering.LightTypePoint)
	one := c.Add(nil, point)
	first := c.Capture(nil)
	id := one.StableID()
	if len(first.Lights) != 1 || len(c.Cache) != 4 || first.Lights[0].StableID() != id {
		t.Fatal("snapshot should contain only registered slots, cache should preserve padding")
	}
	one.SetIntensity(2)
	c.UpdateCache(matrix.Vec3{})
	second := c.Capture(nil)
	if !second.HasChanges || second.Lights[0].StableID() != id || c.HasFrameDirty() {
		t.Fatal("capture should consume changes without replacing identities")
	}
	one.Light = rendering.NewLight(g, nil, nil, rendering.LightTypeDirectional)
	second = c.Capture(second.Lights)
	if !second.HasChanges || second.Lights[0].StableID() != id || second.Lights[0].Type() != rendering.LightTypeDirectional {
		t.Fatal("a changed light type lost its identity")
	}
	c.Remove(one)
	two := c.Add(nil, point)
	if two != one || two.StableID() == id {
		t.Fatal("recycled slot did not issue a fresh identity")
	}
	second = c.Capture(second.Lights)
	replacement := two.StableID()
	if !second.HasChanges || second.Lights[0].StableID() != replacement {
		t.Fatal("replacement did not reach the next frame")
	}
	c.Clear()
	empty := c.Capture(second.Lights)
	if !empty.HasChanges || len(empty.Lights) != 0 || c.Cache[0].IsValid() || second.Lights[0].IsValid() {
		t.Fatal("clear left stale lights in frame storage")
	}
	if fresh := c.Add(nil, point).StableID(); fresh == id || fresh == replacement {
		t.Fatal("clear reset light identity generation")
	}
	c.Capture(empty.Lights)
	if first.Lights[0].StableID() != id || first.Lights[0].Type() != rendering.LightTypePoint {
		t.Fatal("retained frame mutated with live lights")
	}
}

func BenchmarkLightCollectionCapture(b *testing.B) {
	for _, tc := range []struct {
		name string
		n    int
	}{{"one", 1}, {"warehouse", 512}, {"facility", 4096}} {
		b.Run(tc.name, func(b *testing.B) {
			var c LightCollection
			base := rendering.NewLight(new(rendering.GPUDevice), nil, nil, rendering.LightTypePoint)
			for range tc.n {
				c.Add(nil, base)
			}
			frame := c.Capture(nil)
			b.ReportAllocs()
			for b.Loop() {
				frame = c.Capture(frame.Lights)
			}
		})
	}
}
