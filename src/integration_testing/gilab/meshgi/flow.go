package meshgi

import (
	"time"

	"kaijuengine.com/matrix"
)

func (g *lightGraph) gather(j int) {
	s := g.s
	id := g.jobs[j]
	p := &g.nodes[id]
	// Scramble by physical surface, so camera order and pool turnover
	// cannot change a persistent element's sampling sequence.
	seed := p.key.hash()
	avail := min(window, p.seq)
	base := p.fresh
	for k := range p.count {
		f := &g.travel[p.start-g.offset+k]
		if k >= base {
			f.to = p.rays[(int(hash(seed+uint32(s.frame)))+k-base)%avail]
			if f.to != -3 {
				continue
			}
			p.fresh++
		}
		o := p.Position.Add(p.Normal.Scale(offset))
		seq := k
		if k >= base {
			seq = p.fresh - 1
		}
		d := direction(p.Normal, seed, uint32(p.seq+seq))
		h, ok := s.scene.Trace(o, d, matrix.FloatMax)
		f.to = -1
		if ok {
			f.to = int32(g.donor(h, false))
			if f.to < 0 {
				f.to = -2
				f.point = h.Position
				f.normal = h.Normal
				f.color = h.Albedo
				f.instance = int32(h.Instance)
			}
		}
		if seq != k {
			*f, g.travel[p.start-g.offset+seq] = g.travel[p.start-g.offset+seq], *f
		}
	}
	if p.age == 0 || s.lastLight.U != (vec{}) || g.stable == 0 {
		// Correlate area-light samples during movement, so a change of
		// random point on the emitter cannot masquerade as light motion.
		rotation := uint32(g.stable) * 0x91e10da5
		p.Direct = s.direct(p.Position, p.Normal, p.Albedo, s.lastLight, rotation+seed)
	}
}
func (g *lightGraph) commit(batch []int) {
	s := g.s
	for _, id := range batch {
		p := &g.nodes[id]
		s.stats.Fresh += p.fresh
		s.stats.Replayed += p.count - p.fresh
		if p.age == 0 || s.lastLight.U != (vec{}) || g.stable == 0 {
			s.stats.Direct++
		}
		for k := range p.fresh {
			f := &g.travel[p.start-g.offset+k]
			if f.to == -2 {
				f.to = int32(g.donor(Hit{Position: f.point, Normal: f.normal, Albedo: f.color, Instance: int(f.instance)}, id < g.split || int(f.instance) == s.scene.changed))
				if f.to < 0 {
					s.stats.Dropped++
				}
			}
			p.rays[(p.seq+k)%window] = f.to
		}
		p.seq += p.fresh
		for k := range p.count {
			g.destinations[p.start+k] = g.travel[p.start-g.offset+k].to
		}
	}
}
func (g *lightGraph) restrict() {
	// Restriction preserves irradiance across changes of detail. Only
	// compatible visible children participate in the direct-light average.
	for i := range g.parents {
		p := &g.nodes[i]
		p.children = 0
		p.roll = vec{}
	}
	for _, id := range g.jobs {
		if id < g.split {
			continue
		}
		p := &g.nodes[id]
		if p.parent < 0 {
			p.parent = int32(g.donor(Hit{Instance: p.Instance, Position: p.Position, Normal: p.Normal}, false))
		}
		if p.parent < 0 {
			continue
		}
		q := &g.nodes[p.parent]
		if p.Albedo.Subtract(q.Albedo).LengthSquared() < .04 {
			q.roll.AddAssign(p.Direct)
			q.children++
		}
	}
	for i := range g.parents {
		p := &g.nodes[i]
		p.prior = p.outgoing
		p.outgoing = p.Direct
		if p.children > 0 {
			p.outgoing = p.Direct.Scale(.75).Add(p.roll.Scale(.25 / scalar(p.children)))
		}
	}
}
func (g *lightGraph) propagate(j int) {
	s := g.s
	id := g.jobs[j]
	p := &g.nodes[id]
	p.change = flux{}
	if p.count == 0 {
		return
	}
	var v [depth]vec
	var before vec
	regional := g.stable == 0 && s.lastLight.U != (vec{})
	edges := 0
	for _, to := range g.destinations[p.start : p.start+p.count] {
		if to < 0 {
			continue
		}
		q := &g.nodes[to]
		if regional && q.age > 0 {
			f := g.projected[q.group].src
			if !s.lastScreen.blocks(p.Position, q.Position) {
				p.change.before += f.before
			}
			if !s.Screen.blocks(p.Position, q.Position) {
				p.change.after += f.after
			}
		}
		if !regional && g.stable == 0 && !s.lastScreen.blocks(p.Position, q.Position) {
			before.AddAssign(q.prior)
		}
		if s.Screen.blocks(p.Position, q.Position) {
			continue
		}
		edges++
		v[0].AddAssign(q.outgoing)
		for k := 1; k < depth; k++ {
			v[k].AddAssign(q.history[k-1])
		}
	}
	p.refresh = edges

	scale := p.Albedo.Scale(1 / scalar(p.count))
	a := 1 / scalar(min(p.age+1, 48))
	if g.stable == 0 {
		a = max(a, .16)
	}
	if s.lastLight.U != (vec{}) {
		a = max(a, 1/scalar(min(64, g.stable+7)))
	}
	for k := range depth {
		sample := v[k].Multiply(scale)
		old := p.history[k]
		if !regional && g.stable == 0 && k == 0 && p.age > 0 {
			prev := before.Multiply(scale)
			for c := range 3 {
				delta := sample[c] - prev[c]
				old[c] *= 1 + max(-.8, min(.8, delta/(prev[c]+.5*matrix.Abs(delta)+.004)))*.35
			}
		}
		p.result[k] = old.Add(sample.Subtract(old).Scale(a))
	}
}
func (g *lightGraph) publish() {
	s := g.s
	for _, id := range g.jobs {
		p := &g.nodes[id]
		if p.count > 0 {
			s.stats.Edges += p.refresh
			if id >= g.split {
				s.stats.FarEdges += p.refresh
			}
			if g.energy == nil && g.stable == 0 && s.lastLight.U != (vec{}) && p.age > 3 {
				d := g.projected[p.group].after
				for k := range depth {
					a := scalar(.28)
					if k == 0 {
						a = .54
					}
					p.result[k].AddAssign(p.history[k].Scale(d * a))
				}
			}
			p.history = p.result
			p.age++
		}
		p.Indirect = vec{}
		for _, v := range p.history {
			p.Indirect.AddAssign(v)
		}
	}
	// Prolongate the base field onto newly visible detail and keep a
	// low-frequency component when the detail has its own observations.
	for _, id := range g.jobs {
		if id < g.split {
			continue
		}
		p := &g.nodes[id]
		if p.parent < 0 {
			continue
		}
		q := &g.nodes[p.parent]
		if q.age == 0 || q.Albedo.Subtract(p.Albedo).LengthSquared() > .04 {
			continue
		}
		w := scalar(.45)
		if s.lastLight.U != (vec{}) || g.energy != nil && s.cfg.Spacing <= g.coarse {
			w = .1
		}
		if p.age < 8 {
			w = .75
		}
		p.Indirect.AddAssign(q.Indirect.Subtract(p.Indirect).Scale(w))
	}
}
func (g *lightGraph) update(c Camera, l Light, b Budget) Stats {
	if g.energy != nil {
		return g.solveEnergy(c, l, b)
	}
	s := g.s
	start := time.Now()
	moved := s.frame == 0 || s.lastLight != l || s.lastScreen != s.Screen || s.revision != s.scene.revision
	g.prepare(c, l, b, moved)
	s.lastLight = l
	ready := time.Now()
	// A large pool reuses bounded scratch in deterministic batches.
	for start := 0; start < len(g.jobs); start += 8192 {
		end := min(len(g.jobs), start+8192)
		g.offset = g.nodes[g.jobs[start]].start
		parallel(end-start, func(i int) { g.gather(start + i) })
		g.commit(g.jobs[start:end])
	}
	g.restrict()
	if g.stable == 0 && l.U != (vec{}) {
		g.groupSources()
	}
	traced := time.Now()
	parallel(len(g.jobs), g.propagate)
	if g.stable == 0 && l.U != (vec{}) {
		g.project()
	}
	g.publish()
	g.filter()
	s.lastScreen = s.Screen
	s.stats.Resident = g.parents - len(g.holes) + g.detail
	s.stats.Parents = g.parents - len(g.holes)
	s.stats.Pages = (s.stats.Resident + cells - 1) / cells
	s.stats.DiscoverTime = ready.Sub(start)
	s.stats.TraceTime = traced.Sub(ready)
	s.stats.LightingTime = time.Since(traced)
	s.stats.Total = time.Since(start)
	return s.stats
}
