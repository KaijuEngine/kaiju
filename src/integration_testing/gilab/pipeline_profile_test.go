package gilab

import (
	"os"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

// Run separately from other measurements with go test -cpuprofile.
// No display, reference tracing, diagnostics or disk I/O inside the loop.
func TestTransportProfile(t *testing.T) {
	mode := os.Getenv("KAIJU_GI_PROFILE")
	switch mode {
	case "", "paired", "paired-hold", "paired-events", "paired-uniform", "paired-ranked", "paired-speed", "paired-temporal", "paired-confidence", "paired-localized", "paired-guided", "paired-visibility", "paired-correction", "paired-recovery", "paired-simplified", "settled":
		t.Skip("set KAIJU_GI_PROFILE to a solver name")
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
	var modes [2]string
	switch os.Getenv("KAIJU_GI_PROFILE") {
	case "paired":
		modes = [2]string{"direct", "pipeline"}
	case "paired-hold":
		modes = [2]string{"pipeline", "hold"}
	case "paired-events":
		modes = [2]string{"pipeline", "events"}
	case "paired-uniform":
		modes = [2]string{"hold", "uniform"}
	case "paired-ranked":
		modes = [2]string{"hold", "ranked"}
	case "paired-speed":
		modes = [2]string{"hold", "speed"}
	case "paired-temporal":
		modes = [2]string{"hold", "temporal"}
	case "paired-confidence":
		modes = [2]string{"hold", "confidence"}
	case "paired-localized":
		modes = [2]string{"hold", "localized"}
	case "paired-guided":
		modes = [2]string{"hold", "guided"}
	case "paired-visibility":
		modes = [2]string{"hold", "visibility"}
	case "paired-correction":
		modes = [2]string{"hold", "correction"}
	case "paired-recovery":
		modes = [2]string{"hold", "recovery"}
	case "paired-simplified":
		modes = [2]string{"hold", "simplified"}
	default:
		t.Skip("set KAIJU_GI_PROFILE to paired, paired-hold, paired-events, paired-uniform, paired-ranked, paired-speed, paired-temporal, paired-confidence, paired-localized, paired-guided, paired-visibility, paired-correction, paired-recovery or paired-simplified")
	}
	for _, scene := range []int{0, 2} {
		o, cam := (studyConfig{scene: scene}).pose(0)
		o = motionPose(o, 0)
		var caches [2]*surfaceCache
		var sol [2]*solution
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
			if modes[0] == "pipeline" || modes[0] == "hold" {
				// Check drift from the control at the end of the sweep. Only the
				// independent path references in runMotion measure accuracy.
				var total, peak scalar
				indirect := func(s *solution, id int) vec {
					v := &s.values[id]
					return v.sum(bounces, false).Subtract(v[0])
				}
				for _, id := range caches[0].visible {
					for _, ch := range indirect(sol[0], id).Subtract(indirect(sol[1], id)) {
						d := matrix.Abs(ch)
						total += d
						peak = max(peak, d)
					}
				}
				if len(caches[0].visible) == 0 || matrix.IsNaN(total) || matrix.IsInf(total, 0) {
					t.Fatalf("invalid end-of-round comparison in round %d", round)
				}
				t.Logf("DRIFT,%d,%s,%.9f,%.9f", round, scenes[scene], total/scalar(3*len(caches[0].visible)), peak)
			} else if !slices.Equal(sol[0].values, sol[1].values) {
				t.Fatalf("illumination changed in round %d", round)
			}
		}
	}
}
