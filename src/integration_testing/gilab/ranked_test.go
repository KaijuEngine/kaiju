package gilab

import (
	"slices"
	"testing"
)

// A cold ring needs a full batch. Even when every score is tied or a
// pool has a partial final block, the remaining quota is exact.
func TestRankedBudget(t *testing.T) {
	for _, rays := range []int{1, 2, 4, 8, 16, 32} {
		for _, ranked := range []bool{false, true} {
			s, c := newSurface(settings{size: .5}, rays)
			if ranked {
				c.enableRanked(s)
			} else {
				c.enableUniform(s)
			}
			q := c.schedule
			const n = 131
			for i := range n {
				c.request(i)
				if i >= 2 {
					c.predictive.tiles[i].stored = transportWindow
				}
			}
			for target := range n + 1 {
				q.target = target
				q.distribute(c, n)
				total := 0
				for i := range n {
					f := int(q.tiles[i].fresh)
					if f > rays || (i < 2 && f != rays) {
						t.Fatalf("invalid allocation %d for %d rays at %d", f, rays, i)
					}
					total += f
				}
				if total != max(2, target)*rays || total != q.budget {
					t.Fatalf("wrong allocation %d for %d batches of %d rays", total, target, rays)
				}
			}
		}
	}
}

func TestRankedFairness(t *testing.T) {
	s, c := newSurface(settings{size: .5}, 1)
	c.enableRanked(s)
	q := c.schedule
	q.target = 1
	for i := range 8 {
		c.request(i)
		c.predictive.tiles[i].stored = transportWindow
		q.rank[i].gain = .9
	}
	q.rank[3].incoming = 1
	q.active = true
	q.distribute(c, 8)
	if !q.fresh(3) {
		t.Fatal("strong incoming event lost to an equally old quiet tile")
	}
	var served [8]bool
	for range 24 {
		q.distribute(c, 8)
		for i := range served {
			served[i] = served[i] || q.fresh(i)
		}
	}
	if slices.Contains(served[:], false) {
		t.Fatal("a persistent event starved a quiet receiver")
	}
}

func TestRankedLiveMotion(t *testing.T) {
	o, cam := (studyConfig{scene: 2}).pose(0)
	o.size = .4
	s, c := newSurface(o, 4)
	b, ref := newSurface(o, 4)
	s.camera, b.camera = cam, cam
	c.enableRanked(s)
	ref.enableUniform(b)
	if cacheBytes(s, c)-cacheBytes(b, ref) != c.events.bytes()+storage(c.schedule.rank) {
		t.Fatal("missing priority or event storage")
	}
	hits := motionHits(s.world)
	c.discover(s, hits, false)
	ref.discover(b, hits, false)
	monitor(s, c)
	for range 96 {
		c.advance(s, -1)
		ref.advance(b, -1)
	}
	check := func() {
		t.Helper()
		if !c.schedule.active || c.schedule.budget != c.traced || c.traced+c.predictive.predicted != c.gathered*c.rays ||
			c.directEvaluations() != c.diagnostics.directSamples || c.schedule.elapsed > c.elapsed {
			t.Fatalf("frame %d active %v, budget %d vs %d traced + %d cached of %d, direct %d vs %d, scheduler %v of %v",
				c.frame, c.schedule.active, c.schedule.budget, c.traced, c.predictive.predicted, c.gathered*c.rays,
				c.directEvaluations(), c.diagnostics.directSamples, c.schedule.elapsed, c.elapsed)
		}
	}
	var mixed, different bool
	for k := range 70 {
		pose := 17 + k%4
		advanceMotion(s, c, o, pose)
		advanceMotion(b, ref, o, pose)
		check()
		for i := range c.gathered {
			a := c.schedule.tiles[i]
			mixed = mixed || (a.fresh > 0 && int(a.fresh) < c.rays)
			different = different || a.fresh != ref.schedule.tiles[i].fresh
			if int(a.fresh)+c.predictive.tiles[i].reused != c.rays {
				t.Fatal("path count changed")
			}
		}
	}
	if !mixed || !different {
		t.Fatal("did not exercise mixed batches and ranking")
	}
	c.raw = true
	advanceMotion(s, c, o, 19)
	if c.schedule.active || c.schedule.elapsed != 0 {
		t.Fatal("raw view used the scheduler")
	}
	c.raw = false
	advanceMotion(s, c, o, 0)
	if c.schedule.active {
		t.Fatal("jump used the scheduler")
	}
	advanceMotion(s, c, o, 1)
	check()
	c.discover(s, hits, false)
	if c.schedule.active {
		t.Fatal("camera discovery retained stale schedule")
	}
	s.light.power = vec{}
	s.transport.light = s.light
	c.advance(s, -1)
	if c.schedule.active || c.traced != 0 || c.schedule.budget != 0 {
		t.Fatal("lamp off retained the old budget")
	}
}

func TestRankedReplayWindow(t *testing.T) {
	q := raySchedule{tiles: make([]rayAllocation, 1)}
	for stored := 4; stored <= transportWindow; stored++ {
		for offset := range transportWindow {
			p := predictiveTile{next: uint32(100 + offset), stored: uint8(stored)}
			q.tiles[0] = rayAllocation{fresh: 1, cursor: uint8(offset)}
			q.plan(0, 4, &p)
			if p.reused != 3 {
				t.Fatal("expected three cached paths")
			}
			for j := range p.reused {
				lag := (p.next - 1 - p.replay - uint32(j)) % transportWindow
				if lag >= uint32(stored) {
					t.Fatal("replayed an uninitialized link")
				}
			}
		}
	}
}
