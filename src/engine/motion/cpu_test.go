package motion

import (
	"context"
	"image"
	"image/color"
	"sync/atomic"
	"testing"

	"kaijuengine.com/matrix"
)

// Deliberately reverse one triangle. A pixel center lies on the shared
// diagonal at every row and must be blended once, never twice.
func sampleSquare(size matrix.Float, p ink) []triangle {
	verts := [4]vertex{}
	for i, uv := range []matrix.Vec2{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
		verts[i] = vertex{pos: uv.Scale(size), uv: uv, grad: uv, coverage: 1}
	}
	return []triangle{
		{[3]vertex{verts[0], verts[1], verts[2]}, p},
		{[3]vertex{verts[0], verts[3], verts[2]}, p},
	}
}

func TestRasterCoverage(t *testing.T) {
	tris := sampleSquare(8, ink{a: matrix.Color{1, 0, 0, .5}})
	img, err := raster(t.Context(), 8, 8, tris)
	if err != nil {
		t.Fatal(err)
	}
	for y := range 8 {
		for x := range 8 {
			if got := img.RGBAAt(x, y); got != (color.RGBA{128, 0, 0, 128}) {
				t.Fatalf("coverage (%d,%d) %v", x, y, got)
			}
		}
	}
	tris = append(tris, sampleSquare(8, ink{a: matrix.Color{0, 0, 1, 1}, blend: Additive})...)
	tris = append(tris, sampleSquare(8, ink{a: matrix.Color{1, 0, 0, .5}, blend: Multiply})...)
	img, err = raster(t.Context(), 8, 8, tris)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.RGBAAt(0, 0); got != (color.RGBA{128, 0, 128, 255}) {
		t.Fatal(got)
	}
	dst := []byte{128, 0, 0, 128}
	over(dst, matrix.Color{1, 0, 0, .5}, Additive)
	if dst[0] != 255 || dst[3] != 255 {
		t.Fatal("invalid premultiplied additive result", dst)
	}
}

func TestRasterPaint(t *testing.T) {
	p := ink{kind: iRect, half: matrix.Vec2{8, 8}, a: matrix.ColorRed(), b: matrix.ColorWhite(), gradient: 1, radius: 4}
	at := func(x, y matrix.Float) matrix.Color {
		return shade(&p, matrix.Vec2{x, y}, matrix.Vec2{.25, 0}, matrix.Vec2{1, 0}, matrix.Vec2{0, 1}, 0)
	}
	if at(0, 0) != (matrix.Color{1, .25, .25, 1}) || at(8, 8)[3] != 0 || at(8, 0)[3] != .5 {
		t.Fatal("rounded corner, gradient or antialiasing")
	}
	p.kind, p.gradient, p.stroke = iEllipse, 2, 2
	if at(0, 0)[3] != 0 || at(8, 0)[3] != 1 || at(10, 0)[3] != 0 {
		t.Fatal("stroke")
	}
	p.blur = 1
	if d := matrix.Abs(at(10, 0)[3] - .60653); d > 1e-4 {
		t.Fatal("glow", d)
	}
}

func TestRasterTextures(t *testing.T) {
	texture := image.NewRGBA(image.Rect(0, 0, 2, 1))
	texture.SetRGBA(0, 0, color.RGBA{128, 0, 0, 128})
	texture.SetRGBA(1, 0, color.RGBA{0, 255, 255, 255})
	p := ink{kind: iImage, a: matrix.ColorWhite(), pixels: texture}
	img, err := raster(t.Context(), 2, 2, sampleSquare(2, p))
	if err != nil {
		t.Fatal(err)
	}
	if img.RGBAAt(0, 1) != texture.RGBAAt(0, 0) || img.RGBAAt(1, 1) != texture.RGBAAt(1, 0) {
		t.Fatal("alpha or UV mismatch", img.Pix)
	}
	p.kind, p.half = iText, matrix.Vec2{4, 4}
	img, err = raster(t.Context(), 2, 2, sampleSquare(2, p))
	if err != nil {
		t.Fatal(err)
	}
	if img.RGBAAt(0, 1).A != 0 || img.RGBAAt(1, 1).A != 255 {
		t.Fatal("MSDF median", img.Pix)
	}
}

func TestRasterLimits(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := raster(ctx, 1, 1, nil); err != context.Canceled {
		t.Fatal("cancel", err)
	}
	if _, err := raster(t.Context(), maxRasterSize+1, 1, nil); err == nil {
		t.Fatal("oversized request")
	}
	dst := image.NewRGBA(image.Rect(0, 0, 2, 2))
	tris := sampleSquare(2, ink{})
	var work atomic.Int64
	work.Store(3)
	if err := rasterTriangle(t.Context(), dst, &tris[0], 0, 1, &work); err != nil {
		t.Fatal("charged rows outside the stripe", err)
	}
	if err := rasterTriangle(t.Context(), dst, &tris[0], 1, 2, &work); err == nil {
		t.Fatal("unbounded work")
	}
	tris[0].v[0].pos[0] = matrix.NaN()
	if _, err := raster(t.Context(), 2, 2, tris); err == nil {
		t.Fatal("non-finite geometry")
	}
}
