package gilab

import "testing"

func TestSelectiveControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(305, 680)
	click(286, 620) // rebuild geometry
	if !l.cache.selective() {
		t.Fatal("selective solver lost on rebuild")
	}
	click(840, 680)
	if !l.study.selective {
		t.Fatal("study did not inherit selective solver")
	}
	click(321, 30)
	click(930, 80)
	if l.study.selective || !l.study.predictive || !l.study.previousConfig.selective {
		t.Fatal("expected Experiment 6 comparison")
	}
	for l.Poll() {
	}
	click(236, 80)
	click(930, 80)
	m := l.study
	if !m.selective || !m.previousConfig.predictive || m.previousConfig.selective || m.mode != reuseMap || len(m.previous) != m.length() {
		t.Fatal("lost Experiment 6 curve or overlay")
	}
	for !l.StudyLampMoved() && l.Poll() {
	}
	l.Step(0)
	l.Draw()
	if !l.StudyLampMoved() {
		t.Fatal("failed to reach the lamp move")
	}
	rejected := 0
	for i := range m.c.gathered {
		tile := &m.c.predictive.tiles[i]
		if tile.fallback {
			rejected++
			if m.c.reuseColor(i) != coral || tile.reused != 0 {
				t.Fatal("fallback overlay must highlight fully fresh tiles")
			}
		}
	}
	if rejected != m.series[len(m.series)-1].fallbacks {
		t.Fatal("fallback count disagrees with the map")
	}
	click(862, 80)
	if l.study.predictive || l.study.selective || !l.study.spatial {
		t.Fatal("disabling prediction must also disable selective mode")
	}
	click(70, 30)
	click(305, 680)
	if l.cache.selective() || l.cache.predictive == nil {
		t.Fatal("expected live Experiment 6")
	}
}
