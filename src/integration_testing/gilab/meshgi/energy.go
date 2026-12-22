package meshgi

import (
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
)

// The stored quantity is cosine-weighted incident radiance (E/pi).
// Apply a material exactly once at the real hit. The per-direction
// reservoir retains the real endpoint even when it has no donor.
type energyField struct {
	aux                    []energyAux
	partial                bool
	incremental, refitting bool
}
type energyAux struct {
	// valid contains one direct-light validity bit per path. The link
	// survives lamp motion even when its previous radiance cannot.
	paths           [window]endpoint
	valid           uint32
	prev            vec
	conditional     [depth - 1]vec
	accepted        scalar
	samples, probes int
}

type endpoint struct {
	rho, normal, direct uint32
	distance            float32
}

func (g *lightGraph) initEnergy(n int) {
	g.energy = &energyField{aux: make([]energyAux, n)}
	g.s.stats.Bytes += int(unsafe.Sizeof(*g.energy)) + size(g.energy.aux)
}
func nearbyView(a, b Camera) bool {
	return a.Up == b.Up && a.Right == b.Right && a.FovY == b.FovY && a.Aspect == b.Aspect && a.CenterX == b.CenterX && a.CenterY == b.CenterY &&
		a.Eye.Subtract(b.Eye).LengthSquared() < .25 && a.Target.Subtract(b.Target).LengthSquared() < .25 &&
		a.Target.Subtract(a.Eye).Normal().Dot(b.Target.Subtract(b.Eye).Normal()) > .99
}
func (g *lightGraph) surface(k address, h Hit, pitch scalar, visible bool) (int, int) {
	count := 0
	for i := g.table[g.bucket(k)] - 1; i >= 0; i = g.nodes[i].chain - 1 {
		p := &g.nodes[i]
		if p.key != k {
			continue
		}
		count++
		if (!visible || p.seen == g.s.frame) && compatibleVertex(p, h, pitch) {
			return int(i), count
		}
	}
	return -1, count
}

// Interleave maintenance of settled transport. The explicit UpdateBudget
// path always honors its independent hemisphere schedule.
func (g *lightGraph) scheduleEnergy() {
	s := g.s
	used := 0
	for _, id := range g.jobs {
		p := &g.nodes[id]
		count := s.cfg.Rays
		fresh := 0
		switch {
		case p.seq < window:
			fresh = count
			if g.energy.partial {
				count = 1
				if p.age > 0 && (s.frame+id)%4 != 0 {
					count = 0
				}
				fresh = count
			}
		case g.stable == 0:
			if g.energy.incremental && (id+s.frame)%2 == 1 {
				count = 0
			}
			if (s.frame/2+id)%8 == 0 && count > 0 {
				fresh = 1
			}
		case !g.energy.partial && p.seq < 96:
			// Accumulate six independent turns of the ring before
			// reducing maintenance to one cohort per frame.
			count = min(count, 3)
			fresh = count
		default:
			if (id+s.frame)%16 != 0 {
				count = 0
			} else {
				count = 1
				fresh = 1
			}
		}
		p.start, p.count, p.fresh = used, count, fresh
		used += count
	}
}

func packMaterial(v vec) uint32 {
	x := uint32(min(1, max(0, v[0]))*1023 + .5)
	y := uint32(min(1, max(0, v[1]))*1023 + .5)
	z := uint32(min(1, max(0, v[2]))*1023 + .5)
	return x | (y << 10) | (z << 20)
}
func unpackMaterial(v uint32) vec {
	return vec{scalar(v&1023) / 1023, scalar((v>>10)&1023) / 1023, scalar((v>>20)&1023) / 1023}
}

// RGB with a shared binary exponent. A black ray is an exact zero.
func packLight(v vec) uint32 {
	top := max(v[0], v[1], v[2])
	if top < 1e-8 {
		return 0
	}
	e := uint32(0)
	scale := scalar(65536)
	for top*scale > 511 && e < 31 {
		e++
		scale *= .5
	}
	return uint32(min(511, v[0]*scale+.5)) | (uint32(min(511, v[1]*scale+.5)) << 9) | (uint32(min(511, v[2]*scale+.5)) << 18) | (e << 27)
}
func unpackLight(v uint32) vec {
	scale := scalar(uint32(1)<<(v>>27)) / 65536
	return vec{scalar(v&511) * scale, scalar((v>>9)&511) * scale, scalar((v>>18)&511) * scale}
}

// Reserve all ring writes before choosing replay slots. A link that
// refit invalidated can force another fresh ray and move the boundary.
func (g *lightGraph) selectReplay(p *vertex, seed uint32) {
	avail := min(window, p.seq)
	rotation := int(hash(seed + uint32(g.s.frame)))
	for p.fresh < p.count {
		keep := min(avail, window-p.fresh)
		k := p.fresh
		for ; k < p.count; k++ {
			slot := (rotation + k - p.fresh) % keep
			if avail+p.fresh > window {
				slot = (p.seq + p.fresh + slot) % window
			}
			if p.rays[slot] == -3 {
				break
			}
			g.travel[p.start-g.offset+k].instance = int32(slot)
		}
		if k == p.count {
			return
		}
		p.fresh++
	}
}

func (g *lightGraph) gatherEnergy(j int) {
	s := g.s
	id := g.jobs[j]
	p := &g.nodes[id]
	a := &g.energy.aux[id]
	seed := p.key.hash()

	a.probes = 0
	if g.stable == 0 || p.age == 0 {
		a.valid = 0
		a.samples = 0
		a.accepted = 0
		if p.age > 0 && s.frame > 1 {
			a.samples = min(p.age, 8)
		}
	}
	if p.fresh < p.count {
		g.selectReplay(p, seed)
	}
	for seq := range p.fresh {
		f := &g.travel[p.start-g.offset+seq]
		o := p.Position.Add(p.Normal.Scale(offset))
		d := direction(p.Normal, seed, uint32(p.seq+seq))
		if g.index != nil {
			g.index.packets[id].record((p.seq+seq)%window, d)
		}
		h, ok := s.scene.Trace(o, d, matrix.FloatMax)
		f.to = -1
		if ok {
			f.to = int32(g.donor(h, false))
			f.color = h.Albedo
			if f.to < 0 {
				f.to = -2
			}
			f.instance = int32(h.Instance)
			f.point = h.Position
			f.normal = h.Normal
			a.paths[(p.seq+seq)%window] = endpoint{rho: packMaterial(h.Albedo), normal: packMaterial(h.Normal.Scale(.5).Add(vec{.5, .5, .5})), distance: float32(h.T)}
			if g.stable > 0 && (s.lastLight.U == (vec{}) || s.lastLight.Spot) {
				a.paths[(p.seq+seq)%window].direct = packLight(s.direct(h.Position, h.Normal, h.Albedo, s.lastLight, seed+uint32(seq+p.seq)))
				a.probes++
			}
		}
	}
	a.prev = p.outgoing
	if p.age == 0 || s.lastLight.U != (vec{}) || g.stable == 0 && (!g.energy.incremental || (s.frame+id)%2 == 0) || g.stable == 1 {
		// Only persistent emitters supply the indirect solve. The renderer
		// computes the direct term independently at the rasterized hit.
		if id < g.split || s.revision != 0 && p.Instance == s.scene.changed {
			if !g.shadowAffected(p) {
				return
			}
			sourceSeed := uint32(g.stable)*0x91e10da5 + seed
			if g.delta != nil && s.lastLight.U != (vec{}) && !s.lastLight.Spot {
				var probes int
				p.outgoing, probes = g.extendedLight(p, sourceSeed)
				a.probes += probes
			} else {
				p.outgoing = s.direct(p.Position, p.Normal, vec{1, 1, 1}, s.lastLight, sourceSeed)
				a.probes++
			}
			p.Direct = p.outgoing.Multiply(p.Albedo)
		}
	}
}
func (g *lightGraph) commitEnergy(batch []int) {
	s := g.s
	for _, id := range batch {
		p, a := &g.nodes[id], &g.energy.aux[id]
		s.stats.Direct += a.probes
		s.stats.Fresh += p.fresh
		s.stats.Replayed += p.count - p.fresh
		for k := range p.count {
			f := &g.travel[p.start-g.offset+k]
			slot := int(f.instance)
			if k < p.fresh {
				slot = (p.seq + k) % window
				if f.to == -2 {
					h := Hit{Position: f.point, Normal: f.normal, Albedo: f.color, Instance: int(f.instance)}
					donor := g.donor(h, id < g.split || h.Instance == s.scene.changed)
					if donor >= 0 {
						f.to = int32(donor)
					} else {
						// A cast hit with no slot is different from a ray that escaped.
						// Keep the measured first bounce. Dropped counts
						// the admission failure even when we recover it.
						s.stats.Dropped++
					}
				}
				a.valid &^= 1 << slot
				if g.stable > 0 && (s.lastLight.U == (vec{}) || s.lastLight.Spot) {
					a.valid |= 1 << slot
				}
				p.rays[slot] = f.to
				if g.index != nil && f.to == -2 {
					g.index.packets[id].missing |= 1 << slot
				}
			}
			g.destinations[p.start+k] = int32(slot)
		}
		a.probes = 0
		if s.cfg.Selective {
			g.delta.learn(g, p)
		}
		p.seq += p.fresh
	}
}

func (g *lightGraph) endpointPosition(p *vertex, slot int, link *endpoint) vec {
	seq := p.seq - 1 - ((p.seq - 1 - slot) & (window - 1))
	return p.Position.Add(p.Normal.Scale(offset)).Add(direction(p.Normal, p.key.hash(), uint32(seq)).Scale(scalar(link.distance)))
}
func (g *lightGraph) propagateEnergy(j int) {
	s := g.s
	id := g.jobs[j]
	p, a := &g.nodes[id], &g.energy.aux[id]
	p.change = flux{}
	if p.count == 0 {
		return
	}
	var v [depth]vec
	var before, after, freshSum vec
	var lost vec
	var covered scalar
	var incident [depth - 1]vec
	edges := 0
	regional := g.delta == nil && g.stable == 0 && s.lastLight.U != (vec{})
	for idx, slot := range g.destinations[p.start : p.start+p.count] {
		to := p.rays[slot]
		if to == -1 || to == -3 {
			continue
		}
		link := &a.paths[slot]
		rho := unpackMaterial(link.rho)
		if to == -2 {
			if a.valid&(1<<slot) == 0 || s.Screen.Width > 0 {
				seq := p.seq - 1 - ((p.seq - 1 - int(slot)) & (window - 1))
				target := g.endpointPosition(p, int(slot), link)
				if s.Screen.blocks(p.Position, target) {
					continue
				}
				n := unpackMaterial(link.normal).Scale(2).Subtract(vec{1, 1, 1}).Normal()
				link.direct = packLight(s.direct(target, n, rho, s.lastLight, p.key.hash()+uint32(seq)))
				a.probes++
				a.valid |= 1 << slot
			}
			v[0].AddAssign(unpackLight(link.direct))
			if idx < p.fresh {
				freshSum.AddAssign(unpackLight(link.direct))
			}
			lost.AddAssign(rho)
			continue
		}
		q := &g.nodes[to]
		target := q.Position
		if s.Screen.Width > 0 || s.lastScreen.Width > 0 {
			target = g.endpointPosition(p, int(slot), link)
		}
		prev := !s.lastScreen.blocks(p.Position, target)
		current := !s.Screen.blocks(p.Position, target)

		if regional && q.age > 0 {
			// Both hops use the exact same visibility decision. The final hop
			// only needs the two flags, not a retrace or a second rotation.
			src := g.projected[q.group].src
			factor := luminance(rho)
			flags := slot
			if prev {
				p.change.before += src.before * factor
				flags |= wasVisible
			}
			if current {
				p.change.after += src.after * factor
				flags |= nowVisible
			}
			g.destinations[p.start+idx] = flags
		} else if g.delta == nil && g.stable == 0 && !regional && q.age > 0 {
			// Compare only paired endpoints. A measured fallback has no prior
			// donor, so treating it as a positive change pumps energy on refit.
			if prev {
				before.AddAssign(g.energy.aux[to].prev.Multiply(rho))
			}
			if current {
				after.AddAssign(q.outgoing.Multiply(rho))
			}
		}
		if !current {
			continue
		}
		edges++
		covered++
		if a.valid&(1<<slot) != 0 {
			v[0].AddAssign(unpackLight(link.direct))
		} else {
			v[0].AddAssign(q.outgoing.Multiply(rho))
		}
		if idx < p.fresh {
			freshSum.AddAssign(unpackLight(link.direct))
		}
		for k := 1; k < depth; k++ {
			v[k].AddAssign(q.history[k-1].Multiply(rho))
			incident[k-1].AddAssign(q.history[k-1])
		}
	}
	p.refresh = edges
	// Estimate the remaining conditional expectation from represented
	// surface hits only. Never redistribute sky or shutter energy.
	if covered > 0 {
		a.accepted = min(16, a.accepted+covered)
		for i := range a.conditional {
			mean := &a.conditional[i]
			mean.AddAssign(incident[i].Subtract(mean.Scale(covered)).Scale(1 / a.accepted))
		}
	}
	if a.accepted > 0 && lost != (vec{}) {
		for i, x := range a.conditional {
			v[i+1].AddAssign(x.Multiply(lost))
		}
	}
	inv := 1 / scalar(p.count)
	alpha := 1 / scalar(min(p.age+1, 48))
	if g.stable == 0 {
		alpha = max(alpha, .16)
	}
	if g.energy.incremental {
		alpha = max(alpha, .28)
	}
	if s.lastLight.U != (vec{}) {
		alpha = max(alpha, 1/scalar(min(64, g.stable+7)))
	}
	for k := range depth {
		sample := v[k].Scale(inv)
		old := p.history[k]

		if g.delta == nil && !regional && g.stable == 0 && k == 0 && p.age > 0 && !g.energy.refitting {
			prev := before.Scale(inv)
			for c := range 3 {
				delta := after[c]*inv - prev[c]
				// Bound a signed change in incident energy symmetrically.
				// A near-zero prior must not amplify a noisy ratio.
				limit := old[c] * .5
				old[c] += max(-limit, min(limit, delta)) * .5
			}
		}
		weight := alpha
		if g.delta != nil && !g.energy.refitting && g.stable == 0 && p.age > 4 {
			weight = .085
		}
		if !regional && g.stable > 0 && s.lastLight.U == (vec{}) {
			// Later hops initially see incomplete predecessors. Discount this
			// warmup rather than integrating the zero initialization forever.
			weight = max(alpha, min(1, scalar(k+1)/scalar(p.age+1)))
			if k == 0 {
				if p.fresh > 0 {
					sample = freshSum.Scale(1 / scalar(p.fresh))
					a.samples = min(128, a.samples+p.fresh)
					weight = scalar(p.fresh) / scalar(a.samples)
				} else {
					weight = 0
				}
			}
		}
		p.result[k] = old.Add(sample.Subtract(old).Scale(weight))
	}
}

func (g *lightGraph) solveEnergy(c Camera, l Light, b Budget) Stats {
	s := g.s
	start := time.Now()
	if g.delta != nil {
		l = g.delta.basisLight(l)
	}
	moved := s.frame == 0 || s.lastLight != l || s.lastScreen != s.Screen || s.revision != s.scene.revision
	g.energy.refitting = s.revision != s.scene.revision
	if g.index != nil {
		g.index.reuseShadows = g.energy.refitting && s.scene.revision == s.revision+1 && s.frame > 0 &&
			!g.energy.incremental && l.U == (vec{}) && l == s.lastLight && s.lastScreen == s.Screen
	}
	// Stagger only small translations of a point source. A budgeted
	// comparison, shutter change, power change or refit needs both cohorts.
	g.energy.incremental = b.Total == 0 && s.frame > 0 && moved &&
		l.U == (vec{}) && s.lastLight.U == (vec{}) && s.lastLight.Power == l.Power &&
		s.lastScreen == s.Screen && s.revision == s.scene.revision &&
		s.lastLight.Position.Subtract(l.Position).LengthSquared() < .04
	g.prepare(c, l, b, moved)
	s.lastLight = l
	if s.cfg.Selective {
		g.prepareDifferential()
	}
	ready := time.Now()
	for first := 0; first < len(g.jobs); first += 8192 {
		end := min(len(g.jobs), first+8192)
		g.offset = g.nodes[g.jobs[first]].start
		parallel(end-first, func(i int) { g.gatherEnergy(first + i) })
		g.commitEnergy(g.jobs[first:end])
	}

	if g.delta != nil {
		g.advanceDifferential()
	} else if g.stable == 0 && l.U != (vec{}) {
		for _, id := range g.jobs {
			g.nodes[id].prior = g.energy.aux[id].prev
		}
		g.groupSources()
	}
	traced := time.Now()
	parallel(len(g.jobs), g.propagateEnergy)
	if g.delta == nil && g.stable == 0 && l.U != (vec{}) {
		g.relay()
	}
	for _, id := range g.jobs {
		s.stats.Direct += g.energy.aux[id].probes
	}
	g.publish()
	if g.delta != nil {
		g.delta.display(g)
	}
	if l.Power == (vec{}) {
		for _, id := range g.jobs {
			p := &g.nodes[id]
			p.Indirect = vec{}
			p.history = [depth]vec{}
		}
	}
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
