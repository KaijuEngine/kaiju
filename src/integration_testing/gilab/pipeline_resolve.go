package gilab

// resolvePipeline uses the same face-local 3x3 kernel as resolve. Read
// only the completed histories and write each receiver's output once.
func (c *surfaceCache) resolvePipeline(s *solution) {
	limit := c.historyLimit()
	recovering := c.recovering() && !c.simplifiedEnabled()
	tiles := c.adaptive.tiles
	parallelTiles(len(c.slots), func(i int) {
		p := &c.slots[i]
		if p.age == 0 {
			return
		}
		if c.raw {
			s.values[p.id] = p.fresh
			return
		}
		if tiles[i].rays == 0 {
			// Direct lighting is still current even if no indirect
			// notification arrived. Keep history as the detection anchor.
			if c.events != nil && c.events.active {
				s.values[p.id][0] = p.fresh[0]
			}
			return
		}

		// Clip once per receiver. An offset in each contiguous row
		// replaces clamping and recomputing a face index for every tap.
		f := &s.faces[s.origins[p.id].face]
		x := (p.id - f.base) % f.cols
		left, right := max(-1, -x), min(1, f.cols-1-x)
		first := p.id
		if p.id-f.base >= f.cols {
			first -= f.cols
		}
		last := p.id
		if p.id-f.base < (f.rows-1)*f.cols {
			last += f.cols
		}

		light := p.history
		weight := scalar(1)
		age := min(p.age, historyFrames)
		here := tiles[i].weight[1]
		decay := 1 + scalar(min(p.age, limit))*.055
		axis := scalar(.65) / decay
		if c.temporal != nil && c.temporal.active {
			// Share more neighboring samples when the temporal window shrinks.
			axis *= 1.75 + .25*c.temporal.mix
		} else if recovering {
			// Maintain moving-frame support as the stationary history
			// rebuilds. The existing age decay still narrows the filter.
			axis *= 2
		}
		for row := first; row <= last; row += f.cols {
			for dx := left; dx <= right; dx++ {
				id := row + dx
				if id == p.id {
					continue
				}
				j := c.lookup[id] - 1
				if j < 0 {
					continue
				}
				q := &c.slots[j]
				if q.age == 0 {
					continue
				}
				// Mature neighbors use the precomputed weight. Younger
				// ones keep the original multiplication/division order.
				// Halving a normal weight is exact for diagonal taps.
				w := axis
				if q.age < age {
					w = scalar(.65) * (scalar(q.age) / scalar(age)) / decay
				}
				if dx != 0 && row != p.id {
					w *= .5
				}
				if there := tiles[j].weight[1]; there < here {
					w *= there / here
				}
				for n := 1; n <= bounces; n++ {
					dst, src := &light[n], &q.history[n]
					dst[0] += scalar(src[0] * w)
					dst[1] += scalar(src[1] * w)
					dst[2] += scalar(src[2] * w)
				}
				weight += w
			}
		}
		inv := 1 / weight
		for n := 1; n <= bounces; n++ {
			light[n].ScaleAssign(inv)
		}
		s.values[p.id] = light
	})
}
