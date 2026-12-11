package document

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
)

func TestNESAnimationShorthand(t *testing.T) {
	a, err := style.ParseValues("wave .5s infinite steps(1)").DiscreteAnimation()
	name, duration := a.Name, a.Seconds
	if err != nil || name != "wave" || duration != .5 {
		t.Fatalf("wave = %q, %g, %v", name, duration, err)
	}
	a, err = style.ParseValues("blink 1000ms infinite steps(1)").DiscreteAnimation()
	name, duration = a.Name, a.Seconds
	if err != nil || name != "blink" || duration != 1 {
		t.Fatalf("blink = %q, %g, %v", name, duration, err)
	}
}

func TestNESStepsClock(t *testing.T) {
	rules := style.ComputeLonghands(style.Inline("animation:wave .5s infinite steps(1)"))
	s := style.MotionList(rules, false)[0]
	track := playbackTrack{keys: []motionKey{{offset: 0}, {offset: .5}, {offset: 1}}}
	for _, c := range []struct {
		at    float64
		first bool
	}{{0, true}, {.249, true}, {.25, false}, {.499, false}, {.5, true}, {.999, false}, {1, true}} {
		p, ok, _, before := s.Progress(c.at)
		a, _, f := track.interval(p, s.Ease, before)
		if !ok || (a == &track.keys[0]) != c.first || f != 0 {
			t.Errorf("sample(%v) = %v, fraction %v", c.at, p, f)
		}
	}
}
