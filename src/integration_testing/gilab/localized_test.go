package gilab

import "testing"

// A little chain with no direct visibility from end to end. Each ring
// includes eight escapes and eight hits. The fourth region is independent.
func TestLocalizedTwoHops(t *testing.T) {
	s, c := newSurface(settings{scene: 0, size: .4}, 4)
	c.enableLocalized(s)
	a := c.localized
	var ids []int
	var used [regionLimit]bool
	for id, group := range a.region {
		if s.covered[id] || used[group] {
			continue
		}
		used[group] = true
		ids = append(ids, id)
		c.request(id)
		if len(ids) == 4 {
			break
		}
	}
	if len(ids) != 4 {
		t.Fatal("need four surface regions")
	}
	// Use different physical slots and virtual addresses. The first
	// receiver reads the second, which reads the third.
	for i := range ids {
		p := &c.slots[i]
		p.age = 40
		p.history[0] = vec{1, 1, 1}
		p.fresh[0] = p.history[0]
		a.drift[i] = 1
	}
	c.slots[2].fresh[0] = vec{}
	a.project(s, c, len(ids))
	if a.ready || a.drift[0] != 0 {
		t.Fatal("empty rings retained a prediction")
	}
	for i, donor := range []int{1, 2, 1, 3} {
		link := &c.predictive.tiles[i]
		for range transportWindow {
			link.remember(ids[3])
		}
		for range 8 {
			link.remember(ids[donor])
			link.remember(-1)
		}
	}
	a.project(s, c, len(ids))
	if !a.ready || a.drift[0] >= -.9 || a.drift[0] < -1 || a.drift[1] != 0 || a.drift[3] != 0 {
		t.Fatalf("unexpected change at two hops %v", a.drift[:4])
	}
	n := len(a.regions)
	for i, donor := range []int{1, 2, 1, 3} {
		from, to := int(a.region[ids[donor]]), int(a.region[ids[i]])
		if a.transfer[from*n+to] != .5*a.regions[to].rho {
			t.Fatal("escapes or old links affected normalization")
		}
	}
	c.slots[2].fresh[0] = vec{1, 1, 1}
	a.project(s, c, len(ids))
	if a.drift[0] != 0 {
		t.Fatal("the previous frame leaked into the projected signal")
	}
	c.discover(s, motionHits(s.world), false)
	if a.ready {
		t.Fatal("rediscovery kept stale training")
	}
}

func TestLocalizedBudgetAndFallback(t *testing.T) {
	for _, columns := range []int{0, 6} {
		o := settings{scene: 2, size: .4, columns: columns}
		s, c := newSurface(o, 4)
		c.enableLocalized(s)
		a := c.localized
		base, b := newSurface(o, 4)
		b.enableTemporal(base)
		if cacheBytes(s, c)-cacheBytes(base, b) != a.bytes()+storage(c.temporal.confidence) {
			t.Fatal("incorrect solver storage")
		}
		if (len(a.regions) == 0) != (len(s.faces) > regionLimit) || len(a.regions) > regionLimit {
			t.Fatal("incorrect transfer capacity")
		}
		if columns == 0 {
			if len(a.region) != s.count {
				t.Fatal("missing region mapping")
			}
			owner := map[uint8]int{}
			for id, group := range a.region {
				face := s.origins[id].face
				if prev, ok := owner[group]; ok && prev != face {
					t.Fatal("one region spans distinct faces")
				}
				owner[group] = face
			}
		} else if len(a.transfer) > 0 {
			t.Fatal("expected a bounded fallback")
		}
	}
}
