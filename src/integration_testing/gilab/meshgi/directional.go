package meshgi

import (
	"math"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
)

// directional integrates radiance in empty space. Every sample sees its
// *actual* first hit and retains the full normal, albedo and shadow endpoint.
// Six positive cosine integrals per probe encode each order independently.
// The only substitution occurs when querying an indirect field at a hit.
type directional struct {
	w                    *Scene
	revision             uint64
	lamp                 Light
	screen               Screen
	budget, taps, reuse  int
	shape                [3]int
	origin, spacing      vec
	rays                 []dirRay
	centers              []vec
	order                [depth][]dirCube
	bytes, direct, links int
}

type dirCube [6]vec

// Vertex weights apply to the incident field. They sum to one for a unit
// normal, avoiding negative lobes and preserving a constant environment.
func (c *dirCube) at(n vec) vec {
	var r vec
	for k, x := range n {
		if x == 0 {
			continue
		}
		if x < 0 {
			k += 3
		}
		r.AddAssign(c[k].Scale(x * x))
	}
	return r
}

type dirStencil struct {
	ids     [4]uint16
	weights [4]scalar
}

func (s *dirStencil) at(c []dirCube, n vec) vec {
	var r vec
	for i, x := range s.weights {
		if x == 0 {
			break
		}
		r.AddAssign(c[s.ids[i]].at(n).Scale(x))
	}
	return r
}

type dirRay struct {
	position, normal, albedo vec
	// Sign selects one lobe for each axis. Magnitude is the quadrature weight.
	weight  vec
	support dirStencil
}

func newDirectional(w *Scene, c Config, dense bool) *directional {
	budget, taps, reuse := 64, 32, 1
	if dense {
		budget, taps, reuse = 768, 96, 4
	}
	if c.Pages > 0 {
		budget = min(budget, c.Pages*cells)
	}
	return &directional{w: w, budget: budget, taps: taps, reuse: reuse}
}

// Subdivide the longest axis while respecting the hard probe budget.
// A small nonsymmetric displacement avoids sitting exactly on a centered
// divider, including the zero-thickness screen in the closure experiment.
func (g *directional) layout() {
	span := g.w.Max.Subtract(g.w.Min)
	g.shape = [3]int{1, 1, 1}
	count := 1
	for {
		axis := -1
		var widest scalar
		for k, n := range g.shape {
			if d := span[k] / scalar(n); d > widest && (count/n)*(n+1) <= g.budget {
				axis, widest = k, d
			}
		}
		if axis < 0 {
			break
		}
		count += count / g.shape[axis]
		g.shape[axis]++
	}
	for k, n := range g.shape {
		g.spacing[k] = max(span[k]/scalar(n), offset*8)
		g.origin[k] = g.w.Min[k] + g.spacing[k]*(.47+scalar(k)*.009)
	}
	g.centers = make([]vec, count)
	for i := range g.centers {
		p := g.origin
		j := i
		for k, n := range g.shape {
			p[k] += g.spacing[k] * scalar(j%n)
			j /= n
		}
		g.centers[i] = p
	}
}

// Select support only from probes on the correct side and visible from
// the surface. A straight segment is checked for every accepted probe,
// both when building the recurrence and when shading a new receiver.
// No light, camera, or validation distribution enters this selection.
func (g *directional) stencil(p, n vec, limit int) (s dirStencil, checks int) {
	var base [3]int
	for k, count := range g.shape {
		base[k] = max(0, min(count-2, int(floor((p[k]-g.origin[k])/g.spacing[k]))))
	}
	var candidates [8]uint16
	var distances [8]scalar
	num := 0
	p = p.Add(n.Scale(offset))
	for m := range 8 {
		x, y, z := base[0]+(m&1), base[1]+((m>>1)&1), base[2]+(m>>2)
		if x >= g.shape[0] || y >= g.shape[1] || z >= g.shape[2] {
			continue
		}
		id := x + g.shape[0]*(y+g.shape[1]*z)
		d := g.centers[id].Subtract(p)
		if n.Dot(d) <= 0 {
			continue
		}
		r := d.LengthSquared()
		j := num
		for j > 0 && distances[j-1] > r {
			candidates[j], distances[j] = candidates[j-1], distances[j-1]
			j--
		}
		candidates[j], distances[j] = uint16(id), r
		num++
	}
	var total scalar
	used := 0
	for i, id := range candidates[:num] {
		q := g.centers[id]
		if g.screen.blocks(p, q) {
			continue
		}
		checks++
		if g.w.Occluded(p, q.Subtract(p), 1) {
			continue
		}
		weight := 1 / max(distances[i], scalar(1e-10))
		s.ids[used], s.weights[used] = id, weight
		total += weight
		used++
		if used == limit {
			break
		}
	}
	for j := range used {
		s.weights[j] /= total
	}
	return
}

func (g *directional) build(st *Stats) {
	g.layout()
	count := len(g.centers)
	for k := range g.order {
		g.order[k] = make([]dirCube, count)
	}
	g.rays = make([]dirRay, count*g.taps)
	work := make([]Stats, count)
	parallel(count, func(i int) {
		origin := g.centers[i]
		rows := g.rays[i*g.taps : (i+1)*g.taps]
		var mass [6]scalar
		for j := range rows {
			// Equal solid angle Fibonacci spiral with a distinct azimuth per probe.
			y := 1 - 2*(scalar(j)+.5)/scalar(g.taps)
			r := matrix.Sqrt(1 - y*y)
			phi := 2 * math.Pi * unit(hash(uint32(i)^0xad6f)+uint32(j)*0x9e3779b9)
			d := vec{r * matrix.Cos(phi), y, r * matrix.Sin(phi)}
			ray := &rows[j]
			ray.weight = d
			// Integrate the entire sphere, including escapes and blocked paths,
			// when normalizing the discrete cosine kernel.
			for k, x := range d {
				if x < 0 {
					k += 3
				}
				mass[k] += matrix.Abs(x)
			}
			h, ok := g.w.Trace(origin, d, matrix.FloatMax)
			if !ok || g.screen.blocks(origin, h.Position) {
				continue
			}
			ray.position, ray.normal, ray.albedo = h.Position, h.Normal, h.Albedo
			work[i].Direct++
			s, checks := g.stencil(h.Position, h.Normal, g.reuse)
			ray.support = s
			work[i].RayChecks += checks
			if s.weights[0] == 0 {
				work[i].Unmapped++
			}
			for _, v := range s.weights {
				if v > 0 {
					work[i].Edges++
				}
			}
		}
		for j := range rows {
			for k, x := range rows[j].weight {
				lobe := k
				if x < 0 {
					lobe += 3
				}
				if mass[lobe] > 0 {
					rows[j].weight[k] /= mass[lobe]
				}
			}
		}
	})
	g.links, g.direct = 0, 0
	for _, s := range work {
		st.RayChecks += s.RayChecks
		st.Unmapped += s.Unmapped
		g.links += s.Edges
		g.direct += s.Direct
	}
	st.Fresh = len(g.rays)
	st.Rebuilt = 1
	g.bytes = int(unsafe.Sizeof(*g)) + size(g.centers) + size(g.rays)
	for k := range g.order {
		g.bytes += size(g.order[k])
	}
}

func (g *directional) Update(_ Camera, l Light, s Screen) Stats {
	start := time.Now()
	var st Stats
	if g.centers == nil || g.screen != s || g.revision != g.w.revision {
		g.revision, g.screen = g.w.revision, s
		g.build(&st)
	}
	st.Resident, st.Bytes = len(g.centers), g.bytes
	st.Pages = (st.Resident + cells - 1) / cells
	old := g.lamp
	g.lamp = l
	old.Power = l.Power
	if st.Rebuilt != 0 || old != l {
		st.DiscoverTime = time.Since(start)
		st.Active = st.Resident
		st.Direct = g.direct
		unitLamp := l
		unitLamp.Power = vec{1, 1, 1}
		solver := Solver{scene: g.w, Screen: s}
		for b := range depth {
			workers := min(len(g.centers), runtime.GOMAXPROCS(0), 16)
			var group sync.WaitGroup
			for slot := range workers {
				group.Go(func() {
					for i := slot; i < len(g.centers); i += workers {
						j := i * g.taps
						var c dirCube
						for k := j; k < j+g.taps; k++ {
							a := &g.rays[k]
							if a.normal == (vec{}) {
								continue
							}
							var v vec
							if b == 0 {
								v = solver.direct(a.position, a.normal, a.albedo, unitLamp, 1)
							} else {
								v = a.support.at(g.order[b-1], a.normal).Multiply(a.albedo)
							}
							for axis, x := range a.weight {
								if x < 0 {
									axis += 3
									x = -x
								}
								c[axis].AddAssign(v.Scale(x))
							}
						}
						g.order[b][i] = c
					}
				})
			}
			group.Wait()
			if b == 0 {
				st.TraceTime = time.Since(start) - st.DiscoverTime
			}
		}
		st.LightingTime = time.Since(start) - st.DiscoverTime - st.TraceTime
		st.TransferEdges = g.links * (depth - 1)
		st.Edges = st.TransferEdges + depth*g.direct
	}
	st.Total = time.Since(start)
	return st
}

func (g *directional) Components(h Hit) (first, tail, four vec, ok bool) {
	if g.centers == nil || g.revision != g.w.revision {
		return
	}
	s, _ := g.stencil(h.Position, h.Normal, 4)
	if s.weights[0] == 0 {
		return
	}
	response := h.Albedo.Multiply(g.lamp.Power)
	first = s.at(g.order[0], h.Normal).Multiply(response)
	for b := 1; b < depth; b++ {
		if b == depth-1 {
			four = first.Add(tail)
		}
		tail.AddAssign(s.at(g.order[b], h.Normal).Multiply(response))
	}
	return first, tail, four, true
}

func (g *directional) Lookup(h Hit) (vec, bool) {
	a, b, _, ok := g.Components(h)
	return a.Add(b), ok
}

func (g *directional) LookupFirst(h Hit) (vec, bool) {
	a, _, _, ok := g.Components(h)
	return a, ok
}
