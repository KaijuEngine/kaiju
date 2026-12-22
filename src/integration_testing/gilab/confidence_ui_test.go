package gilab

import "testing"

func TestConfidenceControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(1181, 648)
	click(286, 620)
	if !l.cache.confidenceEnabled() {
		t.Fatal("door changes must preserve Confidence")
	}
	click(840, 680)
	if !l.study.confidence || l.study.hold || l.study.temporal || !l.study.c.confidenceEnabled() {
		t.Fatal("Measure lost Confidence or enabled another policy")
	}
	click(898, 30)
	if !l.study.temporal || !l.study.previousConfig.confidence || l.study.c.confidenceEnabled() {
		t.Fatal("Confidence should toggle back to Temporal")
	}
	click(898, 30)
	click(646, 30)
	if l.study.c.temporal != nil || !l.study.ranked || !l.study.previousConfig.confidence {
		t.Fatal("Ranked did not replace Confidence")
	}
	click(70, 30)
	click(502, 30) // Flashlight
	click(1181, 680)
	click(807, 80)
	a := l.cache
	initial := l.world.shutter
	for range 48 {
		l.Poll()
	}
	l.Draw()
	if !a.shutter || !initial.active || !l.sweeping() || l.world.shutter == initial || l.world.shutter != l.transport.shutter {
		t.Fatal("Shutter must animate in both worlds")
	}
	if !a.confidenceEnabled() || !a.temporal.active || l.overlay != refreshOverlay {
		t.Fatal("moving shutter lost confidence map")
	}
	var fresh, paired int
	for i := range a.gathered {
		ink := a.rateColor(a.slots[i].id)
		if a.predictive.tiles[i].reused == 0 {
			if ink != amber {
				t.Fatal("fresh batch should not show confidence")
			}
			fresh++
		} else {
			v := a.temporal.confidence[i]
			if !(v >= 0 && v <= 1) || ink != ramp(coral, sky, mint, v) {
				t.Fatalf("incorrect confidence color at %d for %v", i, v)
			}
			paired++
		}
	}
	if fresh == 0 || paired == 0 {
		t.Fatal("missing fresh or cached batches")
	}
	click(1181, 648)
	if a.temporal == nil || a.confidenceEnabled() || !a.shutter {
		t.Fatal("Temporal comparison lost shutter")
	}
	click(1181, 680)
	if a.shutter || l.world.shutter.active || l.transport.shutter.active || !l.sweeping() {
		t.Fatal("removing the shutter should leave the lamp moving")
	}
	click(1181, 680)
	click(395, 620)
	if a.shutter || l.world.shutter.active || l.transport.shutter.active || l.sweeping() {
		t.Fatal("stopping the sweep must clear the shutter")
	}
}
