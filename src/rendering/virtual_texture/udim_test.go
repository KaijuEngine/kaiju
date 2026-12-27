package virtual_texture

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestSparseUDIM(t *testing.T) {
	red, blue := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0, 255, 255}
	solid := func(n int, c color.NRGBA) *image.NRGBA {
		a := image.NewNRGBA(image.Rect(0, 0, n, n))
		draw.Draw(a, a.Rect, image.NewUniform(c), image.Point{}, draw.Src)
		return a
	}
	data, err := EncodeUDIM(map[int]*image.NRGBA{1001: solid(512, red), 1003: solid(32, blue), 1011: solid(64, blue)}, SRGB)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Width != 1536 || p.Height != 1024 || p.blocks[p.index(Page{X: 5, Y: 5})].length != 0 {
		t.Fatal("missing sparse page")
	}
	if _, err := p.Fallback(0); err == nil {
		t.Fatal("invalid size")
	}
	for _, size := range []int{1536, 480, 128} {
		img, err := p.Fallback(size)
		if err != nil {
			t.Fatal(err)
		}
		cell := img.Rect.Dx() / 3
		for pt, want := range map[image.Point]color.NRGBA{
			{cell / 2, cell / 2}: blue, {cell / 2, cell + cell/2}: red, {cell + cell/2, cell + cell/2}: {}, {2*cell + cell/2, cell + cell/2}: blue,
		} {
			if got := img.NRGBAAt(pt.X, pt.Y); got != want {
				t.Errorf("UDIM %d %v got %v want %v", size, pt, got, want)
			}
		}
	}
	if _, err := EncodeUDIM(map[int]*image.NRGBA{1000: solid(4, red)}, SRGB); err == nil {
		t.Fatal("bad index")
	}
}

func TestUDIMTailAveragesCells(t *testing.T) {
	one := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	one.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	data, err := EncodeUDIM(map[int]*image.NRGBA{1001: one, 1002: image.NewNRGBA(one.Rect)}, Linear)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	tail, err := p.Fallback(1)
	if err != nil {
		t.Fatal(err)
	}
	if got := tail.NRGBAAt(0, 0); got != (color.NRGBA{128, 0, 0, 128}) {
		t.Fatal(got)
	}
}
