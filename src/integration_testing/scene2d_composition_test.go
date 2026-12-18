//go:build editor && debug

package integration_testing

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/matrix"
)

func checkCompositionFrames(t *testing.T, scene, label string, read func(...string) []byte) {
	t.Helper()
	decode := func(data []byte) image.Image {
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	for _, pair := range [][2]string{{"preview", "framing"}, {"aspect", "aspect"}} {
		a, b := read(pair[0]+".png"), read(label, pair[1]+".png")
		_, rms, _, err := automation.CompareStudioPNGs(a, b)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s %s: editor vs Play RMS %.5f", label, pair[1], rms)
		if rms > .025 {
			t.Errorf("%s %s: camera mismatch %.5f", label, pair[1], rms)
		}
		for _, data := range [][]byte{a, b} {
			img := decode(data)
			size := img.Bounds().Size()
			// Reject equally empty captures, off-center letterboxes and lost sprites.
			if size.X == 800 {
				for _, pt := range []image.Point{{10, 240}, {400, 30}, {780, 240}, {400, 445}} {
					r, g, b, _ := img.At(pt.X, pt.Y).RGBA()
					if r|g|b > 0x1000 {
						t.Fatalf("expected letterbox at %v, got %x %x %x", pt, r, g, b)
					}
				}
			}
			beacon := brightBounds(t, img, image.Rect(size.X/2-30, size.Y/2-130, size.X/2+30, size.Y/2-32), false)
			if matrix.Abs(beacon.Min.X+beacon.Max.X-size.X) > 4 {
				t.Fatalf("off-center Beacon %v", beacon)
			}
		}
	}
	if scene != "Pan" || label != "baseline" {
		return
	}
	// A one-design-pixel move shifts the world by exactly two output pixels.
	// At one unit, the sky moves half as far and the camera-relative light stays put.
	var first [3]image.Rectangle
	for i, shot := range []string{"framing", "subpixel", "pixel", "moving"} {
		img := decode(read(label, shot+".png"))
		found := [3]image.Rectangle{
			brightBounds(t, img, image.Rect(240, 45, 360, 125), false),
			brightBounds(t, img, image.Rect(60, 45, 160, 125), false),
			brightBounds(t, img, image.Rect(395, 80, 550, 195), true),
		}
		if i == 0 {
			first = found
			continue
		}
		shift := []int{0, 0, 2, 40}[i]
		if found[0] != first[0].Sub(image.Pt(shift, 0)) || found[1] != first[1] {
			t.Errorf("%s world and relative light bounds %v, starting at %v", shot, found, first)
		}
		if i == 3 && found[2] != first[2].Sub(image.Pt(20, 0)) {
			t.Errorf("parallax sun %v, starting at %v", found[2], first[2])
		}
	}
}

func brightBounds(t *testing.T, img image.Image, area image.Rectangle, sun bool) image.Rectangle {
	t.Helper()
	var result image.Rectangle
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r > 0xd000 && g > 0x9900 && (b > 0x8800) == sun {
				result = result.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if result.Empty() {
		t.Fatalf("missing bright object in %v", area)
	}
	return result
}
