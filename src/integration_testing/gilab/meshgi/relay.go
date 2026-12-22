package meshgi

// During motion the first hop stores visibility above the ring index.
const (
	wasVisible = window
	nowVisible = window * 2
)

// Project the paired change a second time through the same sparse
// operator, using first-bounce irradiance as the new source.
func (g *lightGraph) relay() {
	if g.s.frame == 1 {
		return
	}
	g.project()
	for j := range g.projected {
		r := &g.projected[j]
		if r.count == 0 {
			r.after = 0
		}
		r.src = flux{}
		r.before = 0
		r.count = 0
	}
	for _, id := range g.jobs {
		p := &g.nodes[id]
		r := &g.projected[p.group]
		r.src.before += luminance(p.history[0])
		r.count++
		if p.age > 3 && p.count > 0 {
			p.result[0].AddAssign(p.history[0].Scale(r.after * .68))
		}
	}
	for j := range g.projected {
		r := &g.projected[j]
		if r.count > 0 {
			r.src.before /= scalar(r.count)
			r.src.after = r.src.before * (1 + r.after)
		}
		r.after = 0
		r.count = 0
	}
	parallel(len(g.jobs), func(i int) {
		id := g.jobs[i]
		p := &g.nodes[id]
		var f flux
		for _, flags := range g.destinations[p.start : p.start+p.count] {
			if flags < window {
				continue
			}
			slot := flags & (window - 1)
			q := &g.nodes[p.rays[slot]]
			rho := luminance(unpackMaterial(g.energy.aux[id].paths[slot].rho))
			src := g.projected[q.group].src
			if flags&wasVisible != 0 {
				f.before += rho * src.before
			}
			if flags&nowVisible != 0 {
				f.after += rho * src.after
			}
		}
		p.change = f
	})
	g.project()
	for _, id := range g.jobs {
		p := &g.nodes[id]
		if p.age <= 3 || p.count == 0 {
			continue
		}
		d := g.projected[p.group].after
		for k := 1; k < depth; k++ {
			p.result[k].AddAssign(p.history[k].Scale(d * .54))
		}
	}
}
