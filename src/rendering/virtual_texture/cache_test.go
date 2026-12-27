package virtual_texture

import (
	"bytes"
	"image"
	"image/draw"
	"testing"
)

func fixture(t *testing.T, w, h, side int) *Cache {
	t.Helper()
	p, err := Decode(cooked(t, w, h))
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewCache(p, side)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSVTCacheBoundedLRU(t *testing.T) {
	c := fixture(t, 1024, 512, 2)
	if c.Stats() != (Stats{Resident: 2, Capacity: 4, Loaded: 2}) || c.Fallback().Rect != image.Rect(0, 0, 128, 64) {
		t.Fatal(c.Stats(), c.Fallback().Rect)
	}
	if !bytes.Equal(c.Table.Pix[:4], []byte{255, 3, 255, 1}) {
		t.Fatal("wrong header")
	}
	for _, p := range []Page{{-1, 0, 0}, {11, 0, 0}, {0, 8, 0}, {0, 1, 4}, {1, -1, 1}, {3, 0, 0}} {
		if c.Request(p) {
			t.Fatal("accepted invalid or pinned request", p)
		}
	}
	a, b, d := Page{}, Page{0, 1, 0}, Page{0, 3, 0}
	if !c.Request(a) || c.Request(a) || !c.Request(b) {
		t.Fatal("dedup")
	}
	if ok, err := c.Update(1); err != nil || !ok || c.Stats().Pending != 1 || len(c.Dirty) != 1 {
		t.Fatal(err, c.Stats())
	}
	c.Update(1)
	if c.Request(a) || !c.Request(d) {
		t.Fatal("hit")
	}
	c.Update(1)
	if c.Stats().Evicted != 1 || c.Request(a) || c.Request(d) || !c.Request(b) {
		t.Fatal("LRU", c.Stats())
	}
	if got := c.Table.NRGBAAt(1, 1); got.B != 3 || got.A != 255 {
		t.Fatal("evicted page has stale mapping", got)
	}
	for x := range 8 {
		for y := range 4 {
			c.Request(Page{0, x, y})
		}
	}
	if c.Stats().Pending != 8 {
		t.Fatal("queue bound", c.Stats())
	}
	c.Update(200)
	if c.Stats().Resident != 4 || len(c.Dirty) != 2 {
		t.Fatal("capacity exceeded")
	}
}

func TestSVTTableIncrementalUpdates(t *testing.T) {
	c := fixture(t, 771, 383, 3)
	gpu := image.NewNRGBA(c.Table.Rect)
	draw.Draw(gpu, gpu.Rect, c.Table, image.Point{}, draw.Src)
	c.SetFeedbackID(0x123)
	for _, page := range []Page{{1, 0, 0}, {1, 1, 0}, {0, 2, 1}, {2, 0, 0}, {1, 2, 1}, {0, 0, 0}, {0, 3, 1}, {0, 5, 1}, {2, 1, 0}, {1, 1, 0}} {
		if !c.Request(page) {
			t.Fatal("request", page)
		}
		if ok, err := c.Update(1); !ok || err != nil {
			t.Fatal("load", err)
		}
		for _, r := range c.TableDirty {
			if !r.In(gpu.Rect) {
				t.Fatal("bad dirty range", r)
			}
			draw.Draw(gpu, r, c.Table, r.Min, draw.Src)
		}
		if !bytes.Equal(gpu.Pix, c.Table.Pix) || gpu.Pix[4] != 35 || gpu.Pix[5] != 1 {
			t.Fatal("dirty upload lost changes")
		}
		for m, l := range c.product.levels {
			for y := range l.rows {
				for x := range l.cols {
					i := gpu.PixOffset(x, y+l.tableY)
					if got, want := [4]byte(gpu.Pix[i:i+4]), c.lookup(m, x, y); got != want {
						t.Fatalf("stale address %d (%d,%d) after %v got %v want %v", m, x, y, page, got, want)
					}
				}
			}
		}
	}
	if ok, err := c.Update(2); ok || err != nil || len(c.Dirty)+len(c.TableDirty) != 0 {
		t.Fatal("idle cache had dirty uploads")
	}
}

func TestSVTNPOTAncestorAndMinimumSize(t *testing.T) {
	c := fixture(t, 513, 1, 3)
	if got := c.Table.NRGBAAt(2, 1); got.A != 0 {
		t.Fatal("ambiguous NPOT parent should require UV lookup", got)
	}
	if !c.Request(Page{1, 1, 0}) {
		t.Fatal("request")
	}
	c.Update(1)
	if got := c.Table.NRGBAAt(3, 1); got.A != 255 || got.B != 1 {
		t.Fatal("single ancestor not resolved", got)
	}
	tiny := fixture(t, 1, 1, 2)
	if tiny.Table.Rect != image.Rect(0, 0, 2, 2) || tiny.Stats().Resident != 1 || tiny.Fallback().Rect != image.Rect(0, 0, 1, 1) {
		t.Fatal("tiny fallback")
	}
	if _, err := NewCache(tiny.product, 999); err == nil {
		t.Fatal("invalid side accepted")
	}
}
