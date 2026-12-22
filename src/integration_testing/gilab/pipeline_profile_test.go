package gilab

import (
	"os"
	"slices"
	"testing"
	"time"
)

// Run separately from other measurements with go test -cpuprofile.
// No display, reference tracing, diagnostics or disk I/O inside the loop.
func TestTransportProfile(t *testing.T) {
	mode := os.Getenv("KAIJU_GI_PROFILE")
	if mode == "" || mode == "paired" {
		t.Skip("set KAIJU_GI_PROFILE to direct or pipeline")
	}
	for _, scene := range []int{0, 2} {
		o, cam := (studyConfig{scene: scene}).pose(0)
		s, c := newSurface(o, 4)
		s.camera = cam
		enableQualityMode(t, s, c, mode)
		c.discover(s, motionHits(s.world), false)
		for range 96 {
			c.advance(s, -1)
		}
		for range 12 {
			for range 32 {
				c.advance(s, -1)
			}
			c.sweep = 2
			for i := 1; i <= motionSteps; i++ {
				advanceMotion(s, c, o, i)
			}
			c.sweep = -2
			for i := motionSteps - 1; i >= 0; i-- {
				advanceMotion(s, c, o, i)
			}
			c.sweep = 0
		}
	}
}

// Alternate the order of two warmed caches on the same light trajectory.
// Measure the real cache without diagnostic sample records and verify that
// every accumulated stage, including exposed request wait, sums to elapsed.
func TestPipelineStages(t *testing.T) {
	if os.Getenv("KAIJU_GI_PROFILE") != "paired" {
		t.Skip("set KAIJU_GI_PROFILE=paired")
	}
	for _, scene := range []int{0, 2} {
		o, cam := (studyConfig{scene: scene}).pose(0)
		o = motionPose(o, 0)
		var caches [2]*surfaceCache
		var sol [2]*solution
		modes := [2]string{"direct", "pipeline"}
		for i, mode := range modes {
			s, c := newSurface(o, 4)
			s.camera = cam
			enableQualityMode(t, s, c, mode)
			c.discover(s, motionHits(s.world), false)
			for range 96 {
				c.advance(s, -1)
			}
			caches[i], sol[i] = c, s
		}
		for round := range 12 {
			for k := range 2 {
				i := (round + k) % 2
				c, s := caches[i], sol[i]
				for phase, name := range []string{"static", "sweep"} {
					var sums [6]time.Duration
					var elapsed time.Duration
					c.sweep = scalar(phase * 2)
					for step := range 64 {
						pose := 0
						if phase == 1 {
							pose = min(step+1, 63-step)
						}
						advanceMotion(s, c, o, pose)
						var total time.Duration
						for n, d := range c.stages {
							sums[n] += d
							total += d
						}
						if total != c.elapsed {
							t.Fatal("stage sum mismatch")
						}
						elapsed += total
					}
					ms := func(d time.Duration) float64 { return d.Seconds() * 1000 / 64 }
					t.Logf("STAGE,%d,%s,%s,%s,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f", round, scenes[scene], modes[i], name, ms(elapsed), ms(sums[0]), ms(sums[1]), ms(sums[2]), ms(sums[3]), ms(sums[4]), ms(sums[5]))
				}
			}
			if !slices.Equal(sol[0].values, sol[1].values) {
				t.Fatalf("illumination changed in round %d", round)
			}
		}
	}
}
