package meshgi

import (
	"container/heap"
	"math"
	"slices"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
)

// connected is a discontinuous finite-element experiment. The first lookup
// key is a connected, oriented sheet of triangles, then a local position
// and normal split. This maps actual intersections to a patch, without
// requiring a clear straight chord to the representative of a curved face.
// A row integrates both the area of its patch and its cosine hemisphere.
// Escapes and missing donors have an explicit zero slot in every transfer.
type connected struct {
	w                                *Scene
	limit, taps, samples             int
	screen                           Screen
	revision                         uint64
	lamp                             Light
	start                            []int
	roots                            []int32
	tree                             []connCut
	points                           []Hit
	rows                             []uint16
	packed                           []uint64
	direct, first, four, total, step []vec
	bytes                            int
}

func newConnected(w *Scene, c Config, dense bool) *connected {
	limit, taps, samples := 1536, 128, 1
	if dense {
		limit, taps, samples = 10240, 512, 4
	}
	if c.Pages > 0 {
		limit = min(limit, c.Pages*cells)
	}
	return &connected{w: w, limit: limit, taps: taps, samples: samples}
}

// Children have consecutive indices. Negative tags are 1-based
// quadrature indices. Zero is the sentinel for an unrepresented sheet.
type connCut struct {
	axis  int32
	value scalar
	child int32
}

func (g *connected) sheet(h Hit) int {
	if h.Instance < 0 || h.Instance >= len(g.start)-1 || h.Triangle < 0 || h.Triangle >= g.start[h.Instance+1]-g.start[h.Instance] {
		return -1
	}
	k := 2 * (g.start[h.Instance] + h.Triangle)
	if h.Side < 0 {
		k++
	}
	return k
}

func (g *connected) locate(h Hit) uint16 {
	k := g.sheet(h)
	if k < 0 {
		return 0
	}
	j := g.roots[k]
	if j == 0 {
		return 0
	}
	for {
		node := g.tree[j]
		if node.child <= 0 {
			return uint16(-node.child)
		}
		j = node.child
		if connAxis(h, node.axis) >= node.value {
			j++
		}
	}
}
func connAxis(h Hit, k int32) scalar {
	if k < 3 {
		return h.Position[k]
	}
	return h.Normal[k-3]
}

func (g *connected) Components(h Hit) (first, tail, four vec, ok bool) {
	if g.revision != g.w.revision {
		return
	}
	slot := g.locate(h)
	if slot == 0 {
		return
	}
	i := (int(slot) - 1) / g.samples
	factor := h.Albedo.Multiply(g.lamp.Power)
	return g.first[i].Multiply(factor), g.total[i].Subtract(g.first[i]).Multiply(factor), g.four[i].Multiply(factor), true
}
func (g *connected) Lookup(h Hit) (vec, bool) {
	if g.revision != g.w.revision {
		return vec{}, false
	}
	k := g.locate(h)
	if k == 0 {
		return vec{}, false
	}
	return g.total[(int(k)-1)/g.samples].Multiply(h.Albedo).Multiply(g.lamp.Power), true
}
func (g *connected) LookupFirst(h Hit) (vec, bool) {
	a, _, _, ok := g.Components(h)
	return a, ok
}

// Join consistently wound triangles along complete edges, including
// duplicated vertices at attribute seams. Never weld between instances,
// opposite faces, or across a sharp corner. Separate slots for each side.
func (g *connected) islands() []int {
	g.start = make([]int, len(g.w.Instances)+1)
	parent := make([]int, g.w.Triangles)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	type edge struct{ a, b vec }
	type entry struct {
		tri int
		n   vec
	}
	for i, inst := range g.w.Instances {
		n := len(inst.Mesh.Indices) / 3
		if n == 0 {
			n = len(inst.Mesh.Positions) / 3
		}
		g.start[i+1] = g.start[i] + n
		edges := make(map[edge]entry, 3*n)
		for j := range n {
			k := g.start[i] + j
			a, b, c := g.w.Triangle(i, j)
			norm := b.Subtract(a).Cross(c.Subtract(a)).Normal()
			for _, e := range [3]edge{{a, b}, {b, c}, {c, a}} {
				if other, ok := edges[edge{e.b, e.a}]; ok && norm.Dot(other.n) > .5 {
					u, v := find(k), find(other.tri)
					parent[max(u, v)] = min(u, v)
				}
				edges[e] = entry{k, norm}
			}
		}
	}
	for i := range parent {
		parent[i] = find(i)
	}
	return parent
}

// Uniform surface strata cover disconnected geometry. Additional rays
// from the initial source and its first reflections prioritize relevant
// sheets. Their density steers refinement only, never amplifying energy.
func (g *connected) pilots(st *Stats) []Hit {
	count := g.limit * 8
	rays := make([]Hit, count*3)
	parallel(count, func(i int) {
		y := 1 - 2*(scalar(i)+.5)/scalar(count)
		r := matrix.Sqrt(1 - y*y)
		a := 2 * math.Pi * unit(uint32(i)*0x9e3779b9)
		p := g.lamp.Position
		d := vec{r * matrix.Cos(a), y, r * matrix.Sin(a)}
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
	st.LightDiscovery += count
	hits := rays[:0]
	for i, h := range rays {
		if h.Side != 0 {
			hits = append(hits, h)
			if i%3 < 2 {
				st.Fresh++
			}
		}
	}
	// Allocate proportionally to triangle area, independent of tessellation.
	areas := make([]scalar, g.w.Triangles)
	var area scalar
	for i := range g.w.Instances {
		for j := range g.start[i+1] - g.start[i] {
			a, b, c := g.w.Triangle(i, j)
			v := b.Subtract(a).Cross(c.Subtract(a)).Length()
			areas[g.start[i]+j] = v
			area += v
		}
	}
	if area == 0 {
		return hits
	}
	var cumulative scalar
	at := 0
	for i, inst := range g.w.Instances {
		for j := range g.start[i+1] - g.start[i] {
			k := g.start[i] + j
			if areas[k] <= 0 {
				continue
			}
			cumulative += areas[k]
			until := int(cumulative/area*scalar(count) + .5)
			a, b, c := g.w.Triangle(i, j)
			e, f := b.Subtract(a), c.Subtract(a)
			n := e.Cross(f).Normal()
			m := inst.Mesh
			x, y, z := m.vertices(j)
			for ; at < until; at++ {
				seed := hash(uint32(k) ^ 0x1af06)
				u, v := unit(seed+uint32(at)*0xc13fa9a9), unit(hash(seed)+uint32(at)*0x91e10da5)
				if u+v > 1 {
					u, v = 1-u, 1-v
				}
				col := m.Albedo
				if len(m.Colors) > 0 {
					col = m.Colors[x].Scale(1 - u - v).Add(m.Colors[y].Scale(u)).Add(m.Colors[z].Scale(v))
				}
				h := Hit{Position: a.Add(e.Scale(u)).Add(f.Scale(v)), Normal: n, Albedo: col, Instance: i, Triangle: j, Side: 1}
				hits = append(hits, h)
				h.Normal = n.Scale(-1)
				h.Side = -1
				hits = append(hits, h)
			}
		}
	}
	return hits
}

type connSet struct {
	id    int32
	cloud []Hit
}
type connQueue []connSet

func (q connQueue) Len() int           { return len(q) }
func (q connQueue) Less(a, b int) bool { return len(q[a].cloud) > len(q[b].cloud) }
func (q connQueue) Swap(a, b int)      { q[a], q[b] = q[b], q[a] }
func (q *connQueue) Push(v any)        { *q = append(*q, v.(connSet)) }
func (q *connQueue) Pop() any          { n := len(*q) - 1; v := (*q)[n]; *q = (*q)[:n]; return v }

// Bisect along the widest feature. Dyadic cuts keep axis-aligned features
// on stable boundaries even when the sample count changes.
func (g *connected) split(q connSet) (connSet, connSet, bool) {
	p := q.cloud
	if len(p) < 2 {
		return q, q, false
	}
	var best, cut scalar
	var axis int32
	for a := range int32(6) {
		lo, hi := connAxis(p[0], a), connAxis(p[0], a)
		for _, h := range p[1:] {
			x := connAxis(h, a)
			lo, hi = min(lo, x), max(hi, x)
		}
		span := hi - lo
		if a >= 3 {
			span *= .6
		}
		if span > best {
			best, axis = span, a
			cut = (lo + hi) * .5
			grid := scalar(math.Exp2(math.Floor(math.Log2(float64(hi-lo))))) * .5
			if grid > 0 {
				cut = scalar(math.Round(float64(cut/grid))) * grid
			}
		}
	}
	if best < 1e-6 {
		return q, q, false
	}
	i, j := 0, len(p)
	for i < j {
		if connAxis(p[i], axis) < cut {
			i++
			continue
		}
		j--
		p[i], p[j] = p[j], p[i]
	}
	if i == 0 || j == len(p) {
		return q, q, false
	}
	k := int32(len(g.tree))
	g.tree[q.id] = connCut{axis, cut, k}
	g.tree = append(g.tree, connCut{}, connCut{})
	return connSet{k, p[:i]}, connSet{k + 1, p[i:]}, true
}
func (g *connected) partition(st *Stats) {
	island := g.islands()
	g.partitionCloud(st, island, g.pilots(st))
}
func (g *connected) partitionCloud(st *Stats, island []int, pilot []Hit) {
	g.roots = make([]int32, len(island)*2)
	key := func(h Hit) int { k := g.sheet(h); return island[k/2]*2 + (k & 1) }
	slices.SortFunc(pilot, func(a, b Hit) int { return key(a) - key(b) })
	var work connQueue
	for len(pilot) > 0 {
		id := key(pilot[0])
		end := 1
		for end < len(pilot) && key(pilot[end]) == id {
			end++
		}
		work = append(work, connSet{int32(id), pilot[:end]})
		pilot = pilot[end:]
	}
	slices.SortStableFunc(work, func(a, b connSet) int { return len(b.cloud) - len(a.cloud) })
	if len(work) > g.limit {
		st.Dropped += len(work) - g.limit
		work = work[:g.limit]
	}
	g.tree = make([]connCut, 1, 2*g.samples*g.limit+1)
	for i, v := range work {
		idx := int32(len(g.tree))
		g.roots[v.id] = idx
		work[i].id = idx
		g.tree = append(g.tree, connCut{})
	}
	for i, k := range island {
		g.roots[2*i], g.roots[2*i+1] = g.roots[k*2], g.roots[k*2+1]
	}
	leaves := make([]connSet, 0, g.limit)
	heap.Init(&work)
	for len(work) > 0 && len(work)+len(leaves) < g.limit {
		v := heap.Pop(&work).(connSet)
		a, b, ok := g.split(v)
		if !ok {
			leaves = append(leaves, v)
			continue
		}
		heap.Push(&work, a)
		heap.Push(&work, b)
	}
	leaves = append(leaves, work...)
	g.points = make([]Hit, 0, len(leaves)*g.samples)
	var refine func(connSet, int)
	refine = func(p connSet, n int) {
		if n > 1 {
			if a, b, ok := g.split(p); ok {
				refine(a, n/2)
				refine(b, n/2)
				return
			}
		}
		g.tree[p.id].child = -int32(len(g.points) + 1)
		h := p.cloud[int(hash(uint32(p.id)))%len(p.cloud)]
		for range n {
			g.points = append(g.points, h)
		}
	}
	for _, p := range leaves {
		refine(p, g.samples)
	}
}

func (g *connected) gpuGraph() ([]Hit, []uint16, int) {
	// Dense mode uses four consecutive sites per receiver. IDs refer to
	// the sites. Receiver index = (ID - 1) / g.samples.
	return g.points, g.rows, g.taps
}
func (g *connected) gpuID(h Hit) uint16 { return g.locate(h) }

func (g *connected) build(st *Stats) {
	g.partition(st)
	g.buildRows(st)
}
func (g *connected) buildRows(st *Stats) {
	n := len(g.points) / g.samples
	g.rows = make([]uint16, n*g.taps)
	misses := make([]int, n)
	parallel(n, func(i int) {
		row := g.rows[i*g.taps : (i+1)*g.taps]
		for j := range g.samples {
			h := &g.points[i*g.samples+j]
			p := h.Position.Add(h.Normal.Scale(offset))
			for k := range g.taps / g.samples {
				d := direction(h.Normal, hash(uint32(i*g.samples+j)^0xce132), uint32(k))
				hit, ok := g.w.Trace(p, d, matrix.FloatMax)
				if !ok || g.screen.blocks(p, hit.Position) {
					continue
				}
				id := g.locate(hit)
				if id == 0 {
					misses[i]++
				}
				row[k*g.samples+j] = id
			}
		}
	})
	for _, v := range misses {
		st.Unmapped += v
	}
	st.Fresh += len(g.rows)
	g.packed = make([]uint64, len(g.points)+1)
	g.direct = make([]vec, len(g.points))
	g.first, g.four, g.total, g.step = make([]vec, n), make([]vec, n), make([]vec, n), make([]vec, n)
	g.bytes = int(unsafe.Sizeof(*g)) + size(g.start) + size(g.roots) + size(g.tree) + size(g.points) + size(g.rows) + size(g.packed) + size(g.direct) + size(g.first) + size(g.four) + size(g.total) + size(g.step)
	st.Rebuilt = 1
}

// Propagate each order separately. A tap contains a quadrature point ID.
// RGB radiance has three independent 21-bit lanes in the gather. The
// remaining bits per channel depend on row width. Slot zero is always dark.
func (g *connected) propagate(st *Stats) {
	clear(g.total)
	for bounce := range depth {
		var peak scalar
		for _, x := range g.direct {
			peak = max(peak, sparsePeak27(x))
		}
		if peak == 0 {
			if bounce == 0 {
				clear(g.first)
			}
			if bounce < 4 {
				copy(g.four, g.total)
			}
			break
		}
		scale := scalar((1<<21)/g.taps-1) / max(peak, 1e-20)
		inv := 1 / (scalar(g.taps) * scale)
		for j, x := range g.direct {
			g.packed[j+1] = sparsePack27(x, scale)
		}
		parallel(len(g.total), func(i int) {
			var sum uint64
			for _, id := range g.rows[i*g.taps : (i+1)*g.taps] {
				sum += g.packed[id]
			}
			x := sparseUnpack27(sum, inv)
			g.step[i] = x
			g.total[i].AddAssign(x)
		})
		st.TransferEdges += len(g.rows)
		if bounce == 0 {
			copy(g.first, g.total)
		}
		if bounce == 3 {
			copy(g.four, g.total)
		}
		if bounce < depth-1 {
			for i, h := range g.points {
				g.direct[i] = h.Albedo.Multiply(g.step[i/g.samples])
			}
		}
	}
	st.Edges = st.TransferEdges
}

func (g *connected) Update(_ Camera, l Light, s Screen) Stats { return g.update(l, s, g.build) }
func (g *connected) update(l Light, s Screen, build func(*Stats)) Stats {
	start := time.Now()
	var st Stats
	old := g.lamp
	old.Power = l.Power
	g.lamp = l
	if g.roots == nil || g.revision != g.w.revision || s != g.screen {
		g.revision, g.screen = g.w.revision, s
		build(&st)
	}
	st.Resident, st.Bytes = len(g.total), g.bytes
	st.Pages = (st.Resident + cells - 1) / cells
	if old != l || st.Rebuilt != 0 {
		st.Active = st.Resident
		lamp := l
		lamp.Power = vec{1, 1, 1}
		direct := Solver{scene: g.w, Screen: s}
		st.DiscoverTime = time.Since(start)
		parallel(len(g.points), func(i int) { g.direct[i] = direct.Direct(g.points[i], lamp) })
		st.Direct = len(g.points)
		st.TraceTime = time.Since(start) - st.DiscoverTime
		g.propagate(&st)
		st.LightingTime = time.Since(start) - st.DiscoverTime - st.TraceTime
	}
	st.Total = time.Since(start)
	return st
}
