// Copyright (c) 2015-present Brent Farris. MIT License.
package virtual_texture

import "testing"

func TestRVTProjectionPageReader(t *testing.T) {
	const w, h = 267, 131
	src := pattern(w, h)
	open := func() *Product {
		t.Helper()
		raw, err := Encode(src, Linear)
		if err != nil {
			t.Fatal(err)
		}
		p, err := Decode(raw)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := open()
	c, err := NewCache(p, 2)
	if err != nil {
		t.Fatal(err)
	}
	for pass := range 2 {
		for _, x := range []int{0, 127, 128, 255, 256, w - 1} {
			for _, y := range []int{0, 127, 128, h - 1} {
				got, err := c.ReadPixel(0, x, y)
				if want := [4]byte{byte(x), byte(y), byte(x >> 8), byte(y >> 8)}; err != nil || got != want {
					t.Fatal(pass, x, y, got, want, err)
				}
			}
		}
	}
	if stats := c.Stats(); stats.Evicted == 0 || stats.Resident != 4 || stats.Pending != 0 {
		t.Fatal("bounded synchronous reads", stats)
	}
	for _, pos := range [][3]int{{-1, 0, 0}, {0, -1, 0}, {0, w, 0}, {0, 0, h}, {p.Levels, 0, 0}} {
		if _, err := c.ReadPixel(pos[0], pos[1], pos[2]); err == nil {
			t.Fatal("accepted invalid texel", pos)
		}
	}
	id := p.PageFingerprint()
	if id != open().PageFingerprint() {
		t.Fatal("unstable page fingerprint")
	}
	src.Pix[0]++
	if id == open().PageFingerprint() {
		t.Fatal("page fingerprint did not change after source edit")
	}
}
