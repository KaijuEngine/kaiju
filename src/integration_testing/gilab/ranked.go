package gilab

import (
	"time"

	"kaijuengine.com/matrix"
)

// All receivers still transport a full batch. The scarce resource is
// fresh intersections. Use the rest of each batch to replay cached paths.
type raySchedule struct {
	ranked, responsive, active bool
	target                     int // optional test override in whole batches, -1 uses Hold's quota
	budget                     int // actual fresh rays this update
	elapsed                    time.Duration
	tiles                      []rayAllocation
	rank                       []importance
	offset                     int
}
type rayAllocation struct {
	fresh, wait, cursor uint8
	baseline            bool
}
type importance struct {
	signal, incoming, gain scalar
	bin                    uint8
}

func (c *surfaceCache) enableUniform(s *solution) {
	c.enableHold(s)
	start := time.Now()
	c.schedule = &raySchedule{target: -1, tiles: make([]rayAllocation, cap(c.slots))}
	s.buildTime += time.Since(start)
}

func (c *surfaceCache) enableRanked(s *solution) {
	c.enableEvents(s)
	start := time.Now()
	c.schedule = &raySchedule{ranked: true, responsive: true, target: -1, tiles: make([]rayAllocation, cap(c.slots)), rank: make([]importance, cap(c.slots))}
	s.buildTime += time.Since(start)
}

func (q *raySchedule) bytes() int       { return storage(q.tiles) + storage(q.rank) }
func (q *raySchedule) invalidate()      { q.active = false; q.offset = 0 }
func (q *raySchedule) fresh(i int) bool { return q.active && q.tiles[i].fresh != 0 }

// Compute the number of fresh batches Hold would request, in parallel
// with direct lighting. No reference probe or proposed direction is read.
func (q *raySchedule) observe(c *surfaceCache, s *solution, i int) {
	p, t := &c.slots[i], &c.predictive.tiles[i]
	a := &q.tiles[i]
	period := int(t.stored) / c.rays
	a.baseline = period == 0 || (c.frame+p.id)%(period+1) == period || c.needsFresh(i)
	if q.ranked {
		rho := s.faces[s.origins[p.id].face].rho
		gain := luminance(rho)
		if !c.seen[p.id] {
			gain *= .4
		}
		// A donor can matter to multiple receivers. A change in outgoing
		// energy is distributed before the current frame's gather starts.
		v := outgoing(p)
		if i < c.events.size {
			v = v.Subtract(c.events.indirect[i])
		} else {
			v = vec{}
		}
		d := p.fresh[0].Subtract(p.history[0])
		var magnitude scalar
		for k := range d {
			magnitude = max(magnitude, matrix.Abs(d[k])+matrix.Abs(v[k]))
		}
		q.rank[i] = importance{signal: min(magnitude, 1), gain: gain}
	}
}

// Bucket by expected visible change and time since the last fresh path.
// Six unserved turns outweigh even a new maximum-strength event.
// No per-frame allocation or full sort.
func (q *raySchedule) distribute(c *surfaceCache, count int) {
	var bins [256]int
	demand, forced := 0, 0
	for i := range count {
		a := &q.tiles[i]
		if a.baseline {
			demand++
		}
		if int(c.predictive.tiles[i].stored) < c.rays {
			a.fresh = uint8(c.rays)
			forced++
			continue
		}
		a.fresh = 0
		if q.ranked {
			r := &q.rank[i]
			importance := r.gain * (r.incoming + .2*r.signal)
			// Saturate very bright outliers and reward unserved receivers.
			score := int(32*importance/(.03+importance)) + int(a.wait)*6
			r.bin = uint8(min(255, score))
			bins[r.bin]++
		}
	}
	if q.target >= 0 {
		demand = max(forced, min(count, q.target))
	}
	q.budget = demand * c.rays
	eligible := count - forced
	if eligible == 0 {
		return
	}
	// Spread the quota across as many receivers as possible, then
	// apportion the remainder exactly, even for odd-sized pools.
	total := (demand - forced) * c.rays
	base, extra := total/eligible, total%eligible
	cutoff := 255
	if q.ranked {
		for cutoff > 0 && extra > bins[cutoff] {
			extra -= bins[cutoff]
			cutoff--
		}
	} else {
		cutoff = 0
		bins[0] = eligible
	}
	// Equally spaced winners within the cutoff bin. Rotate the phase
	// between updates so ties never privilege a fixed slot prefix.
	phase := q.offset % max(1, bins[cutoff])
	q.offset = (phase + extra) % max(1, bins[cutoff])
	for i := range count {
		a := &q.tiles[i]
		if a.fresh == 0 {
			bin := 0
			if q.ranked {
				bin = int(q.rank[i].bin)
			}
			a.fresh = uint8(base)
			if bin > cutoff {
				a.fresh++
			} else if bin == cutoff {
				phase += extra
				if phase >= bins[cutoff] {
					a.fresh++
					phase -= bins[cutoff]
				}
			}
		}
		if a.fresh == 0 {
			a.wait = min(40, a.wait+1)
		} else {
			a.wait = 0
		}
	}
}

func (q *raySchedule) plan(i, count int, t *predictiveTile) {
	a := &q.tiles[i]
	t.reused = count - int(a.fresh)
	t.fallback = t.reused == 0 && int(t.stored) >= count
	if t.reused == 0 {
		return
	}
	// Walk the ring without replacing a path until the batch's cached
	// prefix has been consumed. With a partial ring, stay inside its
	// contiguous valid portion. With a full ring, wrapping is safe.
	if t.stored == transportWindow {
		t.replay = uint32(a.cursor)
	} else {
		t.replay = t.next - uint32(t.stored) + uint32(int(a.cursor)%(int(t.stored)-t.reused+1))
	}
	a.cursor = uint8((t.replay + uint32(t.reused)) % transportWindow)
}

func (q *raySchedule) resetTile(i, id int) {
	q.tiles[i] = rayAllocation{cursor: uint8(uint32(id) * 2654435769 >> 27)}
}

// A fast moving emitter can leave a trail in the indirect histories.
// Shorten the history only for notified receivers, using displacement
// measured in emitter widths. Stay below a full history rejection.
func (c *surfaceCache) responseShift(i int, shift scalar) scalar {
	if q := c.schedule; q != nil && q.active && q.responsive && c.events.awake(i) {
		return fasterResponse(shift)
	}
	return shift
}

func fasterResponse(shift scalar) scalar {
	if shift < .08 {
		return shift
	}
	return min(.92, 2*shift)
}
