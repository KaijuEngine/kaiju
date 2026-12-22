package gilab

import "testing"

func TestGuidedControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(1181, 509)
	click(286, 620)
	if !l.cache.guidedEnabled() {
		t.Fatal("door rebuild lost Guided")
	}
	click(840, 680)
	if !l.study.guided || !l.study.c.guidedEnabled() || l.study.localized || l.study.confidence || l.study.temporal || l.study.hold {
		t.Fatal("Measure did not preserve Guided as an exclusive policy")
	}
	click(970, 30)
	if !l.study.previousConfig.guided || !l.study.localized || l.study.c.guidedEnabled() {
		t.Fatal("Guided should toggle back to Localized")
	}
	click(970, 30)
	click(817, 30)
	if !l.study.previousConfig.guided || !l.study.c.confidenceEnabled() || l.study.guided {
		t.Fatal("Confidence did not replace Guided")
	}
	click(60, 30)
	click(502, 30)  // Flashlight
	click(337, 620) // Shutter
	click(807, 80)  // Rate
	for range 48 {
		l.Poll()
	}
	a := l.cache
	if !a.guidedEnabled() || !a.shutter || !a.temporal.active || l.overlay != refreshOverlay {
		t.Fatal("expected regional trust during motion")
	}
	var mapped int
	for i := range a.gathered {
		if a.batchSize(i) == 0 {
			continue
		}
		id := a.slots[i].id
		v, ok := a.regionalTrust(id)
		if !ok || !(v >= 0 && v <= 1) || v != a.localized.guided.trust[a.localized.region[id]] || a.rateColor(id) != ramp(coral, sky, mint, v) {
			t.Fatalf("incorrect trust on patch %d", id)
		}
		mapped++
	}
	if mapped == 0 {
		t.Fatal("no mapped receivers")
	}
	a.localized.ready = false
	if _, ok := a.regionalTrust(l.picked); ok {
		t.Fatal("untrained map displayed stale trust")
	}
	click(1181, 509)
	if !a.shutter || a.guidedEnabled() || a.localized == nil {
		t.Fatal("live toggle must preserve shutter and return to Localized")
	}
	click(1181, 509)
	click(1181, 680)
	if a.guidedEnabled() || a.localized == nil {
		t.Fatal("Localized did not replace Guided")
	}
}
