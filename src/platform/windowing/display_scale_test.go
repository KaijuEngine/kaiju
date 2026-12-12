package windowing

import (
	"os"
	"testing"

	"kaijuengine.com/rendering"
)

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
