package meshgi

import (
	"math"
	"math/bits"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Index each 16-slot ring by the side of nine planes through its launch
// point. For example, if the whole edit is above and right of the origin,
// ANDing two words eliminates all rays going down or left. Diagonal planes
// distinguish shallow from steep rays. Equality may go to either side:
// a parallel ray cannot reach a strictly separated box.
type rayPacket struct {
	positive      [9]uint16
	live, missing uint16
}
type rayIndex struct {
	packets      []rayPacket
	reuseShadows bool
}

func (g *lightGraph) initIndex(n int) {
	g.index = &rayIndex{packets: make([]rayPacket, n)}
	s := g.s
	s.stats.IndexBytes = int(unsafe.Sizeof(*g.index)) + size(g.index.packets)
	s.stats.Bytes += s.stats.IndexBytes
}

func (p *rayPacket) record(slot int, d vec) {
	bit := uint16(1) << slot
	p.live |= bit
	p.missing &^= bit
	x, y, z := d[0], d[1], d[2]
	axes := [9]scalar{x, y, z, x + y, x - y, x + z, x - z, y + z, y - z}
	for k, a := range axes {
		p.positive[k] &^= bit
		if a >= 0 {
			p.positive[k] |= bit
		}
	}
}

func (p *rayPacket) candidates(o, lo, hi vec) uint16 {
	// Bounds must cover the padded box used by overlaps. Extra margin
	// covers rounding when projecting the slab onto a diagonal plane.
	a, b := lo.Subtract(o), hi.Subtract(o)
	mask := p.live &^ p.missing
	const margin = offset * 4
	for k := range 3 {
		if a[k] > margin {
			mask &= p.positive[k]
		} else if b[k] < -margin {
			mask &^= p.positive[k]
		}
	}
	if mask == 0 {
		return 0
	}
	for k := range 3 {
		i, j := k/2, 1+(k+1)/2
		if a[i]+a[j] > margin {
			mask &= p.positive[3+2*k]
		} else if b[i]+b[j] < -margin {
			mask &^= p.positive[3+2*k]
		}
		if a[i]-b[j] > margin {
			mask &= p.positive[4+2*k]
		} else if b[i]-a[j] < -margin {
			mask &^= p.positive[4+2*k]
		}
	}
	return mask
}

// Match E25's infinite-ray policy, including missing donors and former
// hits on the moving instance. A candidate still needs the exact test.
func (g *lightGraph) recheck(i int, o vec) {
	p, idx, w := &g.nodes[i], &g.index.packets[i], g.s.scene
	set := idx.candidates(o, w.changedMin, w.changedMax) | idx.candidates(o, w.previousMin, w.previousMax)
	p.start = bits.OnesCount16(idx.live)
	p.count = bits.OnesCount16(set | idx.missing)
	invalid := idx.missing
	seed := p.key.hash()
	for set != 0 {
		j := bits.TrailingZeros16(set)
		set &= set - 1
		id := p.rays[j]
		seq := p.seq - 1 - ((p.seq - 1 - j) & (window - 1))
		if id >= 0 && g.nodes[id].Instance < 0 ||
			overlaps(o, link{slot: -1, point: direction(p.Normal, seed, uint32(seq))}, w.changedMin, w.changedMax) {
			invalid |= 1 << j
		}
	}
	idx.live &^= invalid
	idx.missing = 0
	p.invalid = bits.OnesCount16(invalid)
	for invalid != 0 {
		p.rays[bits.TrailingZeros16(invalid)] = -3
		invalid &= invalid - 1
	}
}

// A stable point source casts a single, repeatable shadow segment. A
// changed area-light sample, screen, or partially updated source instead
// follows the ordinary direct estimator.
func (g *lightGraph) shadowAffected(p *vertex) bool {
	if g.index == nil || !g.index.reuseShadows || p.age == 0 {
		return true
	}
	w := g.s.scene
	o := p.Position.Add(p.Normal.Scale(offset))
	l := link{point: g.s.lastLight.Position}
	return overlaps(o, l, w.previousMin, w.previousMax) || overlaps(o, l, w.changedMin, w.changedMax)
}

// For a stationary, fully sampled perspective camera, any primary hit
// that can change must project inside one of the two placement boxes.
// Cover their screen-space union with one conservative rectangle. A box
// crossing the eye plane or a custom basis falls back to a full refresh.
func (s *Solver) discoverEdit(c Camera) {
	w, h := s.cfg.Width, s.cfg.Height
	f := c.Target.Subtract(c.Eye).Normal()
	r := f.Cross(c.Up).Normal()
	u := r.Cross(f)
	spread := 2 * matrix.Tan(c.FovY*math.Pi/360)
	aspect := c.Aspect
	if aspect <= 0 {
		aspect = scalar(w) / scalar(h)
	}
	if c.Right != (vec{}) || !(spread > 0 && u.LengthSquared() > .99) {
		s.stats.IndexFallbacks++
		s.discover(c)
		return
	}
	x0, y0, x1, y1 := w, h, 0, 0
	world := s.scene
	for _, b := range [2]footprint{{world.previousMin, world.previousMax}, {world.changedMin, world.changedMax}} {
		for j := range 8 {
			p := b.lo
			for k := range 3 {
				if j&(1<<k) != 0 {
					p[k] = b.hi[k] + offset
				} else {
					p[k] -= offset
				}
			}
			d := p.Subtract(c.Eye)
			z := d.Dot(f)
			if z <= offset {
				s.stats.IndexFallbacks++
				s.discover(c)
				return
			}
			x := min(scalar(1), max(0, scalar(.5)+d.Dot(r)/(z*spread*aspect)))
			y := min(scalar(1), max(0, scalar(.5)-d.Dot(u)/(z*spread)))
			ix, iy := int(x*scalar(w)), int(y*scalar(h))
			x0, y0 = min(x0, ix-1), min(y0, iy-1)
			x1, y1 = max(x1, ix+2), max(y1, iy+2)
		}
	}
	x0, y0 = max(0, x0), max(0, y0)
	s.discoverRect(c, 1, 0, x0, y0, min(w, x1)-x0, min(h, y1)-y0)
}
