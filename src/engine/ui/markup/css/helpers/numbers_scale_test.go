package helpers

import "testing"

type scaledWindow struct {
	testWindow
	scale float32
}

func (w scaledWindow) UIScale() float32 { return w.scale }

func TestWindowSpecificLengths(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2, 1} {
		w := scaledWindow{testWindow{width: 800, height: 400, dpmm: 4}, scale}
		for raw, want := range map[string]float32{"100px": 100 * scale, "2rem": 28 * scale, "2em": 28 * scale, "10vw": 80, "10vh": 40, "50%": 0.5, "2mm": 8} {
			if got := NumFromLength(raw, w); got != want {
				t.Errorf("%s at %g got %g want %g", raw, scale, got, want)
			}
		}
	}
}
