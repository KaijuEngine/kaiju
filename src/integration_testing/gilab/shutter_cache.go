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
	a, b := &s.shutter, &c.previousShutter
	if paired && a.active && b.active && a.axis == b.axis && a.plane == b.plane {
		// A sliding shutter keeps its plane. Share the face rejection and
		// segment intersection, preserving each pose's own edge tests.
		i := a.axis
		if p[i] <= a.plane && f.end[i] <= a.plane || p[i] >= a.plane && f.origin[i] >= a.plane {
			return false, false
		}
		lo, hi := min(p[0], f.origin[0]), max(p[0], f.end[0])
		now := hi >= a.x-.5*a.width && lo <= a.x+.5*a.width
		old := hi >= b.x-.5*b.width && lo <= b.x+.5*b.width
		if !now && !old {
			return false, false
		}
		_, d := c.direction(s, receiver, k, count)
		hit, prev := coplanarHits(a, b, p, d, f)
		return now && hit, old && prev
	}
	now := s.shutter.mayCross(p, f)
	old := paired && c.previousShutter.mayCross(p, f)
	if !now && !old {
		return false, false
	}
	_, d := c.direction(s, receiver, k, count)
	return now && s.shutter.blocksHit(p, d, f), old && c.previousShutter.blocksHit(p, d, f)
}

// Both active rectangles share the same plane. Keep the ray parameter
// and backing-face limit in the same arithmetic order as blocksHit.
func coplanarHits(a, b *shutter, p, d vec, f *face) (bool, bool) {
	i := a.axis
	if d[i] == 0 {
		return false, false
	}
	t := (a.plane - p[i]) / d[i]
	if t <= 0 || t >= (f.origin[f.axis]-p[f.axis])/d[f.axis] {
		return false, false
	}
	x := p[0] + d[0]*t
	j := 3 - i
	y := p[j] + d[j]*t
	return x >= a.x-.5*a.width && x <= a.x+.5*a.width && y >= a.lo && y <= a.hi,
		x >= b.x-.5*b.width && x <= b.x+.5*b.width && y >= b.lo && y <= b.hi
}
