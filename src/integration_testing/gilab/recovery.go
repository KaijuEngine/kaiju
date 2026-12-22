package gilab

import (
	"time"

	"kaijuengine.com/matrix"
)

// The last regional estimates remain valid until the next motion or
// rediscovery. No additional per-receiver state follows the slot pool.
type recoveryCache struct {
	last int
	step int
}

func (c *surfaceCache) enableRecovery(s *solution) {
	c.enableCorrection(s)
	start := time.Now()
	c.visibilityState().correction.recovery = &recoveryCache{}
	s.buildTime += time.Since(start)
}

func (c *surfaceCache) recoveryState() *recoveryCache {
	if c.simplifiedEnabled() {
		return &c.localized.simplified.recovery
	}
	if v := c.visibilityState(); v != nil && v.correction != nil {
		return v.correction.recovery
	}
	return nil
}

func (c *surfaceCache) recoveryEnabled() bool {
	return !c.simplifiedEnabled() && c.recoveryState() != nil
}

func (l *localizedCache) recoveryFilter(id int) *regionFilter {
	if l.simplified != nil {
		return &l.simplified.filters[l.region[id]]
	}
	return &l.guided.filters[l.region[id]]
}

func (c *surfaceCache) recovering() bool {
	a := c.recoveryState()
	return a != nil && a.step > 0
}

// Only a successful moving prediction arms recovery. A jump, loss of
// power, raw sampling or a cold regional map cancels the entire window.
func (a *recoveryCache) advance(c *surfaceCache, s *solution, shift scalar) {
	a.step = 0
	if c.temporal.active && shift < 1 && c.localized.ready {
		a.last = c.frame
	} else if a.last > 0 && !c.adaptive.moving && !c.raw && c.localized.ready &&
		s.light.power == c.adaptive.previous.power && c.frame <= c.predictive.until {
		a.step = c.frame - a.last
	} else {
		a.last = 0
	}
}

func (a *recoveryCache) strength(r *regionFilter) scalar {
	return min(1, 4*matrix.Abs(r.change))
}

// Assign the last prediction a finite number of equivalent batches once.
// First bounce has a current direct-light estimate. Subsequent bounces
// read older donors, so give them only a third as much confidence.
// At a rapidly changing surface keep a quarter of either prior.
func (a *recoveryCache) start(r *regionFilter, t *adaptiveTile) {
	n := scalar(t.rays) * (1 - .75*a.strength(r))
	t.weight[1] = 6 * n
	for b := 2; b <= bounces; b++ {
		t.weight[b] = 2 * n
	}
}

func (c *surfaceCache) recoveryChange(id int) (scalar, bool) {
	if !c.recovering() || id < 0 || id >= len(c.lookup) {
		return 0, false
	}
	a := c.recoveryState()
	i := c.lookup[id] - 1
	if i < 0 || i >= c.gathered || c.slots[i].id != id || c.slots[i].age <= bounces+1+a.step {
		return 0, false
	}
	l := c.localized
	return a.strength(l.recoveryFilter(id)), true
}
