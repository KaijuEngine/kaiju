package gilab

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestLocalizedControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(1181, 680) // Localized
	click(286, 620)  // Rebuild with a closed door.
	if l.cache.localized == nil || l.cache.confidenceEnabled() {
		t.Fatal("door change lost Localized")
	}
	click(840, 680) // Measure
	if !l.study.localized || l.study.c.localized == nil || l.study.confidence || l.study.hold || l.study.temporal {
		t.Fatal("Measure did not preserve Localized as an exclusive policy")
	}
	click(931, 30)
	if !l.study.previousConfig.localized || !l.study.c.confidenceEnabled() || l.study.localized {
		t.Fatal("Localized must toggle back to Confidence")
	}
	click(931, 30)
	click(762, 30) // Temporal
	if !l.study.previousConfig.localized || !l.study.temporal || l.study.c.localized != nil {
		t.Fatal("Temporal did not replace Localized")
	}
	click(70, 30)   // Return to live lab.
	click(502, 30)  // Flashlight
	click(337, 620) // Shutter
	click(807, 80)  // Rate
	for range 48 {
		l.Poll()
	}
	a := l.cache
	if a.localized == nil || !a.shutter || !a.temporal.active || l.overlay != refreshOverlay {
		t.Fatal("expected a live map under the moving shutter")
	}
	visible := false
	for i := range a.gathered {
		if a.batchSize(i) == 0 {
			continue
		}
		d := a.localized.drift[i]
		if a.rateColor(a.slots[i].id) != ramp(coral, raised, mint, .5+.5*d/(.05+matrix.Abs(d))) {
			t.Fatalf("incorrect local prediction color on tile %d", i)
		}
		visible = visible || d != 0
	}
	if !visible {
		t.Fatal("no local changes detected during sweep")
	}
	click(1181, 680)
	if !a.confidenceEnabled() || !a.shutter {
		t.Fatal("live toggle should preserve the shutter and return to Confidence")
	}
	click(1181, 680)
	click(130, 680) // Hold
	if a.localized != nil || a.temporal != nil || a.hold == nil {
		t.Fatal("Hold left predictive reconstruction active")
	}
	click(1181, 680)
	click(556, 680) // Disable spatial sampling.
	if a.localized != nil || a.temporal != nil || a.spatial != nil {
		t.Fatal("disabling spatial sampling retained Localized")
	}
}
