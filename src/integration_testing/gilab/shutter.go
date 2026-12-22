package gilab

import "kaijuengine.com/matrix"

// A two-sided, fully absorbing rectangle. It casts shadows and interrupts
// bounce paths but stays invisible to primary probes. Static geometry and
// ray addresses behind it remain valid when the shutter slides away.
type shutter struct {
	active          bool
	axis            uint8 // plane normal, Y or Z
	plane, x, width scalar
	lo, hi          scalar // extent on the remaining axis
}

func movingShutter(scene int, phase scalar) shutter {
	phase = min(1, max(-1, phase))
	if scene == 0 || scene == 6 {
		// Horizontal shade below the ceiling emitter.
		return shutter{true, 1, 2.75, 1.6 + 2.25*phase, 1.2, .15, 2.75}
	}
	// Vertical shade across the flashlight cone.
	return shutter{true, 2, 1.2, 4 + 3.6*phase, 1.5, 1.3, 3.4}
}

func (a shutter) displacement(old shutter) scalar {
	if !a.active || !old.active {
		return 0
	}
	return matrix.Abs(a.x - old.x)
}

func (a shutter) corners() [4]vec {
	var out [4]vec
	if a.active {
		for i := range out {
			out[i][a.axis] = a.plane
			out[i][0] = a.x - .5*a.width
			if i == 1 || i == 2 {
				out[i][0] = a.x + .5*a.width
			}
			out[i][3-a.axis] = a.lo
			if i >= 2 {
				out[i][3-a.axis] = a.hi
			}
		}
	}
	return out
}

// Bound the entire segment from p to any point on the hit face before
// reconstructing its direction. Testing only the patch center would miss
// rays near a shadow boundary.
func (a shutter) mayCross(p vec, f *face) bool {
	if !a.active {
		return false
	}
	i := a.axis
	if p[i] <= a.plane && f.end[i] <= a.plane || p[i] >= a.plane && f.origin[i] >= a.plane {
		return false
	}
	return max(p[0], f.end[0]) >= a.x-.5*a.width && min(p[0], f.origin[0]) <= a.x+.5*a.width
}

// A replayed ray retains the backing face, whose plane recovers the
// original intersection distance without another BVH query.
func (a shutter) blocksHit(p, d vec, f *face) bool {
	return a.blocks(p, d, (f.origin[f.axis]-p[f.axis])/d[f.axis])
}

func (a shutter) blocks(p, d vec, limit scalar) bool {
	if !a.active || d[a.axis] == 0 {
		return false
	}
	t := (a.plane - p[a.axis]) / d[a.axis]
	if t <= 0 || t >= limit {
		return false
	}
	x := p[0] + d[0]*t
	if x < a.x-.5*a.width || x > a.x+.5*a.width {
		return false
	}
	j := 3 - a.axis
	y := p[j] + d[j]*t
	return y >= a.lo && y <= a.hi
}
