package gilab

import "testing"

func TestCorrectionControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(1184, 509) // Correction
	click(286, 620)  // Rebuild the door.
	if !l.cache.correctionEnabled() || l.cache.visibilityEnabled() || l.cache.guidedEnabled() {
		t.Fatal("door rebuild lost Correction")
	}
	click(840, 680) // Measure
	m := l.study
	if !m.correction || !m.c.correctionEnabled() || m.visibility || m.guided || m.localized || m.confidence || m.temporal || m.hold {
		t.Fatal("Measure did not preserve Correction as an exclusive policy")
	}
	click(1105, 30)
	if !l.study.previousConfig.correction || !l.study.c.visibilityEnabled() || l.study.correction {
		t.Fatal("Correction should toggle back to Visibility")
	}
	click(1105, 30)
	click(900, 30)
	if !l.study.previousConfig.correction || !l.study.localized || l.study.c.correctionEnabled() {
		t.Fatal("Localized did not replace Correction")
	}
	click(60, 30)
	click(502, 30)  // Flashlight
	click(337, 620) // Shutter
	click(807, 80)  // Rate
	for range 48 {
		l.Poll()
	}
	a := l.cache
	if !a.correctionEnabled() || !a.shutter || !a.temporal.active || l.overlay != refreshOverlay {
		t.Fatal("expected an active correction overlay")
	}
	var paired, changed int
	for i := range a.gathered {
		id := a.slots[i].id
		d, ok := a.correctionChange(id)
		col := a.rateColor(id)
		if !ok {
			if col != raised {
				t.Fatalf("unpaired tile %d displayed stale data", id)
			}
			continue
		}
		if a.predictive.tiles[i].reused == 0 || !(d >= -1 && d <= 1) ||
			d == 0 && col != sky || d > 0 && col.R >= sky.R || d < 0 && col.R <= sky.R {
			t.Fatalf("unexpected correction on patch %d, change %g, color %v", id, d, col)
		}
		paired++
		if d != 0 {
			changed++
		}
	}
	if changed == 0 {
		t.Fatalf("no corrections visible on %d paired tiles", paired)
	}
	a.localized.ready = false
	if _, ok := a.correctionChange(l.picked); ok || a.rateColor(l.picked) != raised {
		t.Fatal("untrained map displayed stale correction")
	}
	click(1184, 509)
	if !a.visibilityEnabled() || !a.shutter {
		t.Fatal("live toggle must return to Visibility without dropping the shutter")
	}
	click(1184, 509)
	click(1181, 680)
	if a.correctionEnabled() || a.visibilityEnabled() || a.guidedEnabled() || a.localized == nil {
		t.Fatal("live Localized did not replace Correction")
	}
}
