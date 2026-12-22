package gilab

import "testing"

func TestDirectControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(245, 680)
	click(286, 620) // geometry rebuild
	if l.cache.direct == nil || !l.cache.selective() {
		t.Fatal("lost direct solver on geometry rebuild")
	}
	click(840, 680)
	if !l.study.direct {
		t.Fatal("study did not inherit direct solver")
	}
	click(321, 30)  // replay
	click(1000, 80) // compare against selective
	if !l.study.selective || l.study.direct || !l.study.previousConfig.direct {
		t.Fatal("missing selective control")
	}
	for l.Poll() {
	}
	click(365, 80)
	click(1000, 80)
	m := l.study
	if !m.direct || !m.previousConfig.selective || m.previousConfig.direct || len(m.previous) != m.length() || m.mode != directMap {
		t.Fatal("missing Experiment 7 comparison or lamp map")
	}
	if m.c.lampSamples(m.picked) != -1 {
		t.Fatal("inactive map must not show a sample count")
	}
	for !l.StudyLampMoved() && l.Poll() {
	}
	l.Step(0)
	l.Draw()
	if !l.StudyLampMoved() || !m.c.sharingLamp() {
		t.Fatal("no active lamp pass at update 49")
	}
	total, skipped := 0, 0
	for i := range m.c.gathered {
		n := m.c.lampSamples(m.c.slots[i].id)
		if n < 0 || n > 4 {
			t.Fatal("invalid lamp sample count")
		}
		total += n
		skipped += 4 - n
	}
	r := m.series[len(m.series)-1]
	if skipped == 0 || total == 0 || total > r.directSamples || r.directSamples >= m.previous[len(m.series)-1].directSamples {
		t.Fatal("lamp map should reflect the reduced light sampling cost")
	}
	click(930, 80)
	if l.study.direct || l.study.selective || !l.study.predictive {
		t.Fatal("direct mode requires selective prediction")
	}
	click(70, 30)
	click(245, 680)
	if l.cache.direct != nil || !l.cache.selective() {
		t.Fatal("expected live selective control")
	}
	click(245, 680)
	click(430, 680)
	if l.cache.direct != nil || l.cache.predictive != nil {
		t.Fatal("direct mode survived disabling prediction")
	}
}
