package gilab

import "testing"

func TestRecoveryControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(1098, 541) // Recovery
	click(286, 620)  // Rebuild the door.
	if !l.cache.recoveryEnabled() || l.cache.correctionEnabled() || l.cache.recovering() {
		t.Fatal("door rebuild lost Recovery or reused stale history")
	}
	click(840, 680) // Measure
	m := l.study
	if !m.recovery || !m.c.recoveryEnabled() || m.correction || m.visibility || m.guided || m.localized || m.hold {
		t.Fatal("Measure did not preserve Recovery as an exclusive policy")
	}
	click(1148, 30)
	if !l.study.previousConfig.recovery || !l.study.c.correctionEnabled() || l.study.recovery {
		t.Fatal("Recovery should toggle back to Correction")
	}
	click(1148, 30)
	click(1032, 30)
	if !l.study.previousConfig.recovery || !l.study.visibility || l.study.c.recoveryEnabled() {
		t.Fatal("Visibility did not replace Recovery")
	}
	click(60, 30)
	click(502, 30)  // Flashlight
	click(396, 620) // Sweep
	for range 48 {
		l.Poll()
	}
	click(990, 541) // Pause before stopping, as in the capture route.
	click(396, 620)
	a := l.cache
	if l.Poll() || l.sweeping() || !a.recoveryEnabled() || a.recovering() {
		t.Fatal("stopping Sweep advanced the paused cache")
	}
	click(1040, 541)
	click(807, 80) // Rate
	if !a.recovering() || a.recoveryState().step != 1 || l.overlay != refreshOverlay {
		t.Fatal("first stopped frame did not expose recovery")
	}
	changed := 0
	for i := range a.gathered {
		id := a.slots[i].id
		d, ok := a.recoveryChange(id)
		col := a.rateColor(id)
		if !ok {
			if col != raised {
				t.Fatal("unavailable recovery signal should be dim")
			}
			continue
		}
		if !(d >= 0 && d <= 1) || col != ramp(sky, mint, amber, d) {
			t.Fatalf("invalid recovery strength or color on tile %d, %g %v", id, d, col)
		}
		if d > 0 {
			changed++
		}
	}
	if changed == 0 {
		t.Fatal("no visible recovery signal")
	}
	click(1040, 541)
	if a.recoveryState().step != 2 || l.Poll() {
		t.Fatal("Step must hold the second stopped frame")
	}
	click(870, 80) // Restart
	if a.recovering() {
		t.Fatal("restart retained stale recovery")
	}
	click(1098, 541)
	if !a.correctionEnabled() || a.recoveryEnabled() {
		t.Fatal("live toggle must return to Correction")
	}
}
