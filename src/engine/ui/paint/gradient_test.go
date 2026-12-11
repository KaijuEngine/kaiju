package paint

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestNESGradientHardStops(t *testing.T) {
	red, blue := matrix.Color{1, 0, 0, 1}, matrix.Color{0, 0, 1, 1}
	g := Gradient{Degrees: 90, Stops: []GradientStop{{0, red}, {.5, red}, {.5, blue}, {1, blue}}}
	im, err := RasterGradients(8, 2, []GradientLayer{{Gradient: g, Width: 4, Height: 2, X: 1}})
	if err != nil {
		t.Fatal(err)
	}
	for x, want := range []bool{false, true, true, false, false, true, true, false} {
		c := im.NRGBAAt(x, 0)
		if (c.R == 255) != want || (c.B == 255) == want || c.A != 255 {
			t.Errorf("pixel %d is %v", x, c)
		}
	}
}
