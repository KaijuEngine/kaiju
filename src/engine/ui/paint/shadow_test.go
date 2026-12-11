package paint

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestNESShadowFirstListedOnTop(t *testing.T) {
	s := []Shadow{{X: 4, Color: matrix.ColorRed()}, {X: 4, Color: matrix.ColorBlue()}}
	im, err := RasterShadows(s, 2, 2, matrix.Vec4{}, false)
	if err != nil {
		t.Fatal(err)
	}
	c := im.NRGBAAt(4, 0)
	if c.R != 255 || c.B != 0 || c.A != 255 {
		t.Fatalf("first shadow not on top: %v", c)
	}
	if c := im.NRGBAAt(0, 0); c.A != 0 {
		t.Fatalf("outer shadow leaked into transparent border interior: %v", c)
	}
}
func TestNESInsetShadowClipsToPadding(t *testing.T) {
	im, err := RasterShadows([]Shadow{{X: -4, Y: -4, Inset: true, Color: matrix.ColorRed()}}, 20, 20, matrix.Vec4{2, 2, 2, 2}, true)
	if err != nil {
		t.Fatal(err)
	}
	if im.NRGBAAt(17, 10).A != 255 || im.NRGBAAt(10, 10).A != 0 || im.NRGBAAt(19, 10).A != 0 {
		t.Fatal("inset should cover right padding edge only, not border or center")
	}
}
