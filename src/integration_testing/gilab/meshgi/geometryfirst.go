package meshgi

import (
	"unsafe"

	"kaijuengine.com/matrix"
)

// A receiver accumulates the cosine-weighted solid angle of visible surface
// fragments. A fragment's radiance is the integral of direct lighting over
// its *actual* endpoint population. Keep receiver mass separate from the
// source quadrature: a large patch does not automatically emit more toward
// every receiver. A zero index is an escape or a rejected connection.
type geometryFirst struct {
	w       *Scene
	screen  Screen
	taps    int
	links   []uint16
	offsets []int
	points  []fragmentPoint
	direct  []vec
	packed  []uint64
}

type fragmentPoint struct {
	p, n, rho vec
}

// Weighted stratified quadrature. Split a chart leaf on the two tangent
// axes at its pilot point. Each occupied quadrant keeps one real endpoint
// with the smallest random priority, and its share of the fragment's total
// projected solid angle. This samples direct shadows across a fragment,
// including at sub-triangle positions. No averaging of normals or positions.
type fragmentBin struct {
	sample source27
	rank   uint32
	count  int
}

func newGeometryFirst(w *Scene, sites []Hit, screen Screen, spacing scalar, quality bool, st *Stats) firstLayer {
	return newGuidedGeometry(w, sites, screen, spacing, quality, st, nil)
}
func newGuidedGeometry(w *Scene, sites []Hit, screen Screen, spacing scalar, quality bool, st *Stats, seeds []Hit) firstLayer {
	taps, leaves, strata := 160, 768, 2
	if quality {
		taps, leaves, strata = 896, 6144, 4
		// Limit the receiver graph to 8.6 MB on the high resolution path.
		taps = min(taps, max(1, 4300000/max(len(sites), 1)))
	}
	g := &geometryFirst{w: w, screen: screen, taps: taps, links: make([]uint16, taps*len(sites))}
	if len(sites) == 0 {
		return g
	}
	if spacing <= 0 {
		spacing = DefaultConfig().Spacing
	}
	// Reuse E27's geometric chart partitioner, but discard the centroid
	// radiance estimator. The pilot only sets cell boundaries and visibility
	// witnesses. Reuse its directions in the integral below.
	pilot := min(16, taps)
	hits := make([]Hit, len(sites)*pilot)
	trace := func(i, k int) Hit {
		p := &sites[i]
		a := p.Position.Add(p.Normal.Scale(offset))
		d := direction(p.Normal, hash(uint32(i)+0x1f3267), uint32(k))
		h, ok := w.Trace(a, d, matrix.FloatMax)
		if !ok || screen.blocks(a, h.Position) {
			h.Instance = -1
		}
		return h
	}
	parallel(len(sites), func(i int) {
		for k := range pilot {
			hits[i*pilot+k] = trace(i, k)
		}
	})
	op := compressed27{scene: w, cfg: Config{Spacing: spacing}, pitch: spacing}
	tree := op.basis(append(hits, seeds...), leaves)
	st.Fresh += len(g.links)
	bins := make([]fragmentBin, len(op.source)*strata)
	// Bound transient endpoint storage. Reduce each batch in launch order
	// for deterministic strata and integer masses at any worker count.
	batch := min(64, len(sites))
	block := make([]source27, batch*taps)
	checks := make([]int, batch*taps/8+1)
	missing := make([]int, batch*taps/8+1)
	for start := 0; start < len(sites); start += batch {
		n := min(batch, len(sites)-start)
		parallel(n*taps/8+1, func(job int) {
			for slot := job * 8; slot < min(n*taps, job*8+8); slot++ {
				j, k := slot/taps, slot%taps
				i := start + j
				var h Hit
				if k < pilot {
					h = hits[i*pilot+k]
				} else {
					h = trace(i, k)
				}
				if h.Instance < 0 {
					continue
				}
				id := tree.connect(&op, h, screen, &checks[job])
				if id == 0 {
					missing[job]++
					continue
				}
				g.links[i*taps+k] = id
				block[slot] = source27{h.Position, h.Normal, h.Albedo}
			}
		})
		for slot, id := range g.links[start*taps : (start+n)*taps] {
			if id == 0 {
				continue
			}
			q := &op.source[id]
			sample := block[slot]
			a := axisOf(q.n)
			sector := 0
			if sample.p[(a+1)%3] > q.p[(a+1)%3] {
				sector++
			}
			if strata == 4 && sample.p[(a+2)%3] > q.p[(a+2)%3] {
				sector += 2
			}
			b := &bins[int(id)*strata+sector]
			priority := hash(uint32(start*taps+slot) ^ 0xa9c2f38d)
			if b.count == 0 || priority < b.rank {
				b.rank = priority
				b.sample = sample
			}
			b.count++
		}
	}
	for i := range checks {
		st.Discovery += checks[i]
		st.Unmapped += missing[i]
	}
	g.points = make([]fragmentPoint, 0, len(bins))
	g.offsets = make([]int, len(op.source)+1)
	for i := 1; i < len(op.source); i++ {
		slice := bins[i*strata : (i+1)*strata]
		count := 0
		for _, b := range slice {
			count += b.count
		}
		for _, b := range slice {
			if b.count > 0 {
				s := b.sample
				weight := scalar(b.count) / scalar(count)
				g.points = append(g.points, fragmentPoint{s.p, s.n, s.rho.Scale(weight)})
			}
		}
		g.offsets[i+1] = len(g.points)
	}
	g.direct = make([]vec, len(op.source))
	if !quality {
		g.packed = make([]uint64, len(g.direct))
	}
	return g
}

func (g *geometryFirst) Bytes() int {
	return int(unsafe.Sizeof(*g)) + size(g.links) + size(g.points) + size(g.direct) + size(g.packed) + size(g.offsets)
}

func (g *geometryFirst) Evaluate(l Light, dst []vec, st *Stats) {
	if len(g.direct) == 0 {
		clear(dst)
		return
	}
	s := Solver{scene: g.w, Screen: g.screen}
	parallel(len(g.direct)-1, func(j int) {
		i := j + 1
		var sum vec
		for k := g.offsets[i]; k < g.offsets[i+1]; k++ {
			p := &g.points[k]
			sum.AddAssign(s.direct(p.p, p.n, p.rho, l, hash(uint32(k))))
		}
		g.direct[i] = sum
	})
	st.Direct += len(g.points)
	st.Edges += len(g.links)
	if len(g.packed) > 0 {
		// E27 integer gather with 13-bit values. Eight carry bits leave
		// room for up to 256 terms in each of the three 21-bit lanes.
		var peak scalar
		for _, v := range g.direct {
			peak = max(peak, sparsePeak27(v))
		}
		scale := 8191 / max(peak, 1e-12)
		for i, v := range g.direct {
			g.packed[i] = sparsePack27(v, scale)
		}
		inv := 1 / (scalar(g.taps) * scale)
		parallel(len(dst), func(i int) {
			var sum uint64
			for _, id := range g.links[i*g.taps : (i+1)*g.taps] {
				sum += g.packed[id]
			}
			dst[i] = sparseUnpack27(sum, inv)
		})
	} else {
		inv := 1 / scalar(g.taps)
		parallel(len(dst), func(i int) {
			var sum vec
			for _, id := range g.links[i*g.taps : (i+1)*g.taps] {
				sum.AddAssign(g.direct[id])
			}
			dst[i] = sum.Scale(inv)
		})
	}
}
