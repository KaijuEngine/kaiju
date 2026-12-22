package gilab

import "testing"

func TestRankedControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(1160, 680)
	click(286, 620)
	if l.cache.schedule == nil || !l.cache.schedule.ranked || l.cache.events == nil {
		t.Fatal("ranked scheduling lost on door change")
	}
	click(840, 680)
	if !l.study.ranked || l.study.events || l.study.hold || !l.study.c.schedule.ranked {
		t.Fatal("Measure must inherit ranked scheduling")
	}
	click(630, 30)
	if !l.study.uniform || l.study.ranked || !l.study.previousConfig.ranked || l.study.c.events != nil {
		t.Fatal("Uniform selection")
	}
	click(715, 30)
	if !l.study.ranked || !l.study.previousConfig.uniform {
		t.Fatal("Ranked comparison")
	}
	click(1210, 80)
	if l.study.c.schedule != nil || !l.study.events || l.study.ranked {
		t.Fatal("Events did not disable scheduler")
	}
	click(70, 30)
	click(395, 620)
	click(807, 80)
	checkRate := func(ranked bool) {
		t.Helper()
		for range 48 {
			l.Poll()
		}
		l.Draw()
		a := l.cache
		if l.overlay != refreshOverlay || a.schedule == nil || !a.schedule.active || a.schedule.ranked != ranked {
			t.Fatal("missing live schedule")
		}
		fresh, cached := 0, 0
		for i := range a.gathered {
			n := a.batchSize(i)
			hits := a.predictive.tiles[i].reused
			ink := a.rateColor(a.slots[i].id)
			if n > hits {
				fresh += n - hits
				if ink != amber {
					t.Fatal("fresh rays missing from map")
				}
			} else if n > 0 && ink != sky {
				t.Fatal("cached-only tile missing from map")
			}
			cached += hits
		}
		if fresh == 0 || cached == 0 || fresh != a.traced || cached != a.predictive.predicted {
			t.Fatalf("rate map has %d fresh and %d cached, wanted %d and %d", fresh, cached, a.traced, a.predictive.predicted)
		}
	}
	checkRate(true)
	click(1160, 680)
	checkRate(false)
	click(1020, 680)
	if l.cache.schedule != nil || l.cache.events != nil || l.cache.hold == nil {
		t.Fatal("Uniform did not restore Hold")
	}
	click(1160, 680)
	click(130, 680)
	if l.cache.schedule != nil || l.cache.events != nil || l.cache.hold == nil {
		t.Fatal("Hold did not disable ranking")
	}
	click(1160, 680)
	click(556, 680)
	if l.cache.schedule != nil || l.cache.spatial != nil {
		t.Fatal("ranking requires spatial sampling")
	}
}
