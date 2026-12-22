package gilab

import "time"

// A replayed direction sees the same surface under two lighting fields.
// Use their difference to move the previous first bounce to the new pose.
// The scratch is written during gather and consumed only after its barrier.
// It never crosses frames or follows a slot through eviction.
type temporalCache struct {
	confidence    []scalar
	flux          []fluxPair
	drift         scalar
	active        bool
	change        []vec
	response, mix scalar
	first, higher scalar
}

func (c *surfaceCache) enableSpeed(s *solution) {
	c.enableHold(s)
	c.hold.speedResponse = true
}

func (c *surfaceCache) enableTemporal(s *solution) {
	c.enableHold(s)
	start := time.Now()
	c.temporal = &temporalCache{change: make([]vec, cap(c.slots))}
	s.buildTime += time.Since(start)
}

// Motion is measured in source widths plus change of direction. Choose
// the filter once for the entire single-emitter field. Fast motion favors
// the previous spatial resolve over the noisier individual history. Higher
// bounces already trail their donor by one update, so shorten them first.
func (a *temporalCache) configure(shift scalar) {
	a.response = shift / (1 + shift)
	a.mix = min(1, 4*shift)
	limit := max(1, 6-10*a.response)
	a.first = min(limit, .85/max(.01, shift))
	fast := min(1, max(0, (shift-.05)/.15))
	a.higher = limit + (.35-limit)*fast
}

// During relighting every resident receiver has the full ray budget.
// Fuse prediction and correction so every history layer is written once.
// The direct channel must retain Hold's rounding for the next freshness
// decision. The variance measures the original innovation, before prediction.
func (a *temporalCache) publish(p *surfacePatch, t *adaptiveTile, prev *layers, change vec) {
	n := scalar(t.rays)
	t.change = a.response
	delta := indirectY(&p.fresh) - indirectY(&p.history)
	t.variance += (n*delta*delta - t.variance) / scalar(min(p.age-1, 16))
	t.weight[0] = n
	for k := range 3 {
		p.history[0][k] += p.fresh[0][k] - p.history[0][k]
	}
	// Missing paths contribute zero slope. Damp the paired difference
	// because direct samples at successive poses use different lamp UVs.
	// A disappearing bright donor cannot create negative radiance.
	gain := .5 * a.mix
	t.weight[1] = n * (1 + a.first)
	alpha := n / t.weight[1]
	for k := range 3 {
		old := p.history[1][k]
		prior := old + (prev[1][k]-old)*a.mix
		predicted := max(0, prior+gain*change[k])
		p.history[1][k] = predicted + (p.fresh[1][k]-predicted)*alpha
	}
	weight := n * (1 + a.higher)
	for b := 2; b <= bounces; b++ {
		t.weight[b] = weight
	}
	blendHigher(&p.history, prev, &p.fresh, a.mix, n/weight)
}

func blendHigherGo(dst, prev, fresh *layers, mix, alpha scalar) {
	for b := 2; b <= bounces; b++ {
		for k := range 3 {
			old := dst[b][k]
			prior := old + (prev[b][k]-old)*mix
			dst[b][k] = prior + (fresh[b][k]-prior)*alpha
		}
	}
}
