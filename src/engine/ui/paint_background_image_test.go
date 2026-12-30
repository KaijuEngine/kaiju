package ui

import (
	"image"
	"testing"

	"kaijuengine.com/engine/ui/paint"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func TestBackgroundMultiplyAndIndependentBorder(t *testing.T) {
	s := newPaintRoot(t)
	p := s.addPanel(s.content, 100, 50, false)
	s.giveBackground(p)
	p.EnableCSSPaint()
	p.SetCSSBackgroundColor(matrix.ColorRed())
	ns := textures.NineSlice{Left: 3, Right: 3, Top: 2, Bottom: 2}
	p.SetCSSBackgroundImage(s.tex, &ns)
	p.SetBackgroundMultiply(true)
	s.settle()
	draw := func(slot int) *orderedPanel {
		t.Helper()
		r := s.man.native.records[p.Base()]
		if r == nil || slot >= len(r.slots) || r.slots[slot] == nil || !r.slots[slot].instance.Base().IsInView() {
			t.Fatalf("missing panel slot %d", slot)
		}
		return r.slots[slot].instance.(*orderedPanel)
	}
	// Existing nine-slices keep the fill beneath the tinted image.
	if draw(0).FgColor != matrix.ColorRed() || draw(0).BorderLen != (matrix.Vec2{}) || draw(1).BorderLen != (matrix.Vec2{3, 2}) {
		t.Fatal("multiply lost the default nine-slice fill")
	}
	ns.PreserveTransparency = true
	p.SetCSSBackgroundImage(s.tex, &ns)
	s.frame()
	// With preservation enabled the image becomes the first draw.
	if got := draw(0); got.FgColor != matrix.ColorRed() || got.BorderLen != (matrix.Vec2{3, 2}) || got.UVs != (matrix.Vec4{0, 0, 1, 1}) {
		t.Fatalf("wrong slice tint %v edges %v UVs %v", got.FgColor, got.BorderLen, got.UVs)
	}
	// A white frame on a dark panel must remain white, even with multiply.
	*s.host.TextureCache() = rendering.NewTextureCache(nil, s.host.AssetDatabase())
	b := paint.DefaultBorderImage()
	b.Source = image.NewNRGBA(image.Rect(0, 0, 6, 6))
	for i := range b.Source.Pix {
		b.Source.Pix[i] = 255
	}
	for i := range 4 {
		b.Slice[i] = paint.Metric{Value: 2}
		b.Width[i] = paint.Metric{Unit: "auto"}
	}
	p.SetBorderImage(b)
	p.SetCSSBackgroundColor(matrix.ColorRGBInt(33, 37, 41))
	s.frame()
	if got := draw(1).FgColor; got != matrix.ColorWhite() {
		t.Errorf("border tinted %v", got)
	}
	if got := draw(0); got.FgColor != p.CSSBackgroundColor() || got.BorderLen != (matrix.Vec2{3, 2}) {
		t.Errorf("lost background tint or slices %v %v", got.FgColor, got.BorderLen)
	}
	p.SetCSSBackgroundColor(matrix.Color{0, 0, 1, 0.5})
	s.frame()
	// A partial tint changes RGB without reducing the image's opacity.
	if draw(0).FgColor != (matrix.Color{0.5, 0.5, 1, 1}) {
		t.Error("partial backdrop alpha applied incorrectly")
	}
	s.requirePaintMatchesFullWalk("partial backdrop")
	p.SetCSSBackgroundColor(matrix.Color{})
	s.frame()
	if draw(0).FgColor != matrix.ColorWhite() {
		t.Error("transparent backdrop should preserve image")
	}
	s.requirePaintMatchesFullWalk("transparent backdrop")
	p.SetCSSBackgroundColor(matrix.ColorRed())
	p.SetBackgroundMultiply(false)
	s.frame()
	if draw(0).FgColor != matrix.ColorRed() || draw(1).FgColor != matrix.ColorWhite() {
		t.Error("normal must keep the fill and leave the image untinted")
	}
	s.requirePaintMatchesFullWalk("normal")
	p.SetCSSBackgroundImage(s.tex, nil)
	p.SetBackgroundMultiply(true)
	p.shaderData.UVs = matrix.Vec4{0.25, 0, 0.5, 1}
	s.frame()
	if got := draw(1); draw(0).FgColor != matrix.ColorRed() || got.FgColor != matrix.ColorRed() || got.BorderLen != (matrix.Vec2{}) || got.UVs != p.shaderData.UVs {
		t.Error("plain multiply image must keep its fill, tint and atlas UVs without slicing")
	}
	p.ClearCSSBackgroundImage()
	s.frame()
	if draw(0).FgColor != matrix.ColorRed() || p.HasCSSBackgroundImage() {
		t.Error("removing the URL did not uncover the panel color")
	}
}

func TestBackgroundSliceScale(t *testing.T) {
	s := newPaintRoot(t)
	p := s.addPanel(s.content, 100, 50, false)
	s.giveBackground(p)
	p.EnableCSSPaint()
	p.SetCSSBackgroundColor(matrix.ColorRed())
	ns := textures.NineSlice{Left: 4, Right: 4, Top: 4, Bottom: 4, DisplayScale: 0.44}
	p.SetCSSBackgroundImage(s.tex, &ns)
	s.settle()
	r := s.man.native.records[p.Base()]
	if r == nil || len(r.slots) < 2 || r.slots[1] == nil || !r.slots[1].instance.Base().IsInView() {
		t.Fatalf("missing scaled slice slot")
	}
	check := func(want matrix.Vec2) {
		t.Helper()
		draw := s.man.native.records[p.Base()].slots[1].instance.(*orderedPanel)
		if !matrix.Vec2ApproxTo(draw.BorderLen, want, 0.00001) {
			t.Fatalf("destination edges %v, want %v", draw.BorderLen, want)
		}
		// Match ui_nine.frag's source UV boundaries, not just the destination.
		uv := matrix.Vec2{draw.BorderLen[0] / draw.Size2D[2], draw.BorderLen[1] / draw.Size2D[3]}
		source := matrix.Vec2{matrix.Float(ns.Left) / matrix.Float(s.tex.Width), matrix.Float(ns.Top) / matrix.Float(s.tex.Height)}
		if !matrix.Vec2ApproxTo(uv, source, 0.00001) {
			t.Fatalf("source cut moved to %v, want %v", uv, source)
		}
	}
	check(matrix.Vec2{1.76, 1.76})
	p.SetBackgroundSliceScale(2)
	s.frame()
	check(matrix.Vec2{8, 8})
	p.SetBackgroundSliceScale(0)
	s.frame()
	check(matrix.Vec2{1.76, 1.76})
	s.tex.Width = 64
	ns = textures.NineSlice{Left: 10, Right: 10, Top: 3, Bottom: 3}
	p.SetCSSBackgroundImage(s.tex, &ns)
	s.frame()
	check(matrix.Vec2{10, 3})
}

func TestRasterBackgroundScaleChange(t *testing.T) {
	s := newPaintRoot(t)
	p := s.addPanel(s.content, 100, 40, false)
	s.giveBackground(p)
	p.EnableCSSPaint()
	cache := s.host.TextureCache()
	*cache = rendering.NewTextureCache(nil, s.host.AssetDatabase())
	px := make([]byte, 16*16*4)
	for i := 0; i < 16*16; i++ {
		px[i*4] = byte(i % 16)
		px[i*4+3] = 255
	}
	if _, err := cache.InsertRawTexture(s.tex.Key, px, 16, 16, s.tex.Filter); err != nil {
		t.Fatal(err)
	}
	ns := textures.NineSlice{Left: 4, Right: 4, Top: 4, Bottom: 4, OmitCenter: true}
	p.SetCSSBackgroundImage(s.tex, &ns)
	s.settle()
	check := func(width int, lastSource byte) {
		t.Helper()
		tex := p.paintState(false).backgroundImage.effect.texture
		if tex == nil {
			t.Fatal("missing background raster")
		}
		d, err := cache.TexturePixels(tex.Key, tex.Filter)
		if err != nil {
			t.Fatal(err)
		}
		i := 4 * (d.Width*10 + width)
		if d.Mem[i-4] != lastSource || d.Mem[i-1] != 255 || d.Mem[i+3] != 0 {
			t.Fatalf("expected edge ending at %d with source %d, got %v", width, lastSource, d.Mem[i-4:i+4])
		}
	}
	check(4, 3)
	ns.DisplayScale = 0.5
	p.SetCSSBackgroundImage(s.tex, &ns)
	s.frame()
	check(2, 3)
	p.SetBackgroundSliceScale(1)
	s.frame()
	check(4, 3)
	p.SetBackgroundSliceScale(0)
	s.frame()
	check(2, 3)
}

func TestAsymmetricBackgroundSlice(t *testing.T) {
	s := newPaintRoot(t)
	cache := s.host.TextureCache()
	*cache = rendering.NewTextureCache(nil, s.host.AssetDatabase())
	px := make([]byte, 8*8*4)
	for i := 0; i < 64; i++ {
		px[i*4] = byte(i % 8)
		px[i*4+1] = byte(i / 8)
		px[i*4+3] = 255
	}
	tex, err := cache.InsertRawTexture("slice.png", px, 8, 8, textures.TextureFilterNearest)
	if err != nil {
		t.Fatal(err)
	}
	bg := cssBackgroundImage{texture: tex, slice: textures.NineSlice{Left: 1, Right: 3, Top: 2, Bottom: 1, OmitCenter: true, Repeat: "repeat"}}
	im, err := bg.raster(s.man, matrix.Vec2{20, 14}, bg.slice)
	if err != nil {
		t.Fatal(err)
	}
	if im.NRGBAAt(17, 1).R != 5 || im.NRGBAAt(0, 13).G != 7 || im.NRGBAAt(7, 6).A != 0 || im.NRGBAAt(17, 6).A != 255 {
		t.Fatal("wrong corners or center in asymmetric background")
	}
}
