package meshgi

import (
	"cmp"
	"slices"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
)

// factored keeps a fine first-bounce F but only a local constant basis for
// the remainder. R averages fine values over oriented clusters using area,
// P lifts each coefficient back to its supporting sites, and C = R T P.
// Compile the positive polynomial for orders 2..5 on this reduced basis.
// Runtime evaluates F + P (C+C²+C³+C⁴) R F. No global inverse, extrapolated
// weights, measured lighting values or camera samples enter construction.
type factored struct {
	fine                 connected
	rank                 int
	exposed              bool
	group                []int
	weight               []scalar
	response             []factorResponse
	pooled, fourth, tail []vec
}

type factorResponse struct {
	throughFour vec // C+C²+C³ acting on F
	last        vec // C⁴ acting on F
}

func newFactored(w *Scene, c Config, dense bool) *factored {
	f := &factored{rank: 128, fine: connected{w: w, limit: 2048, taps: 192, samples: 1}}
	if dense {
		f.rank = 384
		f.fine.limit, f.fine.taps, f.fine.samples = 8192, 512, 2
	}
	if c.Pages > 0 {
		f.fine.limit = min(f.fine.limit, c.Pages*cells)
	}
	return f
}

func (f *factored) Lookup(h Hit) (vec, bool)               { return f.fine.Lookup(h) }
func (f *factored) LookupFirst(h Hit) (vec, bool)          { return f.fine.LookupFirst(h) }
func (f *factored) Components(h Hit) (vec, vec, vec, bool) { return f.fine.Components(h) }

// Use two-sided, equal-area quadrature as both construction probes and
// measure. A second set of cosine endpoints refines surfaces that exchange
// light. Those endpoints never increase a surface's integration weight.
func (f *factored) sample(st *Stats) ([]Hit, []Hit) {
	g := &f.fine
	n := g.limit * 16
	pilot := make([]Hit, 0, 4*n)
	var total float64
	for i := range g.w.Instances {
		for j := range g.start[i+1] - g.start[i] {
			a, b, c := g.w.Triangle(i, j)
			total += float64(b.Subtract(a).Cross(c.Subtract(a)).Length())
		}
	}
	if !(total > 0) {
		return nil, nil
	}
	var sum float64
	at := 0
	for i, item := range g.w.Instances {
		m := item.Mesh
		for j := range g.start[i+1] - g.start[i] {
			a, b, c := g.w.Triangle(i, j)
			e, d := b.Subtract(a), c.Subtract(a)
			cross := e.Cross(d)
			sum += float64(cross.Length())
			end := int(sum/total*float64(n) + .5)
			if end <= at {
				continue
			}
			x, y, z := m.vertices(j)
			norm := cross.Normal()
			seed := hash(uint32(g.start[i]+j) ^ 0x53efa3)
			for ; at < end; at++ {
				u, v := unit(seed+uint32(at)*0xc13fa9a9), unit(hash(seed)+uint32(at)*0x91e10da5)
				if u+v > 1 {
					u, v = 1-u, 1-v
				}
				rho := m.Albedo
				if len(m.Colors) > 0 {
					rho = m.Colors[x].Scale(1 - u - v).Add(m.Colors[y].Scale(u)).Add(m.Colors[z].Scale(v))
				}
				h := Hit{Instance: i, Triangle: j, Position: a.Add(e.Scale(u)).Add(d.Scale(v)), Normal: norm, Side: 1, Albedo: rho, U: u, V: v}
				pilot = append(pilot, h)
				h.Normal, h.Side = norm.Scale(-1), -1
				pilot = append(pilot, h)
			}
		}
	}
	area := slices.Clone(pilot)
	pilot = pilot[:2*len(area)]
	parallel(len(area), func(i int) {
		h := area[i]
		o := h.Position.Add(h.Normal.Scale(offset))
		hit, ok := g.w.Trace(o, direction(h.Normal, 0xb54f, uint32(i)), matrix.FloatMax)
		if ok && !g.screen.blocks(o, hit.Position) {
			pilot[len(area)+i] = hit
		}
	})
	st.Fresh += len(area)
	// Keep the equal-area witnesses for all sites, including dark regions.
	// Repeated endpoints steer only the mesh partition.
	cloud := pilot[:len(area)]
	for _, h := range pilot[len(area):] {
		if h.Side != 0 {
			cloud = append(cloud, h)
		}
	}
	return cloud, area
}

// projectedArea builds the fine partition, then measures its area with
// independent copies of the equal-weight witnesses before sorting.
func (f *factored) projectedArea(st *Stats) []scalar {
	g := &f.fine
	island := g.islands()
	hits, witness := f.sample(st)
	g.partitionCloud(st, island, hits)
	area := make([]scalar, len(g.points)/g.samples)
	for _, h := range witness {
		if id := g.locate(h); id > 0 {
			area[(int(id)-1)/g.samples]++
		}
	}
	return area
}

// Do not share coefficients across disconnected components of the
// sampled transfer graph. A component dropped at the rank limit keeps
// its first bounce and receives zero later terms.
func (f *factored) clusters(area []scalar) {
	g := &f.fine
	parents := make([]int, len(area))
	for i := range parents {
		parents[i] = i
	}
	find := func(i int) int {
		for parents[i] != i {
			parents[i] = parents[parents[i]]
			i = parents[i]
		}
		return i
	}
	for k, id := range g.rows {
		if id == 0 || g.points[id-1].Albedo == (vec{}) {
			continue
		}
		a, b := find(k/g.taps), find((int(id)-1)/g.samples)
		if a != b {
			parents[max(a, b)] = min(a, b)
		}
	}
	members := make([][]int, len(area))
	for i := range area {
		r := find(i)
		members[r] = append(members[r], i)
	}
	parts := slices.DeleteFunc(members, func(v []int) bool { return len(v) < 2 })
	slices.SortStableFunc(parts, func(a, b []int) int { return len(b) - len(a) })
	parts = parts[:min(len(parts), f.rank)]
	// Balanced axis splits in position and normal space. The normal
	// distance corresponds to 1/8 of the scene diameter per radian.
	scale := g.w.Max.Subtract(g.w.Min).Length() * .125
	for len(parts) < f.rank {
		largest := -1
		for i, p := range parts {
			if len(p) >= 2 && (largest < 0 || len(p) > len(parts[largest])) {
				largest = i
			}
		}
		if largest < 0 {
			break
		}
		p := parts[largest]
		var axis int32
		var span scalar
		for k := range int32(6) {
			lo, hi := scalar(matrix.FloatMax), scalar(-matrix.FloatMax)
			for _, i := range p {
				x := connAxis(g.points[i*g.samples], k)
				lo, hi = min(lo, x), max(hi, x)
			}
			width := hi - lo
			if k >= 3 {
				width *= scale
			}
			if width > span {
				axis, span = k, width
			}
		}
		slices.SortFunc(p, func(a, b int) int {
			return cmp.Compare(connAxis(g.points[a*g.samples], axis), connAxis(g.points[b*g.samples], axis))
		})
		parts[largest] = p[:len(p)/2]
		parts = append(parts, p[len(p)/2:])
	}
	f.group = make([]int, len(area))
	f.weight = area
	for id, p := range parts {
		var sum scalar
		for _, i := range p {
			sum += area[i]
		}
		for _, i := range p {
			f.group[i] = id + 1
			if sum > 0 {
				f.weight[i] /= sum
			}
		}
	}
	// Index zero is always dark.
	f.pooled = make([]vec, len(parts)+1)
	f.fourth = make([]vec, len(parts)+1)
	f.tail = make([]vec, len(parts)+1)
}

func (f *factored) reduced() []vec {
	g := &f.fine
	r := len(f.pooled)
	exchange := make([]vec, r*r)
	for i, k := range f.group {
		if k == 0 {
			continue
		}
		w := f.weight[i] / scalar(g.taps)
		for _, id := range g.rows[i*g.taps : (i+1)*g.taps] {
			if id == 0 {
				continue
			}
			j := f.group[(int(id)-1)/g.samples]
			if j > 0 {
				exchange[k*r+j].AddAssign(g.points[id-1].Albedo.Scale(w))
			}
		}
	}
	return exchange
}

// Treat each coefficient as a unit input in turn. Nonnegative matrix
// products preserve dark components and make every discarded path a loss.
func (f *factored) compile(c []vec) {
	r := len(f.pooled)
	f.response = make([]factorResponse, r*r)
	a, b := slices.Clone(c), make([]vec, r*r)
	for order := 2; order <= depth; order++ {
		parallel(r, func(i int) {
			row := f.response[i*r : (i+1)*r]
			for j, x := range a[i*r : (i+1)*r] {
				if order == depth {
					row[j].last = x
				} else {
					row[j].throughFour.AddAssign(x)
				}
			}
			if order == depth {
				return
			}
			out := b[i*r : (i+1)*r]
			clear(out)
			for j, v := range c[i*r : (i+1)*r] {
				if v == (vec{}) {
					continue
				}
				for k, x := range a[j*r : (j+1)*r] {
					out[k].AddAssign(v.Multiply(x))
				}
			}
		})
		a, b = b, a
	}
}

// Exchange combines the exposed facet partition with the local polynomial.
// Incoming cosine hit counts weight sites by measured support. For equal
// area rows this estimates relative exposed area by reciprocity. Here row
// sizes differ, so it deliberately biases the measure toward dense regions.
func newExchange(w *Scene, c Config, dense bool) *factored {
	f := newFactored(w, c, dense)
	f.exposed = true
	if dense {
		f.fine.limit = min(newStratified(w, c).limit, 12288)
		f.fine.taps, f.fine.samples, f.rank = 352, 4, 256
	} else {
		f.fine.taps, f.fine.samples = 128, 1
	}
	return f
}

func (f *factored) build(cam Camera, st *Stats) {
	g := &f.fine
	var area []scalar
	if f.exposed {
		(&stratified{g}).strata(cam, st)
		g.buildRows(st)
		area = make([]scalar, len(g.first))
		for _, id := range g.rows {
			if id != 0 {
				area[(int(id)-1)/g.samples]++
			}
		}
	} else {
		area = f.projectedArea(st)
		g.buildRows(st)
	}
	f.clusters(area)
	f.compile(f.reduced())
	g.bytes += int(unsafe.Sizeof(*f)-unsafe.Sizeof(*g)) + size(f.group) + size(f.weight) + size(f.pooled) + size(f.tail) + size(f.fourth) + size(f.response)
}

func (f *factored) apply() {
	g := &f.fine
	var peak scalar
	for _, x := range g.direct {
		peak = max(peak, sparsePeak27(x))
	}
	scale := scalar((1<<21)/g.taps-1) / max(peak, 1e-20)
	inv := 1 / (scalar(g.taps) * scale)
	for i, v := range g.direct {
		g.packed[i+1] = sparsePack27(v, scale)
	}
	parallel(len(g.first), func(i int) {
		var sum uint64
		for _, id := range g.rows[i*g.taps : (i+1)*g.taps] {
			sum += g.packed[id]
		}
		g.first[i] = sparseUnpack27(sum, inv)
	})
	clear(f.pooled)
	for i, k := range f.group {
		if k > 0 {
			f.pooled[k].AddAssign(g.first[i].Scale(f.weight[i]))
		}
	}
	r := len(f.pooled)
	parallel(r, func(i int) {
		var fourth, last vec
		for j, w := range f.response[i*r : (i+1)*r] {
			fourth.AddAssign(w.throughFour.Multiply(f.pooled[j]))
			last.AddAssign(w.last.Multiply(f.pooled[j]))
		}
		f.fourth[i] = fourth
		f.tail[i] = fourth.Add(last)
	})
	for i, k := range f.group {
		g.four[i] = g.first[i].Add(f.fourth[k])
		g.total[i] = g.first[i].Add(f.tail[k])
	}
}

func (f *factored) Update(cam Camera, l Light, s Screen) Stats {
	g := &f.fine
	start := time.Now()
	old := g.lamp
	old.Power = l.Power
	g.lamp = l
	var st Stats
	if g.roots == nil || g.revision != g.w.revision || g.screen != s {
		g.revision, g.screen = g.w.revision, s
		f.build(cam, &st)
	}
	st.Resident, st.Bytes = len(g.total), g.bytes
	st.Pages = (st.Resident + cells - 1) / cells
	st.TransferRegions = len(f.pooled) - 1
	st.Parents = st.TransferRegions
	if old != l || st.Rebuilt > 0 {
		st.Active = st.Resident
		st.DiscoverTime = time.Since(start)
		evaluator := Solver{scene: g.w, Screen: s}
		l.Power = vec{1, 1, 1}
		parallel(len(g.points), func(i int) { g.direct[i] = evaluator.Direct(g.points[i], l) })
		st.Direct = len(g.points)
		st.TraceTime = time.Since(start) - st.DiscoverTime
		f.apply()
		st.TransferEdges = len(g.rows) + 2*len(f.response) + 2*len(f.group)
		st.Edges = st.TransferEdges
		st.LightingTime = time.Since(start) - st.DiscoverTime - st.TraceTime
	}
	st.Total = time.Since(start)
	return st
}
