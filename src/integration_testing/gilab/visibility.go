package gilab

// SolverV1 names the frozen analytic-scene baseline for geometry studies.
// New experiments must keep this policy independently selectable.
const SolverV1 = "visibility"

// The learned matrix predicts a change assuming static visibility. The
// replayed links give a second estimate under the actual shutter. Combine
// them before advancing one more bounce, without scheduling new rays.
type visibilityCache struct {
	correction *correctionCache
	samples    []visibilitySample
	regions    []visibilityRegion
}

type visibilitySample struct {
	direct, first fluxPair
	late          scalar
	net           int8
	region        uint8
	replayed      bool
}

type visibilityRegion struct {
	pairs int
	late  scalar
	first fluxPair
}

func (c *surfaceCache) enableVisibility(s *solution) { c.initRegions(s, visibilityMode) }

func (c *surfaceCache) visibilityEnabled() bool {
	v := c.visibilityState()
	return v != nil && v.correction == nil
}

func (c *surfaceCache) visibilityState() *visibilityCache {
	if l := c.localized; l != nil && l.guided != nil {
		return l.guided.visibility
	}
	return nil
}

func newVisibilityCache(n, capacity int) *guidedCache {
	v := &visibilityCache{}
	g := &guidedCache{visibility: v}
	if n > 0 {
		v.samples = make([]visibilitySample, capacity)
		v.regions = make([]visibilityRegion, n)
		g.filters = make([]regionFilter, n)
	}
	return g
}

// Inspect changes in the receiver-to-donor segment, including changes to
// paths that currently carry no energy. Opposing crossings cancel here.
func (c *surfaceCache) visibilityChange(id int) (scalar, bool) {
	if !c.visibilityEnabled() || !c.temporal.active || !c.localized.ready || id < 0 || id >= len(c.lookup) {
		return 0, false
	}
	i := c.lookup[id] - 1
	if i < 0 || i >= c.gathered {
		return 0, false
	}
	o := &c.localized.guided.visibility.samples[i]
	n := c.predictive.tiles[i].reused
	if !o.replayed || n == 0 || c.slots[i].id != id {
		return 0, false
	}
	return scalar(o.net) / scalar(n), true
}

// Direct energy on this segment is already included in the paired RGB
// difference. Only account for the donor's previous first bounce here.
// A missing or covered donor cannot supply higher bounces.
func (e *visibilitySample) cross(c *surfaceCache, slot int, blocked bool, rho vec, covered bool) {
	sign := int8(1)
	if blocked {
		sign = -1
	}
	e.net += sign
	if slot >= 0 && !covered {
		e.late += scalar(sign) * luminance(c.slots[slot].history[1].Multiply(rho))
	}
}

func (v *visibilityCache) observe(c *surfaceCache, regions []uint8, start, end int) {
	for i := start; i < end; i++ {
		p, o := &c.slots[i], &v.samples[i]
		o.replayed = false
		if p.age == 0 {
			o.region = regionLimit
			continue
		}
		o.region = regions[p.id]
		o.direct = fluxPair{luminance(p.history[0]), luminance(p.fresh[0])}
		n := c.predictive.tiles[i].reused
		if n == 0 || n != c.adaptive.tiles[i].rays {
			continue
		}
		o.replayed = true
		o.late /= scalar(n)
		// Subtracting the signed paired innovation recovers the prior
		// contribution on these very same directions. Missing donors
		// have zero innovation and therefore contribute no false change.
		y := luminance(p.fresh[1])
		o.first = fluxPair{max(0, y-luminance(c.temporal.change[i])), y}
	}
}

func (v *visibilityCache) project(l *localizedCache, tr *temporalCache, count int) {
	g := l.guided
	clear(l.field)
	clear(v.regions)
	for i := range l.regions {
		l.regions[i].samples = 0
	}
	for _, o := range v.samples[:count] {
		i := o.region
		if i == regionLimit {
			continue
		}
		l.regions[i].samples++
		l.field[i].old += o.direct.old
		l.field[i].now += o.direct.now
		if o.replayed {
			v.regions[i].pairs++
			v.regions[i].late += o.late
			v.regions[i].first.old += o.first.old
			v.regions[i].first.now += o.first.now
		}
	}
	for i, f := range l.field {
		inv := 1 / scalar(max(1, l.regions[i].samples))
		l.field[i] = fluxPair{f.old * inv, f.now * inv}
	}
	clear(l.next)
	transferPairs(l.next, l.field, l.transfer)
	for i, f := range l.next {
		r := &v.regions[i]
		inv := 1 / scalar(max(1, r.pairs))
		r.late *= inv
		// Fade in the measured estimate over 16 paired receivers.
		// Blend before the second linear pass to transport only two lanes.
		support := .4 * min(1, scalar(r.pairs)/16)
		b := r.first
		l.next[i] = fluxPair{f.old + support*(b.old*inv-f.old), f.now + support*(b.now*inv-f.now)}
	}
	clear(l.field)
	transferPairs(l.field, l.next, l.transfer)
	for i, f := range l.next {
		if v.correction != nil {
			g.filters[i] = correctionFilter(f, l.field[i], v.regions[i].late, tr)
		} else {
			g.filters[i] = visibilityFilter(f, l.field[i], v.regions[i].late, tr)
		}
	}
}

func visibilityRatio(f fluxPair, extra, floor scalar) scalar {
	d := f.now - f.old + extra
	return max(-1, min(1, d/(f.old+.5*max(0, d)+floor)))
}

func visibilityFilter(f, next fluxPair, late scalar, tr *temporalCache) regionFilter {
	one := visibilityRatio(f, 0, .001)
	// The second bounce changes when either the donor brightens or
	// the receiving segment opens. The latter is a signed energy term.
	drift := visibilityRatio(next, late, .00035)
	first := drift + .75*(one-drift)
	mix := .8 * tr.mix
	alpha := .7 / (1 + tr.first)
	higher := .55 / (1 + tr.higher)
	return makeRegionFilter(alpha, mix, .25, first, higher, 1+.75*drift, drift)
}
