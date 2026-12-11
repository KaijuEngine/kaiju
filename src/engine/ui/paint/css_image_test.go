package paint

import (
	"os"
	"regexp"
	"testing"
)

func TestNESDataURLDecoding(t *testing.T) {
	const svg = `data:image/svg+xml;utf8,<svg xmlns="http://www.w3.org/2000/svg" width="5" height="5"><path d="M2 1 h1 v1 h-1 z" fill="rgb(33,37,41)"/></svg>`
	im, err := DecodeCSSImage(svg)
	if err != nil {
		t.Fatal(err)
	}
	if c := im.NRGBAAt(2, 1); c.R != 33 || c.G != 37 || c.B != 41 || c.A != 255 {
		t.Fatalf("wrong source pixel %v", c)
	}
	if im.NRGBAAt(1, 1).A != 0 {
		t.Fatal("outside source is not transparent")
	}
}
func TestNESSVGCorpusSources(t *testing.T) {
	b, err := os.ReadFile("../markup/css/testdata/nes.min.css")
	if err != nil {
		t.Fatal(err)
	}
	matches := regexp.MustCompile(`url\('(data:image/svg\+xml;utf8,[^']+)'\)`).FindAllSubmatch(b, -1)
	if len(matches) != 21 {
		t.Fatalf("got %d SVG URLs", len(matches))
	}
	for i, m := range matches {
		im, err := DecodeCSSImage(string(m[1]))
		if err != nil {
			t.Fatalf("source %d: %v", i, err)
		}
		if im.Bounds().Dx() != 5 && im.Bounds().Dx() != 8 {
			t.Fatal("bad dimensions")
		}
	}
}
