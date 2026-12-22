package gilab

// Split the resident direct samples before transport. A shared matrix
// and disjoint sets of receivers give two estimates of the same change.
type guidedCache struct {
	visibility  *visibilityCache
	samples     []guidedSample
	field, next []splitFlux
	trust       []scalar
	filters     []regionFilter
}

type guidedSample struct {
	fluxPair
	region, side uint8
}

// Coefficients shared by all receivers in the region. Higher bounces
// can use the same three weights for each of their RGB components.
type regionFilter struct {
	alpha, mix, delta, change, pairedChange scalar
	old, resolved, fresh                    scalar
	weight                                  scalar
}

func (c *surfaceCache) enableGuided(s *solution) { c.initRegions(s, true, false) }

func newGuidedCache(n, capacity int) *guidedCache {
	g := &guidedCache{}
	if n > 0 {
		g.samples = make([]guidedSample, capacity)
		g.field = make([]splitFlux, n)
		g.next = make([]splitFlux, n)
		g.trust = make([]scalar, n)
		g.filters = make([]regionFilter, n)
	}
	return g
}

func (g *guidedCache) bytes() int {
	n := storage(g.samples) + storage(g.field) + storage(g.next) + storage(g.trust) + storage(g.filters)
	if v := g.visibility; v != nil {
		n += storage(v.samples) + storage(v.regions)
		if v.correction != nil {
			n += storage(v.correction.masks)
		}
	}
	return n
}

// Each gather worker packs just the data needed after the barrier.
// Group membership follows the virtual patch through slot compaction.
func (g *guidedCache) observe(slots []surfacePatch, regions []uint8, start, end int) {
	for i := start; i < end; i++ {
		p := &slots[i]
		o := &g.samples[i]
		if p.age == 0 {
			o.side = 2
			continue
		}
		o.region = regions[p.id]
		o.side = uint8((uint32(p.id) * 2654435769) >> 31)
		o.old = luminance(p.history[0])
		o.now = luminance(p.fresh[0])
	}
}

func (g *guidedCache) project(l *localizedCache, tr *temporalCache, count int) {
	if v := g.visibility; v != nil {
		v.project(l, tr, count)
		return
	}
	clear(g.field)
	for i := range l.regions {
		l.regions[i].samples = 0
	}
	for _, o := range g.samples[:count] {
		if o.side == 2 {
			continue
		}
		l.regions[o.region].samples++
		f := &g.field[o.region].a
		if o.side != 0 {
			f = &g.field[o.region].b
		}
		f.old += o.old
		f.now += o.now
	}
	for i := range g.field {
		inv := 1 / scalar(max(1, l.regions[i].samples))
		f := &g.field[i]
		f.a.old *= inv
		f.a.now *= inv
		f.b.old *= inv
		f.b.now *= inv
	}
	clear(g.next)
	transferSplit(g.next, g.field, l.transfer)
	clear(g.field)
	transferSplit(g.field, g.next, l.transfer)
	for i, f := range g.field {
		g.configure(i, f, tr)
	}
}

func (g *guidedCache) configure(i int, f splitFlux, tr *temporalCache) {
	a, b := f.a.now-f.a.old, f.b.now-f.b.old
	old := f.a.old + f.b.old
	d, noise := a+b, a-b
	floor := .015*old + .00005
	trust := d * d / (d*d + 2*noise*noise + floor*floor)
	g.trust[i] = trust
	// Both estimates share the same transfer matrix. Even perfect
	// agreement earns only half of the available response range.
	response := .5 * trust
	drift := max(-1, min(1, (.65+response)*d/(old+.5*max(0, d)+.00035)))
	mix := .8 * tr.mix
	alpha := (.7 + .3*response) / (1 + tr.first)
	higher := (.5 + .5*response) / (1 + tr.higher)
	post := 1 + .75*drift
	// The first bounce follows the sharper one-hop signal. When a
	// paired RGB observation exists, it replaces part of this forecast.
	one := g.next[i]
	prev := one.a.old + one.b.old
	x := one.a.now + one.b.now - prev
	direct := min(1, x/(prev+.5*max(0, x)+.001))
	first := drift + .65*(direct-drift)
	local := .12 + .43*response
	g.filters[i] = makeRegionFilter(alpha, mix, local, first, higher, post, drift)
}

func makeRegionFilter(alpha, mix, local, first, higher, post, drift scalar) regionFilter {
	return regionFilter{
		alpha: alpha, mix: mix, delta: local * mix, change: first, pairedChange: first * (1 - local),
		old:      (1 - mix) * (1 - higher) * post,
		resolved: mix * (1 - higher) * post * min(2, max(.05, 1+1.5*drift)),
		fresh:    higher * post,
		weight:   1 / higher,
	}
}

// Apply the regional prediction and sample innovation in a single pass.
// Keep direct history and adaptive variance in the control's exact order.
func (g *guidedCache) publish(id uint8, tr *temporalCache, p *surfacePatch, t *adaptiveTile, prev *layers, change vec, paired bool) {
	r := &g.filters[id]
	r.publishFirst(tr, p, t, prev, change, paired)
	for b := 2; b <= bounces; b++ {
		for k := range 3 {
			p.history[b][k] = p.history[b][k]*r.old + prev[b][k]*r.resolved + p.fresh[b][k]*r.fresh
		}
	}
}

func (r *regionFilter) publishFirst(tr *temporalCache, p *surfacePatch, t *adaptiveTile, prev *layers, change vec, paired bool) {
	n := scalar(t.rays)
	t.change = tr.response
	delta := indirectY(&p.fresh) - indirectY(&p.history)
	t.variance += (n*delta*delta - t.variance) / scalar(min(p.age-1, 16))
	t.weight[0] = n
	t.weight[1] = n / r.alpha
	drift := r.change
	if paired {
		drift = r.pairedChange
	}
	for k := range 3 {
		p.history[0][k] += p.fresh[0][k] - p.history[0][k]
		old := p.history[1][k]
		prior := old + (prev[1][k]*(1+drift)-old)*r.mix
		predicted := max(0, prior+change[k]*r.delta)
		p.history[1][k] = predicted + (p.fresh[1][k]-predicted)*r.alpha
	}
	for b := 2; b <= bounces; b++ {
		t.weight[b] = n * r.weight
	}
}
