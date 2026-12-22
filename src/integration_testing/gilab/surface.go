package gilab

import (
	"time"

	"kaijuengine.com/matrix"
)

// Face + local grid coordinates form a stable virtual address. Only demanded
// addresses get a physical history slot. values is the display resolve, never
// an input to the next frame. No visibility links persist across updates.
const (
	cacheCapacity = 8192
	maxGather     = 32
	keepFrames    = 12
	historyFrames = 32
)

func (l *Lab) sweeping() bool { return l.cache != nil && l.cache.sweep != 0 }

func (l *Lab) startSweep() {
	if l.cancel != nil {
		l.cancel()
	}
	l.results = nil
	l.ref = reference{}
	// A cancelled reference may still read its old world.
	w := *l.world
	l.world = &w
	l.view = shaded
	l.cache.residency = false
	l.cache.paused = false
	l.cache.sweep = 2
}

func (l *Lab) stopSweep() {
	if !l.sweeping() {
		return
	}
	l.cache.sweep = 0
	if l.preview {
		return
	}
	start := time.Now()
	parallel(vh, func(y int) {
		for x := range vw {
			i := y*vw + x
			if h := l.hits[i]; h.face >= 0 {
				l.directLight[i] = l.area(h, 32, uint32(i+1))
			}
		}
	})
	l.viewTime = time.Since(start)
}

func (l *Lab) updateCache(dt scalar) {
	c := l.cache
	if c.sweep != 0 {
		l.opts.step += dt * c.sweep
		if l.opts.step >= 4 || l.opts.step <= -4 {
			c.sweep = -c.sweep
			l.opts.step = min(4, max(-4, l.opts.step))
		}
		l.light = l.opts.emitter()
		l.transport.light = l.light
	}
	c.advance(l.solution, l.picked)
}

type surfacePatch struct {
	id, last, age  int
	history, fresh layers
	display        vec
	// Scratch for requesting off-screen history after the parallel gather.
	hits [maxGather]int32
}

type surfaceCache struct {
	adaptive                                     *adaptiveCache
	gathered                                     int
	diagnostics                                  *diagnostics
	slots                                        []surfacePatch
	lookup                                       []int // slot + 1, zero means absent
	visible                                      []int
	seen                                         []bool
	frame, rays, traced, added, evicted, dropped int
	paused, raw, residency                       bool
	sweep                                        scalar // signed speed in half-metres per second
	still                                        int
	elapsed                                      time.Duration
}

func newSurface(o settings, rays int) (*solution, *surfaceCache) {
	start := time.Now()
	o.stale = false
	s := patchLayout(o)
	tracing := *s.world
	tracing.accel = buildBVH(s.world)
	s.transport = &tracing
	c := &surfaceCache{
		rays: rays, lookup: make([]int, s.count), seen: make([]bool, s.count),
		slots: make([]surfacePatch, 0, min(s.count, cacheCapacity)),
	}
	s.buildTime = time.Since(start)
	return s, c
}

func (c *surfaceCache) discover(s *solution, hits []hit, preview bool) {
	clear(c.seen)
	c.visible = c.visible[:0]
	// Subsample the view for requests. During flight there is no full hit buffer.
	step := 4
	if preview {
		step = 12
	}
	for y := step / 2; y < vh; y += step {
		for x := step / 2; x < vw; x += step {
			var h hit
			if preview {
				h = s.pick(scalar(x)/vw, scalar(y)/vh)
			} else {
				h = hits[y*vw+x]
			}
			id := s.patch(h)
			if id >= 0 && !s.covered[id] && !c.seen[id] {
				c.seen[id] = true
				c.visible = append(c.visible, id)
			}
		}
	}
}

func (c *surfaceCache) request(id int) {
	if id < 0 {
		return
	}
	if k := c.lookup[id]; k > 0 {
		c.slots[k-1].last = c.frame
		return
	}
	if len(c.slots) >= cap(c.slots) {
		c.dropped++
		return
	}
	c.slots = append(c.slots, surfacePatch{id: id, last: c.frame})
	if c.adaptive != nil {
		c.adaptive.tiles[len(c.slots)-1] = adaptiveTile{}
	}
	c.lookup[id] = len(c.slots)
	c.added++
}

// Replay the same directions in the inspector without storing rays.
// Stratify radius and rotate a golden-angle sequence each frame.
func (c *surfaceCache) direction(s *solution, id, k, count int) (vec, vec) {
	h := s.origins[id]
	f := s.faces[h.face]
	seed := uint32(id+1)*2654435769 + uint32(c.frame)*2246822519
	r := rng(seed | 1)
	return f.offset(h.pos), hemisphere(f, (scalar(k)+r.next())/scalar(count), r.next()+scalar(k)*.61803399)
}

func (c *surfaceCache) gather(s *solution, index int) {
	p := &c.slots[index]
	w := s.transport
	h := s.origins[p.id]
	rho := w.faces[h.face].rho
	count := c.rays
	if a := c.adaptive; a != nil {
		t := &a.tiles[index]
		if a.previous.power == s.light.power {
			t.change = 0
		}
		if !a.moving {
			count = t.budget(p, c.rays, c.seen[p.id])
		}
		t.rays = count
	}
	inv := 1 / scalar(count)
	moving := c.adaptive != nil && c.adaptive.moving
	var old world
	if moving {
		old = *w
		old.light = c.adaptive.previous
	}
	var change scalar
	var batch []rayRecord
	if d := c.diagnostics; d != nil {
		batch = d.samples[index*c.rays : index*c.rays+count]
		clear(batch)
	}
	r := rng((uint32(p.id+1)*3266489917 + uint32(c.frame)*668265263) | 1)
	var sum layers
	for i := range count {
		u, v := r.next(), r.next()
		local := w.direct(h, u, v)
		sum[0] = sum[0].Add(local)
		if moving {
			change = max(change, relativeChange(local, old.direct(h, u, v)))
		}
		start, d := c.direction(s, p.id, i, count)
		q := w.trace(start, d, 100)
		p.hits[i] = -1
		if q.face < 0 {
			continue
		}
		// Evaluate the emitter at the exact hit. This works even on the first
		// frame and for a source or reflector completely outside the view.
		u, v = r.next(), r.next()
		direct := w.direct(q, u, v)
		if moving {
			change = max(change, relativeChange(direct, old.direct(q, u, v)))
		}
		sum[1] = sum[1].Add(direct)
		id := w.patch(q)
		if batch != nil {
			batch[i] = rayRecord{donor: id + 1, energy: luminance(direct.Multiply(rho)) / scalar(count)}
		}
		if s.covered[id] {
			continue
		}
		p.hits[i] = int32(id)
		if slot := c.lookup[id]; slot != 0 {
			prev := &c.slots[slot-1].history
			for n := 2; n <= bounces; n++ {
				sum[n] = sum[n].Add(prev[n-1])
				if batch != nil {
					batch[i].energy += luminance(prev[n-1].Multiply(rho)) / scalar(count)
				}
			}
			if batch != nil {
				batch[i].history = c.slots[slot-1].age > 0
			}
		}
		if batch != nil {
			batch[i].requested = true
		}
	}
	if moving {
		c.adaptive.tiles[index].change = change
	}
	p.fresh[0] = sum[0].Scale(inv)
	for n := 1; n <= bounces; n++ {
		p.fresh[n] = sum[n].Multiply(rho).Scale(inv)
	}
}

func (c *surfaceCache) advance(s *solution, picked int) {
	start := time.Now()
	c.frame++
	if c.sweep != 0 {
		c.still = 0
	} else {
		c.still++
	}
	c.added, c.evicted, c.dropped = 0, 0, 0
	for i := 0; i < len(c.slots); {
		p := &c.slots[i]
		if c.frame-p.last <= keepFrames {
			i++
			continue
		}
		c.lookup[p.id] = 0
		s.values[p.id] = layers{}
		last := len(c.slots) - 1
		if i != last {
			*p = c.slots[last]
			if c.adaptive != nil {
				c.adaptive.tiles[i] = c.adaptive.tiles[last]
			}
			c.lookup[p.id] = i + 1
		}
		c.slots = c.slots[:last]
		c.evicted++
	}
	if picked >= 0 && !s.covered[picked] {
		c.request(picked)
	}
	for _, id := range c.visible {
		c.request(id)
	}
	count := len(c.slots)
	c.gathered = count
	c.traced = count * c.rays
	if c.adaptive != nil {
		c.adaptive.schedule(s, c)
		if s.light.power == (vec{}) {
			count = 0
			c.gathered = 0
		}
	}
	// Read the old history throughout the gather. Publishing a patch early
	// would make both the bounce order and the result depend on worker order.
	parallel(count, func(i int) { c.gather(s, i) })
	if a := c.adaptive; a != nil {
		a.previous = s.light
		parallel(count, func(i int) {
			p := &c.slots[i]
			p.age++
			a.accumulate(p, i)
		})
	}
	for i := range count {
		p := &c.slots[i]
		if a := c.adaptive; a != nil {
			c.traced += a.tiles[i].rays
			if a.tiles[i].change >= .5 {
				a.rejected++
			}
		} else {
			p.age++
			for n, v := range p.fresh {
				// A path travels at most one additional bounce per frame.
				age := min(c.historyLimit(), max(1, p.age-max(0, n-1)))
				p.history[n] = p.history[n].Add(v.Subtract(p.history[n]).Scale(1 / scalar(age)))
			}
		}
		// Only visible receivers drive further allocation. Off-screen patches
		// cannot keep each other resident forever after a camera cut.
		if c.seen[p.id] || p.id == picked {
			for _, id := range p.hits[:c.batchSize(i)] {
				c.request(int(id))
			}
		}
	}
	c.resolve(s)
	c.elapsed = time.Since(start)
	if c.diagnostics != nil {
		c.diagnostics.observe(c)
	}
}

// A compact, face-local spatial filter. Reduce smoothing as history fills.
// Reject missing and embedded centers and never blur across a thin wall.
func (c *surfaceCache) resolve(s *solution) {
	parallel(len(c.slots), func(i int) {
		p := &c.slots[i]
		if p.age == 0 {
			return
		}
		if c.raw {
			s.values[p.id] = p.fresh
			return
		}
		light := p.history
		f := s.faces[s.origins[p.id].face]
		x, y := (p.id-f.base)%f.cols, (p.id-f.base)/f.cols
		weight := scalar(1)
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if dx == 0 && dy == 0 || x+dx < 0 || x+dx >= f.cols || y+dy < 0 || y+dy >= f.rows {
					continue
				}
				slot := c.lookup[f.index(x+dx, y+dy)]
				if slot == 0 {
					continue
				}
				q := &c.slots[slot-1]
				if q.age == 0 {
					continue
				}
				w := scalar(.65) / scalar(dx*dx+dy*dy)
				w *= min(1, scalar(q.age)/scalar(min(p.age, historyFrames)))
				w /= 1 + scalar(min(p.age, c.historyLimit()))*.055
				for n := 1; n <= bounces; n++ {
					light[n] = light[n].Add(q.history[n].Scale(w))
				}
				weight += w
			}
		}
		for n := 1; n <= bounces; n++ {
			light[n] = light[n].Scale(1 / weight)
		}
		s.values[p.id] = light
	})
}

func (c *surfaceCache) historyLimit() int {
	return min(historyFrames, 4+c.still)
}

func (c *surfaceCache) age(id int) int {
	if k := c.lookup[id]; k != 0 {
		return c.slots[k-1].age
	}
	return 0
}

// Sum the requested layers once per resident tile instead of four times
// per pixel. Keep direct illumination separate when pixel shadows are ready.
func (c *surfaceCache) prepare(s *solution, depth int, only, patchDirect bool) {
	for i := range c.slots {
		p := &c.slots[i]
		layers := &s.values[p.id]
		p.display = layers.sum(depth, only)
		if !patchDirect && (!only || depth == 0) {
			p.display = p.display.Subtract(layers[0])
		}
	}
}

func (c *surfaceCache) estimate(s *solution, h hit) vec {
	f := s.faces[h.face]
	u, v := f.coords(h.pos)
	u, v = u-.5, v-.5
	x, y := int(matrix.Floor(u)), int(matrix.Floor(v))
	a, b := u-scalar(x), v-scalar(y)
	var sum vec
	var weight scalar
	for i, w := range [4]scalar{(1 - a) * (1 - b), a * (1 - b), (1 - a) * b, a * b} {
		id := f.index(x+i%2, y+i/2)
		slot := c.lookup[id]
		if slot == 0 || c.slots[slot-1].age == 0 {
			continue
		}
		sum = sum.Add(c.slots[slot-1].display.Scale(w))
		weight += w
	}
	if weight == 0 {
		return vec{}
	}
	return sum.Scale(1 / weight)
}
