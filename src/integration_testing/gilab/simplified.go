package gilab

// Only the regional coefficients and the stop counters survive projection.
// The ordinary temporal replay already sees both poses of the shutter.
type simplifiedCache struct {
	filters  []regionFilter
	recovery recoveryCache
}

func (c *surfaceCache) enableSimplified(s *solution) { c.initRegions(s, simplifiedMode) }

func (c *surfaceCache) simplifiedEnabled() bool {
	return c.localized != nil && c.localized.simplified != nil
}

func (c *surfaceCache) simplifiedChange(id int) (scalar, bool) {
	if !c.simplifiedEnabled() || !c.localized.ready || !c.temporal.active ||
		c.temporal.response >= .5 || id < 0 || id >= len(c.lookup) {
		return 0, false
	}
	i := c.lookup[id] - 1
	if i < 0 || i >= c.gathered || c.slots[i].id != id || c.slots[i].age <= bounces+1 {
		return 0, false
	}
	return c.localized.recoveryFilter(id).change, true
}
