package meshgi

import (
	"unsafe"

	"kaijuengine.com/matrix"
)

// The fine field is still a Monte Carlo estimator. This operator only
// carries changes between regions. Each column links a source back to
// the receivers that sampled it. Indices in the hash and lists are 1-based.
type differentialField struct {
	selective     *selection
	bypass, dirty bool
	overflow      int
	pitch, slab   scalar
	basis, scale  vec
	bins          []transportBin
	heads         []uint16
	links         []transfer
	index         []uint16
}
type transportBin struct {
	key         address
	next, first uint16
	center      vec
	donors      int
	launches    int
	old, delta  [3]vec
	gain, bias  [2]vec
	inv         scalar
}
type transfer struct {
	sum                    vec
	source, receiver, next uint16
}

func (g *lightGraph) initDifferential(n int) {
	bins := min(1536, n)
	links := min(24576, 4*n)
	d := &differentialField{
		bypass: g.s.cfg.DisableDifferentialCorrection,
		bins:   make([]transportBin, 0, bins), heads: make([]uint16, bins*2),
		links: make([]transfer, 0, links), index: make([]uint16, links*2),
	}
	g.delta = d
	if g.s.cfg.Selective {
		d.initSelection(g.s)
	}
	g.s.stats.Bytes += int(unsafe.Sizeof(*d)) + size(d.bins) + size(d.heads) + size(d.links) + size(d.index)
}

// Transport for one diffuse emitter is linear in each power channel.
// Retain its response even during a blackout. Keep the same normalization
// in the scheduling control so disabling corrections cannot alter its rays.
func (d *differentialField) basisLight(l Light) Light {
	if d.basis == (vec{}) {
		d.basis = l.Power
		for c := range 3 {
			if d.basis[c] <= 0 {
				d.basis[c] = 1
			}
		}
	}
	for c := range 3 {
		d.scale[c] = l.Power[c] / d.basis[c]
	}
	l.Power = d.basis
	return l
}
func (d *differentialField) display(g *lightGraph) {
	for _, id := range g.jobs {
		p := &g.nodes[id]
		p.Indirect.MultiplyAssign(d.scale)
		p.Direct = p.outgoing.Multiply(p.Albedo).Multiply(d.scale)
	}
}

func (d *differentialField) bin(p *vertex) int32 {
	// Base and camera observations share the same world grid. Keep the
	// oriented side, instance and a separate depth slab for thin walls.
	k, _, _ := cell(Hit{Position: p.Position, Normal: p.Normal, Instance: p.Instance}, d.pitch, false)
	k.z = floor(p.Position[k.face%3]*d.slab + .5)
	b := k.hash() % uint32(len(d.heads))
	for j := d.heads[b]; j != 0; j = d.bins[j-1].next {
		if d.bins[j-1].key == k {
			return int32(j - 1)
		}
	}
	if a := d.selective; a != nil && len(a.free) > 0 {
		i := a.free[len(a.free)-1]
		a.free = a.free[:len(a.free)-1]
		d.bins[i] = transportBin{key: k, next: d.heads[b], center: p.Position}
		d.heads[b] = i + 1
		return int32(i)
	}
	if len(d.bins) == cap(d.bins) {
		return -1
	}
	d.bins = append(d.bins, transportBin{key: k, next: d.heads[b], center: p.Position})
	d.heads[b] = uint16(len(d.bins))
	return int32(len(d.bins) - 1)
}

func (d *differentialField) deposit(src, dst int32, rho vec) int {
	h := int(hash(uint32(src)<<16|uint32(dst)) % uint32(len(d.index)))
	for {
		j := d.index[h]
		if j == 0 {
			if len(d.links) == cap(d.links) {
				d.overflow++
				return -1
			}
			r := &d.bins[src]
			d.links = append(d.links, transfer{source: uint16(src), receiver: uint16(dst), sum: rho, next: r.first})
			r.first = uint16(len(d.links))
			d.index[h] = r.first
			return len(d.links) - 1
		}
		e := &d.links[j-1]
		if e.source == uint16(src) && e.receiver == uint16(dst) {
			e.sum.AddAssign(rho)
			return int(j) - 1
		}
		h++
		if h == len(d.index) {
			h = 0
		}
	}
}

// A rectangular shutter can intersect only part of the footprint of a
// group of paths. Use a linear edge ramp; the fine estimator still tests
// exact ray positions. Neither a shadow test nor a hemisphere is traced.
func regionalVisibility(s Screen, a, b vec) scalar {
	if s.Width <= 0 || s.Axis < 1 || s.Axis > 2 {
		return 1
	}
	v := b.Subtract(a)
	if v[s.Axis] == 0 {
		return 1
	}
	t := (s.Plane - a[s.Axis]) / v[s.Axis]
	if t <= 0 || t >= 1 {
		return 1
	}
	q := a.Add(v.Scale(t))
	y := q[3-s.Axis]
	x := s.Width*.5 - matrix.Abs(q[0]-s.X)
	return 1 - min(1, max(0, x+.5))*min(1, max(0, min(y-s.Low, s.High-y)+.5))
}

func (g *lightGraph) prepareDifferential() {
	d, s := g.delta, g.s
	d.overflow = 0
	if d.dirty || (d.selective == nil && g.energy.refitting) {
		d.dirty = false
		// Choose a fixed grid for this topology. Narrow beams need
		// smaller tangent cells. A point source in a detailed mesh
		// benefits from more room for distinct instances and normals.
		d.pitch, d.slab = 2, 4
		if s.lastLight.U == (vec{}) {
			d.slab = 1
		}
		if s.lastLight.Spot {
			d.pitch = 1.25
		}
		d.bins = d.bins[:0]
		d.links = d.links[:0]
		clear(d.heads)
		clear(d.index)
		s.stats.Rebuilt++
		if d.selective != nil {
			d.selective.free = d.selective.free[:0]
		}
	} else if g.energy.refitting {
		d.repair(s)
	}
	if d.selective != nil {
		for _, id := range g.jobs {
			p := &g.nodes[id]
			if p.age == 0 || s.stats.Rebuilt != 0 || p.group < 0 {
				p.group = d.bin(p)
			}
			if p.group < 0 {
				s.stats.Unmapped++
			}
		}
	}
}
func (g *lightGraph) advanceDifferential() {
	d, s := g.delta, g.s
	if d.selective == nil {
		g.prepareDifferential()
	} else {
		s.stats.TransferRegions = len(d.bins) - len(d.selective.free)
		s.stats.TransferDropped = d.overflow
		if g.stable != 0 || s.stats.Rebuilt != 0 || d.bypass || len(d.links) == 0 {
			return
		}
	}
	if g.stable == 0 {
		for i := range d.bins {
			b := &d.bins[i]
			b.old, b.delta = [3]vec{}, [3]vec{}
			b.donors = 0
			if d.selective != nil {
				d.selective.rows[i] = selectionRow{}
			}
		}
	}
	for _, id := range g.jobs {
		p := &g.nodes[id]
		if d.selective == nil && (p.age == 0 || s.stats.Rebuilt != 0) {
			p.group = d.bin(p)
		}
		if d.selective == nil && p.group < 0 {
			s.stats.Unmapped++
		}
		if d.selective != nil && p.group >= 0 && p.age >= 4 {
			a := d.selective
			row := &a.rows[p.group]
			a.next[id] = row.head
			row.head = uint16(id + 1)
		}
		if p.group < 0 || id >= g.split || g.stable != 0 {
			continue
		}
		b := &d.bins[p.group]
		if b.donors == 0 {
			b.center = vec{}
		}
		b.center.AddAssign(p.Position)
		b.donors++
		if d.selective != nil {
			r := &d.selective.rows[p.group]
			for k := range 2 {
				r.history[k].AddAssign(p.history[k])
			}
		}
		prev := g.energy.aux[id].prev
		b.old[0].AddAssign(prev)
		b.delta[0].AddAssign(p.outgoing.Subtract(prev))
	}
	if d.selective == nil {
		// Learn only from fresh directions. Escapes count in the denominator.
		// Replaying a cached segment never changes its sampling probability.
		for _, id := range g.jobs {
			p := &g.nodes[id]
			if p.group < 0 || p.fresh == 0 {
				continue
			}
			r := &d.bins[p.group]
			// Freeze converged rows. There is no reason for an unrelated
			// change in camera visibility to erase these coefficients.
			if r.launches >= 8192 {
				continue
			}
			r.launches += p.fresh
			for _, slot := range g.destinations[p.start : p.start+p.fresh] {
				to := p.rays[slot]
				if to < 0 {
					continue
				}
				q := &g.nodes[to]
				if q.age == 0 || q.group < 0 {
					continue
				}
				d.deposit(q.group, p.group, unpackMaterial(g.energy.aux[id].paths[slot].rho))
			}
		}
		s.stats.TransferRegions = len(d.bins)
		s.stats.TransferDropped = d.overflow
		if g.stable != 0 || s.stats.Rebuilt != 0 || d.bypass || len(d.links) == 0 {
			return
		}
	}
	for i := range d.bins {
		b := &d.bins[i]
		b.inv = 1 / scalar(max(1, b.launches))
		if b.donors == 0 {
			continue
		}
		scale := 1 / scalar(b.donors)
		b.center.ScaleAssign(scale)
		b.old[0].ScaleAssign(scale)
		b.delta[0].ScaleAssign(scale)
		if b.delta[0] != (vec{}) {
			s.stats.ChangedSources++
		}
	}
	if s.stats.ChangedSources == 0 && s.lastScreen == s.Screen {
		return
	}
	d.transport(g)
}

func (d *differentialField) transport(g *lightGraph) {
	s := g.s
	if d.selective != nil {
		d.scatter(s)
		d.selective.jobs = d.selective.jobs[:0]
	} else {
		// First hop follows reverse dependencies. The diffuse second hop
		// spreads across most of the scene, so stream its links sequentially.
		for i := range d.bins {
			b := &d.bins[i]
			if b.old[0] == (vec{}) && b.delta[0] == (vec{}) {
				continue
			}
			for j := b.first; j != 0; j = d.links[j-1].next {
				e := &d.links[j-1]
				d.send(s, e, b, 0)
			}
		}
		for i := range d.links {
			e := &d.links[i]
			b := &d.bins[e.source]
			if b.old[1] == (vec{}) && b.delta[1] == (vec{}) {
				continue
			}
			d.send(s, e, b, 1)
		}
	}
	for i := range d.bins {
		b := &d.bins[i]
		if d.selective != nil {
			a := &d.selective.rows[i]
			// Compact significant receivers before touching any fine histories.
			if !significant(b.delta[1], .00038) && !significant(b.delta[2], .00016) {
				continue
			}
			for j := a.head; j != 0; j = d.selective.next[j-1] {
				d.selective.jobs = append(d.selective.jobs, int(j)-1)
			}
			// Pruning columns removes some steady light from the old sum.
			// Use observed fine irradiance as a floor on the gain denominator.
			if b.donors > 0 {
				for k := range 2 {
					prior := a.history[k].Scale(.5 / scalar(b.donors))
					b.old[k+1] = matrix.Vec3Max(b.old[k+1], prior)
				}
			}
		}
		for k := range 2 {
			for c, diff := range b.delta[k+1] {
				floor := scalar(.0005)
				if s.lastLight.Spot {
					floor = matrix.Abs(diff) + .0002
				}
				b.gain[k][c] = diff / (b.old[k+1][c] + floor)
				b.bias[k][c] = floor * b.gain[k][c]
			}
		}
	}
	// Prolongate the regional difference onto the fine histories.
	// Use the second hop's damped relative response for the diffuse
	// tail. The independent five-hop gather corrects these estimates.
	jobs := g.jobs
	if d.selective != nil {
		jobs = d.selective.jobs
		s.stats.AffectedJobs = len(jobs)
	}
	parallel(len(jobs), func(i int) {
		id := jobs[i]
		p := &g.nodes[id]
		p.change = flux{}
		if p.group < 0 || p.age < 4 {
			return
		}

		b := &d.bins[p.group]
		if b.delta[1] == (vec{}) && b.delta[2] == (vec{}) {
			return
		}
		for k := range depth {
			j := min(k, 1)
			for c, x := range p.history[k] {
				change := x * b.gain[j][c]
				if k <= 1 {
					change += b.bias[j][c]
					bound := 2 * matrix.Abs(b.delta[j+1][c])
					change = max(-bound, min(bound, change))
				} else {
					change = min(x, change) * .65
				}
				if g.energy.refitting {
					change = max(-x*.25, min(change, x*.1+.0001))
				}
				p.history[k][c] = max(0, x+change)
			}
		}
		p.change.before = 1
	})
	if d.selective != nil {
		s.stats.Corrected = len(jobs)
	} else {
		for _, id := range jobs {
			s.stats.Corrected += int(g.nodes[id].change.before)
		}
	}
}

func (d *differentialField) send(s *Solver, e *transfer, b *transportBin, k int) {
	r := &d.bins[e.receiver]
	old, new := r.inv, r.inv
	if s.lastScreen.Width > 0 || s.Screen.Width > 0 {
		old *= regionalVisibility(s.lastScreen, r.center, b.center)
		new *= regionalVisibility(s.Screen, r.center, b.center)
	}
	// Delta(T*L) = T_new*delta(L) + delta(T)*L_old.
	for c, mass := range e.sum {
		prior := b.old[k][c]
		r.old[k+1][c] += mass * old * prior
		r.delta[k+1][c] += mass * (new*b.delta[k][c] + (new-old)*prior)
	}
	s.stats.TransferEdges++
}

// Reduce variance where an extended source subtends a large solid angle.
// Four stratified sub-emitter integrals partition the original area.
func (g *lightGraph) extendedLight(p *vertex, seed uint32) (vec, int) {
	s := g.s
	l := s.lastLight
	to := l.Position.Subtract(p.Position)
	if to.LengthSquared() > 2.4*(l.U.LengthSquared()+l.V.LengthSquared()) ||
		to.Dot(p.Normal)+.5*(matrix.Abs(l.U.Dot(p.Normal))+matrix.Abs(l.V.Dot(p.Normal))) <= 0 {
		return s.direct(p.Position, p.Normal, vec{1, 1, 1}, l, seed), 1
	}
	l.U.ScaleAssign(.5)
	l.V.ScaleAssign(.5)
	center := l.Position
	var light vec
	for j := range 4 {
		l.Position = center.Add(l.U.Scale(scalar(j&1) - .5)).Add(l.V.Scale(scalar(j>>1) - .5))
		light.AddAssign(s.direct(p.Position, p.Normal, vec{1, 1, 1}, l, seed+uint32(j)*0x9132a4c7))
	}
	return light, 4
}
