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
	p.SetCSSBackgroundImage(s.tex, &textures.NineSlice{Left: 3, Right: 3, Top: 2, Bottom: 2})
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
	if got := draw(1); got.FgColor != matrix.ColorRed() || got.BorderLen != (matrix.Vec2{3, 2}) || got.UVs != (matrix.Vec4{0, 0, 1, 1}) {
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
	if got := draw(2).FgColor; got != matrix.ColorWhite() {
		t.Errorf("border tinted %v", got)
	}
	if got := draw(1); got.FgColor != p.CSSBackgroundColor() || got.BorderLen != (matrix.Vec2{3, 2}) {
		t.Errorf("lost background tint or slices %v %v", got.FgColor, got.BorderLen)
	}
	p.SetCSSBackgroundColor(matrix.Color{0, 0, 1, 0.5})
	s.frame()
	if draw(0).FgColor != p.CSSBackgroundColor() || draw(1).FgColor != (matrix.Color{0.5, 0.5, 1, 1}) {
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
	if draw(1).FgColor != matrix.ColorWhite() {
		t.Error("normal must leave image untinted")
	}
	s.requirePaintMatchesFullWalk("normal")
	p.SetCSSBackgroundImage(s.tex, nil)
	p.shaderData.UVs = matrix.Vec4{0.25, 0, 0.5, 1}
	s.frame()
	if got := draw(1); got.BorderLen != (matrix.Vec2{}) || got.UVs != p.shaderData.UVs {
		t.Error("plain image retained previous slices or lost atlas UVs")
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
	p.SetCSSBackgroundImage(s.tex, &textures.NineSlice{Left: 4, Right: 4, Top: 4, Bottom: 4})
	p.SetBackgroundSliceScale(0.44)
	s.settle()
	r := s.man.native.records[p.Base()]
	if r == nil || len(r.slots) < 2 || r.slots[1] == nil || !r.slots[1].instance.Base().IsInView() {
		t.Fatalf("missing scaled slice slot")
	}
	draw := r.slots[1].instance.(*orderedPanel)
	if got := draw.BorderLen; got != (matrix.Vec2{1.76, 1.76}) {
		t.Fatalf("scaled BorderLen = %v, want {1.76 1.76}", got)
	}
	// The raster path must draw corners at slice*scale, not slice.
	cache := s.host.TextureCache()
	*cache = rendering.NewTextureCache(nil, s.host.AssetDatabase())
	px := make([]byte, 8*8*4)
	for i := 0; i < 64; i++ {
		px[i*4] = byte(i % 8)
		px[i*4+1] = byte(i / 8)
		px[i*4+3] = 255
	}
	tex, err := cache.InsertRawTexture("slice-scale.png", px, 8, 8, textures.TextureFilterNearest)
	if err != nil {
		t.Fatal(err)
	}
	bg := cssBackgroundImage{texture: tex, slice: textures.NineSlice{Left: 4, Right: 4, Top: 4, Bottom: 4, OmitCenter: true}}
	im, err := bg.raster(s.man, matrix.Vec2{20, 20}, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	// Corner tiles are 2px (4 * 0.5): pixel (0,0) is the corner, (3,3)
	// is the first center pixel (OmitCenter -> transparent).
	if im.NRGBAAt(0, 0).A != 255 || im.NRGBAAt(3, 3).A != 0 {
		t.Fatalf("scaled raster corners wrong: (0,0) alpha %d, (3,3) alpha %d", im.NRGBAAt(0, 0).A, im.NRGBAAt(3, 3).A)
	}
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
	im, err := bg.raster(s.man, matrix.Vec2{20, 14}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if im.NRGBAAt(17, 1).R != 5 || im.NRGBAAt(0, 13).G != 7 || im.NRGBAAt(7, 6).A != 0 || im.NRGBAAt(17, 6).A != 255 {
		t.Fatal("wrong corners or center in asymmetric background")
	}
}
