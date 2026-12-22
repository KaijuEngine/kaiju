package gilab

import "testing"

func TestVisibilityControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(1181, 509) // Visibility
	click(286, 620)  // Rebuild the door.
	if !l.cache.visibilityEnabled() || l.cache.guidedEnabled() {
		t.Fatal("door rebuild lost Visibility")
	}
	click(840, 680) // Measure
	m := l.study
	if !m.visibility || !m.c.visibilityEnabled() || m.guided || m.localized || m.confidence || m.temporal || m.hold {
		t.Fatal("Measure did not preserve Visibility as an exclusive policy")
	}
	click(1032, 30)
	if !l.study.previousConfig.visibility || !l.study.c.guidedEnabled() || l.study.visibility {
		t.Fatal("Visibility should toggle back to Guided")
	}
	click(1032, 30)
	click(900, 30)
	if !l.study.previousConfig.visibility || !l.study.localized || l.study.c.visibilityEnabled() {
		t.Fatal("Localized did not replace Visibility")
	}
	click(60, 30)
	click(502, 30)  // Flashlight
	click(337, 620) // Shutter
	click(807, 80)  // Rate
	for range 48 {
		l.Poll()
	}
	a := l.cache
	if !a.visibilityEnabled() || !a.shutter || !a.temporal.active || l.overlay != refreshOverlay {
		t.Fatal("expected an active visibility overlay")
	}
	var paired int
	for i := range a.gathered {
		id := a.slots[i].id
		d, ok := a.visibilityChange(id)
		col := a.rateColor(id)
		if !ok {
			if col != raised {
				t.Fatalf("unpaired tile %d displayed stale data", id)
			}
			continue
		}
		if a.predictive.tiles[i].reused == 0 || !(d >= -1 && d <= 1) ||
			d == 0 && col != sky || d > 0 && col.R >= sky.R || d < 0 && col.R <= sky.R {
			t.Fatalf("unexpected visibility on patch %d, change %g, color %v", id, d, col)
		}
		paired++
	}
	if paired == 0 {
		t.Fatal("no paired rays in the live overlay")
	}
	a.localized.ready = false
	if _, ok := a.visibilityChange(l.picked); ok || a.rateColor(l.picked) != raised {
		t.Fatal("untrained map displayed stale visibility")
	}
	click(1181, 509)
	if !a.guidedEnabled() || !a.shutter {
		t.Fatal("live toggle must return to Guided without dropping the shutter")
	}
	click(1181, 509)
	click(1181, 680)
	if a.visibilityEnabled() || a.guidedEnabled() || a.localized == nil {
		t.Fatal("live Localized did not replace Visibility")
	}
}
