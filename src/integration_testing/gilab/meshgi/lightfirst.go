package meshgi

import (
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Light tracing onto a piecewise-linear surface basis. Each emitted packet
// splits between three corners of its hit microtriangle. The basis integral
// (area) converts deposited flux to radiance. Receiver rows integrate these
// basis functions once by stochastic barycentric rounding. A zero row entry
// is black. No escaped or occluded energy is reassigned to other nodes.
type lightFirst struct {
	lift       scalar
	normals    []vec
	w          *Scene
	screen     Screen
	taps       int
	offsets    []int
	triangles  []lightTriangle
	ids        []uint16
	nodes      []lightNode
	value      []vec
	rows       []uint16
	directions []vec
	deposits   []lightDeposit
}

type lightTriangle struct {
	base uint32
	n    uint16
}
type lightNode struct {
	anchor vec
	area   scalar
}
type lightDeposit struct {
	ids     [3]uint16
	weights vec
	flux    vec
	checks  int
}

func newLightFirst(w *Scene, sites []Hit, screen Screen, spacing scalar, quality bool, st *Stats) firstLayer {
	return buildLightFirst(w, sites, screen, spacing, quality, false, st)
}
func buildLightFirst(w *Scene, sites []Hit, screen Screen, spacing scalar, quality, lifted bool, st *Stats) firstLayer {
	count, taps := 640, 96
	if quality {
		count, taps = 6144, 640
	}
	// Keep chart precision independent of camera placement and tessellation.
	extent := w.Max.Subtract(w.Min).Length()
	pitch := max(2*spacing, extent/19)
	if quality {
		pitch = max(spacing, extent/38)
	}
	g := &lightFirst{w: w, screen: screen, taps: taps}
	if lifted {
		g.lift = spacing * .2
		g.normals = make([]vec, 1)
	}
	g.chart(max(.001, pitch), max(.001, extent/92), st)
	g.rows = make([]uint16, len(sites)*taps)
	checks := make([]int, len(sites))
	parallel(len(sites), func(i int) {
		s := sites[i]
		a := s.Position.Add(s.Normal.Scale(offset))
		seed := hash(uint32(i) + 8917)
		for j := range taps {
			d := direction(s.Normal, seed, uint32(j))
			h, ok := w.Trace(a, d, matrix.FloatMax)
			if !ok || screen.blocks(a, h.Position) {
				continue
			}
			ids, b := g.basis(h)
			u := unit(hash(seed + uint32(j)*0x9e3779b9))
			id := ids[0]
			if u >= b[0] {
				id = ids[1]
				if u >= b[0]+b[1] {
					id = ids[2]
				}
			}
			if id != 0 {
				checks[i]++
				if g.connected(h, id) {
					g.rows[i*taps+j] = id
				}
			}
		}
	})
	for _, n := range checks {
		st.Discovery += n
	}
	st.Fresh += len(g.rows)
	g.value = make([]vec, len(g.nodes))
	g.directions = make([]vec, count)
	g.deposits = make([]lightDeposit, count)
	for j := range count {
		y := 1 - 2*(scalar(j)+.5)/scalar(count)
		r := matrix.Sqrt(1 - y*y)
		angle := unit(uint32(j)*0x9e3779b9) * (2 * math.Pi)
		g.directions[j] = vec{r * matrix.Cos(angle), y, r * matrix.Sin(angle)}
	}
	return g
}

// A regular triangular lattice has (n+1)(n+2)/2 knots per side.
// A corner belongs to one microtriangle, boundary knots to three,
// and interior knots to six. The linear hat has 1/3 of each one's area.
// Weld spatially close knots only in a common oriented surface chart.
func (g *lightFirst) chart(pitch, minBin scalar, st *Stats) {
	g.offsets = make([]int, len(g.w.Instances))
	g.triangles = make([]lightTriangle, g.w.Triangles)
	g.nodes = make([]lightNode, 1)
	byKey := make(map[address]uint16)
	inv := 1 / max(minBin, pitch*.2)
	base := 0
	for inst, v := range g.w.Instances {
		g.offsets[inst] = base
		nt := len(v.Mesh.Indices) / 3
		if nt == 0 {
			nt = len(v.Mesh.Positions) / 3
		}
		for t := range nt {
			a, b, c := g.w.Triangle(inst, t)
			e, f := b.Subtract(a), c.Subtract(a)
			cross := e.Cross(f)
			area := cross.Length() * .5
			if !(area > 0) {
				continue
			}
			n := min(256, 1+int(matrix.Sqrt(area*2)/pitch))
			g.triangles[base+t] = lightTriangle{uint32(len(g.ids)), uint16(n)}
			weight := area / scalar(3*n*n)
			center := a.Add(e.Add(f).Scale(1. / 3))
			normal := cross.Normal()
			for side := range 2 {
				if side == 1 {
					normal = normal.Scale(-1)
				}
				face := int32(0)
				for _, x := range normal {
					face = face*16 + floor(x*4+4.5)
				}
				for j := 0; j <= n; j++ {
					for i := 0; i <= n-j; i++ {
						mass := weight * 6
						if j == 0 || i == 0 || i+j == n {
							mass = weight * 3
						}
						if i == n || j == n || i+j == 0 {
							mass = weight
						}
						p := a.Add(e.Scale(scalar(i) / scalar(n))).Add(f.Scale(scalar(j) / scalar(n)))
						key := address{u: floor(p[0]*inv + .5), v: floor(p[1]*inv + .5), z: floor(p[2]*inv + .5), instance: int32(inst), face: face}
						id := byKey[key]
						if id == 0 && len(g.nodes) < 65536 {
							id = uint16(len(g.nodes))
							byKey[key] = id
							// Shift slightly into the face to avoid endpoints on perpendicular walls.
							anchor := p.Add(center.Subtract(p).Scale(.001)).Add(normal.Scale(offset))
							g.nodes = append(g.nodes, lightNode{anchor: anchor})
							if g.lift > 0 {
								g.normals = append(g.normals, normal)
							}
						}
						if id != 0 {
							g.nodes[id].area += mass
						} else {
							st.Dropped++
						}
						g.ids = append(g.ids, id)
					}
				}
			}
		}
		base += nt
	}
}

func (g *lightFirst) basis(h Hit) ([3]uint16, vec) {
	tri := g.triangles[g.offsets[h.Instance]+h.Triangle]
	n := int(tri.n)
	if n == 0 {
		return [3]uint16{}, vec{}
	}
	base := int(tri.base)
	if h.Side < 0 {
		base += (n + 1) * (n + 2) / 2
	}
	u := min(scalar(n), max(0, h.U*scalar(n)))
	v := min(scalar(n)-u, max(0, h.V*scalar(n)))
	i := min(n-1, int(u))
	j := min(n-i-1, int(v))
	x, y := u-scalar(i), v-scalar(j)
	a := base + j*(n+1) - j*(j-1)/2 + i
	b := a + n + 1 - j
	if x+y > 1 && i+j < n-1 {
		return [3]uint16{g.ids[b+1], g.ids[b], g.ids[a+1]}, vec{x + y - 1, 1 - x, 1 - y}
	}
	return [3]uint16{g.ids[a], g.ids[a+1], g.ids[b]}, vec{max(0, 1-x-y), x, y}
}

// Check both ends of the basis support. A wall may intersect the interior
// of a chart even when both of its sampled paths are themselves visible.
func (g *lightFirst) connected(h Hit, id uint16) bool {
	a := h.Position.Add(h.Normal.Scale(offset))
	b := g.nodes[id].anchor
	if g.lift > 0 {
		if g.screen.blocks(a, b) {
			return false
		}
		// Do not let the chord through a convex tessellation suppress a
		// physically visible connection. Never redistribute failed weights.
		rise := min(g.lift, a.Subtract(b).Length()*.25)
		a = a.Add(h.Normal.Scale(rise))
		b = b.Add(g.normals[id].Scale(rise))
	}
	return !g.screen.blocks(a, b) && !g.w.Occluded(a, b.Subtract(a), .99999)
}

func (g *lightFirst) Evaluate(l Light, dst []vec, st *Stats) {
	clear(g.value)
	scale := scalar(4) / scalar(len(g.directions))
	area := l.U.Cross(l.V).Length()
	parallel(len(g.directions), func(i int) {
		d := g.directions[i]
		start := l.Position
		factor := scale
		if area > 0 {
			start = start.Add(l.U.Scale(unit(hash(uint32(i))) - .5)).Add(l.V.Scale(unit(hash(uint32(i)+953)) - .5))
			cos := max(0, l.Normal.Dot(d))
			factor *= cos * area
			if l.Spot {
				factor *= min(1, max(0, (cos-.96)*40))
			}
		}
		p := &g.deposits[i]
		*p = lightDeposit{}
		h, ok := g.w.Trace(start, d, matrix.FloatMax)
		if !ok || g.screen.blocks(start, h.Position) {
			return
		}
		p.ids, p.weights = g.basis(h)
		// Uniform direction PDF contributes 4*pi, Lambertian scattering 1/pi.
		// Match the point source's minimum squared distance attenuation.
		if h.T < .1 {
			factor *= h.T * h.T * h.T * 1000
		}
		p.flux = h.Albedo.Multiply(l.Power).Scale(factor)
		for k, id := range p.ids {
			if id != 0 {
				p.checks++
				if !g.connected(h, id) {
					p.ids[k] = 0
				}
			}
		}
	})
	st.LightDiscovery += len(g.directions)
	// Stable reduction independent of worker scheduling.
	for i := range g.deposits {
		p := &g.deposits[i]
		st.Discovery += p.checks
		for k, id := range p.ids {
			if id != 0 {
				g.value[id].AddAssign(p.flux.Scale(p.weights[k] / g.nodes[id].area))
			}
		}
	}
	parallel(len(dst), func(i int) {
		var v vec
		for _, id := range g.rows[i*g.taps : (i+1)*g.taps] {
			v.AddAssign(g.value[id])
		}
		dst[i] = v.Scale(1 / scalar(g.taps))
	})
	st.Edges += len(g.rows)
}

func (g *lightFirst) Bytes() int {
	return int(unsafe.Sizeof(*g)) + size(g.offsets) + size(g.triangles) + size(g.ids) + size(g.nodes) + size(g.value) + size(g.rows) + size(g.directions) + size(g.deposits) + size(g.normals)
}
