package gilab

import (
	"math/bits"
	"time"

	"kaijuengine.com/matrix"
)

// Reverse a bounded sample of the geometry ring. A subscription only
// schedules work. Radiance still comes from the receiver's complete
// batch, so notifications can be coalesced without losing energy.
const eventLinks = 4

type subscription struct {
	receiver uint16
	next     uint16 // edge index + 1
}

type eventCache struct {
	heads          []uint16
	edges          []subscription
	indirect       []vec
	sources, ready []uint64
	size, expires  int
	sent, woken    int
	active         bool
}

func (c *surfaceCache) enableEvents(s *solution) {
	c.enableHold(s)
	start := time.Now()
	n := cap(c.slots)
	c.events = &eventCache{
		heads: make([]uint16, n), edges: make([]subscription, 0, n*eventLinks),
		indirect: make([]vec, n),
		sources:  make([]uint64, (n+63)/64), ready: make([]uint64, (n+63)/64),
	}
	s.buildTime += time.Since(start)
}

func (e *eventCache) bytes() int {
	return storage(e.heads) + storage(e.edges) + storage(e.indirect) + storage(e.sources) + storage(e.ready)
}

func (e *eventCache) invalidate() {
	e.size = 0
	e.active = false
}

func (e *eventCache) awake(i int) bool {
	return e.active && i < e.size && e.ready[i/64]&(1<<uint(i%64)) != 0
}

// The last layer is displayed but cannot feed another bounce.
func outgoing(p *surfacePatch) vec {
	v := p.history[1]
	for b := 2; b < bounces; b++ {
		v.AddAssign(p.history[b])
	}
	return v
}

// Slot indices are safe only until swap removal or donor remapping.
// Rebuild periodically so freshly discovered paths join the graph.
// New receivers after a build keep running regular batches.
func (e *eventCache) subscribe(c *surfaceCache, s *solution, count int) {
	clear(e.heads)
	e.edges = e.edges[:0]
	e.size = count
	e.expires = c.frame + transportWindow
	for i := range count {
		e.indirect[i] = outgoing(&c.slots[i])
		t := &c.predictive.tiles[i]
		for k := range min(eventLinks, int(t.stored)) {
			id := int(t.links[(t.next-1-uint32(k))%transportWindow]) - 1
			if id < 0 || s.covered[id] {
				continue
			}
			donor := c.lookup[c.spatial.donor[id]] - 1
			if donor < 0 || donor == i {
				continue
			}
			e.edges = append(e.edges, subscription{uint16(i), e.heads[donor]})
			e.heads[donor] = uint16(len(e.edges))
		}
	}
}

func (e *eventCache) begin(c *surfaceCache, s *solution, count int) {
	e.sent, e.woken = 0, 0
	// A large jump invalidates the whole light field. Let the full
	// relighting window settle before allowing sparse work again.
	if c.evicted > 0 {
		e.invalidate()
	}
	if !c.gradual(s, count) {
		e.invalidate()
		return
	}
	if e.size == 0 || c.frame >= e.expires {
		e.subscribe(c, s, count)
	}
	clear(e.sources)
	clear(e.ready)
	e.active = true
}

func (c *surfaceCache) gradual(s *solution, count int) bool {
	return count > 0 && !c.raw && c.adaptive.moving &&
		c.adaptive.previous.power == s.light.power &&
		s.light.center.Subtract(c.adaptive.previous.center).Length() <= .5 &&
		s.light.normal.Subtract(c.adaptive.previous.normal).Length() <= .25
}

func changedRGB(a, b vec, floor, relative scalar) bool {
	for k := range a {
		if matrix.Abs(a[k]-b[k]) > floor+relative*max(a[k], b[k]) {
			return true
		}
	}
	return false
}

// Called in the direct prepass. parallelTiles assigns each 64-slot
// word to one worker. The direct field is current, the indirect field
// was published last update. Keep small changes until they accumulate.
func (e *eventCache) detect(i int, p *surfacePatch) {
	if !e.active || i >= e.size {
		return
	}
	mask := uint64(1) << uint(i%64)
	direct := changedRGB(p.fresh[0], p.history[0], .003, .15)
	if direct {
		e.ready[i/64] |= mask
	}
	v := outgoing(p)
	if direct || changedRGB(v, e.indirect[i], .002, .18) {
		e.sources[i/64] |= mask
		e.indirect[i] = v
	}
}

// Dispatch once after the prepass barrier. A receiver notified by
// several sources still gets a single batch. No atomics or sorting.
func (e *eventCache) dispatch() {
	e.dispatchTo(nil)
}

func (e *eventCache) dispatchTo(q *raySchedule) {
	if !e.active {
		return
	}
	for k, m := range e.sources {
		e.sent += bits.OnesCount64(m)
		for ; m != 0; m &= m - 1 {
			i := k*64 + bits.TrailingZeros64(m)
			for edge := e.heads[i]; edge != 0; {
				link := e.edges[edge-1]
				if q != nil {
					q.rank[link.receiver].incoming += q.rank[i].signal
				}
				e.ready[link.receiver/64] |= 1 << (link.receiver % 64)
				edge = link.next
			}
		}
	}
	for _, m := range e.ready {
		e.woken += bits.OnesCount64(m)
	}
}

func (c *surfaceCache) skipTransport(i, picked, count int) bool {
	if c.frame > c.predictive.until {
		return c.shouldHold(i, picked, count)
	}
	if c.schedule != nil {
		return false
	}
	e := c.events
	if e == nil || !e.active || i >= e.size || e.awake(i) {
		return false
	}
	p := &c.slots[i]
	// Refresh even unsubscribed tiles every other frame. Hash the
	// phase independently of selectBatch's periodic fresh directions.
	phase := int((uint32(p.id) * 2654435769) >> 31)
	return p.age >= 8 && p.id != picked && (phase+c.frame)%2 != 0
}
