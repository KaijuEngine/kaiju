package gilab

import (
	"os"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

// TestEventsSettled measures a long stationary interval. Use the same
// jittered reference grid as Experiment 10, separate from the static holdout.
// Keep per-ray diagnostics off and reference work outside the cache timers.
func TestEventsSettled(t *testing.T) {
	if os.Getenv("KAIJU_GI_PROFILE") != "settled" {
		t.Skip("set KAIJU_GI_PROFILE=settled")
	}
	modes := [...]string{"selective", "direct", "pipeline", "hold", "events", "uniform", "ranked", "speed", "temporal", "confidence", "localized", "guided", "visibility", "correction", "recovery", "simplified"}
	for scene, name := range scenes {
		o, cam := (studyConfig{scene: scene}).pose(0)
		w := fixture(o)
		w.camera = cam
		hits := motionHits(w)
		var points []probe
		for _, p := range spatialHoldout(w, scene, 0x8dcfa0e1) {
			points = append(points, p.probe)
		}
		if len(points) == 0 {
			t.Fatalf("%s has no visible probes", name)
		}
		var sols [len(modes)]*solution
		var caches [len(modes)]*surfaceCache
		for i, mode := range modes {
			s, c := newSurface(o, 4)
			s.camera = cam
			enableQualityMode(t, s, c, mode)
			c.discover(s, hits, false)
			for range 256 {
				c.advance(s, -1)
			}
			sols[i], caches[i] = s, c
		}
		for round := range 8 {
			for k := range modes {
				i := (k + round) % len(modes)
				s, c := sols[i], caches[i]
				var elapsed time.Duration
				var rays, held, woken int
				var errSum scalar
				for step := range 64 {
					c.advance(s, -1)
					elapsed += c.elapsed
					rays += c.traced
					if c.hold != nil {
						held += c.hold.held
					}
					if c.events != nil {
						woken += c.events.woken
					}
					if step%8 == 7 {
						c.prepare(s, bounces, false, false)
						e, _ := probeError(points, false, func(h hit) vec { return c.estimate(s, h) })
						if matrix.IsNaN(e) || matrix.IsInf(e, 0) {
							t.Fatalf("invalid steady-state error for %s / %s", name, modes[i])
						}
						errSum += e
					}
				}
				t.Logf("SETTLED,%s,%s,%d,%.6f,%.9f,%d,%d,%d", name, modes[i], round, elapsed.Seconds()*1000/64, errSum/8, rays, held, woken)
			}
		}
	}
}
