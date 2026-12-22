package svg

import (
	"image"
	"image/color"
	"testing"
)

func renderSample(t *testing.T, xml string, w, h int) *image.NRGBA {
	t.Helper()
	doc, err := Parse([]byte(xml))
	if err != nil {
		t.Fatal(err)
	}
	out, err := doc.Rasterize(w, h)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRasterViewport(t *testing.T) {
	for _, tc := range []struct {
		source       string
		w, h, rw, rh int
	}{
		{`<svg/>`, 0, 0, 300, 150},
		{`<svg width="1in" height="2.54cm"/>`, 0, 0, 96, 96},
		{`<svg viewBox="2 0 64 32"/>`, 0, 0, 64, 32},
		{`<svg width="100%" height="100%" viewBox="0 0 64 32"/>`, 0, 0, 64, 32},
		{`<svg width="80" viewBox="0 0 64 32"/>`, 0, 0, 80, 40},
		{`<svg height="20" viewBox="0 0 64 32"/>`, 0, 0, 40, 20},
		{`<svg width="200" height="100"/>`, 128, 0, 128, 64},
		{`<svg viewBox="0 0 24 24"/>`, 0, 15, 15, 15},
	} {
		d, err := Parse([]byte(tc.source))
		if err != nil {
			t.Fatal(err)
		}
		w, h, err := d.RasterSize(tc.w, tc.h)
		if err != nil || w != tc.rw || h != tc.rh {
			t.Errorf("RasterSize(%s) %dx%d, want %dx%d: %v", tc.source, w, h, tc.rw, tc.rh, err)
		}
	}
	img := renderSample(t, `<svg viewBox="10 -4 4 2"><rect x="10" y="-4" width="4" height="2"/></svg>`, 8, 8)
	if img.NRGBAAt(0, 1).A != 0 || img.NRGBAAt(7, 2).A != 255 || img.NRGBAAt(7, 6).A != 0 {
		t.Fatal("default viewBox did not center artwork")
	}
	img = renderSample(t, `<svg viewBox="10 -4 4 2" preserveAspectRatio="none"><rect x="10" y="-4" width="4" height="2"/></svg>`, 8, 8)
	if img.NRGBAAt(7, 0).A != 255 || img.NRGBAAt(0, 7).A != 255 {
		t.Fatal("non-uniform viewBox scaling")
	}
}

func TestRasterStyleAndUse(t *testing.T) {
	img := renderSample(t, `<svg width="32" height="24">
 <style>g > .part {fill: red} .part {fill: blue} #base {color:rgb(0,255,0)}</style>
 <defs><g id="base"><rect class="part" width="8" height="4" fill="white"/>
 <rect class="part" x="8" width="8" height="4" style="fill:currentColor"/></g></defs>
 <use href="#base" x="1" y="2" transform="translate(24,2) rotate(90)" />
 <rect width="4" height="4" fill="red" display="none"/>
 </svg>`, 0, 0)
	for point, want := range map[image.Point]color.NRGBA{
		{0, 0}: {}, {20, 5}: {255, 0, 0, 255}, {20, 13}: {0, 255, 0, 255}, {20, 19}: {},
	} {
		if got := img.NRGBAAt(point.X, point.Y); got != want {
			t.Errorf("at %v got %v want %v", point, got, want)
		}
	}
}

func TestRasterSymbol(t *testing.T) {
	img := renderSample(t, `<svg width="16" height="16"><symbol id="icon" viewBox="0 0 4 4"><rect x="2" width="8" height="4"/></symbol><use href="#icon" fill="red" x="2" y="2" width="8" height="8"/></svg>`, 0, 0)
	if img.NRGBAAt(5, 3).A != 0 || img.NRGBAAt(6, 3).R != 255 || img.NRGBAAt(10, 3).A != 0 {
		t.Fatal("invalid symbol viewport")
	}
}

func TestRasterGroupsAndClips(t *testing.T) {
	img := renderSample(t, `<svg width="12" height="12">
 <defs><clipPath id="half"><rect width="50%" height="100%"/></clipPath></defs>
 <g opacity=".5" clip-path="url(#half)" fill="#f00">
 <rect width="12" height="12"/>
 <rect y="4" width="12" height="8" fill="#00f"/>
 </g>
 <rect y="8" width="12" height="4" fill="rgba(255,0,0,.5)"/>
 </svg>`, 0, 0)
	for point, want := range map[image.Point]color.NRGBA{
		{2, 1}: {255, 0, 0, 128}, {2, 5}: {0, 0, 255, 128}, {6, 5}: {}, {2, 9}: {170, 0, 85, 192},
	} {
		if got := img.NRGBAAt(point.X, point.Y); got != want {
			t.Errorf("at %v got %v want %v", point, got, want)
		}
	}
}

func TestRasterStrokeAtTwoSizes(t *testing.T) {
	d, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" color="#7c3aed" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 12 H20 M12 4 V20"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{24, 96} {
		img, err := d.Rasterize(size, 0)
		if err != nil {
			t.Fatal(err)
		}
		if img.Rect.Dy() != size || img.NRGBAAt(size/2, size/2) != (color.NRGBA{124, 58, 237, 255}) || img.NRGBAAt(0, 0).A != 0 {
			t.Fatalf("incorrect stroke or alpha at %d px", size)
		}
		// A caller mutating a returned texture must not mutate the source.
		clear(img.Pix)
	}
}

func TestRasterGradients(t *testing.T) {
	img := renderSample(t, `<svg width="10" height="12"><defs>
 <linearGradient id="linear"><stop stop-color="#f00"/>
 <stop offset="100%" style="stop-color:blue;stop-opacity:0.5"/></linearGradient>
 <linearGradient id="flip" href="#linear" gradientTransform="rotate(180 .5 .5)"/>
 <radialGradient id="radial" href="#linear"/>
 </defs>
 <rect width="10" height="1" fill="url(#linear)"/>
 <rect y="1" width="10" height="1" fill="url(#flip)"/>
 <rect y="2" width="10" height="10" fill="url(#radial)"/>
 </svg>`, 0, 0)
	a, b := img.NRGBAAt(0, 0), img.NRGBAAt(9, 0)
	if a.R < 235 || b.B < 235 || a.A <= b.A || img.NRGBAAt(0, 1) != b {
		t.Fatal(a, b, img.NRGBAAt(0, 1))
	}
	if img.NRGBAAt(5, 7).R < 210 || img.NRGBAAt(0, 2).B != 255 {
		t.Fatal("radial gradient")
	}
}

func TestRasterFailures(t *testing.T) {
	for _, body := range []string{`<use id="loop" href="#loop"/>`, `<text>Hi</text>`, `<g transform="bad(2)"/>`,
		`<circle r="1" fill="url(#missing)"/>`, `<g filter="url(#blur)"/>`, `<clipPath id="c"><g clip-path="url(#c)"/></clipPath><g clip-path="url(#c)"/>`} {
		d, err := Parse([]byte("<svg>" + body + "</svg>"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Rasterize(32, 16); err == nil {
			t.Fatalf("painted %s", body)
		}
	}
	d, _ := Parse([]byte("<svg/>"))
	if _, err := d.Rasterize(8192, 8192); err == nil {
		t.Fatal("excessive canvas accepted")
	}
}

func TestRasterExpandsOnlyBoundedLocalReferences(t *testing.T) {
	img := renderSample(t, `<svg xmlns="http://www.w3.org/2000/svg"><other:view xmlns:other="urn:editor"><rect width="300" height="150"/></other:view></svg>`, 1, 1)
	if img.NRGBAAt(0, 0).A != 0 {
		t.Fatal("foreign metadata was painted")
	}
	p := painter{expandedBytes: 64 << 20}
	if p.charge(map[string]string{"d": "M0 0"}) {
		t.Fatal("expanded attributes escaped work limit")
	}
}
