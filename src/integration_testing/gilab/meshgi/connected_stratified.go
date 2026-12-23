package meshgi

import (
	"kaijuengine.com/matrix"
	"math"
)

// Stratify by exposed triangle sides. A floor tiled from isolated slabs
// should not consume most of the refinement budget on hidden faces. The
// pilot follows source paths and independent cosine continuations from
// distributed interior probes. This measures projected area rather than
// source brightness. Every exposed facet on a curved sheet also receives
// an angular witness at its centroid.
type stratified struct{ *connected }

func newStratified(w *Scene, c Config) *stratified {
	g := newConnected(w, c, true)
	g.limit = 12288
	if c.Pages > 0 {
		g.limit = min(g.limit, c.Pages*cells)
	}
	g.taps = 352
	return &stratified{g}
}
func (g *stratified) Update(c Camera, l Light, s Screen) Stats {
	return g.update(l, s, func(st *Stats) { g.strata(c, st); g.buildRows(st) })
}

func (g *stratified) strata(c Camera, st *Stats) {
	island := g.islands()
	count := g.limit * 12
	rays := make([]Hit, count*3)
	parallel(count, func(i int) {
		y := 1 - 2*(scalar(i)+.5)/scalar(count)
		r := matrix.Sqrt(1 - y*y)
		a := 2 * math.Pi * unit(uint32(i)*0x9e3779b9)
		p := g.lamp.Position
		d := vec{r * matrix.Cos(a), y, r * matrix.Sin(a)}
		if i%4 != 0 {
			theta := 2 * math.Pi * unit(hash(uint32(i)^0xa1599))
			delta := c.Eye.Subtract(c.Target)
			scale := .3 + .7*unit(hash(uint32(i)^0x5681))
			p = c.Target.Add(vec{delta[0]*matrix.Cos(theta) + delta[2]*matrix.Sin(theta), delta[1], delta[2]*matrix.Cos(theta) - delta[0]*matrix.Sin(theta)}.Scale(scale))
			d = d.Add(c.Target.Subtract(p).Normal().Scale(.5)).Normal()
		}
		for j := range 3 {
			h, ok := g.w.Trace(p, d, matrix.FloatMax)
			if !ok || g.screen.blocks(p, h.Position) {
				break
			}
			rays[3*i+j] = h
			p = h.Position.Add(h.Normal.Scale(offset))
			d = direction(h.Normal, hash(uint32(i)), uint32(j))
		}
	})
	st.LightDiscovery += count / 4
	st.Discovery += count * 3 / 4
	cloud := rays[:0]
	active := make([]bool, len(island)*2)
	for i, h := range rays {
		if h.Side != 0 {
			cloud = append(cloud, h)
			k := g.sheet(h)
			active[2*island[k/2]+k%2] = true
			if i%3 < 2 {
				st.Fresh++
			}
		}
	}
	// Reserve a bounded set of area strata even for completely unseen
	// components, including the back side of disconnected chambers.
	total := scalar(0)
	for i := range g.w.Instances {
		for j := range g.start[i+1] - g.start[i] {
			a, b, d := g.w.Triangle(i, j)
			total += b.Subtract(a).Cross(d.Subtract(a)).Length()
		}
	}
	pitch := total / scalar(max(1, g.limit/24))
	rem := pitch * .5
	for i, item := range g.w.Instances {
		m := item.Mesh
		for j := range g.start[i+1] - g.start[i] {
			base := 2 * island[g.start[i]+j]
			a, b, c := g.w.Triangle(i, j)
			cross := b.Subtract(a).Cross(c.Subtract(a))
			area := cross.Length()
			if area == 0 {
				continue
			}
			rem -= area
			fallback := rem <= 0 && pitch > 0
			if fallback {
				rem += pitch * scalar(1+int(-rem/pitch))
			}
			if !(fallback || active[base] || active[base+1]) {
				continue
			}
			n := cross.Normal()
			x, y, z := m.vertices(j)
			col := m.Albedo
			if len(m.Colors) > 0 {
				col = m.Colors[x].Add(m.Colors[y]).Add(m.Colors[z]).Scale(1.0 / 3)
			}
			h := Hit{Position: a.Add(b).Add(c).Scale(1.0 / 3), Normal: n, Albedo: col, Instance: i, Triangle: j, Side: 1, U: 1.0 / 3, V: 1.0 / 3}
			if fallback || active[base] {
				cloud = append(cloud, h)
			}
			h.Normal = n.Scale(-1)
			h.Side = -1
			if fallback || active[base+1] {
				cloud = append(cloud, h)
			}
		}
	}
	g.partitionCloud(st, island, cloud)
}
