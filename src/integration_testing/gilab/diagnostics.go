package gilab

import (
	"reflect"

	"kaijuengine.com/matrix"
)

// A ray's share of the receiving patch's fresh indirect luminance. Record
// it during gathering, before any donor's previous history is overwritten.
type rayRecord struct {
	donor              int // address + 1, zero for an escape
	energy             scalar
	requested, history bool
	shared             bool // direct field lookup instead of a new light evaluation
}

type tileStats struct {
	mean, variance          scalar
	received, sent, peakRay scalar
}

func (t tileStats) deviation() scalar { return matrix.Sqrt(max(0, t.variance)) }

type diagnostics struct {
	geometrySkips, blockerSkips        int
	directSamples                      int
	samples                            []rayRecord
	tiles                              []tileStats
	lookups, misses, positive, escapes int
	total, maxSent, maxDeviation       scalar
	meanDeviation                      scalar
	faint                              int
}

func monitor(s *solution, c *surfaceCache) *diagnostics {
	d := &diagnostics{samples: make([]rayRecord, cap(c.slots)*c.rays), tiles: make([]tileStats, s.count)}
	c.diagnostics = d
	return d
}

func (d *diagnostics) observe(c *surfaceCache) {
	predicting := c.predictive != nil && c.frame <= c.predictive.until
	d.directSamples = c.traced
	if predicting {
		d.directSamples = min(4, c.rays) * c.gathered
	}
	d.lookups, d.misses, d.positive, d.escapes = 0, 0, 0, 0
	d.total, d.maxSent, d.maxDeviation = 0, 0, 0
	d.faint, d.meanDeviation = 0, 0
	for i := range d.tiles {
		t := &d.tiles[i]
		t.received, t.sent, t.peakRay = 0, 0, 0
		if c.age(i) <= 1 {
			*t = tileStats{}
		}
	}
	for i := range c.gathered {
		receiver := &d.tiles[c.slots[i].id]
		for _, r := range d.samples[i*c.rays : i*c.rays+c.batchSize(i)] {
			if r.donor == 0 {
				d.escapes++
				continue
			}
			if !r.shared {
				d.directSamples++
			}
			if r.requested {
				d.lookups++
				if !r.history {
					d.misses++
				}
			}
			if r.energy <= 0 {
				continue
			}
			d.positive++
			d.total += r.energy
			donor := &d.tiles[r.donor-1]
			donor.sent += r.energy
			d.maxSent = max(d.maxSent, donor.sent)
			receiver.received += r.energy
			receiver.peakRay = max(receiver.peakRay, r.energy)
		}
	}
	// Exponentially weighted population variance of fresh estimates. A
	// changing lamp raises this signal too. It isn't a confidence interval.
	for i := range c.gathered {
		p := &c.slots[i]
		if c.batchSize(i) == 0 {
			d.maxDeviation = max(d.maxDeviation, d.tiles[p.id].deviation())
			continue
		}
		t := &d.tiles[p.id]
		alpha := 1 / scalar(min(32, p.age))
		delta := t.received - t.mean
		t.mean += alpha * delta
		t.variance = (1 - alpha) * (t.variance + alpha*delta*delta)
		d.maxDeviation = max(d.maxDeviation, t.deviation())
		d.meanDeviation += t.deviation()
		for _, r := range d.samples[i*c.rays : i*c.rays+c.batchSize(i)] {
			if r.energy > 0 && r.energy < .01*t.received {
				d.faint++
			}
		}
	}
	if !predicting && c.adaptive != nil && c.adaptive.moving {
		d.directSamples *= 2 // paired evaluation at the previous pose
	}
	d.geometrySkips, d.blockerSkips = 0, 0
	if c.direct != nil {
		for i := range c.gathered {
			work := c.spatial.tiles[i].work
			d.geometrySkips += int(work.geometry)
			d.blockerSkips += int(work.blocked)
		}
		d.directSamples -= d.geometrySkips + d.blockerSkips
	}
	d.meanDeviation /= scalar(max(1, c.sampledTiles()))
}

func storage[T any](s []T) int { return cap(s) * int(reflect.TypeFor[T]().Size()) }

// Capacity, including unused slots, rather than an estimate from current
// occupancy. Report instrumentation separately so higher ray budgets don't
// silently charge the solver for the measurements themselves.
func cacheBytes(s *solution, c *surfaceCache) int {
	b := s.transport.accel
	extra := 0
	if c.localized != nil {
		extra += c.localized.bytes()
	}
	if c.temporal != nil {
		extra += storage(c.temporal.change) + storage(c.temporal.confidence) + storage(c.temporal.flux)
	}
	if c.schedule != nil {
		extra += c.schedule.bytes()
	}
	if c.hold != nil {
		extra += c.hold.bytes()
	}
	if c.events != nil {
		extra += c.events.bytes()
	}
	if c.pipeline != nil {
		extra += storage(c.pipeline.blocks)
	}
	if c.adaptive != nil {
		extra += storage(c.adaptive.tiles)
	}
	if c.spatial != nil {
		extra += storage(c.spatial.donor) + storage(c.spatial.tiles)
	}
	if c.predictive != nil {
		extra += storage(c.predictive.tiles)
	}
	if c.direct != nil {
		extra += storage(c.direct.samples) + storage(c.direct.blockers)
	}
	return extra + b.simdBytes() + storage(c.hits) + storage(c.slots) + storage(c.seen) + storage(c.visible) + storage(c.lookup) +
		storage(s.covered) + storage(s.values) + storage(s.origins) + storage(s.faces) +
		storage(s.solids) + storage(b.nodes) + storage(b.ids)
}
