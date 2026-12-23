package meshgi

import (
	"math"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
)

// A firstLayer integrates reflected direct radiance over the hemisphere
// at each receiver. Output is irradiance divided by pi at unit lamp power.
// The fixed solver supplies later bounces and applies receiver albedo once.
type firstLayer interface {
	Evaluate(Light, []vec, *Stats)
	Bytes() int
}

const tailDirections = 64

type fixedTransport struct {
	wide                bool
	scene               *Scene
	cfg                 Config
	mode                string
	screen              Screen
	revision            uint64
	light               Light
	layer               firstLayer
	sites               []Hit
	keys                []address
	heads, next         []uint16
	rows                [][tailDirections]uint16
	first, total, other []vec
	packed              []uint64
	bytes               int
}

func (g *fixedTransport) add(h Hit) {
	if h.Instance < 0 {
		return
	}
	key, x, y := cell(h, g.cfg.Spacing, false)
	b := int(key.hash() % uint32(len(g.heads)))
	for id := g.heads[b]; id != 0; id = g.next[id-1] {
		i := id - 1
		if g.keys[i] != key {
			continue
		}
		p := g.sites[i]
		if h.Normal.Dot(p.Normal) < .85 || matrix.Abs(h.Position.Subtract(p.Position).Dot(p.Normal)) >= g.cfg.Spacing*.25 {
			continue
		}
		// Prefer the most central measured point for bilinear reconstruction.
		_, u, v := cell(p, g.cfg.Spacing, false)
		cx, cy := scalar(key.u)+.5, scalar(key.v)+.5
		if (x-cx)*(x-cx)+(y-cy)*(y-cy) < (u-cx)*(u-cx)+(v-cy)*(v-cy) {
			g.sites[i] = h
		}
		return
	}
	if len(g.sites) == cap(g.sites) {
		return
	}
	g.sites = append(g.sites, h)
	g.keys = append(g.keys, key)
	g.next = append(g.next, g.heads[b])
	g.heads[b] = uint16(len(g.sites))
}

func (g *fixedTransport) lookup(h Hit, values []vec) (vec, bool) {
	if g.layer == nil || g.revision != g.scene.revision {
		return vec{}, false
	}
	k, x, y := cell(h, g.cfg.Spacing, false)
	x -= .5
	y -= .5
	var sum vec
	var mass scalar
	for j := range int32(2) {
		k.v = floor(y) + j
		for i := range int32(2) {
			k.u = floor(x) + i
			for id := g.heads[k.hash()%uint32(len(g.heads))]; id != 0; id = g.next[id-1] {
				at := id - 1
				if g.keys[at] != k {
					continue
				}
				p := &g.sites[at]
				if h.Normal.Dot(p.Normal) <= .85 || matrix.Abs(h.Position.Subtract(p.Position).Dot(p.Normal)) >= g.cfg.Spacing*.25 || g.screen.blocks(h.Position, p.Position) {
					continue
				}
				w := (1 - matrix.Abs(x-scalar(k.u))) * (1 - matrix.Abs(y-scalar(k.v)))
				mass += w
				sum.AddAssign(values[at].Scale(w))
				break
			}
		}
	}
	if mass <= 0 {
		return vec{}, false
	}
	return sum.Multiply(h.Albedo).Multiply(g.light.Power).Scale(1 / mass), true
}
func (g *fixedTransport) Lookup(h Hit) (vec, bool)      { return g.lookup(h, g.total) }
func (g *fixedTransport) LookupFirst(h Hit) (vec, bool) { return g.lookup(h, g.first) }
func (g *fixedTransport) Samples(dst []Sample) []Sample {
	dst = dst[:0]
	for i, h := range g.sites {
		dst = append(dst, Sample{Position: h.Position, Normal: h.Normal, Instance: h.Instance, Albedo: h.Albedo, Indirect: g.total[i].Multiply(g.light.Power)})
	}
	return dst
}

// Multiple views cover both sides of free standing objects. Add point-source,
// local environment and instance probes to reach off-screen components.
// No light values or reference samples are used in admission.
func (g *fixedTransport) receivers(c Camera, l Light, st *Stats) {
	limit := min(6144, g.cfg.Pages*cells)
	if g.wide {
		limit = min(12288, g.cfg.Pages*cells)
	}
	g.sites = make([]Hit, 0, limit)
	g.keys = make([]address, 0, limit)
	g.next = make([]uint16, 0, limit)
	g.heads = make([]uint16, limit*4)
	cfg := g.cfg
	cfg.Width *= 2
	cfg.Height *= 2
	s := Solver{scene: g.scene, cfg: cfg, view: make([]Hit, cfg.Width*cfg.Height)}
	centers := make([]vec, len(g.scene.Instances))
	for i, inst := range g.scene.Instances {
		for _, p := range inst.Mesh.Positions {
			centers[i].AddAssign(p)
		}
		centers[i] = inst.Transform.TransformPoint(centers[i].Scale(1 / scalar(len(inst.Mesh.Positions))))
	}
	const count = 16384
	hits := make([]Hit, count)
	parallel(count, func(i int) {
		a := unit(uint32(i)*0x9e3779b9) * 2 * math.Pi
		y := 1 - 2*(scalar(i)+.5)/count
		r := matrix.Sqrt(1 - y*y)
		origin := l.Position
		if i%2 == 1 {
			origin = centers[i/2%len(centers)]
		}
		h, ok := g.scene.Trace(origin, vec{r * matrix.Cos(a), y, r * matrix.Sin(a)}, matrix.FloatMax)
		if !ok {
			h.Instance = -1
		}
		hits[i] = h
	})
	st.Discovery += count / 2
	st.LightDiscovery += count / 2
	// Interleave the initial camera with the independent seeds, then include
	// a ring of other viewing directions about its look-at point.
	for pass := range 8 {
		v := c
		t := scalar((pass*5)%8) * math.Pi / 4
		d := c.Eye.Subtract(c.Target)
		v.Eye[0] = c.Target[0] + d[0]*matrix.Cos(t) + d[2]*matrix.Sin(t)
		v.Eye[2] = c.Target[2] + d[2]*matrix.Cos(t) - d[0]*matrix.Sin(t)
		// Move exterior probes back toward the interior of closed environments.
		if pass != 0 && (!g.wide || g.mode == "surface") {
			v.Eye = v.Target.Add(v.Eye.Subtract(v.Target).Scale(.62))
		}
		s.discover(v)
		st.Discovery += len(s.view)
		for i, h := range s.view {
			g.add(h)
			if pass == 0 && i < count {
				g.add(hits[i])
			}
		}
	}
	for _, h := range hits {
		g.add(h)
	}
	if g.mode == "surface" {
		g.surfaceSites(st)
	}
}

// The common later-bounce operator stores one compatible surface per
// sampled endpoint. Zero denotes escape, missing coverage or absorption.
func (g *fixedTransport) donor(h Hit) uint16 {
	k, x, y := cell(h, g.cfg.Spacing, false)
	u, v := floor(x-.5), floor(y-.5)
	best := g.cfg.Spacing * g.cfg.Spacing * 3
	var found uint16
	for j := range int32(2) {
		k.v = v + j
		for i := range int32(2) {
			k.u = u + i
			for id := g.heads[k.hash()%uint32(len(g.heads))]; id != 0; id = g.next[id-1] {
				if g.keys[id-1] != k {
					continue
				}
				p := &g.sites[id-1]
				d := h.Position.Subtract(p.Position)
				dist := d.LengthSquared()
				if dist < best && p.Normal.Dot(h.Normal) > .75 && matrix.Abs(d.Dot(p.Normal)) < g.cfg.Spacing*.3 {
					found, best = id, dist
				}
			}
		}
	}
	if found != 0 {
		p := &g.sites[found-1]
		lift := max(offset, min(g.cfg.Spacing*.12, matrix.Sqrt(best)*.2))
		a, b := h.Position.Add(h.Normal.Scale(lift)), p.Position.Add(p.Normal.Scale(lift))
		if g.screen.blocks(a, b) || g.scene.Occluded(a, b.Subtract(a), .99999) {
			return 0
		}
	}
	return found
}

func (g *fixedTransport) compile(c Camera, l Light, screen Screen, st *Stats) {
	g.revision, g.screen = g.scene.revision, screen
	g.receivers(c, l, st)
	n := len(g.sites)
	g.rows = make([][tailDirections]uint16, n)
	lost := make([]int, n)
	parallel(n, func(i int) {
		p := &g.sites[i]
		a := p.Position.Add(p.Normal.Scale(offset))
		for j := range tailDirections {
			dir := direction(p.Normal, hash(uint32(i)+0x4783), uint32(j))
			h, ok := g.scene.Trace(a, dir, matrix.FloatMax)
			if !ok || screen.blocks(a, h.Position) {
				continue
			}
			id := g.donor(h)
			if id == 0 {
				lost[i]++
			}
			g.rows[i][j] = id
		}
	})
	for _, k := range lost {
		st.Unmapped += k
	}
	st.Fresh += n * tailDirections
	st.Discovery += n * tailDirections // conservative bound on substitution checks
	g.first, g.total, g.other = make([]vec, n), make([]vec, n), make([]vec, n)
	g.packed = make([]uint64, n+1)
	g.layer = g.newLayer(l, st)
	g.bytes = int(unsafe.Sizeof(*g)) + size(g.sites) + size(g.keys) + size(g.heads) + size(g.next) + size(g.rows) + size(g.first) + size(g.total) + size(g.other) + size(g.packed) + g.layer.Bytes()
	st.Rebuilt = 1
}

// T maps incident fields to incident fields, applying donor albedo once.
// Repeated substitution yields F + T F + ... + T^4 F. Packed nonnegative
// RGB sums cannot carry across channels with 64 samples per receiver.
func (g *fixedTransport) propagate(st *Stats) {
	n := len(g.sites)
	copy(g.total, g.first)
	for range depth - 1 {
		var peak scalar
		for _, v := range g.total {
			peak = max(peak, sparsePeak27(v))
		}
		scale := 16383 / max(peak, 1e-12)
		for i, h := range g.sites {
			g.packed[i+1] = sparsePack27(g.total[i].Multiply(h.Albedo), scale)
		}
		inv := 1 / (tailDirections * scale)
		parallel(n, func(i int) {
			var sum uint64
			for _, id := range g.rows[i] {
				sum += g.packed[id]
			}
			g.other[i] = g.first[i].Add(sparseUnpack27(sum, inv))
		})
		g.total, g.other = g.other, g.total
	}
	st.TransferEdges = n * tailDirections * (depth - 1)
	st.Edges += st.TransferEdges
}

func (g *fixedTransport) Update(c Camera, l Light, s Screen) Stats {
	start := time.Now()
	var st Stats
	if g.layer == nil || g.screen != s || g.revision != g.scene.revision {
		g.compile(c, l, s, &st)
	}
	st.Resident, st.Bytes = len(g.sites), g.bytes
	st.Pages = (st.Resident + cells - 1) / cells
	old := g.light
	old.Power = l.Power
	g.light = l
	if st.Rebuilt != 0 || old != l {
		st.Active = st.Resident
		l.Power = vec{1, 1, 1}
		st.DiscoverTime = time.Since(start)
		g.layer.Evaluate(l, g.first, &st)
		st.TraceTime = time.Since(start) - st.DiscoverTime
		g.propagate(&st)
		st.LightingTime = time.Since(start) - st.DiscoverTime - st.TraceTime
	}
	st.Total = time.Since(start)
	return st
}
func (g *fixedTransport) newLayer(l Light, st *Stats) firstLayer {
	switch g.mode {
	case "lifted":
		return buildLightFirst(g.scene, g.sites, g.screen, g.cfg.Spacing, true, true, st)
	case "surface":
		return newGuidedGeometry(g.scene, g.sites, g.screen, g.cfg.Spacing, true, st, g.forwardSeeds(l, st))
	case "geometry", "geometryhq", "wide":
		return newGeometryFirst(g.scene, g.sites, g.screen, g.cfg.Spacing, g.mode != "geometry", st)
	case "flux", "fluxhq":
		return newLightFirst(g.scene, g.sites, g.screen, g.cfg.Spacing, g.mode == "fluxhq", st)
	}
	panic("unknown first layer")
}
