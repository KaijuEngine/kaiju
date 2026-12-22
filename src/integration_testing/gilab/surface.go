package gilab

import (
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
)

// Face + local grid coordinates form a stable virtual address. Only demanded
// addresses get a physical history slot. Experiment 13 also uses the
// previous face-local resolve as a prior in the history pass.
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
	l.cache.shutter = false
	l.setShutter()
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

func (l *Lab) setShutter() {
	l.world.shutter = shutter{}
	if l.cache.shutter {
		l.world.shutter = movingShutter(l.opts.scene, -l.opts.step/4)
	}
	l.transport.shutter = l.world.shutter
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
		l.setShutter()
	}
	c.advance(l.solution, l.picked)
}

type surfacePatch struct {
	id, last, age  int
	history, fresh layers
	display        vec
}

type surfaceCache struct {
	localized       *localizedCache
	shutter         bool
	previousShutter shutter
	temporal        *temporalCache
	schedule        *raySchedule
	events          *eventCache
	hold            *holdCache
	pipeline        *transportPipeline
	timer           chrono.HighResolutionTimer
	stages          [6]time.Duration
	direct          *directCache
	bounds          boundsMode
	clamp           bool
	boundUntil      int
	predictive      *predictiveCache
	// Scratch for deferred requests. Reserve only the chosen ray ceiling.
	hits                                         []int32
	spatial                                      *spatialCache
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
		hits:  make([]int32, min(s.count, cacheCapacity)*rays),
		slots: make([]surfacePatch, 0, min(s.count, cacheCapacity)),
	}
	s.buildTime = time.Since(start)
	return s, c
}

func (c *surfaceCache) discover(s *solution, hits []hit, preview bool) {
	if a := c.recoveryState(); a != nil {
		*a = recoveryCache{}
	}
	if c.localized != nil {
		c.localized.ready = false
	}
	if c.temporal != nil {
		c.temporal.active = false
	}
	if c.schedule != nil {
		c.schedule.invalidate()
	}
	if c.hold != nil {
		c.hold.invalidate()
	}
	if c.events != nil {
		c.events.invalidate()
	}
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
	if c.spatial != nil {
		c.spatial.mapDonors(s, c.seen)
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
	if c.schedule != nil {
		c.schedule.resetTile(len(c.slots)-1, id)
	}
	if c.hold != nil {
		c.hold.tiles[len(c.slots)-1] = holdTile{}
	}
	if c.direct != nil {
		c.direct.blockers[len(c.slots)-1] = 0
	}
	if c.predictive != nil {
		c.predictive.tiles[len(c.slots)-1] = predictiveTile{}
	}
	if c.spatial != nil {
		c.spatial.tiles[len(c.slots)-1] = spatialTile{}
	}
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
	if c.spatial != nil {
		i := c.lookup[id] - 1
		first := c.spatial.tiles[i].first
		if c.predictive != nil {
			t := &c.predictive.tiles[i]
			if k < t.reused {
				if c.schedule != nil && c.schedule.active && t.stored == transportWindow {
					// Reconstruct the original sequence number even if the
					// replayed prefix crossed the end of the ring.
					first = first - transportWindow + (t.replay+uint32(k)-first)%transportWindow
					k = 0
				} else {
					first = t.replay
				}
			} else {
				k -= t.reused
			}
		}
		return f.offset(h.pos), spatialDirection(f, id, first+uint32(k))
	}
	seed := uint32(id+1)*2654435769 + uint32(c.frame)*2246822519
	r := rng(seed | 1)
	return f.offset(h.pos), hemisphere(f, (scalar(k)+r.next())/scalar(count), r.next()+scalar(k)*.61803399)
}

func (c *surfaceCache) gather(s *solution, index, picked int) {
	p := &c.slots[index]
	w := s.transport
	h := s.origins[p.id]
	rho := w.faces[h.face].rho
	count := c.rays
	if c.predictive != nil {
		c.predictive.tiles[index].reused = 0
		c.predictive.tiles[index].fallback = false
	}
	if a := c.adaptive; a != nil {
		t := &a.tiles[index]
		if a.previous.power == s.light.power {
			t.change = 0
		}
		if a.fixed != nil {
			// Replay a recorded steady-state budget after the relighting
			// window. Preserve the sample sequence even on skipped slots.
			c.spatial.tiles[index].first += uint32(t.rays)
			count = int(a.fixed[index])
			if count == 0 {
				c.spatial.tiles[index].work = directWork{}
				t.rays = 0
				return
			}
		} else {
			if c.spatial != nil && !c.spatial.refresh(c, s, index, picked) {
				c.spatial.tiles[index].work = directWork{}
				t.rays = 0
				return
			}
			if !a.moving && (c.predictive == nil || c.frame > c.predictive.until) {
				count = t.budget(p, c.rays, c.seen[p.id])
			}
			if c.hold != nil && c.skipTransport(index, picked, count) {
				c.hold.tiles[index].skipped = true
				if !c.direct.active {
					c.spatial.tiles[index].work = directWork{}
				}
				t.rays = 0
				return
			}
		}
		t.rays = count
	}
	if c.predictive != nil {
		c.spatial.tiles[index].first = c.predictive.tiles[index].next
	}
	inv := 1 / scalar(count)
	moving := c.adaptive != nil && c.adaptive.moving
	var old world
	if moving && (c.pipeline == nil || c.frame > c.predictive.until) {
		old = *w
		old.light = c.adaptive.previous
		old.shutter = c.previousShutter
	}
	var change scalar
	var batch []rayRecord
	if d := c.diagnostics; d != nil {
		batch = d.samples[index*c.rays : index*c.rays+count]
		clear(batch)
	}
	var plan *predictiveTile
	if c.predictive != nil && c.frame <= c.predictive.until {
		plan = &c.predictive.tiles[index]
		if c.schedule != nil && c.schedule.active {
			c.schedule.plan(index, count, plan)
		} else if c.predictive.selective {
			c.selectBatch(index, plan, count)
		} else {
			plan.plan(p.id, c.frame, count)
		}
	}
	var work directWork
	var skipLocal bool
	if plan != nil {
		work.evaluated = uint8(min(4, c.rays))
		if c.direct != nil {
			work = c.spatial.tiles[index].work
		}
		if c.pipeline != nil && plan.reused == count {
			c.replayBatch(s, index, plan, batch, rho, inv)
			return
		}
	} else if c.direct != nil {
		f := &w.faces[h.face]
		skipLocal = c.direct.excluded(w.light, f, f.offset(h.pos))
	} else {
		work.evaluated = uint8(count)
	}
	r := rng((uint32(p.id+1)*3266489917 + uint32(c.frame)*668265263) | 1)
	hits := c.hits[index*c.rays : index*c.rays+count]
	var sum layers
	for i := range count {
		hits[i] = -1
		var id int
		var direct vec
		shared := false
		if plan != nil && i < plan.reused {
			id = int(plan.links[(plan.replay+uint32(i))%transportWindow]) - 1
			if id < 0 {
				continue
			}
			if w.shutter.active {
				if blocked, _ := c.blockedReplay(s, p.id, id, i, count, false); blocked {
					continue
				}
			}
			// Remap at use time so camera cuts and evictions cannot
			// redirect a cached hit to an unrelated surface.
			if slot := c.lookup[c.spatial.donor[id]]; slot > 0 {
				direct = c.slots[slot-1].fresh[0]
				shared = true
			} else {
				q := s.origins[id]
				direct = work.correction(w, q, r.next(), r.next(), c.direct)
				if c.clamp {
					direct = w.boundDirect(q, direct)
				}
			}
		} else {
			if plan == nil {
				u, v := r.next(), r.next()
				var local vec
				if skipLocal {
					work.geometry++
				} else if c.direct != nil {
					f := &w.faces[h.face]
					local = work.sample(w, f, f.offset(h.pos), u, v, &c.direct.blockers[index])
				} else {
					local = w.direct(h, u, v)
				}
				sum[0] = sum[0].Add(local)
				if moving {
					change = max(change, relativeChange(local, old.direct(h, u, v)))
				}
			}
			start, d := c.direction(s, p.id, i, count)
			q := w.trace(start, d, 100)
			id = w.patch(q)
			if c.predictive != nil {
				// Cache the permanent surface behind the shutter. A moving
				// blocker changes visibility, never the stored direction.
				c.predictive.tiles[index].remember(id)
			}
			if id < 0 || (w.shutter.active && w.shutter.blocksHit(start, d, &w.faces[q.face])) {
				continue
			}
			// Fresh corrections always evaluate the exact point.
			u, v := r.next(), r.next()
			direct = work.correction(w, q, u, v, c.direct)
			if plan == nil && moving {
				change = max(change, relativeChange(direct, old.direct(q, u, v)))
			}
			if c.clamp {
				direct = w.boundDirect(q, direct)
			}
		}
		sum[1] = sum[1].Add(direct)
		if batch != nil {
			batch[i] = rayRecord{donor: id + 1, energy: luminance(direct.Multiply(rho)) / scalar(count), shared: shared}
		}
		if s.covered[id] {
			continue
		}
		if c.spatial != nil {
			id = int(c.spatial.donor[id])
		}
		hits[i] = int32(id)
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
		if plan == nil {
			work.evaluated *= 2
		}
	}
	if c.spatial != nil {
		c.spatial.tiles[index].work = work
	}
	if plan == nil {
		p.fresh[0] = sum[0].Scale(inv)
		if c.clamp {
			p.fresh[0] = w.boundDirect(h, p.fresh[0])
		}
	}
	for n := 1; n <= bounces; n++ {
		p.fresh[n] = sum[n].Multiply(rho).Scale(inv)
	}
}

// Adjacent slots share cache lines in the sample counters and occluder
// hints. Distribute blocks, keeping neighbors on the same worker. All
// policies use the same layout for the measured passes.
func parallelTiles(n int, fn func(int)) {
	const block = 64
	parallel((n+block-1)/block, func(k int) {
		first := k * block
		for i := first; i < min(first+block, n); i++ {
			fn(i)
		}
	})
}

func (c *surfaceCache) advance(s *solution, picked int) {
	c.timer.Start()
	c.frame++
	if c.sweep != 0 {
		c.still = 0
	} else {
		c.still++
	}
	c.added, c.evicted, c.dropped = 0, 0, 0
	for i := 0; i < len(c.slots); {
		p := &c.slots[i]
		retention := keepFrames
		if c.spatial != nil && int(c.spatial.donor[p.id]) == p.id && len(c.slots) < cap(c.slots) {
			retention *= 4
		}
		if c.frame-p.last <= retention {
			i++
			continue
		}
		c.lookup[p.id] = 0
		s.values[p.id] = layers{}
		last := len(c.slots) - 1
		if i != last {
			*p = c.slots[last]
			if c.schedule != nil {
				c.schedule.tiles[i] = c.schedule.tiles[last]
			}
			if c.hold != nil {
				c.hold.tiles[i] = c.hold.tiles[last]
			}
			if c.direct != nil {
				c.direct.blockers[i] = c.direct.blockers[last]
			}
			if c.predictive != nil {
				c.predictive.tiles[i] = c.predictive.tiles[last]
			}
			if c.spatial != nil {
				c.spatial.tiles[i] = c.spatial.tiles[last]
			}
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
	if c.spatial != nil {
		c.spatial.reused = 0
		if c.adaptive.moving {
			// Propagate the new lamp pose one bounce per update
			// before resuming the staggered schedule.
			c.spatial.refreshUntil = c.frame + bounces - 1
		}
	}
	if h := c.hold; h != nil {
		h.held = 0
		if c.adaptive.previous.power != s.light.power || (c.adaptive.moving && c.frame > c.predictive.until) {
			h.invalidate()
		}
	}
	var start time.Duration
	if a := c.temporal; a != nil {
		a.active = c.gradual(s, count)
	}
	if q := c.schedule; q != nil {
		start = c.timer.Elapsed()
		q.elapsed, q.budget = 0, 0
		active := c.gradual(s, count)
		if active && !q.active {
			q.offset = 0
			for i := range count {
				q.resetTile(i, c.slots[i].id)
			}
		}
		q.active = active
	}
	if c.events != nil {
		c.events.begin(c, s, count)
	}
	c.stages[0] = c.timer.Elapsed()
	if q := c.schedule; q != nil && q.active {
		q.elapsed = c.stages[0] - start
	}
	if c.direct != nil {
		c.direct.begin(s.light)
	}
	c.prepareRelighting(s, count)
	if q := c.schedule; q != nil && q.active {
		start = c.timer.Elapsed()
		if q.ranked {
			c.events.dispatchTo(q)
		} else if c.events != nil {
			c.events.dispatch()
		}
		q.distribute(c, count)
		q.elapsed += c.timer.Elapsed() - start
	} else if c.events != nil {
		c.events.dispatch()
	}
	c.stages[1] = c.timer.Elapsed()
	if c.pipeline != nil {
		c.runPipeline(s, count, picked)
	} else {
		c.runStandard(s, count, picked)
	}
	c.stages[4] = c.timer.Elapsed()
	c.resolve(s)
	c.previousShutter = s.shutter
	c.elapsed = c.timer.Elapsed()
	c.stages[5] = c.elapsed
	for i := len(c.stages) - 1; i > 0; i-- {
		c.stages[i] -= c.stages[i-1]
	}
	if c.diagnostics != nil {
		c.diagnostics.observe(c)
	}
}

func (c *surfaceCache) runStandard(s *solution, count, picked int) {
	parallelTiles(count, func(i int) { c.gather(s, i, picked) })
	c.stages[2] = c.timer.Elapsed()
	if a := c.adaptive; a != nil {
		var shift scalar
		if c.predictive != nil && a.moving {
			shift = c.motionShift(s)
		}
		a.previous = s.light
		parallelTiles(count, func(i int) {
			p := &c.slots[i]
			if a.tiles[i].rays == 0 {
				return
			}
			if c.predictive != nil && a.moving {
				correctPrediction(p, &a.tiles[i], shift, c.predictive.selective)
			} else if c.predictive != nil && c.frame <= c.predictive.until {
				for n := 2; n <= bounces; n++ {
					if c.frame <= c.predictive.until-bounces+n {
						a.tiles[i].weight[n] *= .25
					}
				}
			}
			p.age++
			a.accumulate(p, i, c.spatial != nil)
		})
	}
	c.stages[3] = c.timer.Elapsed()
	for i := range count {
		p := &c.slots[i]
		if a := c.adaptive; a != nil {
			if a.tiles[i].rays == 0 {
				c.spatial.reused++
				continue
			}
			c.traced += a.tiles[i].rays
			if c.predictive != nil {
				n := c.predictive.tiles[i].reused
				c.traced -= n
				c.predictive.predicted += n
				if c.predictive.tiles[i].fallback {
					c.predictive.fallbacks++
				}
			}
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
			for _, id := range c.hits[i*c.rays : i*c.rays+c.batchSize(i)] {
				c.request(int(id))
			}
		}
	}
}

// A compact, face-local spatial filter. Reduce smoothing as history fills.
// Reject missing and embedded centers and never blur across a thin wall.
func (c *surfaceCache) resolve(s *solution) {
	if c.pipeline != nil {
		c.resolvePipeline(s)
		return
	}
	parallelTiles(len(c.slots), func(i int) {
		p := &c.slots[i]
		if p.age == 0 {
			return
		}
		if c.raw {
			s.values[p.id] = p.fresh
			return
		}
		if c.spatial != nil && c.batchSize(i) == 0 {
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
				if c.spatial != nil {
					// A rarely sampled neighbor has less evidence.
					here, there := c.adaptive.tiles[i].weight[1], c.adaptive.tiles[slot-1].weight[1]
					w *= min(1, there/here)
				}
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
		// A subpixel sliver can be visible between discovery samples.
		// Reconstruct it from the same face-local donor used by transport.
		if c.spatial != nil && (slot == 0 || c.slots[slot-1].age == 0) {
			slot = c.lookup[c.spatial.donor[id]]
		}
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
