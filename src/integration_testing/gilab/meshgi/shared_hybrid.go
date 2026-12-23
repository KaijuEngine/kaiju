package meshgi

import (
	"cmp"
	"math"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
)

// A column stores a bounded set of projected face IDs. The current ray
// tests those planes at its own transverse position. Omitted projections
// leave a conservative depth mask. A ray may use its computed layer only
// if no omitted geometry can precede it, including at the receiver.
const hybridWidth = 32
const hybridCapacity = 10

type hybridColumn struct {
	omitted uint32 // occupancy along the direction in 32 equal depth slabs
	count   uint16
	ids     [hybridCapacity]uint16
}

type hybridPlane struct {
	p, e, f, n vec
	inst, tri  int
}

type hybridProjection struct {
	u, v, d vec
	cells   [hybridWidth * hybridWidth]hybridColumn
}

type sharedHybrid struct {
	s           Solver
	lamp        Light
	revision    uint64
	origin      vec
	scale       scalar
	planes      []hybridPlane
	projections []hybridProjection
	stats       sharedStats
}

func newSharedHybrid(w *Scene, screen Screen, n int) sharedWorld {
	if n <= 0 {
		panic("empty hybrid")
	}
	b := &sharedHybrid{s: Solver{scene: w, Screen: screen}, revision: w.revision,
		origin: w.Min.Add(w.Max).Scale(.5), scale: hybridWidth / max(offset, w.Max.Subtract(w.Min).Length()),
		planes: make([]hybridPlane, 0, w.Triangles), projections: make([]hybridProjection, n)}
	// Prioritize large footprints. The triangle addresses stay in the
	// sorted plane array, so sorting cannot change the source material.
	for i, inst := range w.Instances {
		count := len(inst.Mesh.Indices)
		if count == 0 {
			count = len(inst.Mesh.Positions)
		}
		for j := range count / 3 {
			a, c, d := w.Triangle(i, j)
			e, f := c.Subtract(a), d.Subtract(a)
			b.planes = append(b.planes, hybridPlane{a, e, f, e.Cross(f), i, j})
		}
	}
	slices.SortStableFunc(b.planes, func(a, c hybridPlane) int { return cmp.Compare(c.n.LengthSquared(), a.n.LengthSquared()) })
	for j := range b.planes {
		p := &b.planes[j]
		if p.n.LengthSquared() > 0 {
			p.n = p.n.Normal()
		}
	}
	counts := make([][2]int, n)
	parallel(n, func(i int) {
		a := &b.projections[i]
		z := (float64(i) + .5) / float64(n)
		r := math.Sqrt(1 - z*z)
		sn, cs := math.Sincos(2 * math.Pi * .6180339887498949 * float64(i))
		a.d = vec{scalar(r * cs), scalar(r * sn), scalar(z)}
		a.u = vec{scalar(-sn), scalar(cs), 0}
		a.v = a.d.Cross(a.u)
		for id, p := range b.planes {
			q := p.p.Subtract(b.origin)
			// Conservative projection of the three corners in each basis.
			minU, maxU := b.extent(a.u, q, p.e, p.f)
			minV, maxV := b.extent(a.v, q, p.e, p.f)
			minD, maxD := b.extent(a.d, q, p.e, p.f)
			mask := hybridMask(minD, maxD)
			for v := minV; v <= maxV; v++ {
				for u := minU; u <= maxU; u++ {
					cell := &a.cells[v*hybridWidth+u]
					counts[i][0]++
					if cell.count >= hybridCapacity || id > math.MaxUint16 {
						cell.omitted |= mask
					} else {
						cell.ids[cell.count] = uint16(id)
						cell.count++
						counts[i][1]++
					}
				}
			}
		}
	})
	b.stats.Sites = len(b.planes)
	b.stats.Bytes = int(unsafe.Sizeof(*b)) + size(b.planes) + size(b.projections)
	for _, c := range counts {
		b.stats.Checks += c[0]
		b.stats.Links += c[1]
	}
	return b
}

func hybridCell(x scalar) int { return min(hybridWidth-1, max(0, int(x+hybridWidth*.5))) }

func (b *sharedHybrid) extent(axis, q, e, f vec) (int, int) {
	a, u, v := axis.Dot(q), axis.Dot(e), axis.Dot(f)
	return hybridCell((a+min(0, u, v))*b.scale - .0001), hybridCell((a+max(0, u, v))*b.scale + .0001)
}

func hybridMask(lo, hi int) uint32 {
	return (^uint32(0) << lo) & (^uint32(0) >> (31 - hi))
}

func (b *sharedHybrid) Stats() sharedStats { return b.stats }
func (b *sharedHybrid) Relight(l Light) {
	if b.revision != b.s.scene.revision {
		panic("stale hybrid")
	}
	b.lamp = l
}
func (b *sharedHybrid) Query(h Hit) vec            { x, _, _ := b.QueryDetail(h); return x }
func (b *sharedHybrid) QueryWork(h Hit) (vec, int) { x, rays, _ := b.QueryDetail(h); return x, rays }

func (b *sharedHybrid) QueryDetail(h Hit) (vec, int, int) {
	if b.revision != b.s.scene.revision {
		panic("stale hybrid")
	}
	p := h.Position.Add(h.Normal.Scale(offset))
	q := p.Subtract(b.origin).Scale(b.scale)
	var sum vec
	var total scalar
	var casts, shadows int
	for i := range b.projections {
		a := &b.projections[i]
		d := a.d
		cosine := h.Normal.Dot(d)
		reverse := cosine < 0
		if reverse {
			cosine = -cosine
			d = d.Scale(-1)
		}
		if cosine == 0 {
			continue
		}
		total += cosine
		hit, ok, uncertain := b.resolve(a, p, q, d, reverse)
		if uncertain {
			casts++
			hit, ok = b.s.scene.Trace(p, d, matrix.FloatMax)
		}
		if ok && !b.s.Screen.blocks(p, hit.Position) {
			shadows++
			sum.AddAssign(b.s.Direct(hit, b.lamp).Scale(cosine))
		}
	}
	if total == 0 {
		return vec{}, casts, shadows
	}
	return sum.Multiply(h.Albedo).Scale(1 / total), casts, shadows
}

func (b *sharedHybrid) resolve(a *hybridProjection, p, q, d vec, reverse bool) (Hit, bool, bool) {
	c := &a.cells[hybridCell(q.Dot(a.v))*hybridWidth+hybridCell(q.Dot(a.u))]
	z := q.Dot(a.d)
	start := hybridCell(z)
	// If an omitted face occupies the receiver's own slab, testing
	// candidates first cannot prove visibility.
	if c.omitted&(1<<start) != 0 {
		return Hit{}, false, true
	}
	id := -1
	nearest := scalar(matrix.FloatMax)
	var u, v scalar
	for _, index := range c.ids[:c.count] {
		r := &b.planes[index]
		x := d.Cross(r.f)
		det := r.e.Dot(x)
		if matrix.Abs(det) < 1e-10 {
			return Hit{}, false, true
		}
		inv := 1 / det
		t := p.Subtract(r.p)
		beta := t.Dot(x) * inv
		if beta < -1e-5 || beta > 1.00001 {
			continue
		}
		y := t.Cross(r.e)
		gamma := d.Dot(y) * inv
		if gamma < -1e-5 || beta+gamma > 1.00001 {
			continue
		}
		distance := r.f.Dot(y) * inv
		if distance < -1e-5 || distance > nearest+1e-5 {
			continue
		}
		// Hand shared edges, coincident depths and near-zero intersections
		// back to the scene's actual intersection convention.
		if distance < 1e-5 || beta < 1e-5 || gamma < 1e-5 || beta+gamma > .99999 || nearest-distance < 1e-5 {
			return Hit{}, false, true
		}
		nearest, id, u, v = distance, int(index), beta, gamma
	}
	if c.omitted != 0 {
		end := hybridWidth - 1
		if reverse {
			end = 0
		}
		if id >= 0 {
			delta := nearest*b.scale + .0001
			if reverse {
				delta = -delta
			}
			end = hybridCell(z + delta)
		}
		if c.omitted&hybridMask(min(start, end), max(start, end)) != 0 {
			return Hit{}, false, true
		}
	}
	if id < 0 {
		return Hit{}, false, false
	}
	r := &b.planes[id]
	n := r.n
	side := 1
	if n.Dot(d) > 0 {
		n = n.Scale(-1)
		side = -1
	}
	m := b.s.scene.Instances[r.inst].Mesh
	rho := m.Albedo
	if len(m.Colors) > 0 {
		i, j, k := m.vertices(r.tri)
		x := m.Colors[i]
		rho = x.Add(m.Colors[j].Subtract(x).Scale(u)).Add(m.Colors[k].Subtract(x).Scale(v))
	}
	return Hit{Instance: r.inst, Triangle: r.tri, Normal: n, Position: p.Add(d.Scale(nearest)), Side: side, Albedo: rho, U: u, V: v, T: nearest}, true, false
}
