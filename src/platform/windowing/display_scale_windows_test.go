package windowing

import (
	"testing"

	"kaijuengine.com/platform/windowing/internal/win32"
	"kaijuengine.com/rendering"
)

func TestWin32DisplayScaleChange(t *testing.T) {
	for _, auto := range []bool{false, true} {
		w := Window{width: 800, height: 600, automaticScaling: auto, displayScale: 1}
		changes := 0
		w.OnDisplayScaleChanged.Add(func() { changes++ })
		w.dpmmCache.Store(1)
		for _, dpi := range []int32{144, 144, 120} {
			w.processWin32Event(win32.Event{Kind: win32.DPIChanged, DPI: dpi})
		}
		if w.DisplayScale() != 1.25 || w.dpmmCache.Load() != 0 {
			t.Fatal("stale display metrics")
		}
		if auto && !rendering.HasUIScaleOverride() {
			if changes != 2 || w.ScalePixels(12) != 15 {
				t.Errorf("got %d changes, scale %g", changes, w.UIScale())
			}
		} else if changes != 0 || w.UIScale() != rendering.UIScale {
			t.Error("DPI change disrupted a fixed scale")
		}
	}
}
