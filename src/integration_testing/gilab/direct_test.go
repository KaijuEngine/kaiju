package gilab

import (
	"os"
	"slices"
	"testing"
	"time"
)

// Compare against a full evaluator, keeping the last blocker across light
// poses. Include an oblique spotlight and an emitter spanning a doorway.
func TestDirectField(t *testing.T) {
	for _, scene := range []int{0, 2, 4, 6} {
		o := settings{scene: scene, size: .2}
		s, c := newSurface(o, 4)
		c.enableDirect(s)
		d := c.direct
		for step := -4; step <= 4; step++ {
			o.step = scalar(step)
			w := s.transport
			w.light = o.emitter()
			d.begin(w.light)
			for i, h := range s.origins {
				seed := uint32((i + 1) * (step + 4))
				var work directWork
				got := d.area(w, h, 4, seed, i, &work)
				want := w.area(h, 4, seed)
				if got != want || work.evaluated != d.samples[i] || work.geometry+work.blocked+work.evaluated != 4 {
					t.Fatalf("scene %d step %d patch %d: got %v want %v, work %+v", scene, step, i, got, want, work)
				}
			}
		}
	}
}

func TestDirectParity(t *testing.T) {
	for _, rays := range []int{1, 2, 4, 8, 16, 32} {
		o := settings{size: .5, scene: 0}
		s, c := newSurface(o, rays)
		control, b := newSurface(o, rays)
		b.enableSelective(control)
		c.enableDirect(s)
		d := monitor(s, c)
		base := monitor(control, b)
		skips, blocked := 0, 0
		for frame := range 28 {
			if frame == 0 || frame == 9 {
				s.camera = preset(frame % 2)
				control.camera = s.camera
				c.discover(s, nil, true)
				b.discover(control, nil, true)
			}
			if frame >= 5 && frame < 16 {
				o.step = scalar(frame-10) * .75
			}
			l := o.emitter()
			if frame == 13 {
				l.power = vec{}
			}
			s.light, s.transport.light, control.light, control.transport.light = l, l, l, l
			c.advance(s, -1)
			b.advance(control, -1)
			if !slices.Equal(s.values, control.values) || !slices.Equal(c.slots, b.slots) || c.traced != b.traced || c.predictive.predicted != b.predictive.predicted {
				t.Fatalf("ceiling %d, frame %d: changed radiance or traversal", rays, frame)
			}
			if d.directSamples != c.directEvaluations() || base.directSamples != b.directEvaluations() || d.directSamples+d.geometrySkips+d.blockerSkips != base.directSamples {
				t.Fatalf("ceiling %d, frame %d: direct accounting mismatch", rays, frame)
			}
			if frame == 13 && (c.direct.active || d.directSamples != 0) {
				t.Fatal("work while dark")
			}
			skips += d.geometrySkips
			blocked += d.blockerSkips
		}
		if skips == 0 || blocked == 0 {
			t.Fatal("expected both kinds of early rejection")
		}
	}
}

func TestDirectBlocker(t *testing.T) {
	f := face{axis: 0, sign: -1, origin: vec{1, 0, 0}, end: vec{1, 1, 1}, u: 1, v: 2}
	if !blocksLight(&f, vec{}, vec{2, 1, 1}) || blocksLight(&f, vec{}, vec{2, 3, 1}) || blocksLight(&f, vec{}, vec{1, 1, 1}) || blocksLight(&f, vec{2, 0, 0}, vec{-2, 1, 1}) {
		t.Fatal("blocker must cover the current segment, facing the receiver and before the lamp")
	}
}

// Time the complete shared field in isolation. Both modes get the same
// frozen population and light sequence. Alternate the order and time a
// whole sweep to avoid quantizing individual passes on coarse clocks.
func TestDirectPassTiming(t *testing.T) {
	if os.Getenv("KAIJU_GI_MOTION") != "1" {
		t.Skip("set KAIJU_GI_MOTION=1 to time direct lighting")
	}
	for _, scene := range []int{0, 2} {
		o, cam := (studyConfig{scene: scene}).pose(0)
		o = motionPose(o, motionSteps)
		s, c := newSurface(o, 4)
		c.enableDirect(s)
		s.camera = cam
		c.discover(s, motionHits(s.world), false)
		for range 96 {
			c.advance(s, -1)
		}
		d := c.direct
		var totals [2]time.Duration
		const repeats = 12
		for run := range repeats {
			for j := range 2 {
				mode := (j + run) % 2
				c.direct = nil
				if mode == 1 {
					c.direct = d
					clear(d.blockers)
				}
				c.adaptive.previous = o.emitter()
				begin := time.Now()
				for step := range motionSteps {
					s.light = motionPose(o, motionSteps-step-1).emitter()
					s.transport.light = s.light
					c.frame = 193 + step
					if c.direct != nil {
						d.begin(s.light)
					}
					c.prepareRelighting(s, len(c.slots))
					c.adaptive.previous = s.light
				}
				totals[mode] += time.Since(begin)
			}
		}
		ms := 1000.0 / (repeats * motionSteps)
		t.Logf("%s: %d frozen receivers, %d paired sweeps, mean shared pass selective %.5f ms direct %.5f ms", scenes[scene], len(c.slots), repeats, totals[0].Seconds()*ms, totals[1].Seconds()*ms)
	}
}
