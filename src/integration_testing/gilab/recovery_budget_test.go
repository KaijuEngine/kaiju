package gilab

import (
	"os"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

// TestRecoveryBudget extends four equal-budget trajectories with an abrupt
// stop at their final pose. The original reversal test covers brief pauses.
// Set KAIJU_GI_RECOVERY_LONG=1 for a single 96-update settling trace.
func TestRecoveryBudget(t *testing.T) {
	if os.Getenv("KAIJU_GI_MOTION") != "1" {
		t.Skip("set KAIJU_GI_MOTION=1 to compare recovery at identical ray counts")
	}
	for _, scene := range []int{0, 2} {
		for _, trajectory := range []string{"forward", "reverse", "shutter", "crossing"} {
			t.Run(scenes[scene]+"/"+trajectory, func(t *testing.T) {
				measureRecoveryBudget(t, scene, trajectory)
			})
		}
	}
}

const recoverySteps = motionSteps + 16

type recoveryPlan struct {
	budgetSample
	rays []uint8
	next []uint32
}

func measureRecoveryBudget(t *testing.T, scene int, trajectory string) {
	path := newBudgetPath(t, scene, trajectory)
	modes := budgetModes
	const rounds = 2 * len(modes)
	steps, repeats := recoverySteps, rounds
	long := os.Getenv("KAIJU_GI_RECOVERY_LONG") == "1"
	if long {
		steps, repeats = motionSteps+96, 1
	}
	var results [rounds][len(modes)][]budgetSample
	plan := make([]recoveryPlan, steps)
	var residency []int

	// Record Localized's unmodified sampling decisions in an untimed
	// pilot. The first four stopped updates still use the common replay
	// window. Only after that window can reconstruction change adaptive
	// ray counts, skip decisions and hence future direction sequences.
	run := func(s *solution, c *surfaceCache, mode string, out []budgetSample) {
		record := out == nil
		previous := make([]vec, len(path.refs[0]))
		for j := range steps {
			k := min(j, motionSteps-1)
			path.pose(s, c, k)
			base := &plan[j]
			if j >= motionSteps {
				c.sweep = 0
				if !record && j >= motionSteps+bounces-1 {
					if c.frame < c.predictive.until {
						t.Fatal("cannot replay steady-state counts during relighting")
					}
					c.adaptive.fixed = base.rays
				}
			}
			for slot := range c.slots {
				c.slots[slot].last = c.frame
			}
			advanceMotionPose(s, c, path.poses[k])
			if c.temporal.active != (j < motionSteps) || c.adaptive.moving != (j < motionSteps) {
				t.Fatalf("%s step %d unexpected motion state", mode, j+1)
			}
			if !slices.Equal(residency, c.lookup) {
				t.Fatalf("%s step %d residency changed", mode, j+1)
			}
			if record {
				base.rays = make([]uint8, c.gathered)
				base.next = make([]uint32, c.gathered)
			}
			if c.gathered != len(base.rays) {
				t.Fatalf("%s step %d receiver count changed", mode, j+1)
			}
			total := 0
			for slot := range c.gathered {
				n, next := c.batchSize(slot), c.predictive.tiles[slot].next
				if record {
					base.rays[slot], base.next[slot] = uint8(n), next
				}
				if n != int(base.rays[slot]) || next != base.next[slot] {
					t.Fatalf("%s step %d slot %d sample sequence changed", mode, j+1, slot)
				}
				total += n
			}
			row := budgetSample{
				fresh: c.traced, cached: c.predictive.predicted,
				direct: c.directEvaluations(), dropped: c.dropped,
				cache: c.elapsed, stages: c.stages,
			}
			c.prepare(s, bounces, false, false)
			row.mae, row.changeMAE = scoreMotion(path.refs[k], previous, j == 0, func(h hit) vec { return c.estimate(s, h) })
			if matrix.IsNaN(row.mae) || matrix.IsInf(row.mae, 0) || matrix.IsNaN(row.changeMAE) || matrix.IsInf(row.changeMAE, 0) {
				t.Fatalf("%s step %d invalid error", mode, j+1)
			}
			if row.fresh+row.cached != total {
				t.Fatalf("%s step %d sample sum mismatch", mode, j+1)
			}
			if record {
				base.budgetSample = row
				continue
			}
			if row.fresh != base.fresh || row.cached != base.cached || row.direct != base.direct || row.dropped != base.dropped {
				t.Fatalf("%s step %d work differs from Localized", mode, j+1)
			}
			if mode == "localized" && (row.mae != base.mae || row.changeMAE != base.changeMAE) {
				t.Fatalf("replaying Localized's schedule changed its lighting at step %d", j+1)
			}
			out[j] = row
		}
	}
	s, c := path.warm(t, modes[0])
	residency = slices.Clone(c.lookup)
	run(s, c, modes[0], nil)
	for round := range repeats {
		var solutions [len(modes)]*solution
		var caches [len(modes)]*surfaceCache
		for i, mode := range modes {
			s, c := path.warm(t, mode)
			solutions[i], caches[i] = s, c
			if i > 0 {
				checkPipelineState(t, caches[0], c)
				if !slices.Equal(solutions[0].values, s.values) || !slices.Equal(caches[0].hold.tiles, c.hold.tiles) {
					t.Fatalf("%s did not start with Localized's lighting and refresh state", mode)
				}
			}
		}
		for k := range modes {
			i := (round + k) % len(modes)
			results[round][i] = make([]budgetSample, steps)
			run(solutions[i], caches[i], modes[i], results[round][i])
		}
	}
	// Match BUDGET column order. Step 33 includes the change from
	// the final moving frame. Each stop uses a fixed reference.
	ms := func(d time.Duration) float64 { return d.Seconds() * 1000 }
	for round := range repeats {
		for i, mode := range modes {
			for j, p := range results[round][i] {
				if first := results[0][i][j]; p.mae != first.mae || p.changeMAE != first.changeMAE {
					t.Fatalf("%s step %d nondeterministic lighting", mode, j+1)
				}
				pose := path.poses[min(j, motionSteps-1)]
				t.Logf("RECOVERY,%s,%s,%s,%d,%d,%.8f,%d,%d,%d,%.6f,%.6f,%.9f,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f,%d,%.9f",
					scenes[scene], trajectory, mode, round+1, j+1, pose.step, p.fresh, p.cached, p.direct, ms(p.cache), ms(p.scheduling), p.mae,
					ms(p.stages[0]), ms(p.stages[1]), ms(p.stages[2]), ms(p.stages[3]), ms(p.stages[4]), ms(p.stages[5]), p.dropped, p.changeMAE)
			}
		}
	}
	if long {
		target := settlingCeiling(results[0])
		for i, mode := range modes {
			first := settlingDelay(results[0][i][motionSteps:], target)
			t.Logf("SETTLING,%s,%s,%s,%.10f,%d", scenes[scene], trajectory, mode, target, first)
		}
	}
}

// Keep Experiment 19's common ceiling for each trajectory. A new solver
// cannot qualify earlier by raising the pooled error on updates 81–96.
func settlingCeiling(series [len(budgetModes)][]budgetSample) float64 {
	const controls, tail = 4, 16
	var floor float64
	for _, trace := range series[:controls] {
		for _, sample := range trace[len(trace)-tail:] {
			floor += float64(sample.mae)
		}
	}
	return 1.1 * floor / (controls * tail)
}

func TestRecoverySettlingCeiling(t *testing.T) {
	var series [len(budgetModes)][]budgetSample
	for i, mode := range budgetModes {
		series[i] = make([]budgetSample, 96)
		series[i][79].mae = 100
		switch mode {
		case "localized", "visibility", "correction", "recovery":
			series[i][80].mae = 4
			series[i][95].mae = 12
		default:
			series[i][95].mae = 100
		}
	}
	if got := settlingCeiling(series); got != 1.1 {
		t.Fatalf("settling ceiling %g, want 1.1 from the four original controls", got)
	}
}

// Report the first update of three consecutive samples below the error
// ceiling. Zero means the observation window ended before confirmation.
func settlingDelay(stopped []budgetSample, ceiling float64) int {
	run := 0
	for j, sample := range stopped {
		if float64(sample.mae) <= ceiling {
			run++
			if run == 3 {
				return j - 1
			}
		} else {
			run = 0
		}
	}
	return 0
}

func TestRecoverySettlingDelay(t *testing.T) {
	samples := []budgetSample{{mae: 1}, {mae: 1}, {mae: 2}, {mae: .5}, {mae: 1}, {mae: 1}}
	if settlingDelay(samples, 1) != 4 || settlingDelay(samples[:5], 1) != 0 || settlingDelay(samples, 2) != 1 {
		t.Fatal("settling requires three consecutive updates at or below the ceiling")
	}
}
