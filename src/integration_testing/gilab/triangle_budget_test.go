package gilab

import (
	"os"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

// Exercise the same 14 trajectories as the frozen comparison, including
// its eight 96-update stops. Only the triangle density changes in Scaling.
func TestTriangleParity(t *testing.T) {
	if os.Getenv("KAIJU_GI_TRIANGLES") != "1" {
		t.Skip("set KAIJU_GI_TRIANGLES=1 for Experiment 21")
	}
	for _, scene := range []int{0, 2} {
		for _, name := range []string{"forward", "reverse", "jittered", "eased", "reversal", "shutter", "crossing"} {
			t.Run(scenes[scene]+"/"+name, func(t *testing.T) {
				p := newBudgetPath(t, scene, name)
				steps := motionSteps
				if name == "forward" || name == "reverse" || name == "shutter" || name == "crossing" {
					steps += 96
				}
				measureBridge(t, p, steps, false, 1)
			})
		}
	}
}

func TestTriangleScaling(t *testing.T) {
	if os.Getenv("KAIJU_GI_TRIANGLES") != "1" {
		t.Skip("set KAIJU_GI_TRIANGLES=1 for Experiment 21")
	}
	p := newBudgetPath(t, 0, "shutter")
	for _, guard := range []bool{false, true} {
		measureBridge(t, p, recoverySteps, guard, 1_000, 10_000, 100_000, 1_000_000)
	}
}

func bridgeWarm(t *testing.T, p budgetPath, m *triangleBridge) (*solution, *surfaceCache) {
	if m == nil {
		return p.warm(t, SolverV1)
	}
	s, c := newSurface(p.o, 4)
	s.camera = p.cam
	enableQualityMode(t, s, c, SolverV1)
	s.transport.accel = &faceBVH{triangleTrace: m.trace}
	c.discover(s, p.hits, false)
	for _, pose := range []int{p.first, p.last} {
		for range 96 {
			advanceMotion(s, c, p.o, pose)
		}
	}
	c.slots = c.slots[:len(c.slots):len(c.slots)]
	return s, c
}

func bridgeAdvance(s *solution, c *surfaceCache, p budgetPath, j int) {
	k := min(j, motionSteps-1)
	p.pose(s, c, k)
	if j >= motionSteps {
		c.sweep = 0
	}
	for i := range c.slots {
		c.slots[i].last = c.frame
	}
	advanceMotionPose(s, c, p.poses[k])
	c.prepare(s, bounces, false, false)
}

func bridgePlan(t *testing.T, p budgetPath, steps int) [][]uint8 {
	// The Localized recording gives the same post-stop budgets used in
	// Experiment 20. No sampling override during motion or relighting.
	plan := make([][]uint8, steps)
	if steps > motionSteps {
		s, c := p.warm(t, "localized")
		for j := range steps {
			bridgeAdvance(s, c, p, j)
			if j >= motionSteps+bounces-1 {
				plan[j] = make([]uint8, c.gathered)
				for i := range c.gathered {
					plan[j][i] = uint8(c.batchSize(i))
				}
			}
		}
	}
	return plan
}

func measureBridge(t *testing.T, p budgetPath, steps int, guard bool, targets ...int) {
	plan := bridgePlan(t, p, steps)
	for _, target := range targets {
		w := fixture(p.o)
		n := bridgeDivisions(w, target)
		m := buildTriangleBridge(t, w, n, guard)
		tris := m.tree.PrimitiveCount()
		view := *w
		view.camera = p.cam
		view.accel = &faceBVH{triangleTrace: m.trace}
		start := time.Now()
		candidate := motionHits(&view)
		discovery := time.Since(start)
		var mismatch int
		for i, h := range p.hits {
			if w.patch(h) != w.patch(candidate[i]) {
				mismatch++
			}
		}
		start = time.Now()
		s, c := bridgeWarm(t, p, nil)
		baseWarm := time.Since(start)
		start = time.Now()
		u, v := bridgeWarm(t, p, m)
		meshWarm := time.Since(start)
		ms := func(d time.Duration) float64 { return d.Seconds() * 1e3 }
		// Subtract the analytical BVH. Shared receiver arrays, address tables
		// and chart metadata stay in both budgets.
		a := s.transport.accel
		analytic := storage(a.nodes) + storage(a.ids) + a.simdBytes()
		working := cacheBytes(s, c) - analytic
		t.Logf("BRIDGE,%s,%s,%t,%d,%d,%d,%d,%d,%d,%d,%d,%d,%.5f,%.5f,%.5f,%.5f", scenes[p.o.scene], p.trajectory, guard, n, tris, len(w.faces), len(c.localized.regions), working, analytic, m.bytes(), len(candidate), mismatch, ms(m.build), ms(discovery), ms(baseWarm), ms(meshWarm))
		if working != cacheBytes(u, v) || !slices.Equal(c.lookup, v.lookup) {
			t.Fatalf("triangle %d layout differs (%d vs %d bytes, %d vs %d slots)", tris, working, cacheBytes(u, v), len(c.slots), len(v.slots))
		}
		prevA, prevB := make([]vec, len(p.refs[0])), make([]vec, len(p.refs[0]))
		for j := range steps {
			c.adaptive.fixed, v.adaptive.fixed = plan[j], plan[j]
			if j%2 == 0 {
				bridgeAdvance(s, c, p, j)
				bridgeAdvance(u, v, p, j)
			} else {
				bridgeAdvance(u, v, p, j)
				bridgeAdvance(s, c, p, j)
			}
			refs := p.refs[min(j, motionSteps-1)]
			maeA, changeA := scoreMotion(refs, prevA, j == 0, func(h hit) vec { return c.estimate(s, h) })
			maeB, changeB := scoreMotion(refs, prevB, j == 0, func(h hit) vec { return v.estimate(u, h) })
			var difference, peak scalar
			for i := range prevA {
				for k := range 3 {
					d := matrix.Abs(prevA[i][k] - prevB[i][k])
					difference += d
					peak = max(peak, d)
				}
			}
			difference /= scalar(3 * len(prevA))
			matched := c.traced == v.traced && c.predictive.predicted == v.predictive.predicted && c.directEvaluations() == v.directEvaluations() && c.dropped == v.dropped
			if !v.visibilityEnabled() || !v.localized.ready || !slices.Equal(c.lookup, v.lookup) {
				t.Fatalf("step %d receiver layout or prediction changed", j+1)
			}
			for i := range c.gathered {
				if c.batchSize(i) != v.batchSize(i) || c.predictive.tiles[i].next != v.predictive.tiles[i].next {
					matched = false
					break
				}
			}
			if (guard || n == 1) && !matched {
				t.Fatalf("triangle %d step %d changed the matched workload", tris, j+1)
			}
			if !(difference <= .0001) {
				t.Fatalf("step %d mean RGB difference %g", j+1, difference)
			}
			t.Logf("TRI,%s,%s,%t,%d,%d,%t,%d,%d,%d,%d,%d,%d,%d,%d,%.9f,%.9f,%.9f,%.9f,%.9f,%.9f,%.6f,%.6f", scenes[p.o.scene], p.trajectory, guard, tris, j+1, matched, c.traced, c.predictive.predicted, c.directEvaluations(), c.dropped, v.traced, v.predictive.predicted, v.directEvaluations(), v.dropped, maeA, maeB, changeA, changeB, difference, peak, ms(c.elapsed), ms(v.elapsed))
		}
	}
}
