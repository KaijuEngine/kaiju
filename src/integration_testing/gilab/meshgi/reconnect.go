package meshgi

import (
	"cmp"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
)

// The independent control traces exactly these paths in the original hit
// order. Stratify sample number, independently rotate at each origin.
func pairedDirection(n vec, site, sample, bounce int) vec {
	id := uint32(site) ^ 0xd1b54a35
	if bounce == 0 {
		return direction(n, id, uint32(sample))
	}
	return direction(n, hash(id^hash(uint32(sample)))^uint32(bounce)*0x9e3779b9, 0)
}

// Exchange whole suffixes between actual receivers. An ordinary balance
// mixture is unbiased, but its random row sums can exceed the Lambertian
// bound. Here each possible exchange is a reversible Metropolis move. We
// integrate the choice and acceptance of one partner instead of drawing it.
// No history, clustering of the donors or tail approximation is required.
const exchangeWidth = 16

type exchangeSite struct {
	index, start, end int
	origin, normal    vec
}

type exchangeVertex struct {
	position, normal, throughput vec
}

type exchangePath struct {
	vertices                       [depth]exchangeVertex
	count, fresh, checks, rejected int
	weights                        [exchangeWidth]scalar
	value                          pathValue
}

type reconnect struct {
	scene         *Scene
	screen        Screen
	revision      uint64
	samples       int
	hits          []Hit // borrowed from common driver
	sites         []exchangeSite
	paths         []exchangePath
	direct, edges int
}

func newReconnect(w *Scene, dense bool) pathKernel {
	k := &reconnect{scene: w, samples: 1}
	if dense {
		k.samples = 16
	}
	return k
}

func (k *reconnect) bytes() int {
	return int(unsafe.Sizeof(*k)) + size(k.sites) + size(k.paths)
}

// Select possible partners before tracing any paths. Recursive median
// splits favor nearby, similarly oriented origins. Grouping affects the
// acceptance rate, never the estimator's support.
func (k *reconnect) partition(start, end int, normalScale scalar) {
	sites := k.sites[start:end]
	if len(sites) <= exchangeWidth {
		for i := range sites {
			sites[i].start, sites[i].end = start, end
		}
		return
	}
	axis := 0
	var span scalar
	for i := range 6 {
		lo, hi := scalar(matrix.FloatMax), -scalar(matrix.FloatMax)
		for j := range sites {
			x := sites[j].origin[i%3]
			if i >= 3 {
				x = sites[j].normal[i-3] * normalScale
			}
			lo, hi = min(x, lo), max(x, hi)
		}
		if hi-lo > span {
			axis, span = i, hi-lo
		}
	}
	slices.SortFunc(sites, func(a, b exchangeSite) int {
		if axis >= 3 {
			return cmp.Compare(a.normal[axis-3], b.normal[axis-3])
		}
		return cmp.Compare(a.origin[axis], b.origin[axis])
	})
	middle := (start + end) / 2
	k.partition(start, middle, normalScale)
	k.partition(middle, end, normalScale)
}

func (k *reconnect) trace(i int) {
	site := &k.sites[i/k.samples]
	p := &k.paths[i]
	origin, normal := site.origin, site.normal
	rho := vec{1, 1, 1}
	for j := range depth {
		p.fresh++
		d := pairedDirection(normal, site.index, i%k.samples, j)
		h, ok := k.scene.Trace(origin, d, matrix.FloatMax)
		if !ok || k.screen.blocks(origin, h.Position) {
			break
		}
		rho = rho.Multiply(h.Albedo)
		if rho == (vec{}) {
			break
		}
		p.vertices[j] = exchangeVertex{h.Position, h.Normal, rho}
		p.count++
		normal = h.Normal
		origin = h.Position.Add(normal.Scale(offset))
	}
}

// Cosine hemisphere PDF converted to donor area, up to the common 1/pi.
// The original draw already has known visibility. Test both cross segments
// explicitly, including the oriented side and the finite shutter.
func (k *reconnect) density(site *exchangeSite, v *exchangeVertex, checks *int) float64 {
	d := v.position.Subtract(site.origin)
	a, b := site.normal.Dot(d), -v.normal.Dot(d)
	r2 := float64(d.LengthSquared())
	if a <= 0 || b <= 0 || r2 <= 0 {
		return 0
	}
	if checks != nil {
		*checks++
		if k.screen.blocks(site.origin, v.position) || k.scene.Occluded(site.origin, d, .99999) {
			return 0
		}
	}
	return float64(a) * float64(b) / (r2 * r2)
}

func (k *reconnect) exchange(i int) {
	a := i / k.samples
	s := &k.sites[a]
	p := &k.paths[i]
	x := &p.vertices[0]
	pdf := k.density(s, x, nil)
	for b := a + 1; b < s.end; b++ {
		t := &k.sites[b]
		q := &k.paths[b*k.samples+i%k.samples]
		// Keep escape and absorbing samples in their own zero slots.
		if p.count == 0 || q.count == 0 || pdf == 0 {
			p.rejected++
			continue
		}
		y := &q.vertices[0]
		joint := pdf * k.density(t, y, nil)
		cross := k.density(s, y, &p.checks)
		if cross > 0 {
			cross *= k.density(t, x, &p.checks)
		}
		if !(joint > 0 && cross > 0) {
			p.rejected++
			continue
		}
		// Diffuse suffix distributions conditional on x and y cancel in
		// the ratio. Each unordered pair owns two distinct matrix entries.
		weight := scalar(min(1, cross/joint) / float64(s.end-s.start))
		p.weights[b-s.start] = weight
		q.weights[a-s.start] = weight
	}
}

func (k *reconnect) Build(hits []Hit, s Screen) Stats {
	k.screen, k.revision, k.hits = s, k.scene.revision, hits
	n := len(hits)
	if cap(k.sites) < n {
		k.sites = make([]exchangeSite, n)
	}
	k.sites = k.sites[:n]
	if cap(k.paths) < n*k.samples {
		k.paths = make([]exchangePath, n*k.samples)
	}
	k.paths = k.paths[:n*k.samples]
	clear(k.paths)
	var lo, hi vec
	for i, h := range hits {
		k.sites[i] = exchangeSite{index: i, origin: h.Position.Add(h.Normal.Scale(offset)), normal: h.Normal}
		if i == 0 {
			lo, hi = h.Position, h.Position
		}
		lo, hi = matrix.Vec3Min(lo, h.Position), matrix.Vec3Max(hi, h.Position)
	}
	k.partition(0, n, hi.Subtract(lo).Length()*.15)
	parallel(len(k.paths), k.trace)
	parallel(len(k.paths), k.exchange)
	st := Stats{Bytes: k.bytes()}
	k.direct = 0
	for i := range k.paths {
		p := &k.paths[i]
		st.Fresh += p.fresh
		st.RayChecks += p.checks
		st.Unmapped += p.rejected
		k.direct += p.count
		site := i / k.samples
		s := &k.sites[site]
		own := scalar(1)
		for _, w := range p.weights[:s.end-s.start] {
			if w > 0 {
				st.Edges++
				own -= w
			}
		}
		p.weights[site-s.start] = own
	}
	k.edges = st.Edges
	return st
}

func (k *reconnect) Relight(l Light, out []pathValue) Stats {
	st := Stats{Bytes: k.bytes()}
	if k.revision != k.scene.revision {
		clear(out)
		st.Unmapped = len(out)
		return st
	}
	k.eval(l)
	k.gather(out)
	st.Direct, st.Edges = k.direct, k.edges+len(k.paths)
	return st
}

func (k *reconnect) eval(l Light) {
	solver := Solver{scene: k.scene, Screen: k.screen}
	parallel(len(k.paths), func(i int) {
		p := &k.paths[i]
		var value pathValue
		for j := range p.count {
			v := &p.vertices[j]
			direct := solver.direct(v.position, v.normal, v.throughput, l, hash(uint32(i*depth+j)))
			if j == 0 {
				value.first = direct
			} else {
				value.tail.AddAssign(direct)
			}
			if j < depth-1 {
				value.four.AddAssign(direct)
			}
		}
		p.value = value
	})
}

func (k *reconnect) gather(out []pathValue) {
	parallel(len(k.sites), func(i int) {
		s := &k.sites[i]
		var sum pathValue
		for j := range k.samples {
			p := &k.paths[i*k.samples+j]
			for slot, w := range p.weights[:s.end-s.start] {
				if w == 0 {
					continue
				}
				v := &k.paths[(s.start+slot)*k.samples+j].value
				sum.first.AddAssign(v.first.Scale(w))
				sum.tail.AddAssign(v.tail.Scale(w))
				sum.four.AddAssign(v.four.Scale(w))
			}
		}
		scale := k.hits[s.index].Albedo.Scale(1 / scalar(k.samples))
		out[s.index] = pathValue{sum.first.Multiply(scale), sum.tail.Multiply(scale), sum.four.Multiply(scale)}
	})
}
