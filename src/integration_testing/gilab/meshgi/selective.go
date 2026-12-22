package meshgi

import (
	"unsafe"

	"kaijuengine.com/matrix"
)

// The envelope covers all measured segments in a link, including hits
// away from the donor's representative point. A crossing can evict more
// than needed. A clear envelope certifies every segment in the bundle.
type footprint struct{ lo, hi vec }
type selection struct {
	paths []footprint
	rows  []selectionRow
	free  []uint16
	next  []uint16
	jobs  []int
}
type selectionRow struct {
	scale   scalar
	head    uint16
	history [2]vec
}

func (d *differentialField) initSelection(s *Solver) {
	n := cap(d.bins)
	a := &selection{next: make([]uint16, len(s.graph.nodes)), jobs: make([]int, 0, len(s.graph.nodes)), paths: make([]footprint, cap(d.links)), rows: make([]selectionRow, n), free: make([]uint16, 0, n)}
	d.selective = a
	s.stats.Bytes += int(unsafe.Sizeof(*a)) + size(a.paths) + size(a.rows) + size(a.free) + size(a.next) + size(a.jobs)
}

func (f footprint) touches(lo, hi vec) bool {
	for k := range 3 {
		if f.hi[k]+offset < lo[k] || f.lo[k]-offset > hi[k] {
			return false
		}
	}
	return true
}

// A single observed refit has a reliable changed instance. Missed edits
// and source reseeding take the ordinary full-reset path in prepare.
func (d *differentialField) repair(s *Solver) {
	a, w := d.selective, s.scene
	clear(d.heads)
	a.free = a.free[:0]
	for i := range d.bins {
		b := &d.bins[i]
		a.rows[i] = selectionRow{scale: 1}
		if b.key.instance < 0 || int(b.key.instance) == w.changed {
			*b = transportBin{key: address{instance: -1}}
			a.free = append(a.free, uint16(i))
			continue
		}
		h := b.key.hash() % uint32(len(d.heads))
		b.first, b.next = 0, d.heads[h]
		d.heads[h] = uint16(i + 1)
	}
	// Compact survivors before new measurements can reuse a slot.
	n := 0
	for i, e := range d.links {
		r := &d.bins[e.receiver]
		if r.key.instance < 0 || d.bins[e.source].key.instance < 0 ||
			a.paths[i].touches(w.changedMin, w.changedMax) || a.paths[i].touches(w.previousMin, w.previousMax) {
			// Reopen a frozen receiver without changing the normalized mass
			// of any surviving source. Removed rays initially count as black.
			if r.launches > 128 {
				a.rows[e.receiver].scale = 128 / scalar(r.launches)
				r.launches = 128
			}
			continue
		}
		d.links[n], a.paths[n] = e, a.paths[i]
		n++
	}
	s.stats.InvalidatedLinks = len(d.links) - n
	s.stats.RetainedLinks = n
	d.links = d.links[:n]
	clear(d.index)
	for i := range d.links {
		e := &d.links[i]
		if f := a.rows[e.receiver].scale; f != 1 {
			e.sum.ScaleAssign(f)
		}
		h := int(hash(uint32(e.source)<<16|uint32(e.receiver)) % uint32(len(d.index)))
		for d.index[h] != 0 {
			h++
			if h == len(d.index) {
				h = 0
			}
		}
		d.index[h] = uint16(i + 1)
		e.next = d.bins[e.source].first
		d.bins[e.source].first = uint16(i + 1)
	}
}

// Capture exact path extents while the batch still holds the true hit.
// Only fresh samples teach the operator. Escapes stay in the denominator.
func (d *differentialField) learn(g *lightGraph, p *vertex) {
	if p.group < 0 || p.fresh == 0 {
		return
	}
	r := &d.bins[p.group]
	if r.launches >= 8192 {
		return
	}
	r.launches += p.fresh
	for i := range p.fresh {
		f := &g.travel[p.start-g.offset+i]
		if f.to < 0 {
			continue
		}
		q := &g.nodes[f.to]
		if q.age == 0 || q.group < 0 {
			continue
		}
		n := len(d.links)
		j := d.deposit(q.group, p.group, unpackMaterial(packMaterial(f.color)))
		if j < 0 {
			continue
		}
		a := &d.selective.paths[j]
		lo, hi := matrix.Vec3Min(p.Position, f.point), matrix.Vec3Max(p.Position, f.point)
		if j == n {
			*a = footprint{lo, hi}
		} else {
			a.lo = matrix.Vec3Min(a.lo, lo)
			a.hi = matrix.Vec3Max(a.hi, hi)
		}
	}
}

func significant(v vec, t scalar) bool {
	return matrix.Abs(v[0]) > t || matrix.Abs(v[1]) > t || matrix.Abs(v[2]) > t
}

// Traverse only the outgoing lists of sources with material changes.
// A moving shutter can change transport even for a stationary source,
// so all previously lit columns remain candidates in that case.
func (d *differentialField) scatter(s *Solver) {
	shutter := s.lastScreen != s.Screen
	for k := range 2 {
		threshold := scalar(.00002)
		if k == 1 {
			threshold = .0003
		}
		for i := range d.bins {
			b := &d.bins[i]
			if b.first == 0 {
				continue
			}
			if !significant(b.delta[k], threshold) && !(shutter && b.old[k] != (vec{})) {
				s.stats.Pruned++
				continue
			}
			for j := b.first; j != 0; {
				e := &d.links[j-1]
				s.stats.ScannedLinks++
				d.send(s, e, b, k)
				j = e.next
			}
		}
	}
}
