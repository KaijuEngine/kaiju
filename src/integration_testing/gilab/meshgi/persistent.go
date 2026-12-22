package meshgi

import (
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
)

// A lightGraph has two disjoint pools. The camera can replace detail
// anywhere without displacing the surfaces carrying the diffuse solution.
// Paths target the persistent layer, never the volatile camera pool.
type lightGraph struct {
	index                        *rayIndex
	delta                        *differentialField
	energy                       *energyField
	s                            *Solver
	nodes                        []vertex
	table                        []int32
	travel                       []flight
	destinations                 []int32
	offset                       int
	seeds                        []Hit
	jobs                         []int
	split, parents, detail, hand int
	coarse                       scalar
	origin                       vec
	stable, visible, misses      int
	holes                        []int
	rebuild                      bool
	projected                    []projected
	head                         []int32
}
type vertex struct {
	Sample
	key                     address
	chain                   int32
	parent                  int32
	seen, age, seq, refresh int
	children                int
	outgoing, prior, roll   vec
	history                 [depth]vec
	rays                    [window]int32
	// History of the irradiance estimator is separate from filtered output.
	result              [depth]vec
	near                [4]int32
	group               int32
	change              flux
	filtered            vec
	invalid             int
	start, count, fresh int
}
type flight struct {
	point, normal, color vec
	instance, to         int32
}

func newPersistent(scene *Scene, cfg Config, n int) *Solver {
	if cfg.Energy || cfg.Differential || cfg.Selective {
		// A larger page request is a ceiling. Limit the directional
		// reservoir as well as batching transient hit records.
		n = min(n, 14*1024)
	}
	s := &Solver{scene: scene, cfg: cfg, view: make([]Hit, cfg.Width*cfg.Height)}
	// Keep a third of the capacity independent of the view. The base
	// grid is capped in world units even for very coarse camera views.
	g := &lightGraph{
		s:     s,
		holes: make([]int, 0, n/3), nodes: make([]vertex, n), table: make([]int32, 2*n),
		travel: make([]flight, min(n, 8192)*cfg.Rays), destinations: make([]int32, n*cfg.Rays),
		seeds: make([]Hit, min(n/2, 4096)), jobs: make([]int, 0, n),
		split: n / 3, coarse: max(.32, min(cfg.Spacing*1.6, .48)),
	}
	if !cfg.Selective {
		g.projected, g.head = make([]projected, n), make([]int32, n)
	}
	s.graph = g
	s.stats.Bytes = int(unsafe.Sizeof(*s)+unsafe.Sizeof(*g)) + size(s.view) + size(g.nodes) + size(g.table) + size(g.travel) + size(g.destinations) + size(g.seeds) + size(g.jobs) + size(g.holes) + size(g.head) + size(g.projected)
	if cfg.Energy || cfg.Differential || cfg.Selective {
		g.initEnergy(n)
	}
	if cfg.Differential || cfg.Selective {
		g.initDifferential(n)
	}
	if cfg.Indexed {
		g.initIndex(n)
	}
	return s
}
func cell(h Hit, pitch scalar, base bool) (address, scalar, scalar) {
	a := axisOf(h.Normal)
	f := int32(a)
	if h.Normal[a] < 0 {
		f += 3
	}
	if base {
		f += 6
	}
	p := h.Position.Scale(1 / pitch)
	x, y := p[(a+1)%3], p[(a+2)%3]
	return address{floor(x), floor(y), floor(p[a] + .5), int32(h.Instance), f}, x, y
}
func (g *lightGraph) bucket(k address) int { return int(k.hash() % uint32(len(g.table))) }
func (g *lightGraph) find(k address) int {
	for i := g.table[g.bucket(k)] - 1; i >= 0; i = g.nodes[i].chain - 1 {
		if g.nodes[i].key == k {
			return int(i)
		}
	}
	return -1
}
func compatibleVertex(p *vertex, h Hit, pitch scalar) bool {
	return p.Normal.Dot(h.Normal) > .85 && matrix.Abs(p.Position.Subtract(h.Position).Dot(p.Normal)) < pitch*.25
}
func (g *lightGraph) lookup(h Hit) (vec, bool) {
	first, second := g.s.cfg.Spacing, g.coarse
	baseFirst := g.energy != nil && first > second
	if baseFirst {
		first, second = second, first
	}
	v, ok := g.interpolate(h, first, baseFirst)
	if !ok {
		v, ok = g.interpolate(h, second, !baseFirst)
	}
	if g.energy != nil {
		v = v.Multiply(h.Albedo)
	}
	return v, ok
}
func (g *lightGraph) interpolate(h Hit, pitch scalar, base bool) (vec, bool) {
	k, x, y := cell(h, pitch, base)
	u, v := floor(x-.5), floor(y-.5)
	var sum vec
	var w scalar
	for j := range int32(2) {
		for i := range int32(2) {
			k.u, k.v = u+i, v+j
			var id int
			if g.energy != nil {
				id, _ = g.surface(k, h, pitch, !base)
			} else {
				id = g.find(k)
			}
			if id < 0 {
				continue
			}
			p := &g.nodes[id]
			if (!base && p.seen != g.s.frame) || !compatibleVertex(p, h, pitch) {
				continue
			}
			weight := (1 - matrix.Abs(x-.5-scalar(k.u))) * (1 - matrix.Abs(y-.5-scalar(k.v)))
			sum.AddAssign(p.Indirect.Scale(weight))
			w += weight
		}
	}
	if w <= 0 {
		return vec{}, false
	}
	return sum.Scale(1 / w), true
}
func (g *lightGraph) samples(dst []Sample) []Sample {
	dst = dst[:0]
	for i := range g.detail {
		p := &g.nodes[g.split+i]
		if p.seen == g.s.frame {
			dst = append(dst, p.Sample)
		}
	}
	return dst
}
func (g *lightGraph) detach(id int) {
	p := &g.nodes[id]
	b := &g.table[g.bucket(p.key)]
	for *b != int32(id+1) {
		b = &g.nodes[*b-1].chain
	}
	*b = p.chain
	// Restrict a disappearing sample's residual into its persistent parent.
	if p.parent >= 0 && p.age > 0 && p.Instance >= 0 {
		q := &g.nodes[p.parent]
		for k := range depth {
			q.history[k].AddAssign(p.history[k].Subtract(q.history[k]).Scale(.125))
		}
	}
}
func (g *lightGraph) insert(h Hit, k address, id int) int {
	if g.energy != nil {
		g.energy.aux[id] = energyAux{}
		if g.index != nil {
			g.index.packets[id] = rayPacket{}
		}
	}
	b := &g.table[g.bucket(k)]
	p := &g.nodes[id]
	*p = vertex{Sample: Sample{Position: h.Position, Normal: h.Normal, Albedo: h.Albedo, Instance: h.Instance}, key: k, chain: *b, parent: -1}
	*b = int32(id + 1)
	return id
}

// Each base cell represents a small surface element. A failed compatible
// lookup must never redirect a path to the other side of a thin wall.
func (g *lightGraph) donor(h Hit, add bool) int {
	k, _, _ := cell(h, g.coarse, true)
	i := g.find(k)
	if g.energy != nil && i >= 0 && !compatibleVertex(&g.nodes[i], h, g.coarse) {
		var count int
		i, count = g.surface(k, h, g.coarse, false)
		if i < 0 && count >= 3 {
			return -1
		}
	}
	if i >= 0 {
		if compatibleVertex(&g.nodes[i], h, g.coarse) {
			return i
		}
		return -1
	}
	if !add {
		return -1
	}
	if j := len(g.holes); j > 0 {
		i = g.holes[j-1]
		g.holes = g.holes[:j-1]
		return g.insert(h, k, i)
	}
	if g.parents == g.split {
		return -1
	}
	i = g.parents
	g.parents++
	return g.insert(h, k, i)
}
func (g *lightGraph) touch(h Hit) int {
	s := g.s
	k, _, _ := cell(h, s.cfg.Spacing, false)
	i := g.find(k)
	if g.energy != nil && i >= 0 && !compatibleVertex(&g.nodes[i], h, s.cfg.Spacing) {
		var count int
		i, count = g.surface(k, h, s.cfg.Spacing, false)
		if i < 0 && count >= 3 {
			return -1
		}
	}
	if i < 0 {
		if g.split+g.detail < len(g.nodes) {
			i = g.split + g.detail
			g.detail++
		} else {
			for range g.detail {
				j := g.split + g.hand
				g.hand = (g.hand + 1) % g.detail
				if g.nodes[j].seen != s.frame {
					i = j
					g.detach(i)
					s.stats.Evicted++
					break
				}
			}
			if i < 0 {
				return -1
			}
		}
		g.insert(h, k, i)
		p := &g.nodes[i]
		p.parent = int32(g.donor(h, false))
		if p.parent >= 0 {
			q := &g.nodes[p.parent]
			p.history = q.history
			p.Indirect = q.Indirect
		}
	}
	p := &g.nodes[i]
	if !compatibleVertex(p, h, s.cfg.Spacing) {
		return -1
	}
	if p.seen < s.frame-1 {
		p.age = 0
	}
	p.seen = s.frame
	return i
}

// Discover the source neighborhood at startup and after discontinuities.
// Its rays are counted separately, like the camera's primary rays.
func (g *lightGraph) seed(l Light) {
	g.origin = l.Position
	g.s.stats.LightDiscovery += len(g.seeds)
	parallel(len(g.seeds), func(i int) {
		y := 1 - 2*(scalar(i)+.5)/scalar(len(g.seeds))
		r := matrix.Sqrt(1 - y*y)
		a := unit(uint32(i)*0x9e3779b9) * 2 * math.Pi
		d := vec{r * matrix.Cos(a), y, r * matrix.Sin(a)}
		h, ok := g.s.scene.Trace(l.Position, d, matrix.FloatMax)
		if !ok {
			h.Instance = -1
		}
		g.seeds[i] = h
	})
	for _, h := range g.seeds {
		if h.Instance >= 0 {
			g.donor(h, true)
		}
	}
}
func (g *lightGraph) reset() {
	if g.delta != nil {
		g.delta.dirty = true
	}
	clear(g.table)
	g.holes = g.holes[:0]
	g.parents, g.detail, g.hand = 0, 0, 0
}
func (g *lightGraph) prepare(c Camera, l Light, b Budget, moved bool) {
	s := g.s
	s.frame++
	s.stats = Stats{Bytes: s.stats.Bytes, IndexBytes: s.stats.IndexBytes}
	geometry := s.revision != s.scene.revision
	reseed := s.frame == 1 || l.Position.Subtract(g.origin).LengthSquared() > 36
	if !reseed && l.U == (vec{}) && s.lastLight.Position != l.Position {
		// A small teleport can take a point light through a sealed wall.
		// Don't keep an entire source graph on the wrong side.
		s.stats.LightDiscovery++
		reseed = s.scene.Occluded(s.lastLight.Position, l.Position.Subtract(s.lastLight.Position), 1)
	}
	singleEdit := geometry && !reseed && s.scene.revision == s.revision+1
	if singleEdit {
		g.refit()
	} else if reseed || geometry {
		if geometry && g.index != nil {
			s.stats.IndexFallbacks++
		}
		s.stats.Evicted = g.detail + g.parents
		if geometry {
			for _, id := range g.jobs {
				s.stats.Invalidated += min(g.nodes[id].seq, window)
			}
		}
		g.reset()
		g.seed(l)
	}
	s.revision = s.scene.revision
	g.rebuild = c != s.previous || geometry || reseed
	if c != s.previous || geometry || s.frame == 1 {
		if singleEdit && g.index != nil && c == s.previous && !g.energy.partial {
			s.discoverEdit(c)
		} else if g.energy != nil && !reseed && !geometry && nearbyView(s.previous, c) {
			s.discoverSubset(c, 8, s.frame%8)
			g.energy.partial = true
		} else {
			s.discover(c)
			if g.energy != nil {
				g.energy.partial = false
			}
		}
		s.previous = c
	} else if g.energy != nil && g.energy.partial {
		s.discover(c)
		g.energy.partial = false
		g.rebuild = true
	}
	if moved {
		g.stable = 0
	} else {
		g.stable++
	}
	if s.stats.Discovery > 0 || reseed {
		for _, h := range s.view {
			if h.Instance < 0 {
				continue
			}
			s.stats.Visible++
			if g.touch(h) < 0 {
				s.stats.Misses++
				s.stats.Dropped++
			}
		}
	} else {
		s.stats.Visible = g.visible
		s.stats.Misses = g.misses
		for i := range g.detail {
			p := &g.nodes[g.split+i]
			if p.seen == s.frame-1 {
				p.seen = s.frame
			}
		}
	}
	s.stats.CameraChecks = s.stats.Discovery
	g.visible, g.misses = s.stats.Visible, s.stats.Misses
	g.jobs = g.jobs[:0]
	for i := range g.parents {
		if g.nodes[i].Instance >= 0 {
			g.jobs = append(g.jobs, i)
		}
	}
	for i := range g.detail {
		id := g.split + i
		if g.nodes[id].seen == s.frame && g.nodes[id].Instance >= 0 {
			g.jobs = append(g.jobs, id)
		}
	}
	n := len(g.jobs)
	s.stats.Active = n
	if n == 0 {
		return
	}
	if g.energy != nil && b.Total == 0 && l.U == (vec{}) {
		g.scheduleEnergy()
		return
	}
	total := n * s.cfg.Rays
	if b.Total > 0 {
		total = min(total, b.Total)
	}
	quota := min(total, max(0, b.Fresh))
	phase := int(hash(uint32(s.frame))) % n
	rot := int(hash(uint32(s.frame+13))) % total
	used := 0
	for j, id := range g.jobs {
		p := &g.nodes[id]
		rank := (j + phase) % n
		count := (rank+1)*total/n - rank*total/n
		fresh := ((used+count)*quota+rot)/total - (used*quota+rot)/total
		if b.Total == 0 {
			if p.seq < window {
				fresh = count
			} else if l.U != (vec{}) {
				fresh = ((id+s.frame)%8*count+count)/8 - ((id+s.frame)%8*count)/8
			} else if (id+s.frame)%8 == 0 {
				fresh = 1
			}
		}
		p.start, p.count, p.fresh = used, count, max(fresh, count-min(p.seq, window))
		used += count
	}
	if b.Total > 0 {
		for _, id := range g.jobs {
			quota -= g.nodes[id].fresh
		}
		for _, id := range g.jobs {
			if quota >= 0 {
				break
			}
			p := &g.nodes[id]
			d := min(-quota, p.fresh-max(0, p.count-min(p.seq, window)))
			p.fresh -= d
			quota += d
		}
	}
}
