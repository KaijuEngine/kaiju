// Copyright (c) 2015-present Brent Farris. MIT License.
package terrainvt

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"math/bits"
	"testing"

	"kaijuengine.com/matrix"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func adaptiveFixture(t *testing.T, n int) *Cache {
	t.Helper()
	config := vt.DefaultAsset()
	config.Adaptive, config.VirtualSide, config.PhysicalSide, config.TileSize = true, n, 2, 8
	c, err := NewRVT(matrix.Vec3{}, matrix.Vec3{matrix.Float(n), 2, matrix.Float(n)}, cachePlane(0, 0, matrix.Float(n)), config)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Decode the image as the shader does, without access to CPU allocations.
func adaptiveLookup(t *testing.T, c *Cache, x, z int) color.NRGBA {
	t.Helper()
	m := c.Table.NRGBAAt(0, c.Table.Rect.Dy()-1)
	if m.A < 243 || m.A > 249 {
		t.Fatalf("invalid descriptor: %v", m)
	}
	n := 1 << (m.A - 240)
	leaf := min(8, max(2, n/32))
	dir := c.Table.NRGBAAt(x/leaf, z/leaf)
	if dir.B != 254 {
		return dir
	}
	return c.Table.NRGBAAt(int(dir.R)*leaf+x%leaf, int(dir.G)*leaf+z%leaf)
}

func TestAdaptiveDirectoryAndFeedback(t *testing.T) {
	for _, n := range []int{8, 16, 32, 64, 128, 256, 512} {
		c := adaptiveFixture(t, n)
		c.SetFeedbackID(1023)
		if !c.stats.Adaptive || c.stats.RegionCapacity != 4 || c.stats.Regions != 0 || len(c.pages) >= n*n {
			t.Fatal(n, "eager fine page allocation", len(c.pages), c.stats)
		}
		meta := c.Table.Pix[(c.Table.Rect.Dy()-1)*c.Table.Stride:]
		if binary.LittleEndian.Uint16(meta[28:]) != 1023 {
			t.Fatal("missing feedback id")
		}
		if n == 512 && len(c.Table.Pix) >= n*n*4/8 {
			t.Fatal("directory did not reduce table memory")
		}
		eye := matrix.Vec3{}
		c.RequestPage(bits.Len(uint(n))-1, 0, 0)
		if !c.Update(eye, 1) || c.stats.Regions != 0 || c.stats.FeedbackRequests != 1 {
			t.Fatal(n, "coarse feedback allocated fine regions", c.stats)
		}
		root := adaptiveLookup(t, c, 0, 0)
		if root.B != 255 || int(255-root.A) != bits.Len(uint(n))-1 {
			t.Fatal("bad root", n, root)
		}
		for i := range 2 {
			c.RequestPage(0, n-1, n-1)
			c.RequestPage(0, n, n-1)
			c.RequestPage(-1, i, i)
		}
		if !c.Update(eye, 1) || c.stats.Regions != 1 || c.stats.FeedbackRequests != 1 {
			t.Fatal(n, c.stats)
		}
		leaf := adaptiveLookup(t, c, n-1, n-1)
		if leaf.B != 255 || leaf.A != 255 || adaptiveLookup(t, c, n-2, n-1) != root || adaptiveLookup(t, c, 0, 0) != root {
			t.Fatal(n, "lost inheritance around fine request", leaf, root)
		}
		if c.Table.NRGBAAt(0, c.Table.Rect.Dy()-1).A != byte(240+bits.Len(uint(n))-1) {
			t.Fatal("metadata overwritten")
		}
	}
}

func TestAdaptiveRegionReuseAndDirtyFallback(t *testing.T) {
	c := adaptiveFixture(t, 512)
	eye := matrix.Vec3{}
	for i := range 32 {
		p := i*16 + 1
		c.Request(matrix.Vec3{matrix.Float(p), 0, matrix.Float(p)})
		c.Update(eye, 4)
		if c.stats.Regions != min(i+1, 4) || c.stats.Resident > 4 || c.stats.RegionEvictions != min(1, max(0, i-3)) {
			t.Fatalf("region capacity %d: %+v", i, c.stats)
		}
		if entry := adaptiveLookup(t, c, p, p); entry.B != 255 || entry.A != 255 {
			t.Fatal("missing focused page", i, entry)
		}
		if i >= 4 {
			if prior := adaptiveLookup(t, c, p-64, p-64); prior.B != 255 || prior.A == 255 {
				t.Fatal("stale reused pointer", i, prior)
			}
		}
	}
	// A writer change must invalidate both the lookup directory and packed
	// leaves even when there is no budget to rasterize replacements.
	if err := c.SetWriter(0, nil); err != nil {
		t.Fatal(err)
	}
	if !c.Update(eye, 0) || c.stats.Resident != 0 || adaptiveLookup(t, c, 497, 497).B != 0 {
		t.Fatal("retained removed writer", c.stats)
	}
}

func TestAdaptiveBakesRemainIndependentOfResidency(t *testing.T) {
	c := adaptiveFixture(t, 64)
	initial, err := c.Bake(6, nil)
	if err != nil {
		t.Fatal(err)
	}
	c.RequestPage(0, 12, 14)
	c.Update(matrix.Vec3{}, 4)
	active, err := c.Bake(6, nil)
	if err != nil || !bytes.Equal(initial, active) {
		t.Fatal("allocation changed low mip product", err)
	}
	if err := c.SetBake(active, nil); err != nil {
		t.Fatal(err)
	}
	c.RequestPage(0, 55, 23)
	c.Update(matrix.Vec3{}, 4)
	if c.stats.BakedLevels != 6 || adaptiveLookup(t, c, 55, 23).A != 255 {
		t.Fatal("bake prevented refinement", c.stats)
	}
}

func TestAdaptiveBurstAndFeedbackHold(t *testing.T) {
	c := adaptiveFixture(t, 512)
	eye := matrix.Vec3{}
	for frame := 1; frame <= 4; frame++ {
		for i := range 8 {
			c.RequestPage(0, 200+i*16, 200)
		}
		c.Update(eye, 1)
		if c.stats.Regions != frame || c.stats.Updated > 1 || c.stats.RegionEvictions != 0 {
			t.Fatalf("feedback burst exceeded allocation budget on frame %d: %+v", frame, c.stats)
		}
	}
	for range 2 {
		c.Request(matrix.Vec3{1, 0, 1})
		c.Update(eye, 1)
		if c.stats.RegionEvictions != 0 || c.stats.FeedbackRequests != 0 {
			t.Fatal("lost held demand before next fence", c.stats)
		}
	}
	c.Request(matrix.Vec3{1, 0, 1})
	c.Update(eye, 1)
	if c.stats.RegionEvictions != 1 {
		t.Fatal("expired demand retained a region")
	}
}
