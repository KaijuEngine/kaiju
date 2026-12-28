package motion

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

func samplePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 128})
	img.SetNRGBA(1, 1, color.NRGBA{B: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageCropAndCache(t *testing.T) {
	db := assets.NewMockDB(map[string][]byte{"opaque-key": samplePNG(t)})
	c := New(400, 300)
	s := c.Image("opaque-key", 4, 2, 6, 10).UV(1, 0, .5, 1)
	if _, err := c.media.layout(nil, s); err == nil {
		t.Fatal("missing database accepted")
	}
	c.SetAssets(db)
	quads, err := c.media.layout(nil, s)
	if err != nil || len(quads) != 1 {
		t.Fatalf("image: %d quads, %v", len(quads), err)
	}
	q := quads[0]
	wantPos := [4]matrix.Vec2{{4, 2}, {10, 2}, {10, 12}, {4, 12}}
	wantUV := [4]matrix.Vec2{{1, 0}, {.5, 0}, {.5, 1}, {1, 1}}
	if q.tex != nil || q.pos != wantPos || q.uv != wantUV || q.opacity != 1 ||
		q.pixels.At(0, 0) != (color.RGBA{R: 128, A: 128}) || q.pixels.At(1, 1) != (color.RGBA{B: 255, A: 255}) {
		t.Fatalf("unexpected image quad %+v", q)
	}
	db.RemoveFile("opaque-key")
	if cached, err := c.media.layout(nil, s); err != nil || cached[0].pixels != q.pixels {
		t.Errorf("cached image unavailable: %v", err)
	}
	c.SetAssets(db)
	if _, err := c.media.layout(nil, s); err == nil {
		t.Error("stale image survived SetAssets")
	}
	db.AddFile("opaque-key", []byte("invalid"))
	if _, err := c.media.layout(nil, s); err == nil {
		t.Error("invalid pixels accepted")
	}
}

func TestImageAndGlyphShareAsset(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 255, A: 128})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	const key = "Sample-Bold.png"
	db := testTextAssets(t)
	db.AddFile(key, buf.Bytes())
	for _, textFirst := range []bool{false, true} {
		c := New(2, 2)
		c.SetAssets(db)
		checkImage := func() {
			c.Image(key, 0, 0, 2, 2).Fill("#80ffff")
			img, err := c.Preview(t.Context(), 2, 2)
			if err != nil {
				t.Fatal(err)
			}
			if got := img.RGBAAt(1, 0); got != (color.RGBA{R: 64, A: 128}) {
				t.Fatalf("tinted image = %v, text first = %t", got, textFirst)
			}
		}
		if !textFirst {
			checkImage()
		}
		q, err := c.media.layout(nil, c.Text("A", 1).Font("Sample").Bold())
		if err != nil || len(q) != 1 {
			t.Fatalf("atlas: %d quads, %v", len(q), err)
		}
		if got := q[0].pixels.At(0, 0); got != (color.RGBA{R: 255, G: 255}) {
			t.Fatalf("lost glyph distances at zero alpha: %v", got)
		}
		if textFirst {
			c.Reset()
			checkImage()
		}
	}
}
