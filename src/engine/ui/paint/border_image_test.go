package paint

import (
	"image"
	"image/color"
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSVGProjectBorder(t *testing.T) {
	source, err := DecodeBorderTexture([]byte(`<svg viewBox="0 0 8 4"><path d="M0 0H4V4H0Z" fill="red"/></svg>`))
	if err != nil || source.Bounds() != image.Rect(0, 0, 8, 4) || source.NRGBAAt(1, 1).R != 255 || source.NRGBAAt(6, 1).A != 0 {
		t.Fatal(source, err)
	}
}

func TestNESBorderImageRegions(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 5, 5))
	for y := 0; y < 5; y++ {
		for x := 0; x < 5; x++ {
			source.SetNRGBA(x, y, color.NRGBA{255, 0, 0, 255})
		}
	}
	b := DefaultBorderImage()
	b.Source = source
	for i := range 4 {
		b.Slice[i] = Metric{2, ""}
		b.Width[i] = Metric{2, ""}
		b.Outset[i] = Metric{1, ""}
	}
	im, err := RasterBorderImage(b, 20, 16, matrix.Vec4{2, 2, 2, 2})
	if err != nil {
		t.Fatal(err)
	}
	if im.Bounds() != image.Rect(-2, -2, 22, 18) {
		t.Fatalf("outset not ink-only: %v", im.Bounds())
	}
	if im.NRGBAAt(-1, -1).A != 255 || im.NRGBAAt(10, 8).A != 0 {
		t.Fatal("nine-slice corners missing or unrequested center painted")
	}
}

func TestBorderImageSpaceCoversFractionalGaps(t *testing.T) {
	// A 10px slice fits two 4px tiles separated and surrounded by 2/3px gaps.
	for i, want := range []float64{1.0 / 3, 1, 1, 1, 2.0 / 3, 2.0 / 3, 1, 1, 1, 1.0 / 3} {
		_, coverage := borderTile(float64(i)+0.5, 10, 1, 4, "space")
		if math.Abs(coverage-want) > 1e-6 {
			t.Errorf("pixel %d: coverage %v, want %v", i, coverage, want)
		}
	}
	if _, coverage := borderTile(1, 2, 1, 4, "space"); coverage != 0 {
		t.Fatal("space painted a clipped partial tile")
	}
}
