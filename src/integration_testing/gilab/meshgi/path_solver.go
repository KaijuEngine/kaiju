package meshgi

import (
	"kaijuengine.com/matrix"
	"time"
	"unsafe"
)

func newPathKernel(name string, w *Scene) pathKernel {
	switch name {
	case "solo", "solohq":
		samples := 1
		if name == "solohq" {
			samples = 16
		}
		return &soloPaths{w: w, samples: samples}
	case "swap", "swaphq":
		return newReconnect(w, name == "swaphq")
	case "bridge", "bridgehq":
		return newBridge(w, name == "bridgehq")
	case "knot", "knothq":
		return newKnot(w, name == "knothq")
	}
	panic("unknown path kernel " + name)
}

// Cache exact traced vertices, without reconnecting or snapping any donor.
// Unit receiver albedo gives an incoming estimate for spatial interpolation.
type soloVertex struct{ p, n, rho vec }
type soloPaths struct {
	w        *Scene
	samples  int
	screen   Screen
	hits     []Hit
	vertices []soloVertex
	fresh    []int
	direct   int
}

func (s *soloPaths) Build(hits []Hit, screen Screen) Stats {
	s.hits, s.screen = hits, screen
	s.vertices = make([]soloVertex, len(hits)*s.samples*depth)
	s.fresh = make([]int, len(hits))
	parallel(len(hits), func(i int) {
		for j := range s.samples {
			h := hits[i]
			for k := range depth {
				p := h.Position.Add(h.Normal.Scale(offset))
				s.fresh[i]++
				next, ok := s.w.Trace(p, pairedDirection(h.Normal, i, j, k), matrix.FloatMax)
				if !ok || screen.blocks(p, next.Position) {
					break
				}
				s.vertices[(i*s.samples+j)*depth+k] = soloVertex{next.Position, next.Normal, next.Albedo}
				h = next
			}
		}
	})
	st := Stats{Bytes: int(unsafe.Sizeof(*s)) + size(s.vertices) + size(s.fresh)}
	for _, n := range s.fresh {
		st.Fresh += n
	}
	s.direct = 0
	for i := range s.vertices {
		if s.vertices[i].n != (vec{}) {
			s.direct++
		}
	}
	return st
}
func (s *soloPaths) Relight(l Light, out []pathValue) Stats {
	eval := Solver{scene: s.w, Screen: s.screen}
	parallel(len(out), func(i int) {
		var v pathValue
		for j := range s.samples {
			weight := s.hits[i].Albedo.Scale(1 / scalar(s.samples))
			for k := range depth {
				x := &s.vertices[(i*s.samples+j)*depth+k]
				if x.n == (vec{}) {
					break
				}
				y := weight.Multiply(eval.direct(x.p, x.n, x.rho, l, 1))
				if k == 0 {
					v.first.AddAssign(y)
				} else {
					v.tail.AddAssign(y)
				}
				if k < 4 {
					v.four.AddAssign(y)
				}
				weight.MultiplyAssign(x.rho)
			}
		}
		out[i] = v
	})
	return Stats{Direct: s.direct, Edges: s.direct}
}

const pathWidth, pathHeight, pathHidden = 28, 16, 96

type pathSolver struct {
	w                    *Scene
	kernel               pathKernel
	revision             uint64
	camera               Camera
	light                Light
	screen               Screen
	view                 []Hit
	hidden               []Hit
	hits                 []Hit
	values               []pathValue
	slots                [pathWidth * pathHeight]int
	bytes, visible       int
	lastBuild, lastLight Stats
}

func newPathSolver(w *Scene, name string) *pathSolver {
	return &pathSolver{w: w, kernel: newPathKernel(name, w)}
}

// Pin a camera-independent pool. Each batch cycles through placements,
// taking both sides of a triangle. It is independent of light and probes.
// Every visible path may also travel to geometry absent from this pool.
func (p *pathSolver) seed() {
	p.hidden = make([]Hit, 0, pathHidden)
	for j := range pathHidden / 2 {
		i := j % len(p.w.Instances)
		m := p.w.Instances[i].Mesh
		n := len(m.Indices)
		if n == 0 {
			n = len(m.Positions)
		}
		if n < 3 {
			continue
		}
		index := int(hash(uint32(j)+0x7d35) % uint32(n/3))
		a, b, c := p.w.Triangle(i, index)
		normal := b.Subtract(a).Cross(c.Subtract(a))
		if normal.LengthSquared() == 0 {
			continue
		}
		h := Hit{Instance: i, Triangle: index, Position: a.Add(b).Add(c).Scale(1.0 / 3), Normal: normal.Normal(), Albedo: vec{1, 1, 1}, U: 1.0 / 3, V: 1.0 / 3, Side: 1}
		p.hidden = append(p.hidden, h)
		h.Normal, h.Side = h.Normal.Scale(-1), -1
		p.hidden = append(p.hidden, h)
	}
}
func (p *pathSolver) Update(c Camera, l Light, s Screen) Stats {
	start := time.Now()
	var st Stats
	rebuild := p.view == nil || p.revision != p.w.revision || p.screen != s || p.camera != c
	if rebuild {
		if p.view == nil || p.revision != p.w.revision {
			p.seed()
		}
		if p.view == nil {
			p.view = make([]Hit, len(p.slots))
			p.hits = make([]Hit, 0, len(p.slots)+pathHidden)
			p.values = make([]pathValue, cap(p.hits))
		}
		q := Solver{scene: p.w, cfg: Config{Width: pathWidth, Height: pathHeight}, view: p.view}
		q.discover(c)
		p.hits = append(p.hits[:0], p.hidden...)
		for i, h := range p.view {
			p.slots[i] = -1
			if h.Instance < 0 {
				continue
			}
			p.slots[i] = len(p.hits)
			h.Albedo = vec{1, 1, 1}
			p.hits = append(p.hits, h)
		}
		p.visible = len(p.hits) - len(p.hidden)
		p.revision, p.camera, p.screen = p.w.revision, c, s
		discovery := time.Since(start)
		st = p.kernel.Build(p.hits, s)
		st.Discovery += len(p.view)
		st.CameraChecks += len(p.view)
		st.Rebuilt++
		st.DiscoverTime = discovery
		st.TraceTime = time.Since(start) - discovery
		p.bytes = int(unsafe.Sizeof(*p)) + size(p.view) + size(p.hidden) + size(p.hits) + size(p.values) + st.Bytes
		p.lastBuild = st
	}
	if rebuild || l != p.light {
		p.light = l
		before := time.Now()
		x := p.kernel.Relight(l, p.values[:len(p.hits)])
		p.lastLight = x
		st.Fresh += x.Fresh
		st.Direct += x.Direct
		st.RayChecks += x.RayChecks
		st.Edges += x.Edges
		st.Unmapped += x.Unmapped
		st.LightDiscovery += x.LightDiscovery
		st.Rebuilt += x.Rebuilt
		st.Active = len(p.hits)
		st.LightingTime = time.Since(before)
	}
	st.Visible = p.visible
	st.Resident = len(p.hits)
	st.Bytes = p.bytes
	st.Pages = (len(p.hits) + cells - 1) / cells
	st.Total = time.Since(start)
	return st
}

// Up to four compatible nearby samples in world space. Check visibility
// to the receiver separately from all light path visibility. A missing
// stencil remains black. The phone shader has a separate screen stencil.
func (p *pathSolver) sample(h Hit) (pathValue, bool, int) {
	if p.view == nil || p.w.revision != p.revision || h.Instance < 0 {
		return pathValue{}, false, 0
	}
	var best [4]int
	var costs [4]scalar
	count := 0
	for i := range p.hits {
		q := &p.hits[i]
		if h.Instance != q.Instance {
			continue
		}
		dot := h.Normal.Dot(q.Normal)
		if dot < .68 {
			continue
		}
		d := h.Position.Subtract(q.Position)
		cost := d.LengthSquared() + 4*matrix.Abs(d.Dot(h.Normal)) + .5*(1-dot)
		if count == 4 && cost >= costs[3] {
			continue
		}
		k := min(3, count)
		for k > 0 && cost < costs[k-1] {
			costs[k], best[k] = costs[k-1], best[k-1]
			k--
		}
		costs[k], best[k] = cost, i
		count = min(4, count+1)
	}
	a := h.Position.Add(h.Normal.Scale(offset))
	var out pathValue
	var sum scalar
	checks := 0
	for j, i := range best[:count] {
		q := &p.hits[i]
		b := q.Position.Add(q.Normal.Scale(offset))
		if p.screen.blocks(a, b) {
			continue
		}
		d := b.Subtract(a)
		if d.LengthSquared() > offset*offset {
			checks++
			if p.w.Occluded(a, d, .99999) {
				continue
			}
		}
		weight := 1 / (.015 + max(0, costs[j]))
		v := &p.values[i]
		out.first.AddAssign(v.first.Scale(weight))
		out.tail.AddAssign(v.tail.Scale(weight))
		out.four.AddAssign(v.four.Scale(weight))
		sum += weight
	}
	if sum == 0 {
		return pathValue{}, false, checks
	}
	scale := h.Albedo.Scale(1 / sum)
	return pathValue{out.first.Multiply(scale), out.tail.Multiply(scale), out.four.Multiply(scale)}, true, checks
}
func (p *pathSolver) Components(h Hit) (vec, vec, vec, bool) {
	v, ok, _ := p.sample(h)
	return v.first, v.tail, v.four, ok
}
func (p *pathSolver) Lookup(h Hit) (vec, bool) {
	v, ok, _ := p.sample(h)
	return v.first.Add(v.tail), ok
}
func (p *pathSolver) LookupFirst(h Hit) (vec, bool) {
	v, ok, _ := p.sample(h)
	return v.first, ok
}
