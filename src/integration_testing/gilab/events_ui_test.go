package gilab

import "testing"

func TestEventsControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(65, 680)
	click(286, 620)
	if l.cache.events == nil || l.cache.hold == nil || l.cache.pipeline == nil {
		t.Fatal("lost event solver on door change")
	}
	click(840, 680)
	if !l.study.events || l.study.hold || l.study.pipeline {
		t.Fatal("did not inherit events")
	}
	click(1145, 80)
	if !l.study.hold || l.study.c.events != nil || !l.study.previousConfig.events {
		t.Fatal("missing Hold control")
	}
	click(489, 80)
	for l.Poll() {
	}
	l.Draw()
	checkMap := func(a *surfaceCache) {
		t.Helper()
		var held, woken int
		for _, p := range a.slots {
			switch a.rateColor(p.id) {
			case sky:
				held++
			case mint:
				woken++
			}
		}
		if held == 0 || held != a.hold.held {
			t.Fatalf("map shows %d held, want %d", held, a.hold.held)
		}
		if a.events != nil && (woken == 0 || woken != a.events.woken) {
			t.Fatalf("map shows %d woken, want %d", woken, a.events.woken)
		}
	}
	checkMap(l.study.c)
	click(1210, 80)
	if !l.study.events || l.study.mode != rateMap || !l.study.previousConfig.hold || l.study.c.events == nil {
		t.Fatal("missing comparison with Hold")
	}
	click(1080, 80)
	if !l.study.pipeline || l.study.c.events != nil || l.study.c.hold != nil {
		t.Fatal("Pipeline must disable both modes")
	}
	click(70, 30)
	click(395, 620)
	for range 48 {
		l.Poll()
	}
	click(807, 80)
	l.Draw()
	if l.overlay != refreshOverlay {
		t.Fatal("missing live Rate map")
	}
	checkMap(l.cache)
	click(65, 680)
	if l.cache.events != nil || l.cache.hold == nil {
		t.Fatal("disabling Events must restore Hold")
	}
	click(130, 680)
	if l.cache.hold != nil || l.cache.pipeline == nil {
		t.Fatal("disabling Hold must restore Pipeline")
	}
	click(65, 680)
	click(556, 680)
	if l.cache.hold != nil || l.cache.events != nil || l.cache.pipeline != nil || l.cache.spatial != nil {
		t.Fatal("events require spatial sampling")
	}
}
