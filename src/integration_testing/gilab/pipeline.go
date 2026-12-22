package gilab

import (
	"math/bits"
	"sync"
	"time"
)

// One bit per sampled receiver. Keep counters private to the block until
// history publication finishes. No per-update queues or persistent workers.
type pipelineBlock struct {
	active                                 uint64
	traced, predicted, rejected, fallbacks uint16 // at most 64 * 32 samples
}

type transportPipeline struct {
	blocks []pipelineBlock
}

func (c *surfaceCache) enablePipeline(s *solution) {
	c.localized = nil
	c.enableDirect(s)
	start := time.Now()
	c.pipeline = &transportPipeline{blocks: make([]pipelineBlock, (cap(c.slots)+63)/64)}
	s.buildTime += time.Since(start)
}

// The gather is the only reader of other tiles' previous histories. Once
// it finishes, update history and apply requests independently. Requests
// retain the original slot and sample order, including at capacity.
func (c *surfaceCache) runPipeline(s *solution, count, picked int) {
	blocks := c.pipeline.blocks[:(count+63)/64]
	movingBlocker := s.shutter != c.previousShutter
	parallel(len(blocks), func(k int) {
		var b pipelineBlock
		var held uint8
		for i := k * 64; i < min(count, k*64+64); i++ {
			if c.hold != nil {
				c.hold.tiles[i].skipped = false
			}
			c.gather(s, i, picked)
			if c.adaptive.tiles[i].rays != 0 {
				b.active |= 1 << uint(i%64)
			} else if c.hold != nil && c.hold.tiles[i].skipped {
				held++
			}
		}
		if c.hold != nil {
			c.hold.blocks[k] = held
		}
		blocks[k] = b
		if l := c.localized; l != nil && l.guided != nil && c.temporal.active && len(l.regions) > 0 {
			start, end := k*64, min(count, k*64+64)
			if v := l.guided.visibility; v != nil {
				v.observe(c, l.region, start, end)
			} else {
				l.guided.observe(c.slots, l.region, start, end)
			}
		}
		if tr := c.temporal; movingBlocker && c.localized == nil && tr != nil && tr.active && tr.confidence != nil {
			tr.observeBlock(c.slots[k*64:min(count, k*64+64)], k)
		}
	})
	c.stages[2] = c.timer.Elapsed()

	a := c.adaptive
	var shift scalar
	if a.moving {
		shift = c.motionShift(s)
		if c.hold != nil && c.hold.speedResponse && c.gradual(s, count) {
			shift = fasterResponse(shift)
		}
		if c.temporal != nil && c.temporal.active {
			c.temporal.configure(shift)
			if c.localized != nil {
				c.localized.project(s, c, count)
			} else if c.temporal.confidence != nil {
				c.temporal.reduce(count, movingBlocker)
			}
		}
	}
	recovery := c.recoveryState()
	if recovery != nil {
		recovery.advance(c, s, shift)
	}
	a.previous = s.light
	// Capture the old prefix before the request lane appends to c.slots.
	// Its only writes to existing slots are to last, never age or light.
	slots := c.slots[:count:count]
	var requests sync.WaitGroup
	if count > 0 {
		requests.Go(func() {
			for k := range blocks {
				for m := blocks[k].active; m != 0; m &= m - 1 {
					i := 64*k + bits.TrailingZeros64(m)
					id := slots[i].id
					if !c.seen[id] && id != picked {
						continue
					}
					begin := i * c.rays
					for _, target := range c.hits[begin : begin+a.tiles[i].rays] {
						if target < 0 {
							continue
						}
						if j := c.lookup[target]; j > 0 {
							c.slots[j-1].last = c.frame
						} else {
							c.request(int(target))
						}
					}
				}
			}
		})
	}
	parallel(len(blocks), func(k int) {
		b := &blocks[k]
		for m := b.active; m != 0; m &= m - 1 {
			i := 64*k + bits.TrailingZeros64(m)
			p, t := &slots[i], &a.tiles[i]
			tile := &c.predictive.tiles[i]
			if tr := c.temporal; tr != nil && tr.active && p.age > bounces && shift < 1 {
				var change vec
				if tile.reused == t.rays {
					change = tr.change[i]
				}
				p.age++
				if l := c.localized; l != nil && l.simplified != nil && l.ready {
					r := &l.simplified.filters[l.region[p.id]]
					r.publishFirst(tr, p, t, &s.values[p.id], change, tile.reused == t.rays)
					correctionBlend(&p.history, &s.values[p.id], &p.fresh, r.old, r.resolved, r.fresh)
				} else if l != nil && l.guided != nil && l.ready {
					if v := l.guided.visibility; v != nil && v.correction != nil {
						v.correction.publish(c, s, i, p, t, tile, change)
					} else {
						l.guided.publish(l.region[p.id], tr, p, t, &s.values[p.id], change, tile.reused > 0)
					}
				} else if tr.confidence != nil {
					drift := tr.drift
					if c.localized != nil {
						drift = c.localized.drift[i]
					}
					tr.reconstruct(i, p, t, &s.values[p.id], change, tile.reused > 0, drift)
				} else {
					tr.publish(p, t, &s.values[p.id], change)
				}
			} else {
				if a.moving {
					correctPrediction(p, t, c.responseShift(i, shift), true)
				} else if recovery != nil && recovery.step > 0 && p.age > bounces+recovery.step {
					if recovery.step == 1 {
						l := c.localized
						recovery.start(l.recoveryFilter(p.id), t)
					}
				} else if c.frame <= c.predictive.until {
					for n := 2; n <= bounces; n++ {
						if c.frame <= c.predictive.until-bounces+n {
							t.weight[n] *= .25
						}
					}
				}
				p.age++
				t.publish(p, a.moving)
			}
			b.predicted += uint16(tile.reused)
			b.traced += uint16(t.rays - tile.reused)
			if tile.fallback {
				b.fallbacks++
			}
			if t.change >= .5 {
				b.rejected++
			}
		}
	})
	c.stages[3] = c.timer.Elapsed()
	c.spatial.reused = count
	if c.hold != nil {
		for _, held := range c.hold.blocks[:len(blocks)] {
			c.hold.held += int(held)
		}
	}
	for _, b := range blocks {
		c.spatial.reused -= bits.OnesCount64(b.active)
		c.traced += int(b.traced)
		c.predictive.predicted += int(b.predicted)
		c.predictive.fallbacks += int(b.fallbacks)
		a.rejected += int(b.rejected)
	}
	requests.Wait()
}

// Retain the addition order of layers.sum, including direct light before
// subtracting it. Rounding here can affect future sampling decisions.
func indirectY(l *layers) scalar {
	v := l[bounces]
	for i := 0; i < bounces; i++ {
		v.AddAssign(l[i])
	}
	return luminance(v.Subtract(l[0]))
}

// Spatial-only equivalent of adaptiveCache.accumulate. Work in place,
// hoist the batch limits and avoid copying both layers per luminance sum.
func (t *adaptiveTile) publish(p *surfacePatch, moving bool) {
	n := scalar(t.rays)
	if t.change >= .5 {
		t.weight[0], t.weight[1], t.variance = 0, 0, 0
	}
	if p.age > 1 {
		delta := indirectY(&p.fresh) - indirectY(&p.history)
		t.variance += (n*delta*delta - t.variance) / scalar(min(p.age-1, 16))
	}
	limit := max(128, n*64) - n
	if moving {
		limit = min(limit, n*max(1, 6-10*t.change))
	}
	for depth := range t.weight {
		mass := t.weight[depth]
		if depth > 1 && p.age <= 2*depth {
			mass *= .5
		}
		if p.age <= depth {
			mass = 0
		}
		t.weight[depth] = min(mass, limit) + n
		alpha := n / t.weight[depth]
		dst, src := &p.history[depth], &p.fresh[depth]
		dst[0] += scalar((src[0] - dst[0]) * alpha)
		dst[1] += scalar((src[1] - dst[1]) * alpha)
		dst[2] += scalar((src[2] - dst[2]) * alpha)
	}
}

// A fully replayed batch needs only one donor lookup per direction.
// Consume the direct field and previous bounces together. Keep the
// original hit address for the inspector even when the donor is coarse.
func (c *surfaceCache) replayBatch(s *solution, i int, t *predictiveTile, batch []rayRecord, rho vec, inv scalar) {
	p := &c.slots[i]
	r := rng((uint32(p.id+1)*3266489917 + uint32(c.frame)*668265263) | 1)
	hits := c.hits[i*c.rays : i*c.rays+t.reused]
	var sum layers
	var delta vec
	var evidence confidenceEvidence
	paired := c.temporal != nil && c.temporal.active
	weighted := paired && c.temporal.confidence != nil
	var edge *visibilitySample
	var mask *correctionMask
	if v := c.visibilityState(); paired && v != nil && len(v.samples) > 0 {
		edge = &v.samples[i]
		edge.late, edge.net = 0, 0
		if v.correction != nil {
			mask = &v.correction.masks[i]
			*mask = correctionMask{}
		}
	}
	for j := range hits {
		hits[j] = -1
		id := int(t.links[(t.replay+uint32(j))%transportWindow]) - 1
		if id < 0 {
			continue
		}
		addr := c.spatial.donor[id]
		slot := c.lookup[addr] - 1
		var prior vec
		if paired && slot >= 0 {
			prior = c.slots[slot].history[0]
		}
		if s.shutter.active || (paired && c.previousShutter.active) {
			blocked, wasBlocked := c.blockedReplay(s, p.id, id, j, t.reused, paired)
			if blocked != wasBlocked && edge != nil {
				edge.cross(c, slot, blocked, rho, s.covered[id])
				if mask != nil && slot >= 0 && !s.covered[id] && c.slots[slot].age > 0 {
					mask.mark(j, blocked)
				}
			}
			if wasBlocked {
				prior = vec{}
			}
			if blocked {
				if paired {
					delta.SubtractAssign(prior)
					if weighted {
						evidence.add(-luminance(prior))
					}
				}
				continue
			}
		}
		var light vec
		if slot >= 0 {
			light = c.slots[slot].fresh[0]
			if paired {
				diff := light.Subtract(prior)
				delta.AddAssign(diff)
				if weighted {
					evidence.add(luminance(diff))
				}
			}
		} else {
			q := s.origins[id]
			light = c.spatial.tiles[i].work.correction(s.transport, q, r.next(), r.next(), c.direct)
			if c.clamp {
				light = s.transport.boundDirect(q, light)
			}
		}
		sum[1].AddAssign(light)
		if batch != nil {
			batch[j] = rayRecord{donor: id + 1, energy: luminance(light.Multiply(rho)) / scalar(t.reused), shared: slot >= 0}
		}
		if s.covered[id] {
			continue
		}
		hits[j] = addr
		if batch != nil {
			batch[j].requested = true
		}
		if slot < 0 {
			continue
		}
		src := &c.slots[slot]
		for n := 2; n <= bounces; n++ {
			sum[n].AddAssign(src.history[n-1])
		}
		if batch != nil {
			for n := 2; n <= bounces; n++ {
				batch[j].energy += luminance(src.history[n-1].Multiply(rho)) / scalar(t.reused)
			}
			batch[j].history = src.age > 0
		}
	}
	if paired {
		c.temporal.change[i] = delta.Multiply(rho).Scale(inv)
		if weighted {
			c.temporal.confidence[i] = evidence.weight()
		}
	}
	for n := 1; n <= bounces; n++ {
		p.fresh[n] = sum[n].Multiply(rho).Scale(inv)
	}
}
