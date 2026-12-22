package gilab

import (
	"os"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

// Localized supplies the budget at each pose in the motion, stop and
// isolation comparisons. The first four modes define the Experiment 19
// settling ceiling. Append new candidates after the controls.
var budgetModes = [...]string{"localized", "visibility", "correction", "recovery", "simplified"}

// Preserve fresh rays, replays, direct evaluations and requests outside
// the warmed pool. Only reconstruction may change.
func TestEqualBudget(t *testing.T) {
	if os.Getenv("KAIJU_GI_MOTION") != "1" {
		t.Skip("set KAIJU_GI_MOTION=1 to compare reconstruction at identical ray counts")
	}
	for _, scene := range []int{0, 2} {
		for _, trajectory := range []string{"forward", "reverse", "jittered", "eased", "reversal", "shutter", "crossing"} {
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
	mae, changeMAE        scalar
}

// Each probe measures the same surface at every pose. The change in its
// signed error is the predicted RGB change minus the reference change.
// At a stop this isolates flicker and settling. Exclude frame one from
// aggregate change scores since it has no previous measured frame.
func scoreMotion(points []probe, previous []vec, first bool, estimate func(hit) vec) (scalar, scalar) {
	var mae, change scalar
	for i, p := range points {
		d := estimate(p.h).Subtract(p.ref)
		for k, ch := range d {
			mae += matrix.Abs(ch)
			if !first {
				change += matrix.Abs(ch - previous[i][k])
			}
		}
		previous[i] = d
	}
	n := scalar(3 * len(points))
	return mae / n, change / n
}

func TestMotionChangeError(t *testing.T) {
	previous := make([]vec, 1)
	// A fixed bias causes no temporal error. Reversing its sign on
	// a stationary frame doubles the error even if MAE is unchanged.
	for j, frame := range []struct {
		reference, estimate, change scalar
	}{{1, 2, 0}, {2, 3, 0}, {2, 1, 2}} {
		p := []probe{{ref: vec{frame.reference, 0, 0}}}
		mae, change := scoreMotion(p, previous, j == 0, func(hit) vec { return vec{frame.estimate, 0, 0} })
		if mae != scalar(1)/3 || change != frame.change/3 {
			t.Fatalf("frame %d error %g, change %g", j+1, mae, change)
		}
	}
}

// Reuse the exact motion, initial state and reference probes for the
// original moving-light comparison and the following recovery window.
type budgetPath struct {
	o                   settings
	hits                []hit
	cam                 camera
	first, last, stride int
	trajectory          string
	poses               [motionSteps]settings
	shutters            []shutter
	refs                [][]probe
}

func newBudgetPath(t *testing.T, scene int, trajectory string) budgetPath {
	t.Helper()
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
	} else if trajectory == "reversal" {
		salt = 0x4a982c21
	} else if trajectory == "crossing" {
		salt = 0x8573d42b
	}
	o = motionPose(o, first)
	w := fixture(o)
	w.camera = cam
	hits := motionHits(w)
	var poses [motionSteps]settings
	var shutters []shutter
	if trajectory == "shutter" || trajectory == "crossing" {
		shutters = make([]shutter, motionSteps)
	}
	// Jitter interior positions by at most 40% of a step using a separate stream.
	r := rng(0x693b3f57)
	for i := range poses {
		poses[i] = motionPose(o, last+(i+1)*stride)
		if trajectory == "jittered" && i+1 < motionSteps {
			poses[i].step += (r.next() - .5) * .8 * (8.0 / motionSteps)
		} else if trajectory == "eased" {
			u := scalar(i+1) / motionSteps
			poses[i].step = 4 - 8*(u*u*(3-2*u))
		} else if trajectory == "reversal" {
			// Move twice as fast, reverse on frame 13, then stop on
			// frames 21–22 and 31–32 inside the full relighting window.
			step := min(i+1, 12) - min(max(i-11, 0), 8) + min(max(i-21, 0), 8)
			poses[i].step = 4 - scalar(step)*.5
		} else if trajectory == "shutter" {
			// Match forward's lamp, reference probes and path seeds so
			// the only scene difference is the moving blocker.
			shutters[i] = movingShutter(scene, -1+2*scalar(i)/(motionSteps-1))
		} else if trajectory == "crossing" {
			// A stationary lamp isolates changing visibility. Reach the
			// far edge on frame 16 without duplicating the turn pose.
			// Starting at phase -1 before the first update keeps each
			// step at 0.125, below the half-meter jump threshold.
			poses[i] = motionPose(o, last)
			const half = motionSteps / 2
			phase := -1 + 2*scalar(min(i+1, motionSteps-i-1))/half
			shutters[i] = movingShutter(scene, phase)
		}
	}
	refs := motionReferenceWithShutters(w, poses[:], shutters, salt)
	if len(refs[0]) == 0 {
		t.Fatal("no visible probes")
	}
	if trajectory == "crossing" {
		// With a fixed light and fixed path seeds, revisiting a blocker
		// position must reproduce its reference exactly. Also reject a
		// no-op fixture where the shutter never changes indirect light.
		changed := false
		for i, probes := range refs {
			for j, p := range probes {
				if i < motionSteps/2-1 && p.ref != refs[motionSteps-2-i][j].ref {
					t.Fatalf("crossing reference changed on return to pose %d", i+1)
				}
				changed = changed || p.ref != refs[0][j].ref
			}
		}
		if !changed {
			t.Fatal("moving shutter did not affect indirect light")
		}
	}
	return budgetPath{
		o: o, hits: hits, cam: cam, first: first, last: last, stride: stride,
		trajectory: trajectory, poses: poses, shutters: shutters, refs: refs,
	}
}

func (p *budgetPath) warm(t *testing.T, mode string) (*solution, *surfaceCache) {
	t.Helper()
	s, c := newSurface(p.o, 4)
	s.camera = p.cam
	enableQualityMode(t, s, c, mode)
	c.discover(s, p.hits, false)
	// The legacy warmup, then 16 jump updates and 80 more at
	// the same pose. Both fixtures warm up without a shutter.
	for _, pose := range []int{p.first, p.last} {
		for range 96 {
			advanceMotion(s, c, p.o, pose)
		}
	}
	// Keep the warmed donor pool identical. Otherwise a single
	// changed hit can admit a new receiver and increase every
	// subsequent frame's budget. Report requests outside the pool.
	c.slots = c.slots[:len(c.slots):len(c.slots)]
	return s, c
}

func (p *budgetPath) pose(s *solution, c *surfaceCache, j int) {
	c.sweep = scalar(p.stride * 2)
	if p.trajectory == "reversal" && j > 0 {
		c.sweep = 4 * (p.poses[j].step - p.poses[j-1].step)
	}
	if p.shutters != nil {
		c.shutter = true
		s.shutter, s.transport.shutter = p.shutters[j], p.shutters[j]
	}
}

func measureEqualBudget(t *testing.T, scene int, trajectory string) {
	path := newBudgetPath(t, scene, trajectory)
	refs := path.refs
	modes := budgetModes
	const rounds = 2 * len(modes)
	var results [rounds][len(modes)][motionSteps]budgetSample
	var residency [motionSteps][]int
	for round := range rounds {
		var solutions [len(modes)]*solution
		var caches [len(modes)]*surfaceCache
		for i, mode := range modes {
			s, c := path.warm(t, mode)
			solutions[i], caches[i] = s, c
			if i > 0 {
				checkPipelineState(t, caches[0], c)
				if !slices.Equal(solutions[0].values, s.values) ||
					!slices.Equal(caches[0].hold.tiles, c.hold.tiles) {
					t.Fatalf("%s did not start with Localized's lighting and refresh state", mode)
				}
			}
		}
		// Time complete trajectories in rotating order. Round zero
		// measures Localized first, providing the schedule for every repeat.
		for k := range modes {
			i := (round + k) % len(modes)
			s, c := solutions[i], caches[i]
			previous := make([]vec, len(refs[0]))
			for j, pose := range path.poses {
				path.pose(s, c, j)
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
					if c.schedule.active != (c.sweep != 0) {
						t.Fatalf("%s step %d unexpected scheduling state", modes[i], j+1)
					}
					row.scheduling = c.schedule.elapsed
				}
				if c.temporal != nil && c.temporal.active != (c.sweep != 0) {
					t.Fatalf("%s step %d unexpected reconstruction state", modes[i], j+1)
				}
				if row.direct != base.direct {
					t.Fatalf("%s step %d direct evaluations %d, Localized %d", modes[i], j+1, row.direct, base.direct)
				}
				if row.dropped != base.dropped {
					t.Fatalf("%s step %d dropped requests %d, Localized %d", modes[i], j+1, row.dropped, base.dropped)
				}
				if row.fresh%c.rays != 0 || row.fresh+row.cached != c.gathered*c.rays ||
					row.fresh != base.fresh || row.cached != base.cached {
					t.Fatalf("%s step %d fresh/cached %d/%d, Localized %d/%d, expected total %d", modes[i], j+1, row.fresh, row.cached, base.fresh, base.cached, c.gathered*c.rays)
				}
				if round == 0 && i == 0 {
					residency[j] = slices.Clone(c.lookup)
				}
				if !slices.Equal(residency[j], c.lookup) {
					t.Fatalf("%s step %d residency changed", modes[i], j+1)
				}
				c.prepare(s, bounces, false, false)
				row.mae, row.changeMAE = scoreMotion(refs[j], previous, j == 0, func(h hit) vec { return c.estimate(s, h) })
				if matrix.IsNaN(row.mae) || matrix.IsInf(row.mae, 0) || matrix.IsNaN(row.changeMAE) || matrix.IsInf(row.changeMAE, 0) {
					t.Fatalf("%s step %d invalid error", modes[i], j+1)
				}
				prev := results[0][i][j]
				if row.mae != prev.mae || row.changeMAE != prev.changeMAE || row.direct != prev.direct {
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
			for j, pose := range path.poses {
				p := results[round][i][j]
				t.Logf("BUDGET,%s,%s,%s,%d,%d,%.8f,%d,%d,%d,%.6f,%.6f,%.9f,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f,%d,%.9f",
					scenes[scene], trajectory, mode, round+1, j+1, pose.step, p.fresh, p.cached, p.direct, ms(p.cache), ms(p.scheduling), p.mae,
					ms(p.stages[0]), ms(p.stages[1]), ms(p.stages[2]), ms(p.stages[3]), ms(p.stages[4]), ms(p.stages[5]), p.dropped, p.changeMAE)
			}
		}
	}
}
