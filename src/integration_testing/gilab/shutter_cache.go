package gilab

// Express movement of a blocker in its own widths, including when
// a fixed emitter would otherwise leave the cache asleep.
func (c *surfaceCache) motionShift(s *solution) scalar {
	prev := c.adaptive.previous
	shift := prev.center.Subtract(s.light.center).Length()/max(s.light.width, s.light.height, 2*s.opts.size) + prev.normal.Subtract(s.light.normal).Length()
	if s.shutter.active {
		shift = max(shift, s.shutter.displacement(c.previousShutter)/s.shutter.width)
	}
	return shift
}

// A virtual patch center is not the original hit. Recreate the ray only
// if the current or previous shutter could cross the segment to its face.
// This also works across a rolled-over prediction ring.
func (c *surfaceCache) blockedReplay(s *solution, receiver, donor, k, count int, paired bool) (blocked, wasBlocked bool) {
	h := s.origins[receiver]
	p := s.faces[h.face].offset(h.pos)
	f := &s.faces[s.origins[donor].face]
	now := s.shutter.mayCross(p, f)
	old := paired && c.previousShutter.mayCross(p, f)
	if !now && !old {
		return false, false
	}
	_, d := c.direction(s, receiver, k, count)
	return now && s.shutter.blocksHit(p, d, f), old && c.previousShutter.blocksHit(p, d, f)
}
