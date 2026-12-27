package terrainvt

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"testing"

	"kaijuengine.com/matrix"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func rvtFixture(t *testing.T, triangles []Triangle, pool int) *Cache {
	t.Helper()
	cfg := vt.DefaultAsset()
	cfg.VirtualSide, cfg.PhysicalSide, cfg.TileSize, cfg.Border, cfg.Layout = 8, pool, 8, 2, vt.LayoutSurface
	c, err := NewRVT(matrix.Vec3{}, matrix.Vec3{8, 2, 8}, triangles, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRVTAttributeProjectionAndMipFallback(t *testing.T) {
	source := cachePlane(0, 0, 8)
	for i := range source {
		for j, p := range source[i].P {
			source[i].UV[j] = matrix.Vec2{p[0] / 8, p[2] / 8}
		}
		source[i].Writer = func(s Sample) Sample {
			s.Color = matrix.ColorFromVec3(matrix.Vec3{s.UV[0], s.UV[1], s.Normal[1]})
			s.Normal = matrix.Vec3Right()
			s.Position[1] = 1.5
			s.Roughness, s.Specular = .2, .8
			return s
		}
	}
	c := rvtFixture(t, source, 2)
	if c.Table.Rect != image.Rect(0, 0, 8, 9) || c.Atlas.Rect != image.Rect(0, 0, 24, 48) || c.Table.NRGBAAt(0, 8) != (color.NRGBA{2, 2, 2, 255}) {
		t.Fatal("invalid runtime descriptor")
	}
	for i, v := range []float32{0, 0, 0, 8, 2, 8} {
		if binary.LittleEndian.Uint32(c.Table.Pix[c.Table.Stride*8+(i+1)*4:]) != math.Float32bits(v) {
			t.Fatalf("bad bound %d", i)
		}
	}
	eye := matrix.Vec3{.1, 1, .1}
	if !c.Update(eye, 1) || c.Stats().MipPages != 1 || c.Stats().Pending != 3 || len(c.AtlasChanges) != 2 {
		t.Fatal(c.Stats())
	}
	root := c.Table.NRGBAAt(7, 7)
	if root.B != 255 || root.A != 252 || root != c.Table.NRGBAAt(0, 0) {
		t.Fatal("missing shared root", root)
	}
	c.Request(matrix.Vec3{7.5, 0, 7.5})
	if !c.Update(eye, 1) {
		t.Fatal("receiver request did not load")
	}
	leaf := c.Table.NRGBAAt(7, 7)
	if leaf.A != 255 || c.Table.NRGBAAt(0, 0) != root || c.Table.NRGBAAt(0, 8).A != 255 {
		t.Fatal("bad fallback", leaf)
	}
	x, z := int(leaf.R)*12+2, int(leaf.G)*12+2
	if p := c.Atlas.NRGBAAt(x, z); p != (color.NRGBA{225, 225, 255, 192}) {
		t.Fatal("writer height or UV", p)
	}
	if p := c.Atlas.NRGBAAt(x, z+24); p != (color.NRGBA{255, 128, 51, 204}) {
		t.Fatal("packed normal and surface", p)
	}
	if c.Stats().Bytes != len(c.Atlas.Pix)+len(c.Table.Pix) {
		t.Fatal("sampler byte count")
	}
	for i := range 32 {
		eye[0], eye[2] = matrix.Float((i*3)%8), matrix.Float(i%8)
		c.Update(eye, 3)
		if c.Stats().Resident != 4 || c.Stats().MipPages < 1 {
			t.Fatal("lost fallback", c.Stats())
		}
		for id := range 64 {
			if c.Table.Pix[id*4+2] != 255 {
				t.Fatal("hole after eviction", id)
			}
		}
	}
}

func TestRVTDirtyPagesAndWriterRemoval(t *testing.T) {
	c := rvtFixture(t, nil, 10)
	a, b := cachePlane(.1, .1, .8), cachePlane(7.1, 7.1, .8)
	if err := c.SetWriter(1, a); err != nil {
		t.Fatal(err)
	}
	if err := c.SetWriter(2, b); err != nil {
		t.Fatal(err)
	}
	eye := matrix.Vec3{}
	if !c.Update(eye, 100) {
		t.Fatal("expected pages")
	}
	unchanged := c.Table.NRGBAAt(7, 7)
	if unchanged.B != 255 || unchanged.A != 255 {
		t.Fatal("missing independent leaf")
	}
	original := bytes.Clone(c.Atlas.Pix)
	for i := range a {
		a[i].Writer = func(s Sample) Sample { s.Color = matrix.ColorRed(); return s }
	}
	if err := c.SetWriter(1, a); err != nil {
		t.Fatal(err)
	}
	if !c.Update(eye, 100) || c.Stats().Dirty == 0 || c.Stats().Dirty >= c.Stats().Resident || bytes.Equal(original, c.Atlas.Pix) {
		t.Fatal("no localized writer change", c.Stats())
	}
	target := image.Pt(int(unchanged.R)*12, int(unchanged.G)*12)
	for _, r := range c.AtlasChanges {
		if target.In(r) || target.Add(image.Pt(0, 120)).In(r) {
			t.Fatal("distant writer patched")
		}
	}
	if c.Table.NRGBAAt(7, 7) != unchanged {
		t.Fatal("unrelated leaf remapped")
	}
	if err := c.SetWriter(1, nil); err != nil {
		t.Fatal(err)
	}
	if !c.Update(eye, 0) || c.Table.NRGBAAt(0, 0).B != 0 || c.Table.NRGBAAt(7, 7) != unchanged {
		t.Fatal("stale dirty slot at zero budget")
	}
	c.Update(eye, 100)
	if c.Update(eye, 100) || len(c.TableChanges) != 0 || len(c.AtlasChanges) != 0 {
		t.Fatal("stationary cache kept uploading")
	}
}

func TestRVTWriterHeightWinsDepth(t *testing.T) {
	a, b := cachePlane(0, 0, 8), cachePlane(0, 0, 8)
	for i := range a {
		a[i].Writer = func(s Sample) Sample { s.Position[1] = 1.75; s.Color = matrix.ColorRed(); return s }
		b[i].Writer = func(s Sample) Sample { s.Position[1] = 1.6; s.Color = matrix.ColorBlue(); return s }
	}
	for _, tris := range [][]Triangle{append(a, b...), append(b, a...)} {
		c := rvtFixture(t, tris, 2)
		c.Update(matrix.Vec3{}, 1)
		if pix := c.Atlas.NRGBAAt(3, 4); pix.R != 255 || pix.B != 0 {
			t.Fatal("wrong projected depth", pix)
		}
	}
}

func TestRVTGPURequestsLevelAndAlias(t *testing.T) {
	c := rvtFixture(t, cachePlane(0, 0, 8), 2)
	c.SetFeedbackID(987)
	c.Request(matrix.Vec3{.2, 1, .2})
	c.RequestPage(1, 3, 2)
	c.RequestPage(1, 3, 2)
	c.RequestPage(1, 4, 2)
	c.RequestPage(1, 3, -1)
	c.RequestPage(4, 0, 0)
	if !c.Update(matrix.Vec3{}, 2) {
		t.Fatal("no update")
	}
	if s := c.Stats(); s.FeedbackID != 987 || s.FeedbackRequests != 1 || s.MipPages != 2 {
		t.Fatal(s)
	}
	if meta := c.Table.NRGBAAt(7, 8); meta.R != 219 || meta.G != 3 {
		t.Fatalf("packed feedback ID %v", meta)
	}
	if leaf, parent := c.Table.NRGBAAt(0, 0), c.Table.NRGBAAt(7, 5); leaf.A != 252 || parent.A != 254 {
		t.Fatalf("GPU demand did not precede camera demand: %v, %v", leaf, parent)
	}
	c.Update(matrix.Vec3{}, 2)
	if c.Stats().FeedbackRequests != 0 || c.Table.NRGBAAt(0, 0).A != 255 {
		t.Fatal("camera fallback failed")
	}
}

func TestRVTExtendedPriorityAndMipCulling(t *testing.T) {
	cfg := vt.DefaultAsset()
	cfg.TileSize, cfg.VirtualSide, cfg.PhysicalSide, cfg.Layout = 8, 8, 2, vt.LayoutExtended
	c, err := NewRVT(matrix.Vec3{}, matrix.Vec3{8, 2, 8}, nil, cfg)
	if err != nil {
		t.Fatal(err)
	}
	base, overlay := cachePlane(0, 0, 8), cachePlane(0, 0, 8)
	for i := range overlay {
		overlay[i].Writer = func(s Sample) Sample {
			s.Color = matrix.ColorRed()
			s.Mask, s.Displacement = .2, .8
			s.Position[1] = .5
			return s
		}
	}
	if err := c.TakeWriterWithSettings(20, overlay, WriterSettings{SortPriority: 2, SkipMips: 1}); err != nil {
		t.Fatal(err)
	}
	if err := c.SetWriter(10, base); err != nil {
		t.Fatal(err)
	}
	c.Update(matrix.Vec3{}, 2)
	if c.Table.NRGBAAt(0, 8).B != 3 || len(c.AtlasChanges) != 6 {
		t.Fatal("extended layout mismatch")
	}
	for _, tc := range []struct {
		x    int
		code color.NRGBA
	}{
		{0, color.NRGBA{128, 0, 255, 0}}, // Coarsest mip skips overlay.
		{1, color.NRGBA{64, 0, 51, 204}}, // Finer page includes overlay despite lower height.
	} {
		entry := c.Table.NRGBAAt(7, 7)
		if tc.x == 1 {
			entry = c.Table.NRGBAAt(0, 0)
		}
		x, z := int(entry.R)*10+2, int(entry.G)*10+2
		if p := c.Atlas.NRGBAAt(x, z+40); p != tc.code || c.Atlas.NRGBAAt(x, z).A != 255 {
			t.Fatalf("extended layer %d = %v", tc.x, p)
		}
	}
	// Diameter of this full writer covers 11.3 texels in the root page.
	// A threshold of 8 keeps it even with 7 skipped mips. A threshold
	// of 16 omits it from the root and keeps it in the next level.
	for _, exponent := range []int{3, 4} {
		if err := c.TakeWriterWithSettings(20, overlay, WriterSettings{SortPriority: 2, SkipMips: 7, MinCoverage: exponent}); err != nil {
			t.Fatal(err)
		}
		c.Update(matrix.Vec3{}, 4)
		root := c.Table.NRGBAAt(7, 7)
		got := c.Atlas.NRGBAAt(int(root.R)*10+2, int(root.G)*10+42)
		if (got.B == 51) != (exponent == 3) {
			t.Fatal("minimum coverage", exponent, got)
		}
	}
}
