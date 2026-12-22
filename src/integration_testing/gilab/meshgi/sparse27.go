package meshgi

import (
	"math"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
)

// sparse27 compiles a diffuse transport operator in two resolutions.
// The first hop sees individual surfaces; longer walks use pools of
// geometrically compatible surfaces. A stored zero is a black sample
// (escape, occluder or unmapped donor), never redistributed to survivors.
const (
	sparseFine27 = 128
	sparseTail27 = 64
)

type sparsePatch27 struct {
	pos, normal, rho vec
	radius           scalar
	instance         int
	parent, next     uint16
}
type sparseParent27 struct {
	count int
	rho   vec
	row   [sparseTail27]uint16
}
type sparse27 struct {
	scene                      *Scene
	cfg                        Config
	revision                   uint64
	light                      Light
	screen                     Screen
	anchor                     vec
	width                      scalar
	patches                    []sparsePatch27
	grid                       []uint16
	rows                       [][sparseFine27]uint16
	parents                    []sparseParent27
	direct, outgoing, incident []vec
	restriction, step, tail    []vec
	phase, pending             int
	full                       bool
	packed                     []uint64
	visible                    []bool
	resident                   Stats
}

func newSparse27(scene *Scene, cfg Config) Operator27 {
	if cfg.Spacing <= 0 {
		cfg.Spacing = DefaultConfig().Spacing
	}
	if cfg.Pages <= 0 {
		cfg.Pages = DefaultConfig().Pages
	}
	if cfg.Width <= 0 {
		cfg.Width = DefaultConfig().Width
	}
	if cfg.Height <= 0 {
		cfg.Height = DefaultConfig().Height
	}
	return &sparse27{scene: scene, cfg: cfg, width: cfg.Spacing * 5}
}

// The floating-point ablation evaluates every directly illuminated source.
func newSparseFull27(scene *Scene, cfg Config) Operator27 {
	op := newSparse27(scene, cfg).(*sparse27)
	op.full = true
	return op
}
func (g *sparse27) key(p vec, instance int) address {
	p = p.Scale(1 / g.width)
	return address{u: floor(p[0]), v: floor(p[1]), z: floor(p[2]), instance: int32(instance)}
}
func (g *sparse27) bucket(a address) int { return int(a.hash() % uint32(len(g.grid))) }

// Search eight bins around the query point. A radius of half a bin is
// fully covered. Query-time interpolation can access a larger support
// than the nearest-neighbor build pass. Keep thin parallel layers apart.
func (g *sparse27) query(h Hit, blend bool) (uint16, scalar, vec) {
	p := h.Position.Scale(1 / g.width)
	k := address{u: floor(p[0] - .5), v: floor(p[1] - .5), z: floor(p[2] - .5), instance: int32(h.Instance)}
	var closest uint16
	best := matrix.FloatMax
	var sum vec
	var total scalar
	for i := range 8 {
		a := k
		a.u += int32(i & 1)
		a.v += int32((i >> 1) & 1)
		a.z += int32(i >> 2)
		for id := g.grid[g.bucket(a)]; id != 0; id = g.patches[id].next {
			q := &g.patches[id]
			if q.instance != h.Instance {
				continue
			}
			d := q.pos.Subtract(h.Position)
			d2 := d.LengthSquared()
			if d2 > g.width*g.width || (blend && g.screen.blocks(h.Position, q.pos)) {
				continue
			}
			if !blend && d2 >= best {
				continue
			}
			cosine := q.normal.Dot(h.Normal)
			if cosine < .65 {
				continue
			}
			err := d2 + (1-cosine)*q.radius*q.radius
			if !blend && err >= best {
				continue
			}
			gap := max(matrix.Abs(d.Dot(h.Normal)), matrix.Abs(d.Dot(q.normal)))
			if gap > q.radius*.30 {
				continue
			}
			if err < best {
				best, closest = err, id
			}
			if blend {
				w := max(0, 1-err/(3.24*q.radius*q.radius))
				w = w * w * cosine
				sum.AddAssign(g.incident[id].Scale(w))
				total += w
			}
		}
	}
	if total > 0 {
		sum = sum.Scale(1 / total)
	} else if blend && closest != 0 {
		sum = g.incident[closest]
	}
	return closest, best, sum
}
func (g *sparse27) admit(h Hit) {
	if len(g.patches) == cap(g.patches) || h.Instance < 0 {
		return
	}
	// Fine near the source, where both incoming light and shadowing vary fastest.
	r := min(g.width*.49, g.cfg.Spacing*(.64+.20*h.Position.Subtract(g.anchor).Length()))
	if _, d, _ := g.query(h, false); d < r*r {
		return
	}
	b := g.bucket(g.key(h.Position, h.Instance))
	id := uint16(len(g.patches))
	g.patches = append(g.patches, sparsePatch27{
		pos: h.Position, normal: h.Normal, rho: h.Albedo, radius: r, instance: h.Instance, next: g.grid[b],
	})
	g.grid[b] = id
}

func (g *sparse27) compile(c Camera, l Light, screen Screen, r *Stats) {
	g.anchor, g.revision, g.screen = l.Position, g.scene.revision, screen
	n := min(g.cfg.Pages*cells, 2600)
	g.patches = make([]sparsePatch27, 1, n+1)
	g.grid = make([]uint16, n*4)
	// Grow from the light and initial view, then trace off-screen
	// continuations. Keep discovery separate from transport samples.
	const seeds = 4096
	hits := make([]Hit, seeds)
	parallel(seeds, func(i int) {
		y := 1 - 2*(scalar(i)+.5)/seeds
		radial := matrix.Sqrt(1 - y*y)
		a := unit(uint32(i)*0x9e3779b9) * 2 * math.Pi
		d := vec{radial * matrix.Cos(a), y, radial * matrix.Sin(a)}
		h, ok := g.scene.Trace(l.Position, d, matrix.FloatMax)
		if !ok {
			h.Instance = -1
		}
		hits[i] = h
	})
	camera := Solver{scene: g.scene, cfg: g.cfg, view: make([]Hit, g.cfg.Width*g.cfg.Height)}
	camera.discover(c)
	r.LightDiscovery = seeds
	r.Discovery += len(camera.view)
	for i := range max(len(camera.view), seeds) {
		if i < seeds {
			g.admit(hits[i])
		}
		if i < len(camera.view) {
			g.admit(camera.view[i])
		}
	}
	for i := 1; i < len(g.patches) && len(g.patches) < cap(g.patches); i++ {
		p := &g.patches[i]
		for j := range 12 {
			r.Fresh++
			h, ok := g.scene.Trace(p.pos.Add(p.normal.Scale(offset)), direction(p.normal, uint32(i), uint32(j)), matrix.FloatMax)
			if ok {
				g.admit(h)
			}
		}
	}
	n = len(g.patches)
	g.rows = make([][sparseFine27]uint16, n)
	unknown, checks := make([]int, n), make([]int, n)
	parallel(n-1, func(j int) {
		i := j + 1
		p := &g.patches[i]
		start := p.pos.Add(p.normal.Scale(offset))
		for k := range sparseFine27 {
			d := direction(p.normal, hash(uint32(i)), uint32(k))
			h, ok := g.scene.Trace(start, d, matrix.FloatMax)
			if !ok || screen.blocks(start, h.Position) {
				continue
			}
			id, _, _ := g.query(h, false)
			if id != 0 {
				// A geometric neighbor across an opaque divider cannot be substituted
				// for this hit, even if its material, instance and normal agree.
				checks[i]++
				if !g.connected(h.Position, h.Normal, id) {
					id = 0
				}
			}
			if id == 0 {
				unknown[i]++
			}
			g.rows[i][k] = id
		}
	})
	r.Fresh += (n - 1) * sparseFine27
	for i, v := range unknown {
		r.Unmapped += v
		r.Discovery += checks[i]
	}
	g.coarsen(r)
	if !g.full {
		g.packed = make([]uint64, n)
		g.visible = make([]bool, n)
	}
	g.direct, g.outgoing, g.incident = make([]vec, n), make([]vec, n), make([]vec, n)
	m := len(g.parents)
	g.restriction, g.step, g.tail = make([]vec, m), make([]vec, m), make([]vec, m)
	g.resident = Stats{Resident: n - 1, Parents: m - 1, Pages: (n - 1 + cells - 1) / cells, TransferRegions: m - 1,
		Bytes: int(unsafe.Sizeof(*g)) + size(g.grid) + size(g.patches) + size(g.rows) + size(g.parents) + size(g.outgoing) + size(g.incident) + size(g.direct) + size(g.restriction) + size(g.step) + size(g.tail) + size(g.visible) + size(g.packed)}
	r.Rebuilt = 1
}

// Restrict patches to coarser clusters on the same instance. A parent
// shares an outgoing radiance estimate for hops 2–5. Its stochastic row
// samples each child in proportion to its contribution to the average.
func (g *sparse27) coarsen(r *Stats) {
	n := len(g.patches)
	type group struct {
		head  int
		count int
	}
	groups := make([]group, 1, n)
	next := make([]int, n)
	ids := make(map[address]uint16, n)
	pitch := g.width * .85
	for i := 1; i < n; i++ {
		p := &g.patches[i]
		key, _, _ := cell(Hit{Position: p.pos, Normal: p.normal, Instance: p.instance}, pitch, false)
		id := ids[key]
		if id != 0 {
			r.Discovery++
			if !g.connected(p.pos, p.normal, uint16(groups[id].head)) {
				id = 0
			}
		}
		if id == 0 {
			id = uint16(len(groups))
			ids[key] = id
			groups = append(groups, group{})
		}
		p.parent = id
		b := &groups[id]
		next[i], b.head = b.head, i
		b.count++
	}
	g.parents = make([]sparseParent27, len(groups))
	for id := 1; id < len(groups); id++ {
		bucket := groups[id]
		v := &g.parents[id]
		v.count = bucket.count
		k := 0
		for i, child := bucket.head, 1; i != 0; i, child = next[i], child+1 {
			v.rho.AddAssign(g.patches[i].rho)
			for k < child*sparseTail27/bucket.count {
				to := g.rows[i][(k+int(uint32(id)*113%sparseFine27))%sparseFine27]
				v.row[k] = g.patches[to].parent
				k++
			}
		}
		v.rho = v.rho.Scale(1 / scalar(bucket.count))
	}
}

// Lift the segment off the tangent plane to avoid rejecting neighbors
// across small bumps. This local proxy can still miss a thin barrier
// entirely inside the lift, or reject a valid near-neighbor at a corner.
func (g *sparse27) connected(p, n vec, id uint16) bool {
	q := &g.patches[id]
	e := min(q.radius*.25, p.Subtract(q.pos).Length()*.25)
	a, b := p.Add(n.Scale(e)), q.pos.Add(q.normal.Scale(e))
	return !g.scene.Occluded(a, b.Subtract(a), .99999) && !g.screen.blocks(a, b)
}

func (g *sparse27) solve() {
	clear(g.restriction)
	for i := 1; i < len(g.patches); i++ {
		g.restriction[g.patches[i].parent].AddAssign(g.direct[i])
	}
	for i := 1; i < len(g.parents); i++ {
		g.restriction[i] = g.restriction[i].Scale(1 / scalar(g.parents[i].count))
	}
	// Repeated application in Horner form. The tail carries four terms
	// after the direct field. Each row sums to at most one before albedo.
	if !g.full {
		g.packedSolve()
		return
	}
	a, b := g.tail, g.step
	copy(a, g.restriction)
	for range depth - 1 {
		for i := 1; i < len(g.parents); i++ {
			var sum vec
			p := &g.parents[i]
			for _, id := range p.row {
				sum.AddAssign(a[id])
			}
			b[i] = sum.Scale(1.0 / sparseTail27)
		}
		for i := 1; i < len(g.parents); i++ {
			a[i] = g.restriction[i].Add(g.parents[i].rho.Multiply(b[i]))
		}
	}
	for i := 1; i < len(g.patches); i++ {
		p := &g.patches[i]
		g.outgoing[i] = g.direct[i].Add(p.rho.Multiply(b[p.parent]))
	}
	parallel(len(g.patches)-1, func(j int) {
		i := j + 1
		var sum vec
		for _, id := range g.rows[i] {
			sum.AddAssign(g.outgoing[id])
		}
		g.incident[i] = sum.Scale(1.0 / sparseFine27)
	})
}

// Accumulate RGB with a single integer gather and add. 14-bit positive
// values plus 7 carry bits per channel accommodate all 128 samples.
// Recompute the shared scale at each bounce from a conservative peak
// so that direct light, radiosity and filter values remain bounded.
func sparsePack27(v vec, scale scalar) uint64 {
	x, y, z := v[0]*scale, v[1]*scale, v[2]*scale
	return uint64(x+.5) | uint64(y+.5)<<21 | uint64(z+.5)<<42
}
func sparseUnpack27(x uint64, inv scalar) vec {
	const mask = (1 << 21) - 1
	return vec{scalar(x&mask) * inv, scalar((x>>21)&mask) * inv, scalar(x>>42) * inv}
}
func sparsePeak27(v vec) scalar { return max(v[0], v[1], v[2]) }

func (g *sparse27) packedSolve() {
	a, b := g.tail, g.step
	var peak scalar
	for i := 1; i < len(g.parents); i++ {
		a[i] = g.restriction[i]
		peak = max(peak, sparsePeak27(a[i]))
	}
	for k := range depth - 1 {
		scale := 16383 / max(peak, 1e-12)
		for i := 1; i < len(g.parents); i++ {
			g.packed[i] = sparsePack27(a[i], scale)
		}
		inv := 1 / (sparseTail27 * scale)
		peak = 0
		for i := 1; i < len(g.parents); i++ {
			p := &g.parents[i]
			var sum uint64
			for _, id := range p.row {
				sum += g.packed[id]
			}
			b[i] = sparseUnpack27(sum, inv)
			if k != depth-2 {
				a[i] = g.restriction[i].Add(p.rho.Multiply(b[i]))
				peak = max(peak, sparsePeak27(a[i]))
			}
		}
	}
	peak = 0
	for i := 1; i < len(g.patches); i++ {
		p := &g.patches[i]
		g.outgoing[i] = g.direct[i].Add(p.rho.Multiply(b[p.parent]))
		peak = max(peak, sparsePeak27(g.outgoing[i]))
	}
	scale := 16383 / max(peak, 1e-12)
	for i := 1; i < len(g.patches); i++ {
		g.packed[i] = sparsePack27(g.outgoing[i], scale)
	}
	inv := 1 / (sparseFine27 * scale)
	parallel(len(g.patches)-1, func(j int) {
		var sum uint64
		for _, id := range g.rows[j+1] {
			sum += g.packed[id]
		}
		g.incident[j+1] = sparseUnpack27(sum, inv)
	})
}

func (g *sparse27) Update(c Camera, l Light, screen Screen) Stats {
	start := time.Now()
	r := Stats{}
	moved := l.Position != g.light.Position
	rebuild := g.patches == nil || g.revision != g.scene.revision || screen != g.screen
	if !rebuild && moved {
		// Crossing a barrier can expose a previously disconnected component.
		r.Discovery++
		rebuild = g.scene.Occluded(g.light.Position, l.Position.Subtract(g.light.Position), 1) || screen.blocks(g.light.Position, l.Position) || l.Position.Subtract(g.anchor).LengthSquared() > 36
	}
	if rebuild {
		g.compile(c, l, screen, &r)
	}
	r.Resident, r.Parents, r.Pages, r.Bytes, r.TransferRegions = g.resident.Resident, g.resident.Parents, g.resident.Pages, g.resident.Bytes, g.resident.TransferRegions
	ready := time.Now()
	r.DiscoverTime = ready.Sub(start)
	old := g.light
	g.light = l
	old.Power, l.Power = vec{1, 1, 1}, vec{1, 1, 1}
	if rebuild || old != l || g.pending != 0 {
		g.phase = (g.phase + 1) % 3
		// Recompute geometry factors immediately for every patch. Share a
		// visibility result for at most two more frames on smooth motion.
		all := g.full || rebuild || (!moved && g.pending == 0) || l.U != (vec{}) || old.U != (vec{}) || l.Position.Subtract(old.Position).LengthSquared() > .04
		if all {
			g.pending = 0
		} else if moved {
			g.pending = 2
		} else {
			g.pending--
		}
		s := Solver{scene: g.scene, Screen: screen}
		parallel(len(g.patches)-1, func(j int) {
			i := j + 1
			p := &g.patches[i]
			if g.full || l.U != (vec{}) {
				g.direct[i] = s.direct(p.pos, p.normal, p.rho, l, hash(uint32(i)))
				return
			}
			start := p.pos.Add(p.normal.Scale(offset))
			d := l.Position.Subtract(start)
			a := p.normal.Dot(d)
			if all || i%3 == g.phase {
				g.visible[i] = a > 0 && !g.scene.Occluded(start, d, .99999) && !screen.blocks(start, l.Position)
			}
			if !g.visible[i] || a <= 0 {
				g.direct[i] = vec{}
				return
			}
			r2 := max(scalar(.01), d.LengthSquared())
			g.direct[i] = p.rho.Scale(a / (math.Pi * r2 * matrix.Sqrt(r2)))
		})
		r.Direct = len(g.patches) - 1
		traced := time.Now()
		r.TraceTime = traced.Sub(ready)
		g.solve()
		r.LightingTime = time.Since(traced)
		r.Active = r.Resident
		r.Edges = r.Resident * sparseFine27
		r.TransferEdges = r.Edges + r.Parents*sparseTail27*(depth-1)
	}
	r.Total = time.Since(start)
	return r
}
func (g *sparse27) Lookup(h Hit) (vec, bool) {
	if len(g.patches) == 0 {
		return vec{}, false
	}
	id, _, sum := g.query(h, true)
	return sum.Multiply(h.Albedo).Multiply(g.light.Power), id != 0
}
