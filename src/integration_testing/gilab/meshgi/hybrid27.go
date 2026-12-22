package meshgi

import (
	"math"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
)

// The hybrid stores sampled directions as donor indices. The cheap path
// reevaluates a short prefix every update. A rotating cohort measures the
// residual of that prefix against the entire row on the SAME input field.
// No extra BVH gather is needed. Keep source power outside the solve.
const (
	hyTaps27   = 384
	hyPrefix27 = 24
	hyTail27   = 64
)

type hyPoint27 struct {
	pos, normal, rho vec
	instance         int
	next             uint16
}
type hybrid27 struct {
	w                                          *Scene
	cfg                                        Config
	nodes                                      []hyPoint27
	table                                      []uint16
	rows                                       [][hyTaps27]uint16
	direct, bounce, scratch, correction, field []vec
	screen                                     Screen
	lamp                                       Light
	revision                                   uint64
	anchor                                     vec
	pitch                                      scalar
	tick, pending                              int
	full, preview, fine                        bool
}

func newHybrid27(w *Scene, cfg Config) Operator27 {
	return &hybrid27{w: w, cfg: cfg, pitch: cfg.Spacing * .73}
}

// Hash the tangent-plane cell. Each bucket can contain several layers,
// including different sides of the same wall.
func (g *hybrid27) key(p, n vec, instance int) (address, scalar, scalar) {
	k, x, y := cell(Hit{Position: p, Normal: n, Instance: instance}, g.pitch, false)
	k.z = 0
	return k, x, y
}
func (g *hybrid27) bucket(a address) int { return int(a.hash() % uint32(len(g.table))) }

func (g *hybrid27) add(h Hit) {
	if h.Instance < 0 || len(g.nodes) == cap(g.nodes) {
		return
	}
	k, _, _ := g.key(h.Position, h.Normal, h.Instance)
	b := g.bucket(k)
	for i := g.table[b]; i != 0; i = g.nodes[i].next {
		p := &g.nodes[i]
		if p.instance != h.Instance || p.normal.Dot(h.Normal) < .89 {
			continue
		}
		pk, _, _ := g.key(p.pos, p.normal, p.instance)
		if pk == k && matrix.Abs(p.pos.Subtract(h.Position).Dot(h.Normal)) < .24*g.pitch {
			return
		}
	}
	g.nodes = append(g.nodes, hyPoint27{h.Position, h.Normal, h.Albedo, h.Instance, g.table[b]})
	g.table[b] = uint16(len(g.nodes) - 1)
}

// At a measured endpoint, use nearest-neighbor transport. At display time,
// reconstruct the incident field and apply the actual hit reflectance.
func (g *hybrid27) find(h Hit, display bool) (uint16, vec) {
	k, x, y := g.key(h.Position, h.Normal, h.Instance)
	var sum vec
	var weight scalar
	best := scalar(8)
	var id uint16
	inv := 1 / (g.pitch * g.pitch)
	u, v := floor(x-.5), floor(y-.5)
	for pass := range 2 {
		for j := range int32(2 + 2*pass) {
			for i := range int32(2 + 2*pass) {
				if pass == 1 && i > 0 && i < 3 && j > 0 && j < 3 {
					continue
				}
				k.u, k.v = u+i-int32(pass), v+j-int32(pass)
				for slot := g.table[g.bucket(k)]; slot != 0; slot = g.nodes[slot].next {
					p := &g.nodes[slot]
					if p.instance != h.Instance {
						continue
					}
					d := p.pos.Subtract(h.Position)
					ds := d.LengthSquared() * inv
					if ds > best && !display || ds > 7 {
						continue
					}
					dot := h.Normal.Dot(p.normal)
					if dot < .7 || matrix.Abs(d.Dot(h.Normal)) > g.pitch*.3 || matrix.Abs(d.Dot(p.normal)) > g.pitch*.3 {
						continue
					}
					pk, _, _ := g.key(p.pos, p.normal, p.instance)
					if k != pk {
						continue
					}
					dist := ds + 3*(1-dot)
					if dist < best {
						best, id = dist, slot
					}
					if display {
						f := 1 / (.3 + dist)
						f *= f
						sum.AddAssign(g.field[slot].Scale(f))
						weight += f
					}
				}
			}
		}
		if id != 0 && (!display || best < .55) {
			break
		}
	}
	if weight != 0 {
		sum = sum.Scale(1 / weight)
	}
	return id, sum
}
func (g *hybrid27) Lookup(h Hit) (vec, bool) {
	if len(g.nodes) == 0 || g.revision != g.w.revision {
		return vec{}, false
	}
	i, v := g.find(h, true)
	return v.Multiply(h.Albedo).Multiply(g.lamp.Power), i != 0
}

func (g *hybrid27) compile(c Camera, l Light, screen Screen, st *Stats) {
	g.revision, g.screen, g.anchor = g.w.revision, screen, l.Position
	n := min(6400, g.cfg.Pages*cells)
	cfg := g.cfg
	if g.fine {
		n = min(12288, g.cfg.Pages*cells)
		cfg.Width *= 2
		cfg.Height *= 2
	}
	g.nodes = make([]hyPoint27, 1, n+1)
	g.table = make([]uint16, n*4)
	s := Solver{scene: g.w, cfg: cfg, view: make([]Hit, cfg.Width*cfg.Height)}
	s.discover(c)
	st.Discovery = len(s.view)
	for _, h := range s.view {
		g.add(h)
	}
	// Include direct-light surfaces and the environment around the eye, even
	// when absent from the view. Trace another layer for hidden participants.
	const count = 12288
	seeds := make([]Hit, count)
	// Distribute a portion of the discovery rays across instances. A second
	// room need not be visible from either primary origin at construction.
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
	parallel(count, func(i int) {
		y := 1 - 2*(scalar(i/2)+.5)/(count/2)
		rad := matrix.Sqrt(1 - y*y)
		a := unit(uint32(i/2)*0x9e3779b9) * 2 * math.Pi
		d := vec{rad * matrix.Cos(a), y, rad * matrix.Sin(a)}
		start := l.Position
		if i%2 == 1 {
			start = c.Eye
			if i%4 == 3 {
				start = centers[i/4%len(centers)]
			}
		}
		h, ok := g.w.Trace(start, d, matrix.FloatMax)
		if !ok {
			h.Instance = -1
		}
		seeds[i] = h
	})
	st.LightDiscovery += count / 2
	st.Discovery += count / 2
	for _, h := range seeds {
		g.add(h)
	}
	n = len(g.nodes)
	if n > 1 {
		parallel(count, func(i int) {
			p := &g.nodes[1+i%(n-1)]
			h, ok := g.w.Trace(p.pos.Add(p.normal.Scale(offset)), direction(p.normal, uint32(i+1), 53), matrix.FloatMax)
			if !ok {
				h.Instance = -1
			}
			seeds[i] = h
		})
		st.Fresh += count
		for _, h := range seeds {
			g.add(h)
		}
	}
	n = len(g.nodes)
	g.rows = make([][hyTaps27]uint16, n)
	gaps := make([]int, n)
	checks := make([]int, n)
	parallel(n-1, func(j int) {
		i := j + 1
		p := &g.nodes[i]
		start := p.pos.Add(p.normal.Scale(offset))
		for k := range hyTaps27 {
			d := direction(p.normal, hash(uint32(i)), uint32(k))
			h, ok := g.w.Trace(start, d, matrix.FloatMax)
			if !ok || screen.blocks(start, h.Position) {
				continue
			}
			id, _ := g.find(h, false)
			if id == 0 || screen.blocks(start, g.nodes[id].pos) {
				gaps[i]++
				continue
			}
			// Snapping the endpoint to a donor must not tunnel through a
			// divider that neither the sampled path nor the light intersects.
			q := &g.nodes[id]
			// An unlifted chord cuts into convex tessellated surfaces.
			// Limit the lift by both separation and spatial resolution.
			lift := max(offset, min(g.pitch*.2, h.Position.Subtract(q.pos).Length()*.25))
			a := h.Position.Add(h.Normal.Scale(lift))
			b := q.pos.Add(q.normal.Scale(lift))
			checks[i]++
			if screen.blocks(a, b) || g.w.Occluded(a, b.Subtract(a), .99999) {
				gaps[i]++
				continue
			}
			g.rows[i][k] = id
		}
	})
	for _, v := range checks {
		st.Discovery += v
	}
	for _, v := range gaps {
		st.Unmapped += v
	}
	st.Fresh += (n - 1) * hyTaps27
	st.Rebuilt = 1
	g.direct = make([]vec, n)
	g.bounce = make([]vec, n)
	g.scratch = make([]vec, n)
	g.correction = make([]vec, n)
	g.field = make([]vec, n)
}

func (g *hybrid27) solve(l Light, all bool, st *Stats) {
	n := len(g.nodes) - 1
	lamp := l
	lamp.Power = vec{1, 1, 1}
	s := Solver{scene: g.w, Screen: g.screen}
	// Four interleaved sets of shadow samples. A large or discontinuous
	// source edit refreshes all sets before the first propagation.
	phase := g.tick & 3
	every := 4
	if all {
		every = 1
		phase = 0
	}
	jobs := (n + every - 1 - phase) / every
	parallel(jobs, func(j int) {
		i := 1 + j*every + phase
		p := &g.nodes[i]
		g.direct[i] = s.direct(p.pos, p.normal, p.rho, lamp, hash(uint32(i)))
	})
	st.Direct = jobs
	st.Active = n
	// Finite Neumann series, D + T(D + T(...)), with short prefix control.
	// Entry zero is black, including for all escaped and uncovered directions.
	copy(g.bounce, g.direct)
	taps := hyPrefix27
	if all && !g.preview {
		taps = hyTail27
	}
	for range depth - 1 {
		parallel(n, func(j int) {
			i := 1 + j
			var v vec
			for _, id := range g.rows[i][:taps] {
				v.AddAssign(g.bounce[id])
			}
			g.scratch[i] = g.direct[i].Add(v.Scale(1 / scalar(taps)).Multiply(g.nodes[i].rho))
		})
		g.bounce, g.scratch = g.scratch, g.bounce
	}
	parallel(n, func(j int) {
		i := j + 1
		var prefix vec
		row := &g.rows[i]
		for _, id := range row[:hyPrefix27] {
			prefix.AddAssign(g.bounce[id])
		}
		control := prefix.Scale(1.0 / hyPrefix27)
		if !g.preview && (all || j&3 == phase) {
			measured := prefix
			for _, id := range row[hyPrefix27:] {
				measured.AddAssign(g.bounce[id])
			}
			g.correction[i] = measured.Scale(1.0 / hyTaps27).Subtract(control)
		}
		g.field[i] = control.Add(g.correction[i])
		for k := range 3 {
			g.field[i][k] = max(0, g.field[i][k])
		}
	})
	st.Edges = n * ((depth-1)*taps + hyPrefix27)
	if !g.preview {
		st.Edges += jobs * (hyTaps27 - hyPrefix27)
		st.Corrected = jobs
	}
}

func (g *hybrid27) Update(c Camera, l Light, screen Screen) Stats {
	start := time.Now()
	var st Stats
	reset := len(g.nodes) == 0 || g.revision != g.w.revision || screen != g.screen
	change := l
	change.Power = g.lamp.Power
	moving := change != g.lamp
	if !reset && moving && l.Position != g.lamp.Position {
		reset = l.Position.Subtract(g.anchor).LengthSquared() > 36 || screen.blocks(g.lamp.Position, l.Position) || g.w.Occluded(g.lamp.Position, l.Position.Subtract(g.lamp.Position), 1)
		st.LightDiscovery++
	}
	if reset {
		g.compile(c, l, screen, &st)
	}
	ready := time.Now()
	if reset || moving || g.pending != 0 {
		all := reset || !moving || g.full || l.U != (vec{}) || g.lamp.U != (vec{}) || l.Spot != g.lamp.Spot || l.Position.Subtract(g.lamp.Position).LengthSquared() > .04
		g.solve(l, all, &st)
		g.pending = 0
		if !all {
			g.pending = 1
		}
		g.tick++
	}
	g.lamp = l
	st.Resident = len(g.nodes) - 1
	st.Pages = (st.Resident + cells - 1) / cells
	st.Bytes = int(unsafe.Sizeof(*g)) + size(g.nodes) + size(g.table) + size(g.rows) + size(g.direct) + size(g.bounce) + size(g.scratch) + size(g.correction) + size(g.field)
	st.DiscoverTime = ready.Sub(start)
	st.Total = time.Since(start)
	st.LightingTime = st.Total - st.DiscoverTime
	return st
}
