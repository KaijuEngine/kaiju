package gilab

import "kaijuengine.com/matrix"

// State follows physical slots, including swap removal. It is independent of
// the lab's optional measurement buffers and never reads reference pixels.
type adaptiveTile struct {
	rays     int
	weight   [bounces + 1]scalar
	variance scalar
	change   scalar
}

type adaptiveCache struct {
	tiles    []adaptiveTile
	fixed    []uint8 // matched stop test only, nil during normal scheduling
	previous emitter
	moving   bool
	rejected int
}

func (c *surfaceCache) enableAdaptive() {
	c.adaptive = &adaptiveCache{tiles: make([]adaptiveTile, cap(c.slots))}
}

func (c *surfaceCache) batchSize(slot int) int {
	if c.adaptive == nil {
		return c.rays
	}
	return c.adaptive.tiles[slot].rays
}

// Estimate the number of samples needed to keep the standard error of
// the accumulated estimate below an absolute + relative luminance floor.
// A one-ray floor keeps dark or hidden reflectors discoverable.
func (t *adaptiveTile) budget(p *surfacePatch, limit int, visible bool) int {
	if p.age < 8 {
		return limit
	}
	mean := luminance(p.history.sum(bounces, false).Subtract(p.history[0]))
	tolerance := scalar(.003) + .05*mean
	target := t.variance / (tolerance * tolerance * scalar(min(64, p.age)))
	floor := 1
	if !visible {
		target *= .5
	} else if limit >= 4 && (p.age < 32 || mean > .04) {
		// Keep enough directions to rediscover off-screen donors while
		// warming up and on receivers carrying substantial bounce light.
		floor = 2
	}
	return min(limit, max(floor, int(matrix.Ceil(min(target, scalar(limit))))))
}

// One emitter and no sky: zero power implies zero energy at every depth.
// Drop the entire previous solution before a donor can be sampled. A new
// light must start cold. Cuts of the camera alone do not change transport.
func (a *adaptiveCache) schedule(s *solution, c *surfaceCache) {
	light := s.light
	dark := light.power == (vec{})
	powerChanged := a.previous.power != light.power
	a.moving = !powerChanged && (light != a.previous || s.shutter != c.previousShutter)
	a.rejected = 0
	c.traced = 0
	if !powerChanged && !dark {
		return
	}
	for i := range c.slots {
		p, t := &c.slots[i], &a.tiles[i]
		t.change = 0
		if powerChanged && p.age > 0 {
			*t = adaptiveTile{change: 1}
			p.history = layers{}
			p.fresh = layers{}
			p.age = 0
			s.values[p.id] = layers{}
			if dark {
				a.rejected++
			}
		}
	}
}

// Compare identical illumination samples under both emitter poses. Using
// the same surface, direction and lamp UV avoids treating Monte Carlo
// variation between two unrelated batches as a lighting change.
func relativeChange(now, old vec) scalar {
	x, y := luminance(now), luminance(old)
	return matrix.Abs(x-y) / (.002 + max(x, y))
}

func (a *adaptiveCache) accumulate(p *surfacePatch, i int, spatial bool) {
	t := &a.tiles[i]
	n := scalar(t.rays)
	if t.change >= .5 {
		// A large local change discards direct and first-bounce history.
		// Higher orders still read the previous frame, so keep their weight
		// short instead of promoting potentially stale donors to certainty.
		t.weight[0], t.weight[1] = 0, 0
		t.variance = 0
	}
	before := luminance(p.history.sum(bounces, false).Subtract(p.history[0]))
	after := luminance(p.fresh.sum(bounces, false).Subtract(p.fresh[0]))
	delta := after - before
	if p.age > 1 {
		// Convert batch variance to approximate single-ray variance.
		t.variance += (n*delta*delta - t.variance) / scalar(min(p.age-1, 16))
	}
	for depth, v := range p.fresh {
		mass := t.weight[depth]
		if spatial && depth > 1 && p.age <= 2*depth {
			// Early donors are still missing long paths. Fade out
			// incomplete samples as those paths become available.
			mass *= .5
		}
		if a.moving {
			mass = min(mass, n*max(1, 6-10*t.change))
		}
		if p.age <= depth {
			mass = 0
		}
		// Weight by rays rather than updates. Old samples have a bounded
		// influence even when a previously quiet tile receives more work.
		mass = min(mass, max(128, n*64)-n)
		p.history[depth] = p.history[depth].Add(v.Subtract(p.history[depth]).Scale(n / (mass + n)))
		t.weight[depth] = mass + n
	}
}
