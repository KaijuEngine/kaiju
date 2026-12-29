package windowing

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/rendering"
)

func TestFixedUIScale(t *testing.T) {
	w := Window{automaticScaling: true, displayScale: 1.5}
	game := Window{displayScale: 1.5}
	changes := 0
	w.OnDisplayScaleChanged.Add(func() { changes++ })
	w.SetUIScaleOverride(1.5)
	if changes != 0 {
		t.Fatal("setting the current scale should not trigger layout")
	}
	w.displayScale = 2
	w.SetUIScaleOverride(1.75)
	w.SetUIScaleOverride(1.75)
	w.SetUIScaleOverride(-1)
	w.SetUIScaleOverride(float32(math.NaN()))
	w.SetUIScaleOverride(float32(math.Inf(1)))
	if rendering.HasUIScaleOverride() {
		if w.UIScale() != rendering.UIScale || changes != 0 {
			t.Fatal("environment override lost priority")
		}
		return
	}
	if changes != 1 || w.ScalePixels(100) != 175 || game.UIScale() != 1 {
		t.Fatalf("fixed scale %g, game scale %g, changes %d", w.UIScale(), game.UIScale(), changes)
	}
	w.SetUIScaleOverride(0)
	if w.UIScale() != 2 || changes != 2 {
		t.Fatal("automatic did not restore current monitor scale")
	}
}

func TestWindowScaleIsolation(t *testing.T) {
	first := Window{automaticScaling: true, displayScale: 1.75}
	second := Window{automaticScaling: true, displayScale: 2}
	game := Window{displayScale: 1.75}
	wantFirst, wantSecond := float32(1.75), float32(2)
	if rendering.HasUIScaleOverride() {
		wantFirst, wantSecond = rendering.UIScale, rendering.UIScale
	}
	if os.Getenv("KAIJU_UI_SCALE") == "1" {
		wantFirst, wantSecond = 1, 1
	}
	if first.DisplayScale() != 1.75 || second.DisplayScale() != 2 || first.ScalePixels(100) != 100*wantFirst || second.UIScale() != wantSecond || game.UIScale() != rendering.UIScale {
		t.Fatalf("unexpected UI scales %g %g %g", first.UIScale(), second.UIScale(), game.UIScale())
	}
}
