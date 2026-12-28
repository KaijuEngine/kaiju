// Copyright (c) 2015-present Brent Farris. MIT License.
package terrainvt

import (
	"bytes"
	"errors"
	"testing"

	"kaijuengine.com/matrix"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestRVTDirectSlotPressure(t *testing.T) {
	for _, adaptive := range []bool{false, true} {
		cfg := vt.DefaultAsset()
		cfg.VirtualSide, cfg.PhysicalSide, cfg.TileSize = 64, 2, 8
		cfg.Adaptive, cfg.Layout = adaptive, vt.LayoutExtended
		makeCache := func() *Cache {
			c, err := NewRVT(matrix.Vec3{}, matrix.Vec3{64, 2, 64}, cachePlane(0, 0, 64), cfg)
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		c, cpu := makeCache(), makeCache()
		mock := &mockBatchRenderer{}
		c.SetBatchRenderer(mock)
		var evicted, regions, mixed int
		for i := range 24 {
			x, z := i*13%64, i*7%64
			eye := matrix.Vec3{matrix.Float(x) + .5, 1, matrix.Float(z) + .5}
			// Interleave a small CPU-only decal with supported geometry.
			// Removing the decal also invalidates the volume-wide parent.
			var overlay []Triangle
			if i%2 == 1 {
				overlay = cachePlane(eye.X()-.5, eye.Z()-.5, 1)
				for j := range overlay {
					overlay[j].Priority = 3
					overlay[j].Writer = func(s Sample) Sample { s.Color = matrix.Color{1, 0, 1, 1}; return s }
				}
			}
			for _, dst := range []*Cache{c, cpu} {
				if err := dst.SetWriter(1, overlay); err != nil {
					t.Fatal(err)
				}
				dst.RequestPage(0, x, z)
				dst.RequestPage(0, 63-x, 63-z)
				dst.Update(eye, 8)
			}
			s := c.Stats()
			evicted += s.Evicted
			regions += s.RegionEvictions
			if s.GPUPages > 0 && s.CPUPages > 0 {
				mixed++
			}
			seen := map[int]bool{}
			direct := 0
			for _, p := range c.pages {
				if p.direct {
					direct++
					if p.slot == 0 {
						t.Fatal("unmapped direct slot")
					}
				}
				if p.slot == 0 {
					continue
				}
				if seen[p.slot] {
					t.Fatal("aliased slot", p.slot)
				}
				seen[p.slot] = true
			}
			if len(seen) != s.Resident || direct != s.DirectResident || s.Resident != s.Capacity ||
				!bytes.Equal(mock.publish(t, c), cpu.Atlas.Pix) || !bytes.Equal(c.Table.Pix, cpu.Table.Pix) {
				t.Fatalf("frame %d: mixed slot replacement diverged: %+v", i, s)
			}
		}
		if evicted == 0 || adaptive && regions == 0 || mixed == 0 {
			t.Fatalf("adaptive %v: expected pressure, saw %d evictions, %d region evictions, %d mixed frames", adaptive, evicted, regions, mixed)
		}
	}
}

func TestRVTDirectBakeAndRendererChange(t *testing.T) {
	src := cachePlane(0, 0, 8)
	c, cpu := rvtFixture(t, src, 3), rvtFixture(t, src, 3)
	mock := &mockBatchRenderer{}
	c.SetBatchRenderer(mock)
	eye := matrix.Vec3{}
	c.Update(eye, 9)
	wantPixels := bytes.Clone(mock.publish(t, c))
	// Deliberately make the CPU atlas stale. Bake must evaluate source
	// geometry instead of copying bytes from a GPU-only destination.
	for i := range c.Atlas.Pix {
		c.Atlas.Pix[i] = 0x5a
	}
	data, err := c.Bake(2, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, err := cpu.Bake(2, nil)
	if err != nil || !bytes.Equal(data, want) {
		t.Fatal("bake depended on stale CPU atlas", err)
	}
	if err := c.SetBake(data, nil); err != nil {
		t.Fatal(err)
	}
	c.Update(eye, 9)
	if s := c.Stats(); s.BakedPages == 0 || s.DirectResident+s.BakedPages != s.Resident || !bytes.Equal(mock.publish(t, c), wantPixels) {
		t.Fatal("restored coarse pages overwrote GPU slots", s)
	}
	c.SetBatchRenderer(nil)
	c.Update(eye, 9)
	if s := c.Stats(); s.DirectResident != 0 || s.CPUPages == 0 || !bytes.Equal(mock.publish(t, c), c.Atlas.Pix) {
		t.Fatal("GPU-only slots survived destination change", s)
	}
	src[0].Color[0] = matrix.Color{1, 0, 1, 1}
	if err := c.SetWriter(0, src); err != nil {
		t.Fatal(err)
	}
	if c.Stats().BakedLevels != 0 || !errors.Is(c.SetBake(data, nil), ErrStaleBake) {
		t.Fatal("writer changed but old bake still active")
	}
}

func TestRVTDirectTransparentSlots(t *testing.T) {
	src := cachePlane(0, 0, 8)
	c := rvtFixture(t, src, 2)
	mock := &mockBatchRenderer{}
	c.SetBatchRenderer(mock)
	eye := matrix.Vec3{}
	c.Update(eye, 4)
	zero := make([]byte, len(c.Atlas.Pix))
	if bytes.Equal(mock.publish(t, c), zero) {
		t.Fatal("expected opaque pixels")
	}
	for i := range src {
		src[i].Writer = func(s Sample) Sample { s.Position[1] = 100; return s }
		src[i].GPUWriter = &GPUWriter{Words: []uint32{1}}
	}
	replace := func(src []Triangle) {
		t.Helper()
		if err := c.SetWriter(0, src); err != nil {
			t.Fatal(err)
		}
		c.Update(eye, 4)
		mock.publish(t, c)
	}
	replace(src)
	if s := c.Stats(); s.DirectResident != 4 || !bytes.Equal(mock.atlas.Pix, zero) {
		t.Fatal("transparent direct pages retained old pixels", s)
	}
	mock.fail = true
	replace(src)
	if s := c.Stats(); s.DirectResident != 0 || s.Resident != 0 || s.Updated != 0 || s.GPUFallbacks != 4 {
		t.Fatal("failed transparent pages still mapped", s)
	}
	for i := 2; i < len(c.next); i += 4 {
		if c.Table.Pix[i] != 0 {
			t.Fatal("table points at abandoned slot")
		}
	}
	mock.fail = false
	replace(cachePlane(0, 0, 8))
	if s := c.Stats(); s.DirectResident != 4 || bytes.Equal(mock.atlas.Pix, zero) {
		t.Fatal("empty fallback leaked slots", s)
	}
}
