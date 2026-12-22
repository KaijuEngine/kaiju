package gilab

import (
	"os"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

// The closed divider runs from x=3.2 to x=3.4. Center the uniform
// ceiling source over it to leave two optically independent 80 cm panels.
// Only the scorer knows the room labels. Both rooms share one solver.
func TestLocalizedIsolation(t *testing.T) {
	if os.Getenv("KAIJU_GI_MOTION") != "1" {
		t.Skip("set KAIJU_GI_MOTION=1 to measure spill across a closed divider")
	}
	o, _ := (studyConfig{scene: 0}).pose(0)
	o.closed, o.step = true, (3.3-1.6)/.175
	s := patchLayout(o)
	s.camera = preset(2)
	hits := motionHits(s.world)
	checkIsolatedPanels(t, s)
	var poses [motionSteps]settings
	var shades [motionSteps]shutter
	for j := range shades {
		poses[j] = o
		x := -.6 + .2*scalar(min(j+1, motionSteps-j-1))
		shades[j] = shutter{true, 1, 3.5, x, 1.1, 0, 2.5}
	}
	refs := motionReferenceWithShutters(s.world, poses[:], shades[:], 0xd83e57b1)
	var left, right [motionSteps][]probe
	var changed bool
	for j, row := range refs {
		for k, p := range row {
			if p.h.pos[0] < 3.3 {
				left[j] = append(left[j], p)
				changed = changed || p.ref != refs[0][k].ref
			} else {
				right[j] = append(right[j], p)
				if p.ref != refs[0][k].ref {
					t.Fatalf("right reference changed on frame %d at %+v", j+1, p.h)
				}
			}
		}
	}
	if !changed || len(left[0]) == 0 || len(right[0]) == 0 {
		t.Fatal("need visible probes on both sides and a moving shadow on the left")
	}
	t.Logf("Probes left %d right %d, %d paths each", len(left[0]), len(right[0]), motionPaths)

	// A sham shutter above the ceiling produces the same motion signal
	// and identical right-side sampling without changing visibility.
	warm := func(mode string) (*solution, *surfaceCache) {
		v, c := newSurface(o, 4)
		v.camera = s.camera
		enableQualityMode(t, v, c, mode)
		c.discover(v, hits, false)
		for range 96 {
			c.advance(v, -1)
		}
		c.slots = c.slots[:len(c.slots):len(c.slots)]
		c.sweep, c.shutter = 2, true
		return v, c
	}
	advance := func(v *solution, c *surfaceCache, a shutter) {
		v.shutter, v.transport.shutter = a, a
		for i := range c.slots {
			c.slots[i].last = c.frame
		}
		c.advance(v, -1)
		c.prepare(v, bounces, false, false)
	}
	type work struct{ fresh, cached, direct, dropped int }
	type score struct{ left, leftChange, right, rightChange, spill, bias scalar }
	modes := [...]string{"confidence", "localized", "guided", "visibility"}
	const rounds = 2 * len(modes)
	var budget [motionSteps]work
	var quality [len(modes)][motionSteps]score
	var elapsed [rounds][len(modes)][motionSteps]time.Duration
	var lookup []int
	for round := range rounds {
		for k := range modes {
			i := (k + round) % len(modes)
			mode := modes[i]
			v, c := warm(mode)
			b, base := warm(mode)
			checkPipelineState(t, c, base)
			if lookup == nil {
				lookup = slices.Clone(c.lookup)
			}
			prevL, prevR := make([]vec, len(left[0])), make([]vec, len(right[0]))
			for j, a := range shades {
				advance(v, c, a)
				elapsed[round][i][j] = c.elapsed
				a.plane = 4.5
				advance(b, base, a)
				if !slices.Equal(lookup, c.lookup) || !slices.Equal(lookup, base.lookup) {
					t.Fatalf("%s frame %d residency changed", mode, j+1)
				}
				counts := work{c.traced, c.predictive.predicted, c.directEvaluations(), c.dropped}
				if round == 0 && i == 0 {
					budget[j] = counts
				}
				if counts != budget[j] || counts.fresh+counts.cached != c.gathered*c.rays {
					t.Fatalf("%s frame %d work %+v, want %+v", mode, j+1, counts, budget[j])
				}
				for slot, p := range c.slots {
					if v.origins[p.id].pos[0] >= 3.3 && (p.fresh[0] != base.slots[slot].fresh[0] || c.predictive.tiles[slot] != base.predictive.tiles[slot]) {
						t.Fatalf("%s frame %d sham changed right direct light or ray selection at patch %d", mode, j+1, p.id)
					}
				}
				var q score
				estimate := func(h hit) vec { return c.estimate(v, h) }
				q.left, q.leftChange = scoreMotion(left[j], prevL, j == 0, estimate)
				q.right, q.rightChange = scoreMotion(right[j], prevR, j == 0, estimate)
				for _, p := range right[j] {
					d := estimate(p.h).Subtract(base.estimate(b, p.h))
					q.bias += luminance(d)
					for _, x := range d {
						q.spill += matrix.Abs(x)
					}
				}
				q.bias /= scalar(len(right[j]))
				q.spill /= scalar(3 * len(right[j]))
				if mode != "confidence" && q.spill != 0 {
					t.Fatalf("%s leaked across sealed divider on frame %d", mode, j+1)
				}
				if round == 0 {
					quality[i][j] = q
				}
				if q != quality[i][j] || matrix.IsInf(q.left+q.right+q.leftChange+q.rightChange+q.spill, 0) {
					t.Fatalf("%s frame %d invalid or nondeterministic scores %+v", mode, j+1, q)
				}
			}
		}
	}
	for round := range rounds {
		for i, mode := range modes {
			for j, a := range shades {
				n, q := budget[j], quality[i][j]
				t.Logf("ISOLATION,%s,%d,%d,%.5f,%d,%d,%d,%d,%.6f,%.9f,%.9f,%.9f,%.9f,%.9f,%.9f",
					mode, round+1, j+1, a.x, n.fresh, n.cached, n.direct, n.dropped, elapsed[round][i][j].Seconds()*1000,
					q.left, q.leftChange, q.right, q.rightChange, q.spill, q.bias)
			}
		}
	}
}

// Sample the two halves independently before introducing the shutter.
// A black second room would make any spill measurement meaningless.
func checkIsolatedPanels(t *testing.T, s *solution) {
	var lit [2]bool
	for i, h := range s.origins {
		if s.covered[i] {
			continue
		}
		side := 0
		if h.pos[0] >= 3.3 {
			side = 1
		}
		for x := range 8 {
			for y := range 4 {
				if s.direct(h, (scalar(x)+.5)/8, (scalar(y)+.5)/4) != (vec{}) {
					if side != x/4 {
						t.Fatalf("opposite ceiling panel lit patch %d", i)
					}
					lit[side] = true
				}
			}
		}
	}
	if !lit[0] || !lit[1] {
		t.Fatal("missing direct light in a chamber")
	}
}
