package gilab

import (
	"time"

	"kaijuengine.com/matrix"
)

// A coarse transport operator learned from the receiver rings. Groups
// stay on one side of a single face. Only observed hits connect groups.
// Bound the dense working set even in the high-column scaling study.
const regionLimit = 128

type localizedCache struct {
	simplified  *simplifiedCache
	guided      *guidedCache
	region      []uint8
	transfer    []scalar
	regions     []lightRegion
	field, next []fluxPair
	drift       []scalar
	ready       bool
}

type lightRegion struct {
	rho     scalar
	samples int
	change  scalar
}

func (c *surfaceCache) enableLocalized(s *solution) {
	c.initRegions(s, localizedMode)
}

type regionalMode uint8

const (
	localizedMode regionalMode = iota
	guidedMode
	visibilityMode
	simplifiedMode
)

func (c *surfaceCache) initRegions(s *solution, mode regionalMode) {
	c.enableTemporal(s)
	start := time.Now()
	a := &localizedCache{}
	c.localized = a
	// Fall back to the per-receiver votes on very fragmented scenes.
	// Merging unrelated faces to fit the cap could bridge a closed wall.
	if len(s.faces) <= regionLimit {
		a.region = make([]uint8, s.count)
		for width := scalar(2); ; width *= 2 {
			n := 0
			for _, f := range s.faces {
				nx, ny := regionSize(f, width)
				n += nx * ny
			}
			if n > regionLimit {
				continue
			}
			a.regions = make([]lightRegion, n)
			a.transfer = make([]scalar, n*n)
			base := 0
			for _, f := range s.faces {
				nx, ny := regionSize(f, width)
				for i := range nx * ny {
					a.regions[base+i].rho = luminance(f.rho)
				}
				for y := range f.rows {
					for x := range f.cols {
						a.region[f.index(x, y)] = uint8(base + (y*ny/f.rows)*nx + x*nx/f.cols)
					}
				}
				base += nx * ny
			}
			break
		}
	}
	n := len(a.regions)
	if mode != guidedMode {
		a.field = make([]fluxPair, n)
		a.next = make([]fluxPair, n)
	}
	switch mode {
	case simplifiedMode:
		a.simplified = &simplifiedCache{filters: make([]regionFilter, n)}
	case visibilityMode:
		a.guided = newVisibilityCache(n, cap(c.slots))
	case guidedMode:
		a.guided = newGuidedCache(n, cap(c.slots))
	case localizedMode:
		c.temporal.confidence = make([]scalar, cap(c.slots))
		a.drift = make([]scalar, cap(c.slots))
	}
	s.buildTime += time.Since(start)
}

func regionSize(f face, width scalar) (int, int) {
	return max(1, int(matrix.Ceil(f.du*scalar(f.cols)/width-.001))), max(1, int(matrix.Ceil(f.dv*scalar(f.rows)/width-.001)))
}

func (a *localizedCache) bytes() int {
	n := storage(a.region) + storage(a.regions) + storage(a.transfer) + storage(a.drift) + storage(a.field) + storage(a.next)
	if a.guided != nil {
		n += a.guided.bytes()
	}
	if a.simplified != nil {
		n += storage(a.simplified.filters)
	}
	return n
}

// Build from permanent virtual addresses, never slot numbers. Escapes
// absorb energy, so count them in the denominator. Scene discovery
// invalidates the estimate. The exact gather still tests the shutter.
func (a *localizedCache) learn(s *solution, c *surfaceCache, count int) {
	n := len(a.regions)
	clear(a.transfer)
	for i := range a.regions {
		a.regions[i].samples = 0
	}
	for i := range count {
		t := &c.predictive.tiles[i]
		area := int(a.region[c.slots[i].id])
		m := min(16, int(t.stored))
		a.regions[area].samples += m
		for k := range m {
			id := int(t.links[(t.next-1-uint32(k))%transportWindow]) - 1
			if id >= 0 && !s.covered[id] {
				// Contiguous receivers let SSE2 advance two pairs at once.
				a.transfer[int(a.region[id])*n+area]++
			}
		}
	}
	for i := range a.regions {
		r := &a.regions[i]
		scale := r.rho / scalar(max(1, r.samples))
		for j := range n {
			a.transfer[j*n+i] *= scale
		}
	}
	a.ready = true
}

// Pair the old and current lighting under exactly the same approximate
// visibility. Their ratio predicts delayed energy even at receivers
// that have never seen the emitter directly.
func (a *localizedCache) project(s *solution, c *surfaceCache, count int) {
	n := len(a.regions)
	if n == 0 {
		return
	}
	if !a.ready {
		// A live sweep can start immediately after clearing history.
		// Wait for enough directions before freezing the operator.
		stored := 0
		for i := range count {
			stored += int(c.predictive.tiles[i].stored)
		}
		if stored < 12*count {
			if a.drift != nil {
				clear(a.drift[:count])
			}
			return
		}
		a.learn(s, c, count)
	}
	if a.guided != nil {
		a.guided.project(a, c.temporal, count)
		return
	}
	clear(a.field)
	for i := range a.regions {
		a.regions[i].samples = 0
	}
	for i := range count {
		p := &c.slots[i]
		if p.age == 0 {
			continue
		}
		j := a.region[p.id]
		a.regions[j].samples++
		a.field[j].old += luminance(p.history[0])
		a.field[j].now += luminance(p.fresh[0])
	}
	for i := range a.regions {
		r := &a.regions[i]
		inv := 1 / scalar(max(1, r.samples))
		a.field[i].old *= inv
		a.field[i].now *= inv
	}
	// Two hops suppress single-direction noise but retain local contrast.
	clear(a.next)
	transferPairs(a.next, a.field, a.transfer)
	clear(a.field)
	transferPairs(a.field, a.next, a.transfer)
	if a.simplified != nil {
		for i := range a.regions {
			a.simplified.filters[i] = correctionFilter(a.next[i], a.field[i], 0, c.temporal)
		}
		return
	}
	for i := range a.regions {
		f := a.field[i]
		// Use the brighter midpoint for rising energy. This damps
		// reappearance without slowing the extinction of a shadow.
		d := f.now - f.old
		a.regions[i].change = min(1, d/(f.old+.5*max(0, d)+.00035))
	}
	for i := range count {
		a.drift[i] = a.regions[a.region[c.slots[i].id]].change
	}
}
