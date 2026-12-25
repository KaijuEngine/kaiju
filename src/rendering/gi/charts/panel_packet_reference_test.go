//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"math/bits"

	"kaijuengine.com/matrix"
)

type panelPackets struct {
	ids     []int
	offsets []int
}

func (e *panelExchange) packets(parts []Placement, interleave bool) *panelPackets {
	p := &panelPackets{ids: make([]int, len(e.basis))}
	var face uint32
	i := 0
	for _, part := range parts {
		a := i
		p.offsets = append(p.offsets, a)
		face += uint32(len(part.Indices) / 3)
		for i < len(p.ids) && e.basis[i].Face < face {
			i++
		}
		for j := a; j < i; j++ {
			p.ids[j] = j
		}
		if interleave {
			// Transpose complete 8-column blocks independently per placement.
			// Keep partial end packets addressable at either object boundary.
			lo, hi := (a+7)&^7, i&^7
			for j := lo; j < hi; j++ {
				p.ids[j] = lo + (j-lo)/8 + ((j-lo)%8)*((hi-lo)/8)
			}
		}
	}
	p.offsets = append(p.offsets, i)
	return p
}

type packetChoice struct {
	id, mask int
	mass     float64
}

// Select a minimum squared error equal-weight subset. For any cardinality
// the best subset contains the largest positive coefficients. This permits
// dropping weak members without admitting a single unsupported path.
func (p *panelPackets) choose(start, end int, w []float64) packetChoice {
	var ids [8]int
	size := 0
	c := packetChoice{id: start >> 3}
	for i := start; i < end; i++ {
		v := w[p.ids[i]]
		if v <= 0 {
			continue
		}
		j := size
		for j > 0 && w[p.ids[ids[j-1]]] < v {
			ids[j] = ids[j-1]
			j--
		}
		ids[j] = i
		size++
		c.mass += v
	}
	best, part, mask := math.Inf(1), 0., 0
	for j, i := range ids[:size] {
		mask |= 1 << (i & 7)
		part += w[p.ids[i]]
		loss := (c.mass - 2*part) / float64(j+1)
		if loss < best {
			best, c.mask = loss, mask
		}
	}
	return c
}

func (p *panelPackets) read(c packetChoice, light []matrix.Vec3) contactPoint {
	var sum contactPoint
	for mask := c.mask; mask != 0; mask &= mask - 1 {
		i := p.ids[c.id*8+bits.TrailingZeros(uint(mask))]
		sum = sum.Add(cacheWorld(light[i]))
	}
	return sum.Scale(1 / float64(bits.OnesCount(uint(c.mask))))
}

// Five exponent bits, six mantissa bits, downward rounding. Reserve the
// subnormal region rather than setting an entire small contribution to one.
func packetMass(v float64) float64 {
	if v <= 0 {
		return 0
	}
	_, e := math.Frexp(v)
	step := math.Ldexp(1, max(-30, e-1)-6)
	return math.Floor(v/step) * step
}

type packetBudget struct {
	group []packetChoice
	mass  float64
	k     int
}

func (p *panelPackets) fit(weights []float64, light []matrix.Vec3, limit int) (contactPoint, int, float64, contactPoint) {
	var obj []packetBudget
	var all contactPoint
	for z, a := range p.offsets[:len(p.offsets)-1] {
		g := packetBudget{k: 1}
		for j := a; j < p.offsets[z+1]; j = (j | 7) + 1 {
			c := p.choose(j, min((j|7)+1, p.offsets[z+1]), weights)
			if c.mask == 0 {
				continue
			}
			g.group = append(g.group, c)
			g.mass += c.mass
			all = all.Add(p.read(c, light).Scale(c.mass))
		}
		if g.mass > 0 {
			obj = append(obj, g)
		}
	}
	if len(obj) > limit {
		panic("insufficient object budget")
	}
	used := len(obj)
	for used < limit {
		high, best := 0., -1
		for j, g := range obj {
			if len(g.group) <= g.k {
				continue
			}
			score := g.mass / float64(g.k*(g.k+1))
			if score > high {
				high, best = score, j
			}
		}
		if best < 0 {
			break
		}
		obj[best].k++
		used++
	}
	var rgb contactPoint
	total := 0.
	emit := func(c packetChoice, w float64) {
		mass := packetMass(w)
		total += mass
		rgb = rgb.Add(p.read(c, light).Scale(mass))
	}
	for _, g := range obj {
		if len(g.group) == g.k {
			for _, c := range g.group {
				emit(c, c.mass)
			}
			continue
		}
		// Preserve projected extent per stratum. Choose its midpoint in
		// cumulative projected measure along the original surface ordering.
		step := g.mass / float64(g.k)
		j := 0
		hi := g.group[0].mass
		for slot := range g.k {
			x := (float64(slot) + .5) * step
			for x > hi && j+1 < len(g.group) {
				j++
				hi += g.group[j].mass
			}
			emit(g.group[j], step)
		}
	}
	if total > 1+1e-8 {
		panic("gain")
	}
	return rgb, used, total, all
}
