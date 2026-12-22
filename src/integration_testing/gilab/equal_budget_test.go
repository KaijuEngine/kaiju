package gilab

import (
	"os"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

// Hold supplies the actual budget at each pose. Its batch count is the
// only input passed to either competing policy. Direct light evaluations
// depend on where the fresh rays land, so measure them separately.
func TestEqualBudget(t *testing.T) {
	if os.Getenv("KAIJU_GI_MOTION") != "1" {
		t.Skip("set KAIJU_GI_MOTION=1 to compare schedulers at identical ray counts")
	}
	for _, scene := range []int{0, 2} {
		for _, trajectory := range []string{"forward", "reverse", "jittered", "eased"} {
			t.Run(scenes[scene]+"/"+trajectory, func(t *testing.T) {
				measureEqualBudget(t, scene, trajectory)
			})
		}
	}
}

type budgetSample struct {
	dropped               int
	fresh, cached, direct int
	cache, scheduling     time.Duration
	stages                [6]time.Duration
	mae                   scalar
}

func measureEqualBudget(t *testing.T, scene int, trajectory string) {
	o, cam := (studyConfig{scene: scene}).pose(0)
	first, last, stride := 0, motionSteps, -1
	var salt uint32
	if trajectory == "reverse" {
		first, last, stride = motionSteps, 0, 1
		salt = 0x91875a4b
	} else if trajectory == "jittered" {
		salt = 0xea0dda75
	} else if trajectory == "eased" {
		salt = 0x18d3b97b
	}
	o = motionPose(o, first)
	w := fixture(o)
	w.camera = cam
	hits := motionHits(w)
	var poses [motionSteps]settings
	// Preserve both endpoints and the direction of motion. Perturb each
	// interior position by at most 40% of a step using a separate stream.
	r := rng(0x693b3f57)
	for i := range poses {
		poses[i] = motionPose(o, last+(i+1)*stride)
		if trajectory == "jittered" && i+1 < motionSteps {
			poses[i].step += (r.next() - .5) * .8 * (8.0 / motionSteps)
		} else if trajectory == "eased" {
			u := scalar(i+1) / motionSteps
			poses[i].step = 4 - 8*(u*u*(3-2*u))
		}
	}
	refs := motionReferencePoses(w, poses[:], salt)
	if len(refs[0]) == 0 {
		t.Fatal("no visible probes")
	}

	modes := [...]string{"hold", "uniform", "ranked", "allocation", "response", "speed"}
	const rounds = len(modes)
	var results [rounds][len(modes)][motionSteps]budgetSample
	var residency [motionSteps][]int
	for round := range rounds {
		var solutions [len(modes)]*solution
		var caches [len(modes)]*surfaceCache
		for i, mode := range modes {
			s, c := newSurface(o, 4)
			s.camera = cam
			switch mode {
			case "speed":
				c.enableHold(s)
				c.hold.speedResponse = true
			case "allocation":
				c.enableRanked(s)
				c.schedule.responsive = false
			case "response":
				c.enableRanked(s)
				c.schedule.ranked = false
			default:
				enableQualityMode(t, s, c, mode)
			}
			c.discover(s, hits, false)
			// The legacy warmup, then 16 jump updates and 80 more at
			// the same pose. Measurement begins with the moving lamp.
			for _, pose := range []int{first, last} {
				for range 96 {
					advanceMotion(s, c, o, pose)
				}
			}
			// Keep the warmed donor pool identical. Otherwise a single
			// changed hit can admit a new receiver and increase every
			// subsequent frame's budget. Report requests outside the pool.
			c.slots = c.slots[:len(c.slots):len(c.slots)]
			solutions[i], caches[i] = s, c
			if i > 0 {
				checkPipelineState(t, caches[0], c)
				if !slices.Equal(solutions[0].values, s.values) ||
					!slices.Equal(caches[0].hold.tiles, c.hold.tiles) {
					t.Fatalf("%s did not start with Hold's lighting and refresh state", mode)
				}
			}
		}
		// Time complete trajectories in rotating order. Round zero
		// measures Hold first, providing the schedule for every repeat.
		for k := range modes {
			i := (round + k) % len(modes)
			s, c := solutions[i], caches[i]
			c.sweep = scalar(stride * 2)
			for j, pose := range poses {
				base := &results[0][0][j]
				if c.schedule != nil {
					c.schedule.target = base.fresh / c.rays
				}
				for slot := range c.slots {
					c.slots[slot].last = c.frame
				}
				advanceMotionPose(s, c, pose)
				row := &results[round][i][j]
				row.fresh, row.cached, row.direct = c.traced, c.predictive.predicted, c.directEvaluations()
				row.cache, row.stages = c.elapsed, c.stages
				row.dropped = c.dropped
				if c.schedule != nil {
					if !c.schedule.active {
						t.Fatalf("%s step %d skipped scheduling", modes[i], j+1)
					}
					row.scheduling = c.schedule.elapsed
				}
				if row.fresh%c.rays != 0 || row.fresh+row.cached != c.gathered*c.rays ||
					row.fresh != base.fresh || row.cached != base.cached {
					t.Fatalf("%s step %d fresh/cached %d/%d, Hold %d/%d, expected total %d", modes[i], j+1, row.fresh, row.cached, base.fresh, base.cached, c.gathered*c.rays)
				}
				if round == 0 && i == 0 {
					residency[j] = slices.Clone(c.lookup)
				}
				if !slices.Equal(residency[j], c.lookup) {
					t.Fatalf("%s step %d residency changed", modes[i], j+1)
				}
				c.prepare(s, bounces, false, false)
				row.mae, _ = probeError(refs[j], false, func(h hit) vec { return c.estimate(s, h) })
				if matrix.IsNaN(row.mae) || matrix.IsInf(row.mae, 0) {
					t.Fatalf("%s step %d invalid error", modes[i], j+1)
				}
				prev := results[0][i][j]
				if row.mae != prev.mae || row.direct != prev.direct {
					t.Fatalf("%s step %d nondeterministic lighting or direct count", modes[i], j+1)
				}
			}
		}
	}
	// Scheduling time is a subset of the cache stages. Write output
	// outside the loops so logging cannot perturb the timed trajectories.
	ms := func(d time.Duration) float64 { return d.Seconds() * 1000 }
	for round := range rounds {
		for i, mode := range modes {
			for j, pose := range poses {
				p := results[round][i][j]
				t.Logf("BUDGET,%s,%s,%s,%d,%d,%.8f,%d,%d,%d,%.6f,%.6f,%.9f,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f,%d",
					scenes[scene], trajectory, mode, round+1, j+1, pose.step, p.fresh, p.cached, p.direct, ms(p.cache), ms(p.scheduling), p.mae,
					ms(p.stages[0]), ms(p.stages[1]), ms(p.stages[2]), ms(p.stages[3]), ms(p.stages[4]), ms(p.stages[5]), p.dropped)
			}
		}
	}
}
