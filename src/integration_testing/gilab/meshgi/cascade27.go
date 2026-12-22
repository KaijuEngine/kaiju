package meshgi

import (
	"time"
	"unsafe"
)

// Use a detailed field as a stationary anchor. During motion the sparse
// operator carries changes to its receivers. Precompute the prolongation
// map once, so a displayed hit doesn't need three spatial searches.
type cascade27 struct {
	fast            *sparse27
	detail          *hybrid27
	mapping         []uint16
	reference, base []vec
	bytes           int
	moving          bool
}

func newCascade27(w *Scene, cfg Config) *cascade27 {
	fine := hybridVariant27(w, cfg, "fine").(*hybrid27)
	fine.full = true
	return &cascade27{fast: newSparse27(w, cfg).(*sparse27), detail: fine}
}

func (d *cascade27) Update(c Camera, l Light, screen Screen) Stats {
	start := time.Now()
	prev := d.fast.light
	prev.Power = l.Power
	r := d.fast.Update(c, l, screen)
	g := d.detail
	shift := prev.Position.Subtract(l.Position).LengthSquared()
	moved := shift > 0
	prev.Position = l.Position
	refresh := r.Rebuilt != 0 || prev != l || shift > .04 || (d.moving && !moved) || l.U != (vec{}) && moved
	if refresh {
		if r.Rebuilt != 0 {
			g.nodes = nil
		}
		t := g.Update(c, l, screen)
		r.Fresh += t.Fresh
		r.Unmapped += t.Unmapped
		r.Discovery += t.Discovery
		r.LightDiscovery += t.LightDiscovery
		r.Active += t.Active
		r.Edges += t.Edges
		r.Direct += t.Direct
		r.Corrected += t.Corrected
		if t.Rebuilt != 0 {
			r.Rebuilt = 1
			d.mapping = make([]uint16, len(g.nodes))
			parallel(len(g.nodes)-1, func(j int) {
				p := g.nodes[j+1]
				h := Hit{Position: p.pos, Normal: p.normal, Instance: p.instance}
				id, _, _ := d.fast.query(h, false)
				if id != 0 && !screen.blocks(p.pos, d.fast.patches[id].pos) {
					q := d.fast.patches[id]
					a := p.pos.Add(p.normal.Scale(offset))
					b := q.pos.Add(q.normal.Scale(offset))
					if !g.w.Occluded(a, b.Subtract(a), .99999) {
						d.mapping[j+1] = id
					}
				}
			})
			r.Discovery += len(g.nodes) - 1 // upper bound on prolongation checks
			d.reference = make([]vec, len(g.field))
			d.base = make([]vec, len(d.fast.incident))
			d.bytes = t.Bytes + size(d.mapping) + size(d.reference) + size(d.base) + int(unsafe.Sizeof(*d))
		}
		if t.Active != 0 {
			copy(d.reference, g.field)
		} else {
			copy(g.field, d.reference)
		}
		d.moving = false
	}
	g.lamp.Power = l.Power
	if !refresh && moved {
		d.moving = true
		// A nonnegative ratio damped by anchor brightness limits amplification
		// near vanishing denominators. Missing coarse donors keep their anchor.
		parallel(len(d.mapping)-1, func(j int) {
			i := j + 1
			k := d.mapping[i]
			v := d.reference[i]
			for b := range 3 {
				old := d.base[k][b]
				gain := max(old, v[b])
				if gain > 0 {
					v[b] *= max(0, 1+(d.fast.incident[k][b]-old)/gain)
				}
			}
			g.field[i] = v
		})
		r.Edges += len(d.mapping) - 1
		r.Active += len(d.mapping) - 1
	} else if refresh || r.Active != 0 {
		copy(d.base, d.fast.incident)
	}
	r.Bytes += d.bytes
	r.Resident += len(g.nodes) - 1
	r.Total = time.Since(start)
	return r
}

func (d *cascade27) Lookup(h Hit) (vec, bool) {
	if v, ok := d.detail.Lookup(h); ok {
		return v, true
	}
	return d.fast.Lookup(h)
}
