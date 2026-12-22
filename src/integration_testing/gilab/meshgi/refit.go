package meshgi

import "kaijuengine.com/matrix"

// Repair one changed instance. Remove both levels first so links to
// retired indices are invalidated before those indices may be reused.
// For previously clear paths use a conservative infinite ray. Recover
// its exact direction from the same rotating sequence used in gather.
func (g *lightGraph) refit() {
	world := g.s.scene
	for i := 0; i < g.split+g.detail; i++ {
		if i >= g.parents && i < g.split {
			continue
		}
		p := &g.nodes[i]
		if p.Instance != world.changed {
			continue
		}
		p.Instance = -1
		g.detach(i)
		if i < g.split {
			g.holes = append(g.holes, i)
		}
		g.s.stats.Invalidated += min(p.seq, window)
		g.s.stats.Evicted++
	}
	// Pack surviving detail cells. Only persistent cells are link targets.
	n := 0
	for i := range g.detail {
		id := g.split + i
		p := &g.nodes[id]
		if p.Instance < 0 {
			continue
		}
		if i != n {
			b := &g.table[g.bucket(p.key)]
			for *b != int32(id+1) {
				b = &g.nodes[*b-1].chain
			}
			*b = int32(g.split + n + 1)
			g.nodes[g.split+n] = *p
			if g.energy != nil {
				g.energy.aux[g.split+n] = g.energy.aux[id]
				if g.index != nil {
					g.index.packets[g.split+n] = g.index.packets[id]
				}
			}
		}
		n++
	}
	g.detail = n
	parallel(g.split+g.detail, func(i int) {
		if i >= g.parents && i < g.split {
			return
		}
		p := &g.nodes[i]
		if p.Instance < 0 {
			return
		}
		// Scheduling replaces start and count after refit. Use these fields
		// for per-worker counters until the serial reduction below.
		p.invalid, p.start, p.count = 0, 0, 0
		o := p.Position.Add(p.Normal.Scale(offset))
		if g.index != nil {
			g.recheck(i, o)
			return
		}
		seed := p.key.hash()
		for j := range min(p.seq, window) {
			id := p.rays[j]
			if id == -3 {
				continue
			}
			p.start++
			p.count++
			seq := p.seq - 1 - ((p.seq - 1 - j) & (window - 1))
			if (id >= 0 && g.nodes[id].Instance < 0) || id == -2 ||
				overlaps(o, link{slot: -1, point: direction(p.Normal, seed, uint32(seq))}, world.changedMin, world.changedMax) {
				p.rays[j] = -3
				p.invalid++
			}
		}
	})
	for i := range g.split + g.detail {
		if i >= g.parents && i < g.split {
			continue
		}
		if g.nodes[i].Instance >= 0 {
			g.s.stats.Invalidated += g.nodes[i].invalid
			g.s.stats.RaySlots += g.nodes[i].start
			g.s.stats.RayChecks += g.nodes[i].count
		}
	}
}

// Cache compatible fine neighbors when the view changes. Filter only
// displayed radiance. No display value is reused by the transport loop.
func (g *lightGraph) filter() {
	s := g.s
	// A zoomed-out camera cell can already cover several base elements.
	// Blurring across those cells again erases local lighting gradients.
	if s.cfg.Spacing > g.coarse || g.energy != nil && g.energy.partial {
		return
	}
	if g.rebuild {
		parallel(g.detail, func(i int) {
			p := &g.nodes[g.split+i]
			if p.seen != s.frame {
				return
			}
			p.near = [4]int32{}
			for k := range 4 {
				a := p.key
				switch k {
				case 0:
					a.u--
				case 1:
					a.u++
				case 2:
					a.v--
				case 3:
					a.v++
				}
				j := g.find(a)
				if j < 0 {
					continue
				}
				q := &g.nodes[j]
				if q.seen != s.frame || q.Normal.Dot(p.Normal) < .95 || matrix.Abs(q.Position.Subtract(p.Position).Dot(p.Normal)) > s.cfg.Spacing*.15 || q.Albedo.Subtract(p.Albedo).LengthSquared() > .04 {
					continue
				}
				p.near[k] = int32(j + 1)
			}
		})
	}
	passes := 1
	if s.lastLight.U != (vec{}) {
		passes = 3
	}
	for range passes {
		for _, id := range g.jobs {
			if id < g.split {
				continue
			}
			p := &g.nodes[id]
			v, w := p.Indirect.Scale(2), scalar(2)
			for _, i := range p.near[:2] {
				if i != 0 {
					v.AddAssign(g.nodes[i-1].Indirect)
					w++
				}
			}
			p.filtered = v.Scale(1 / w)
		}
		for _, id := range g.jobs {
			if id < g.split {
				continue
			}
			p := &g.nodes[id]
			v, w := p.filtered.Scale(2), scalar(2)
			for _, i := range p.near[2:] {
				if i != 0 {
					v.AddAssign(g.nodes[i-1].filtered)
					w++
				}
			}
			p.Indirect = v.Scale(1 / w)
		}
	}
}
