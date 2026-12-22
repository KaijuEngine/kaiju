package meshgi

// Project paired source changes on a local tangent grid. The history
// stores the radiance integral, so only its relative change should be
// transferred. Shuttered and formerly shuttered segments are both counted.
type projected struct {
	key           address
	next          int32
	before, after scalar
	src           flux
	count         int
}

func (g *lightGraph) groupSources() {
	clear(g.head)
	bins := g.projected[:0]
	for _, id := range g.jobs {
		p := &g.nodes[id]
		k := p.key.coarse()
		b := int(k.hash() % uint32(len(g.head)))
		j := g.head[b] - 1
		for j >= 0 && bins[j].key != k {
			j = bins[j].next - 1
		}
		if j < 0 {
			j = int32(len(bins))
			bins = append(bins, projected{key: k, next: g.head[b]})
			g.head[b] = j + 1
		}
		p.group = j
		r := &bins[j]
		r.src.add(flux{luminance(p.prior), luminance(p.outgoing)})
		r.count++
	}
	for i := range bins {
		r := &bins[i]
		r.src.scale(1 / scalar(r.count))
		r.count = 0
	}
	g.projected = bins
}
func (g *lightGraph) project() {
	for _, id := range g.jobs {
		p := &g.nodes[id]
		r := &g.projected[p.group]
		r.before += p.change.before
		r.after += p.change.after
		r.count += p.count
	}
	for i := range g.projected {
		r := &g.projected[i]
		d := r.after - r.before
		r.after = max(-1, min(1, d/(r.before+.5*max(0, d)+.00035*scalar(r.count))))
	}
}
