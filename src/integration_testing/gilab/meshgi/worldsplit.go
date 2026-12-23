package meshgi

import (
	"cmp"
	"math"
	"slices"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
)

// worldSplit quantizes *paths*, independent of the mesh triangulation.
// Intersections of short random walks define a measure on (position, normal).
// Median cuts allocate more knots where paths actually meet, including
// indirectly accessible surfaces. A knot is a real hit, never the mean of
// two surfaces. A zero donor preserves any unrepresented solid angle.
type worldSplit struct {
	w                            *Scene
	cfg                          Config
	dense                        bool
	revision                     uint64
	screen                       Screen
	light                        Light
	stride, prefix, bytes, phase int
	pending                      bool

	sites              []Hit
	roots              []uint16
	tree               []worldCut
	links              []uint16
	first, total, four []vec
	packed             []uint64
	clear              []bool
}

type worldCut struct {
	plane                 scalar
	axis, left, right, id uint16
}

func newWorldSplit(w *Scene, c Config, dense bool) *worldSplit {
	if c.Pages <= 0 {
		c.Pages = DefaultConfig().Pages
	}
	if c.Spacing <= 0 {
		c.Spacing = DefaultConfig().Spacing
	}
	return &worldSplit{w: w, cfg: c, dense: dense}
}

func (g *worldSplit) gpuGraph() (sites []Hit, links []uint16, stride int) {
	return g.sites, g.links, g.stride
}

// Camera rays, lamp rays and independent origins all start walks. Include
// instance centers so a room behind a closed partition can be relit. No
// reference or test positions enter this distribution.
func (g *worldSplit) cloud(c Camera, l Light, n int, st *Stats) []Hit {
	centers := make([]vec, len(g.w.Instances))
	for i, inst := range g.w.Instances {
		lo := inst.Transform.TransformPoint(inst.Mesh.Positions[0])
		hi := lo
		for _, p := range inst.Mesh.Positions {
			q := inst.Transform.TransformPoint(p)
			lo, hi = matrix.Vec3Min(lo, q), matrix.Vec3Max(hi, q)
		}
		centers[i] = lo.Add(hi).Scale(.5)
	}
	// A lattice of independent rays in each family, scrambled over centers.
	seeds := 4 * n
	points := make([]Hit, seeds*3)
	counts := make([]int, seeds)
	parallel(seeds, func(i int) {
		group := i % 4
		o := l.Position
		if group == 2 {
			o = centers[int(hash(uint32(i)))%len(centers)]
		}
		if group == 3 {
			o = c.Eye
		}
		y := 1 - 2*(scalar(i)+.5)/scalar(seeds)
		r := matrix.Sqrt(1 - y*y)
		phi := unit(uint32(i)*0x9e3779b9) * 2 * math.Pi
		d := vec{matrix.Cos(phi) * r, y, matrix.Sin(phi) * r}
		for j := range 3 {
			counts[i]++
			h, ok := g.w.Trace(o, d, matrix.FloatMax)
			if !ok || g.screen.blocks(o, h.Position) {
				break
			}
			points[3*i+j] = h
			o = h.Position.Add(h.Normal.Scale(offset))
			d = direction(h.Normal, hash(uint32(i)+0xcf28), uint32(j))
		}
	})
	st.LightDiscovery += seeds / 2
	st.Discovery += seeds / 2
	for _, v := range counts {
		st.Fresh += v - 1
	}
	dst := points[:0]
	for _, p := range points {
		if p.Side != 0 {
			dst = append(dst, p)
		}
	}
	// Several viewpoints reduce disocclusion holes on curved props.
	s := Solver{scene: g.w, cfg: Config{Width: 64, Height: 36}, view: make([]Hit, 64*36)}
	for j := range 6 {
		v := c
		if j != 0 {
			t := scalar(j) * (2 * math.Pi / 6)
			d := c.Eye.Subtract(c.Target)
			v.Eye[0] = c.Target[0] + (d[0]*matrix.Cos(t)+d[2]*matrix.Sin(t))*.75
			v.Eye[2] = c.Target[2] + (d[2]*matrix.Cos(t)-d[0]*matrix.Sin(t))*.75
		}
		s.discover(v)
		st.Discovery += len(s.view)
		for _, p := range s.view {
			if p.Instance >= 0 {
				dst = append(dst, p)
			}
		}
	}
	return dst
}

// One unit of normal difference is worth approximately two patch pitches.
// Keeping the normal coordinates unscaled in the tree preserves split tests.
func worldCoord(h *Hit, axis uint16) scalar {
	if axis < 3 {
		return h.Position[axis]
	}
	return h.Normal[axis-3]
}

func (g *worldSplit) partition(a []Hit, budget int) uint16 {
	if len(a) == 0 || budget == 0 {
		return 0
	}
	index := uint16(len(g.tree))
	g.tree = append(g.tree, worldCut{})
	angular := 2 * g.cfg.Spacing
	if budget == 1 || len(a) == 1 {
		var p, n vec
		for i := range a {
			p.AddAssign(a[i].Position)
			n.AddAssign(a[i].Normal)
		}
		p = p.Scale(1 / scalar(len(a)))
		n = n.Scale(1 / scalar(len(a)))
		best, at := scalar(matrix.FloatMax), 0
		for i := range a {
			d := a[i].Position.Subtract(p).LengthSquared() + angular*angular*a[i].Normal.Subtract(n).LengthSquared()
			if d < best {
				best, at = d, i
			}
		}
		g.sites = append(g.sites, a[at])
		g.tree[index].id = uint16(len(g.sites))
		return index
	}
	lo, hi := a[0].Position, a[0].Position
	ln, hn := a[0].Normal, a[0].Normal
	for j := 1; j < len(a); j++ {
		p := &a[j]
		lo, hi = matrix.Vec3Min(lo, p.Position), matrix.Vec3Max(hi, p.Position)
		ln, hn = matrix.Vec3Min(ln, p.Normal), matrix.Vec3Max(hn, p.Normal)
	}
	var axis uint16
	var width scalar
	for k := range uint16(3) {
		if d := hi[k] - lo[k]; d > width {
			axis, width = k, d
		}
		if d := angular * (hn[k] - ln[k]); d > width {
			axis, width = k+3, d
		}
	}
	if width < offset {
		g.sites = append(g.sites, a[0])
		g.tree[index].id = uint16(len(g.sites))
		return index
	}
	slices.SortFunc(a, func(x, y Hit) int { return cmp.Compare(worldCoord(&x, axis), worldCoord(&y, axis)) })
	left := budget / 2
	mid := len(a) * left / budget
	plane := (worldCoord(&a[mid-1], axis) + worldCoord(&a[mid], axis)) * .5
	l := g.partition(a[:mid], left)
	r := g.partition(a[mid:], budget-left)
	g.tree[index] = worldCut{plane: plane, axis: axis, left: l, right: r}
	return index
}

type worldNeighbors struct {
	ids  [6]uint16
	dist [6]scalar
	n    int
}

func (g *worldSplit) nearest(h *Hit, node uint16, out *worldNeighbors) {
	for node != 0 {
		q := &g.tree[node]
		last := out.n - 1
		if q.id != 0 {
			p := &g.sites[q.id-1]
			cosine := p.Normal.Dot(h.Normal)
			if cosine < .48 {
				return
			}
			diff := p.Position.Subtract(h.Position)
			d2 := diff.LengthSquared() + 8*g.cfg.Spacing*g.cfg.Spacing*max(0, 1-cosine)
			if d2 >= out.dist[last] || g.screen.blocks(h.Position, p.Position) {
				return
			}
			k := last
			for k > 0 && d2 < out.dist[k-1] {
				out.dist[k], out.ids[k] = out.dist[k-1], out.ids[k-1]
				k--
			}
			out.dist[k], out.ids[k] = d2, q.id
			return
		}
		d := worldCoord(h, q.axis) - q.plane
		if q.axis >= 3 {
			d *= 2 * g.cfg.Spacing
		}
		front, back := q.left, q.right
		if d > 0 {
			front, back = back, front
		}
		g.nearest(h, front, out)
		if d*d >= out.dist[last] {
			return
		}
		node = back
	}
}

func (g *worldSplit) search(h *Hit, n int) worldNeighbors {
	var out worldNeighbors
	out.n = n
	for i := range n {
		out.dist[i] = 49 * g.cfg.Spacing * g.cfg.Spacing
	}
	g.nearest(h, g.roots[h.Instance], &out)
	return out
}

// For a path ending at h, a point anywhere on its last unobstructed
// segment is a free-space witness. Require that a replacement knot also
// sees this witness. Unlike a tangential chord this path can go around
// curved facets while still respecting sealed barriers.
func (g *worldSplit) donor(origin vec, h Hit, checks *int) uint16 {
	near := g.search(&h, 2)
	witness := h.Position.Add(origin.Subtract(h.Position).Scale(.25))
	for _, id := range near.ids[:2] {
		if id == 0 {
			break
		}
		p := &g.sites[id-1]
		b := p.Position.Add(p.Normal.Scale(offset))
		if g.screen.blocks(witness, b) {
			continue
		}
		*checks++
		if !g.w.Occluded(b, witness.Subtract(b), 1) {
			return id
		}
	}
	return 0
}

func (g *worldSplit) compile(c Camera, l Light, screen Screen, st *Stats) {
	g.revision, g.screen = g.w.revision, screen
	g.stride, g.prefix = 128, 48
	limit := 1728
	if g.dense {
		limit, g.stride, g.prefix = 10240, 256, 64
	}
	limit = min(limit, g.cfg.Pages*cells)
	points := g.cloud(c, l, limit, st)
	limit = min(limit, len(points))
	slices.SortFunc(points, func(a, b Hit) int { return cmp.Compare(a.Instance, b.Instance) })
	g.roots = make([]uint16, len(g.w.Instances))
	g.tree = make([]worldCut, 1, 2*limit+1)
	g.sites = make([]Hit, 0, limit)
	// The rounded cumulative allocation obeys the global budget even
	// when there are more instances than representable knots.
	for i := 0; i < len(points); {
		j := i + 1
		for j < len(points) && points[j].Instance == points[i].Instance {
			j++
		}
		n := len(points)
		budget := (j*limit+n/2)/n - (i*limit+n/2)/n
		g.roots[points[i].Instance] = g.partition(points[i:j], budget)
		i = j
	}
	n := len(g.sites)
	g.links = make([]uint16, n*g.stride)
	checks := make([]int, n)
	missing := make([]int, n)
	parallel(n, func(i int) {
		p := &g.sites[i]
		o := p.Position.Add(p.Normal.Scale(offset))
		for j := range g.stride {
			h, ok := g.w.Trace(o, direction(p.Normal, hash(uint32(i)+0xdb28), uint32(j)), matrix.FloatMax)
			if !ok || screen.blocks(o, h.Position) {
				continue
			}
			id := g.donor(o, h, &checks[i])
			g.links[i*g.stride+j] = id
			if id == 0 {
				missing[i]++
			}
		}
	})
	for i := range checks {
		st.Discovery += checks[i]
		st.Unmapped += missing[i]
	}
	st.Fresh += len(g.links)
	g.first, g.total, g.four = make([]vec, n), make([]vec, n), make([]vec, n)
	g.packed = make([]uint64, n+1)
	g.clear = make([]bool, n)
	g.pending = false
	g.phase = 0
	g.bytes = int(unsafe.Sizeof(*g)) + size(g.roots) + size(g.tree) + size(g.sites) + size(g.links) + size(g.first) + size(g.total) + size(g.four) + size(g.packed) + size(g.clear)
	st.Rebuilt = 1
}

// Keep per-knot source distance and cosine current. On smooth point-light
// motion the fast variant shares only a binary shadow result over two
// updates. Refresh the full set at a stop or a discontinuity.
func (g *worldSplit) inject(l Light, st *Stats) {
	s := Solver{scene: g.w, Screen: g.screen}
	l.Power = vec{1, 1, 1}
	n := len(g.sites)
	delta := l.Position.Subtract(g.light.Position)
	partial := !g.dense && st.Rebuilt == 0 && delta != (vec{}) && delta.LengthSquared() < .04 && l.U == (vec{}) && g.light.U == (vec{})
	if partial {
		st.Discovery++
		partial = !g.screen.blocks(g.light.Position, l.Position) && !g.w.Occluded(g.light.Position, delta, 1)
	}
	g.pending = partial
	g.phase ^= 1
	if partial {
		st.Direct = (n + 1 - g.phase) / 2
	} else {
		st.Direct = n
	}
	parallel(n, func(i int) {
		h := &g.sites[i]
		if l.U != (vec{}) {
			g.total[i] = s.direct(h.Position, h.Normal, h.Albedo, l, hash(uint32(i)))
			return
		}
		o := h.Position.Add(h.Normal.Scale(offset))
		d := l.Position.Subtract(o)
		cosine := d.Dot(h.Normal)
		if !partial || i%2 == g.phase {
			g.clear[i] = cosine > 0 && !g.screen.blocks(o, l.Position) && !g.w.Occluded(o, d, .99999)
		}
		if cosine <= 0 || !g.clear[i] {
			g.total[i] = vec{}
			return
		}
		r2 := max(scalar(.01), d.LengthSquared())
		g.total[i] = h.Albedo.Scale(cosine / (math.Pi * r2 * matrix.Sqrt(r2)))
	})
}

// Use one packed gather per sample, with enough carry bits for the
// longest row. Each Horner iteration adds F to another propagated term.
// The penultimate buffer remains available for visible transport.
func (g *worldSplit) solve(st *Stats) {
	n := len(g.sites)
	for j := range depth {
		taps, bits := g.prefix, scalar(16383)
		if j == 0 {
			taps = g.stride
			bits = 8191
		}
		var peak scalar
		for _, v := range g.total {
			peak = max(peak, sparsePeak27(v))
		}
		scale := bits / max(peak, 1e-12)
		for i, v := range g.total {
			if j != 0 {
				v = v.Multiply(g.sites[i].Albedo)
			}
			g.packed[i+1] = sparsePack27(v, scale)
		}
		inv := 1 / (scale * scalar(taps))
		parallel(n, func(i int) {
			var sum uint64
			for _, id := range g.links[i*g.stride : i*g.stride+taps] {
				sum += g.packed[id]
			}
			v := sparseUnpack27(sum, inv)
			if j == 0 {
				g.first[i] = v
				g.four[i] = v
			} else {
				g.four[i] = g.first[i].Add(v)
			}
		})
		g.four, g.total = g.total, g.four
		st.Edges += n * taps
	}
	st.TransferEdges = st.Edges
}

func (g *worldSplit) Update(c Camera, l Light, s Screen) Stats {
	start := time.Now()
	var st Stats
	if g.roots == nil || g.revision != g.w.revision || s != g.screen {
		g.compile(c, l, s, &st)
	}
	st.Bytes, st.Resident = g.bytes, len(g.sites)
	st.Pages = (st.Resident + cells - 1) / cells
	last := g.light
	last.Power = l.Power
	if st.Rebuilt != 0 || last != l || g.pending {
		st.Active = st.Resident
		st.DiscoverTime = time.Since(start)
		g.inject(l, &st)
		st.TraceTime = time.Since(start) - st.DiscoverTime
		g.solve(&st)
		st.LightingTime = time.Since(start) - st.DiscoverTime - st.TraceTime
	}
	g.light = l
	st.Total = time.Since(start)
	return st
}

func (g *worldSplit) valid(h Hit) bool {
	return g.revision == g.w.revision && h.Instance >= 0 && h.Instance < len(g.roots)
}

// Arbitrary-hit lookups have no incident ray to serve as a witness.
// Check a short chord, or a two-segment connection above a convex crease.
func (g *worldSplit) supported(h Hit, id uint16) bool {
	q := &g.sites[id-1]
	a := h.Position.Add(h.Normal.Scale(offset))
	b := q.Position.Add(q.Normal.Scale(offset))
	d := b.Subtract(a)
	if !g.w.Occluded(a, d, 1) {
		return true
	}
	if h.Normal.Dot(q.Normal) > .99999 {
		return false
	}
	m := a.Add(b).Scale(.5).Add(h.Normal.Add(q.Normal).Scale(.2 * d.Length()))
	return !g.screen.blocks(a, m) && !g.screen.blocks(b, m) && !g.w.Occluded(a, m.Subtract(a), 1) && !g.w.Occluded(b, m.Subtract(b), 1)
}

func (g *worldSplit) gpuID(h Hit) uint16 {
	if !g.valid(h) {
		return 0
	}
	near := g.search(&h, 2)
	for _, id := range near.ids[:2] {
		if id != 0 && g.supported(h, id) {
			return id
		}
	}
	return 0
}

func (g *worldSplit) Components(h Hit) (first, tail, four vec, ok bool) {
	if !g.valid(h) {
		return
	}
	near := g.search(&h, 6)
	var weight scalar
	for j, id := range near.ids {
		if id == 0 {
			break
		}
		if !g.supported(h, id) {
			continue
		}
		i := id - 1
		w := 1 / (near.dist[j] + .2*near.dist[0] + 1e-9)
		weight += w
		first.AddAssign(g.first[i].Scale(w))
		tail.AddAssign(g.total[i].Subtract(g.first[i]).Scale(w))
		four.AddAssign(g.four[i].Scale(w))
	}
	if weight == 0 {
		return
	}
	k := g.light.Power.Multiply(h.Albedo).Scale(1 / weight)
	return first.Multiply(k), tail.Multiply(k), four.Multiply(k), true
}

func (g *worldSplit) Lookup(h Hit) (vec, bool) {
	first, tail, _, ok := g.Components(h)
	return first.Add(tail), ok
}

func (g *worldSplit) LookupFirst(h Hit) (vec, bool) {
	first, _, _, ok := g.Components(h)
	return first, ok
}
