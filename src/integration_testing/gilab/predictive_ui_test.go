package gilab

import "testing"

func TestPredictiveControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(430, 680)
	if l.cache.predictive == nil || l.cache.spatial == nil || l.cache.adaptive == nil {
		t.Fatal("predictive transport must include spatial and adaptive sampling")
	}
	click(286, 620) // door rebuild
	if l.cache.predictive == nil {
		t.Fatal("rebuild dropped policy")
	}
	click(840, 680)
	if !l.study.predictive {
		t.Fatal("study did not inherit prediction")
	}
	click(384, 30) // replay
	click(862, 80) // compare against spatial
	for l.Poll() {
	}
	if !l.StudyComplete() {
		t.Fatal("spatial baseline stopped early")
	}
	click(236, 80)
	click(862, 80)
	m := l.study
	if m.mode != reuseMap || !m.predictive || !m.previousConfig.spatial || m.previousConfig.predictive || len(m.previous) != m.length() {
		t.Fatal("missing spatial comparison or reuse overlay")
	}
	for !l.StudyLampMoved() && l.Poll() {
	}
	l.Step(0)
	r := m.series[len(m.series)-1]
	if !l.StudyLampMoved() || r.predicted == 0 || r.traced == 0 || l.Poll() {
		t.Fatal("expected a paused replay with cached and fresh directions")
	}
	l.Draw()
	var mixed bool
	for i := range m.c.gathered {
		v := m.c.cachedShare(i)
		if v > 0 && v < 1 {
			mixed = true
			break
		}
	}
	if !mixed {
		t.Fatal("reuse map never combined fresh and cached light")
	}
	click(70, 30)
	click(430, 680)
	if l.cache.predictive != nil || l.cache.spatial == nil {
		t.Fatal("expected spatial control after disabling prediction")
	}
	click(430, 680)
	click(556, 680)
	if l.cache.predictive != nil || l.cache.spatial != nil || l.cache.adaptive == nil {
		t.Fatal("expected adaptive control after disabling spatial mode")
	}
}
