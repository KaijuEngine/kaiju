package gilab

import (
	"testing"
	"time"
)

func TestProfileMeans(t *testing.T) {
	rows := []measurement{
		{},
		{elapsed: time.Millisecond, stages: [6]time.Duration{2: 600 * time.Microsecond, 5: 400 * time.Microsecond}},
	}
	means, total := meanStages(rows)
	if total != 500*time.Microsecond || means[2] != 300*time.Microsecond || means[5] != 200*time.Microsecond {
		t.Fatal("must include updates whose recorded time was zero")
	}
}

func TestPipelineControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(170, 680)
	click(286, 620)
	if l.cache.pipeline == nil || l.cache.direct == nil {
		t.Fatal("pipeline must survive geometry rebuilds")
	}
	click(840, 680)
	if !l.study.pipeline {
		t.Fatal("study must inherit the live pipeline")
	}
	click(384, 30)
	click(1080, 80)
	if !l.study.direct || l.study.pipeline || !l.study.previousConfig.pipeline {
		t.Fatal("disabling the pipeline must restore the direct control")
	}
	for l.Poll() {
	}
	click(1010, 177)
	click(1080, 80)
	m := l.study
	if m.mode != profileMap || !m.pipeline || m.previousConfig.pipeline || !m.previousConfig.direct || len(m.previous) != m.length() {
		t.Fatal("profile must persist across solver comparisons")
	}
	l.Draw()
	for l.Poll() {
	}
	click(1010, 177)
	if m.mode != litMap || !l.StudyComplete() {
		t.Fatal("closing the profile must preserve results")
	}
	click(1000, 80)
	if l.study.pipeline || l.study.direct || !l.study.selective {
		t.Fatal("pipeline requires direct evaluation")
	}
	click(70, 30)
	click(170, 680)
	if l.cache.pipeline != nil || l.cache.direct == nil {
		t.Fatal("expected live direct control")
	}
	click(170, 680)
	click(556, 680)
	if l.cache.pipeline != nil || l.cache.spatial != nil {
		t.Fatal("pipeline requires spatial sampling")
	}
}
