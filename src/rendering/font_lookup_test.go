/******************************************************************************/
/* font_lookup_test.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"bytes"
	"encoding/binary"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

// Tests that text layout asks the font cache for faces and measurements
// without allocating once the faces are loaded, and that a cache without a
// renderer still measures text.

// testFontBin encodes a font .bin with the given advance for each rune.
func testFontBin(t *testing.T, advances map[rune]float32) []byte {
	t.Helper()
	var out bytes.Buffer
	write := func(v any) {
		if err := binary.Write(&out, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	write(int32(len(advances)))
	write(int32(64)) // atlas width
	write(int32(64)) // atlas height
	write(fontBinMetrics{EMSize: 1, LineHeight: 1.25, Ascender: 0.9, Descender: -0.3})
	for r, advance := range advances {
		write(uint32(r))
		write(advance)
		write([4]float32{0, -0.2, advance, 0.8}) // plane bounds
		write([4]float32{0, 0, 8, 8})            // atlas bounds
	}
	return out.Bytes()
}

func newTestFontCache(t *testing.T) *FontCache {
	t.Helper()
	advances := map[rune]float32{'a': 0.5, 'b': 0.6, ' ': 0.25, '-': 0.3, '_': 0.4}
	cache := NewFontCache(nil, assets.NewMockDB(map[string][]byte{
		"Plain.bin":      testFontBin(t, advances),
		"Styled.bin":     testFontBin(t, advances),
		"Styled.css.bin": testFontBin(t, advances),
	}))
	return &cache
}

// TestFontCacheMeasuresWithoutRenderer guards that a cache that was never
// given render caches loads a face's metrics, so headless layout measures
// text, and lays out no glyphs, having nothing to draw them with.
func TestFontCacheMeasuresWithoutRenderer(t *testing.T) {
	cache := newTestFontCache(t)
	if got := cache.MeasureString("Plain", "ab a", 10); got != 18.5 {
		t.Errorf("measured %v, want 18.5", got)
	}
	glyphs := 0
	cache.EachWrappedGlyph(nil, "ab a", 0, 0, 0, 10, 100, matrix.ColorWhite(), matrix.ColorWhite(),
		FontJustifyLeft, FontBaselineTop, matrix.Vec3{100, 20, 1}, true, false,
		"Plain", 0, 0, nil, false, func(TextGlyph) { glyphs++ })
	if glyphs != 0 {
		t.Errorf("laid out %d glyphs without render caches, want 0", glyphs)
	}
}

// TestFontCacheLookupsAllocationFree guards that the face lookups layout
// makes on every pass, and measuring wrapped text, allocate nothing once
// the faces are loaded.
func TestFontCacheLookupsAllocationFree(t *testing.T) {
	cache := newTestFontCache(t)
	if cache.CSSFace("Plain") != "Plain" || cache.CSSFace("Styled") != "Styled.css" {
		t.Fatalf("CSSFace picked %q and %q", cache.CSSFace("Plain"), cache.CSSFace("Styled"))
	}
	cases := map[string]func(){
		"CSSFace": func() {
			cache.CSSFace("Plain")
			cache.CSSFace("Styled")
		},
		"requireFace":    func() { cache.requireFace("Styled.css") },
		"CSSLineMetrics": func() { cache.CSSLineMetrics("Styled", 14, 20) },
		"MeasureWrappedString": func() {
			cache.MeasureWrappedString("Plain", "ab ab ab ab-ab\nab", 14, 30, 0, 0.5, true)
		},
	}
	for name, lookup := range cases {
		lookup()
		if allocs := testing.AllocsPerRun(100, lookup); allocs != 0 {
			t.Errorf("%s: %v allocations, want 0", name, allocs)
		}
	}
}

// TestFontFaceStylingAllocationFree guards that restyling text to a
// built-in face, or to the face it already has, allocates nothing: CSS sets
// the weight and style of text on every restyle.
func TestFontFaceStylingAllocationFree(t *testing.T) {
	custom := FontFace("Custom-SemiBold")
	allocs := testing.AllocsPerRun(100, func() {
		if FontRegular.AsSemiBold() != FontSemiBold || FontSemiBold.AsSemiBold() != FontSemiBold ||
			FontBoldItalic.RemoveBold() != FontItalic || FontBold.AsItalic() != FontBoldItalic ||
			FontLight.AsRegular() != FontRegular || custom.AsSemiBold() != custom {
			t.Fatal("restyled to the wrong face")
		}
	})
	if allocs != 0 {
		t.Errorf("%v allocations restyling faces, want 0", allocs)
	}
	if got := custom.AsBold(); got != "Custom-Bold" {
		t.Errorf("custom AsBold = %q", got)
	}
}
