package gilab

import (
	"slices"
	"testing"
)

// Exercise clipped one-cell faces, holes and unequal evidence without
// depending on which patches a particular camera or sampling path sees.
func TestPipelineResolve(t *testing.T) {
	s, c := newSurface(settings{scene: 6, size: .2}, 4)
	c.enableDirect(s)
	r := rng(0x894d32c7)
	for id := range s.origins {
		if id%13 == 0 || s.covered[id] {
			continue
		}
		c.request(id)
		i := c.lookup[id] - 1
		p := &c.slots[i]
		p.age = id % 53
		for n := range p.history {
			p.history[n] = vec{r.next(), r.next(), r.next()}
			p.fresh[n] = vec{r.next(), r.next(), r.next()}
		}
		c.adaptive.tiles[i].rays = id % 5
		c.adaptive.tiles[i].weight[1] = 1 + 128*r.next()
		s.values[id] = p.fresh
	}
	initial := slices.Clone(s.values)
	for _, still := range []int{0, 11, historyFrames} {
		c.still = still
		for _, raw := range []bool{false, true} {
			c.raw = raw
			copy(s.values, initial)
			c.resolve(s)
			want := slices.Clone(s.values)
			copy(s.values, initial)
			c.resolvePipeline(s)
			for id := range want {
				if s.values[id] != want[id] {
					t.Fatalf("patch %d still %d raw %v: got %v, want %v", id, still, raw, s.values[id], want[id])
				}
			}
		}
	}
}
