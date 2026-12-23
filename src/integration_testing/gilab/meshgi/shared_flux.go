package meshgi

import (
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Each light cube texel subtends omega steradians. Its closest surface
// intercepts that beam. Keep individual lit samples for partial visibility,
// and build a power pyramid over disjoint groups of beams.
type fluxTexel struct {
	ray                        vec
	omega                      scalar
	point, normal, rho, direct vec
	depth                      scalar
}

type fluxTile struct {
	center            vec
	radius, mass      scalar
	start, end, child int
}

type fluxSample struct {
	index int
	cdf   scalar
}

type sharedFlux struct {
	w                          *Scene
	screen                     Screen
	side, levels, receiver     int
	forward, exhaustive, guard bool
	open                       bool // diagnostic only: assume receiver-to-lamp-map connections are clear
	pixels                     []fluxTexel
	tiles                      []fluxTile
	samples                    []fluxSample
	lamp                       Light
	rev                        uint64
	counts                     sharedStats
}

func fluxAxis(face int) (int, int, int, scalar) {
	z := face / 2
	return z, (z + 1) % 3, (z + 2) % 3, scalar(1 - 2*(face%2))
}

// Negative side visits every illuminated leaf with no approximation to
// inter-surface visibility beyond its raster footprint. 100+side uses
// forward triangle rasterization in place of inverse BVH rasterization.
func newSharedFlux(w *Scene, s Screen, n int) sharedWorld {
	f := &sharedFlux{w: w, screen: s, exhaustive: n < 0, forward: n > 100}
	if f.exhaustive {
		n = -n
	}
	if f.forward {
		n -= 100
	}
	if n < 2 || n > 100 || n%2 != 0 {
		panic("invalid flux layout")
	}
	f.side = n
	f.levels = 1
	for f.levels < 3 && n%(2<<f.levels) == 0 && n >= 6*(2<<f.levels) {
		f.levels++
	}
	if !f.exhaustive {
		f.receiver = 2 << (2 * f.levels)
	}
	f.pixels = make([]fluxTexel, 6*n*n)
	f.samples = make([]fluxSample, 0, len(f.pixels))
	f.tiles = make([]fluxTile, 6, 6*((4<<(2*f.levels))-1)/3)
	corner := func(i, j int) float64 {
		u, v := 2*float64(i)/float64(n)-1, 2*float64(j)/float64(n)-1
		return math.Atan2(u*v, math.Sqrt(1+u*u+v*v))
	}
	for y := range n {
		for x := range n {
			omega := scalar(corner(x, y) + corner(x+1, y+1) - corner(x+1, y) - corner(x, y+1))
			for k := range 6 {
				d, a, b, sign := fluxAxis(k)
				var ray vec
				ray[d], ray[a], ray[b] = sign, scalar(2*x+1)/scalar(n)-1, scalar(2*y+1)/scalar(n)-1
				p := &f.pixels[(k*n+y)*n+x]
				p.ray, p.omega = ray.Normal(), omega
			}
		}
	}
	return f
}

// A dyadic cube ray can land exactly where two opaque surfaces meet.
// Keep the original half-open estimator as a separate control.
func newSafeFlux(w *Scene, s Screen, n int) sharedWorld {
	f := newSharedFlux(w, s, n).(*sharedFlux)
	f.guard = true
	return f
}

func (f *sharedFlux) Stats() sharedStats {
	s := f.counts
	s.Bytes = int(unsafe.Sizeof(*f)) + size(f.pixels) + size(f.tiles) + size(f.samples)
	s.Sites = len(f.samples)
	s.Links = len(f.tiles) - 6
	return s
}

func (f *sharedFlux) Relight(l Light) {
	if l.U.Cross(l.V).LengthSquared() != 0 {
		panic("point lights only")
	}
	f.lamp = l
	f.rev = f.w.revision
	f.counts = sharedStats{}
	if f.forward {
		f.raster()
	} else {
		f.counts.Traces = len(f.pixels)
		parallel(len(f.pixels), func(i int) {
			p := &f.pixels[i]
			p.depth = 0
			if h, ok := f.w.Trace(l.Position, p.ray, matrix.FloatMax); ok {
				p.point, p.normal, p.rho, p.depth = h.Position, h.Normal, h.Albedo, h.T
			}
		})
	}
	f.samples = f.samples[:0]
	f.tiles = f.tiles[:6]
	for k := range 6 {
		f.build(k, k, 0, 0, f.side, 0)
	}
}

// A tile mass is the sum of solid angle times diffuse reflectivity.
// Choose weights independently of lamp color to preserve RGB linearity.
// Keep the CDF local to each leaf to avoid cancellation on small tiles.
func (f *sharedFlux) build(id, face, x, y, n, level int) {
	t := fluxTile{start: len(f.samples)}
	var lo, hi vec
	add := func(a, b vec) {
		if t.mass == 0 {
			lo, hi = a, b
		} else {
			lo, hi = matrix.Vec3Min(lo, a), matrix.Vec3Max(hi, b)
		}
	}
	if level < f.levels {
		t.child = len(f.tiles)
		f.tiles = append(f.tiles, fluxTile{}, fluxTile{}, fluxTile{}, fluxTile{})
		for j := range 4 {
			f.build(t.child+j, face, x+(j%2)*(n/2), y+(j/2)*(n/2), n/2, level+1)
			c := f.tiles[t.child+j]
			if c.mass > 0 {
				r := vec{c.radius, c.radius, c.radius}
				add(c.center.Subtract(r), c.center.Add(r))
				t.mass += c.mass
			}
		}
	} else {
		for row := y; row < y+n; row++ {
			for col := x; col < x+n; col++ {
				i := (face*f.side+row)*f.side + col
				p := &f.pixels[i]
				if p.depth <= 0 || f.screen.blocks(f.lamp.Position, p.point) {
					continue
				}
				// The light depth pass already established lamp visibility.
				d := f.lamp.Position.Subtract(p.point.Add(p.normal.Scale(offset)))
				a := d.Dot(p.normal)
				mass := p.omega * luminance(p.rho)
				if a <= 0 || mass <= 0 {
					continue
				}
				r2 := max(scalar(.01), d.LengthSquared())
				p.direct = f.lamp.Power.Multiply(p.rho).Scale(a / (math.Pi * r2 * matrix.Sqrt(r2)))
				f.counts.Shadows++
				add(p.point, p.point)
				t.mass += mass
				f.samples = append(f.samples, fluxSample{i, t.mass})
			}
		}
	}
	t.end = len(f.samples)
	t.center = lo.Add(hi).Scale(.5)
	t.radius = hi.Subtract(lo).Length() * .5
	f.tiles[id] = t
}

// At least four separate subfootprints per occupied cube face. Subdivide
// further if this bundle spans a wide angle at the actual receiver.
func (t fluxTile) split(p vec) bool {
	return t.child != 0 && t.radius*t.radius > .04*t.center.Subtract(p).LengthSquared()
}

func (f *sharedFlux) pick(t fluxTile, r scalar) *fluxTexel {
	for t.child != 0 {
		for j := range 4 {
			c := f.tiles[t.child+j]
			if c.mass > 0 && (r < c.mass || c.end == t.end) {
				t = c
				break
			}
			r -= c.mass
		}
	}
	a, b := t.start, t.end-1
	for a < b {
		mid := (a + b) / 2
		if f.samples[mid].cdf <= r {
			a = mid + 1
		} else {
			b = mid
		}
	}
	return &f.pixels[f.samples[a].index]
}

// Recover the same conditional proposal mass for a BSDF-sampled donor.
func (f *sharedFlux) massAt(origin, fromLight vec) scalar {
	d := 0
	for k := 1; k < 3; k++ {
		if matrix.Abs(fromLight[k]) > matrix.Abs(fromLight[d]) {
			d = k
		}
	}
	id := 2 * d
	if fromLight[d] < 0 {
		id++
	}
	a, b := fromLight[(d+1)%3], fromLight[(d+2)%3]
	t := f.tiles[id]
	scale := matrix.Abs(fromLight[d])
	for {
		j := 0
		if a >= 0 {
			j++
		}
		if b >= 0 {
			j += 2
		}
		t = f.tiles[t.child+j]
		if !t.split(origin) {
			return t.mass
		}
		scale *= .5
		a -= scalar(2*(j%2)-1) * scale
		b -= scalar(2*(j/2)-1) * scale
	}
}

// Change variables to surface area. Balance receiver cosine rays against
// one light sample per selected tile. The latter has density
// luminance(rho)*cosLight/(distanceLight^2 * tileMass).
func fluxPDF(light, point, normal vec) scalar {
	d := light.Subtract(point)
	d2 := d.LengthSquared()
	if d2 <= 0 {
		return 0
	}
	return max(0, normal.Dot(d)) / (d2 * matrix.Sqrt(d2))
}

func (f *sharedFlux) Query(h Hit) vec { v, _ := f.QueryCost(h); return v }

func (f *sharedFlux) QueryCost(h Hit) (vec, int) { return f.query(h, nil) }

// Emit only receiver-to-donor BVH tests for independent replay. This excludes
// lamp-map construction and the receiver correction's hemisphere and shadow rays.
func (f *sharedFlux) QuerySegments(h Hit, emit func(origin, delta vec, limit scalar)) vec {
	v, _ := f.query(h, emit)
	return v
}

func (f *sharedFlux) query(h Hit, emit func(origin, delta vec, limit scalar)) (vec, int) {
	if f.w.revision != f.rev {
		panic("relight after geometry change")
	}
	origin := h.Position.Add(h.Normal.Scale(offset))
	seed := areaKey(h)
	var sum vec
	checks := 0
	visit := func(p *fluxTexel, selection scalar) {
		pr := scalar(bridgePDF(origin, h.Normal, p.point, p.normal) / math.Pi)
		if pr <= 0 {
			return
		}
		pl := selection * fluxPDF(f.lamp.Position, p.point, p.normal)
		if pl <= 0 {
			return
		}
		if !f.open {
			checks++
			end := p.point.Add(p.normal.Scale(offset))
			segment := end.Subtract(origin)
			limit := scalar(1)
			if f.guard {
				// Continue a short distance beyond the offset endpoint to include
				// coplanar junctions in the visibility test. Keep half the normal
				// offset as clearance, even at normal incidence. Only reject energy.
				limit += .5 * offset / max(offset, segment.Length())
				end = origin.Add(segment.Scale(limit))
			}
			if f.screen.blocks(origin, end) {
				return
			}
			if emit != nil {
				emit(origin, segment, limit)
			}
			if f.w.Occluded(origin, segment, limit) {
				return
			}
		}
		sum.AddAssign(p.direct.Scale(pr / (pl + scalar(f.receiver)*pr)))
	}
	if f.exhaustive {
		for _, s := range f.samples {
			p := &f.pixels[s.index]
			visit(p, 1/p.omega)
		}
	} else {
		// Depth first traversal. At most 4+3*(levels-1) live entries.
		for face := range 6 {
			root := f.tiles[face]
			if root.mass == 0 {
				continue
			}
			stack := [12]int{root.child, root.child + 1, root.child + 2, root.child + 3}
			for count := 4; count > 0; {
				count--
				id := stack[count]
				t := f.tiles[id]
				if t.mass <= 0 {
					continue
				}
				if t.split(origin) {
					for j := range 4 {
						stack[count+j] = t.child + j
					}
					count += 4
					continue
				}
				p := f.pick(t, unit(hash(seed^uint32(id)))*t.mass)
				visit(p, luminance(p.rho)/t.mass)
			}
		}
		solver := Solver{scene: f.w, Screen: f.screen}
		for i := range f.receiver {
			checks++
			q, ok := f.w.Trace(origin, direction(h.Normal, seed^0xe45d4861, uint32(i)), matrix.FloatMax)
			if !ok || f.screen.blocks(origin, q.Position) {
				continue
			}
			pr := scalar(bridgePDF(origin, h.Normal, q.Position, q.Normal) / math.Pi)
			if pr <= 0 {
				continue
			}
			delta := f.lamp.Position.Subtract(q.Position.Add(q.Normal.Scale(offset)))
			if q.Normal.Dot(delta) <= 0 || f.screen.blocks(q.Position.Add(q.Normal.Scale(offset)), f.lamp.Position) {
				continue
			}
			checks++
			v := solver.Direct(q, f.lamp)
			if v == (vec{}) {
				continue
			}
			var pl scalar
			if m := f.massAt(origin, q.Position.Subtract(f.lamp.Position)); m > 0 {
				pl = luminance(q.Albedo) * fluxPDF(f.lamp.Position, q.Position, q.Normal) / m
			}
			sum.AddAssign(v.Scale(pr / (pl + scalar(f.receiver)*pr)))
		}
	}
	return h.Albedo.Multiply(sum), checks
}

// Project every triangle into its potentially overlapping cube faces.
// Compute barycentrics at pixel centers using ray-plane intersection so
// interpolation is perspective correct. A face-crossing triangle that
// straddles the lamp plane is conservatively tested over the whole face.
func (f *sharedFlux) raster() {
	for i := range f.pixels {
		f.pixels[i].depth = 0
	}
	for i, inst := range f.w.Instances {
		m := inst.Mesh
		count := len(m.Indices)
		if count == 0 {
			count = len(m.Positions)
		}
		for j := range count / 3 {
			a, b, c := f.w.Triangle(i, j)
			e1, e2 := b.Subtract(a), c.Subtract(a)
			normal := e1.Cross(e2)
			if normal.LengthSquared() == 0 {
				continue
			}
			a, b, c = a.Subtract(f.lamp.Position), b.Subtract(f.lamp.Position), c.Subtract(f.lamp.Position)
			// Cramer's rule. The numerator of t and the two barycentric
			// dual bases are constant over the rasterized triangle.
			numerator := a.Dot(normal)
			if numerator == 0 {
				continue
			}
			u, v := e2.Cross(a), a.Cross(e1)
			n := normal.Normal()
			if numerator > 0 {
				n = n.Scale(-1)
			}
			for k := range 6 {
				d, x, y, s := fluxAxis(k)
				da, db, dc := a[d]*s, b[d]*s, c[d]*s
				if max(da, db, dc) <= 0 {
					continue
				}
				outside := func(axis int) bool {
					return max(da+a[axis], db+b[axis], dc+c[axis]) < 0 || max(da-a[axis], db-b[axis], dc-c[axis]) < 0
				}
				if outside(x) || outside(y) {
					continue
				}
				bounds := func(axis int) (int, int) {
					if min(da, db, dc) <= 0 {
						return 0, f.side - 1
					}
					p, q, r := a[axis]/da, b[axis]/db, c[axis]/dc
					scale := scalar(f.side) * .5
					return max(0, int((min(p, q, r)+1)*scale)), min(f.side-1, int((max(p, q, r)+1)*scale))
				}
				x0, x1 := bounds(x)
				y0, y1 := bounds(y)
				for row := y0; row <= y1; row++ {
					for col := x0; col <= x1; col++ {
						f.counts.Checks++
						p := &f.pixels[(k*f.side+row)*f.side+col]
						det := normal.Dot(p.ray)
						if det == 0 {
							continue
						}
						depth := numerator / det
						if depth <= 0 || p.depth > 0 && p.depth <= depth {
							continue
						}
						h, g := u.Dot(p.ray)/det, v.Dot(p.ray)/det
						if h < 0 || g < 0 || h+g > 1 {
							continue
						}
						p.point = f.lamp.Position.Add(p.ray.Scale(depth))
						p.depth, p.normal, p.rho = depth, n, m.Albedo
						if len(m.Colors) > 0 {
							a, b, c := m.vertices(j)
							p.rho = m.Colors[a].Scale(1 - h - g).Add(m.Colors[b].Scale(h)).Add(m.Colors[c].Scale(g))
						}
					}
				}
			}
		}
	}
}
