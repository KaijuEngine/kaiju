package terrainvt

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"kaijuengine.com/matrix"
)

func cachePlane(x, z, size matrix.Float) []Triangle {
	a, b := matrix.Vec3{x, 1, z}, matrix.Vec3{x, 1, z + size}
	c, d := matrix.Vec3{x + size, 1, z}, matrix.Vec3{x + size, 1, z + size}
	tris := []Triangle{{P: [3]matrix.Vec3{a, b, c}}, {P: [3]matrix.Vec3{b, d, c}}}
	for i := range tris {
		for j, p := range tris[i].P {
			tris[i].Color[j] = matrix.Color{float32((p.X() - x) / size), float32((p.Z() - z) / size), 1, 1}
		}
	}
	return tris
}

func cacheFixture(t *testing.T, tris []Triangle) *Cache {
	t.Helper()
	c, err := New(matrix.Vec3{}, matrix.Vec3{32, 2, 32}, tris)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func checkResident(t *testing.T, c *Cache, want int) {
	t.Helper()
	used := map[int]bool{}
	for z := range 32 {
		for x := range 32 {
			v := c.Table.NRGBAAt(x, z)
			if v.A != 255 || v.R >= 8 || v.G >= 8 || v.B != 0 && v.B != 255 {
				t.Fatalf("bad page entry at %d,%d: %v", x, z, v)
			}
			if v.B == 0 {
				continue
			}
			slot := int(v.G)*8 + int(v.R)
			if used[slot] {
				t.Fatalf("aliased physical tile %d", slot)
			}
			used[slot] = true
		}
	}
	if len(used) != want {
		t.Fatalf("resident count %d, expected %d", len(used), want)
	}
}

func TestCacheStreamAndEvict(t *testing.T) {
	tris := cachePlane(0, 0, 32)
	c := cacheFixture(t, tris)
	clear(tris)
	if c.Table.Rect != image.Rect(0, 0, 32, 32) || c.Atlas.Rect != image.Rect(0, 0, 528, 528) {
		t.Fatal("bad image dimensions")
	}
	checkResident(t, c, 0)
	eye := matrix.Vec3{.5, 3, .5}
	if !c.Update(eye, 2) || c.Table.NRGBAAt(0, 0).B != 255 || c.Table.NRGBAAt(1, 0).B != 255 {
		t.Fatal("expected camera page and row-major tie break")
	}
	checkResident(t, c, 2)
	first := c.Table.NRGBAAt(0, 0)
	if !c.Update(eye, 100) || c.Update(eye, 1) {
		t.Fatal("expected stable cache after fill")
	}
	checkResident(t, c, 64)
	if first != c.Table.NRGBAAt(0, 0) {
		t.Fatal("steady page changed slot")
	}
	far := matrix.Vec3{32, -8, 32}
	c.Request(far)
	if !c.Update(eye, 1) || c.Table.NRGBAAt(31, 31).B != 255 || first != c.Table.NRGBAAt(0, 0) {
		t.Fatal("did not service receiver while retaining camera page")
	}
	c.Request(far)
	if c.Update(eye, 1) {
		t.Fatal("resident receiver caused an upload")
	}
	if !c.Update(eye, 1) || c.Table.NRGBAAt(31, 31).B != 0 {
		t.Fatal("receiver demand did not expire")
	}
	checkResident(t, c, 64)
	c.Request(far)
	if c.Update(eye, 0) || c.Update(eye, 1) {
		t.Fatal("zero budget retained a request")
	}
	if !c.Update(far, 64) || c.Table.NRGBAAt(0, 0).B != 0 || c.Table.NRGBAAt(31, 31).B != 255 {
		t.Fatal("camera move did not evict stale pages")
	}
	checkResident(t, c, 64)
}

func TestCacheGutters(t *testing.T) {
	c := cacheFixture(t, cachePlane(0, 0, 2))
	if !c.Update(matrix.Vec3{}, 64) {
		t.Fatal("empty cache")
	}
	checkResident(t, c, 4)
	texel := func(x, z, col, row int) color.NRGBA {
		slot := c.Table.NRGBAAt(x, z)
		return c.Atlas.NRGBAAt(int(slot.R)*66+col, int(slot.G)*66+row)
	}
	for n := 1; n <= 64; n++ {
		if texel(0, 0, 65, n) != texel(1, 0, 1, n) || texel(0, 0, 64, n) != texel(1, 0, 0, n) ||
			texel(0, 0, n, 65) != texel(0, 1, n, 1) || texel(0, 0, n, 64) != texel(0, 1, n, 0) {
			t.Fatalf("discontinuous page edge at %d", n)
		}
	}
	if texel(0, 0, 65, 65) != texel(1, 1, 1, 1) || texel(0, 0, 65, 65).A != 128 {
		t.Fatal("invalid corner or height")
	}
	if texel(0, 0, 0, 0).A != 0 {
		t.Fatal("exterior border not transparent")
	}
}

func TestCacheReusesScratch(t *testing.T) {
	c := cacheFixture(t, cachePlane(0, 0, 32))
	eye := matrix.Vec3{.5, 0, .5}
	c.Update(eye, 64)
	request := false
	allocs := testing.AllocsPerRun(10, func() {
		request = !request
		if request {
			c.Request(matrix.Vec3{30, 1, 30})
		}
		if !c.Update(eye, 1) {
			t.Fatal("expected a page replacement")
		}
	})
	if allocs != 0 {
		t.Fatalf("steady page replacement allocated %v times", allocs)
	}
}

func TestCacheEmptyAndSparse(t *testing.T) {
	c := cacheFixture(t, nil)
	if c.Update(matrix.Vec3{}, 64) {
		t.Fatal("empty terrain changed the atlas")
	}
	checkResident(t, c, 0)
	c = cacheFixture(t, cachePlane(1, 1, 1))
	c.Request(matrix.Vec3{})
	if !c.Update(matrix.Vec3{}, 1) || c.Table.NRGBAAt(1, 1).B != 255 {
		t.Fatal("gutter-only pages consumed the budget")
	}
	checkResident(t, c, 1)
	saved := bytes.Clone(c.Atlas.Pix)
	if c.Update(matrix.Vec3{}, 64) || !bytes.Equal(saved, c.Atlas.Pix) {
		t.Fatal("empty page evicted valid data")
	}
	for axis := range 3 {
		hi := matrix.Vec3One()
		hi[axis] = 0
		if _, err := New(matrix.Vec3{}, hi, nil); err == nil {
			t.Fatal("accepted empty axis", axis)
		}
	}
}
