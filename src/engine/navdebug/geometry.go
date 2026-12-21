package navdebug

import (
	"math"

	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/agents"
	"kaijuengine.com/matrix"
)

type pos = nav.Position
type color = matrix.Color

var (
	walk    = color{.05, .91, .37, .42}
	swim    = color{.06, .45, 1, .55}
	edge    = color{.6, 1, .82, .9}
	cut     = color{1, .022, .045, 1}
	door    = color{1, .30, .008, 1}
	dormant = color{1, .72, .37, .45}
	path    = color{.005, .76, 1, 1}
	outline = color{.008, .018, .046, .8}
	gold    = color{1, .91, .08, 1}
	violet  = color{.82, .32, 1, 1}
)

type painter struct {
	lo, hi       pos
	emit         func(Primitive)
	count, limit int
	truncated    bool
	visible      func(Primitive) bool
}

func (p *painter) draw(t Primitive) {
	if p.truncated {
		return
	}
	for i := range 3 {
		if max(t.A[i], t.B[i], t.C[i]) < p.lo[i] || min(t.A[i], t.B[i], t.C[i]) > p.hi[i] {
			return
		}
	}
	if p.visible != nil && !p.visible(t) {
		return
	}
	if min(t.A[1], t.B[1], t.C[1]) < p.lo[1] || max(t.A[1], t.B[1], t.C[1]) > p.hi[1] {
		ClipHeight(t, p.lo[1], p.hi[1], p.send)
		return
	}
	p.send(t)
}

func (p *painter) send(t Primitive) {
	if p.count >= p.limit {
		p.truncated = true
		return
	}
	p.count++
	p.emit(t)
}

// ClipHeight emits the portion of a line or triangle inside the closed height
// interval. The preview overlay and its picking geometry share this cut.
func ClipHeight(t Primitive, minY, maxY float32, emit func(Primitive)) {
	var verts, scratch [6]pos
	verts[0], verts[1], verts[2] = t.A, t.B, t.C
	n := 3
	if t.Width > 0 {
		n = 2
	}
	for i, y := range []float32{minY, maxY} {
		inside := func(v pos) bool {
			if i == 0 {
				return v[1] >= y
			}
			return v[1] <= y
		}
		k := 0
		prev := verts[n-1]
		for j, v := range verts[:n] {
			if (j > 0 || t.Width == 0) && inside(v) != inside(prev) {
				scratch[k] = prev.Add(v.Subtract(prev).Scale((y - prev[1]) / (v[1] - prev[1])))
				scratch[k][1] = y
				k++
			}
			if inside(v) {
				scratch[k] = v
				k++
			}
			prev = v
		}
		if k < 2 {
			return
		}
		n, verts = k, scratch
	}
	if t.Width > 0 {
		emit(Primitive{verts[0], verts[1], verts[1], t.Color, t.Width})
		return
	}
	for i := 2; i < n; i++ {
		emit(Primitive{verts[0], verts[i-1], verts[i], t.Color, 0})
	}
}
func (p *painter) line(a, b pos, w float32, c color) { p.draw(Primitive{a, b, b, c, w}) }
func (p *painter) tri(a, b, d pos, c color)          { p.draw(Primitive{a, b, d, c, 0}) }
func lift(v pos, h float32) pos                      { v[1] += h; return v }
func (p *painter) ring(v pos, r, w float32, c color) {
	prev := v.Add(pos{r, 0, 0})
	for i := 1; i <= 24; i++ {
		a := float64(i) * math.Pi / 12
		next := v.Add(pos{r * float32(math.Cos(a)), 0, r * float32(math.Sin(a))})
		p.line(prev, next, w, c)
		prev = next
	}
}
func (p *painter) marker(v pos, c color) {
	p.ring(lift(v, .12), .24, 3, c)
	p.stroke(lift(v, .12), lift(v, .72), c)
}
func (p *painter) stroke(a, b pos, c color) {
	p.line(a, b, 7, outline)
	p.line(a, b, 4, c)
}
func (p *painter) arrow(a, b pos, c color) {
	d := b.Subtract(a)
	if d.Length() < 1e-4 {
		return
	}
	p.line(a, b, 3, c)
	d = d.Normal().Scale(min(.22, d.Length()*.35))
	x := d.Cross(pos{0, 1, 0}).Scale(.55)
	p.line(b, b.Subtract(d).Add(x), 3, c)
	p.line(b, b.Subtract(d).Subtract(x), 3, c)
}
func (p *painter) box(b nav.Box, c color, fill bool) {
	m := matrix.QuaternionFromEuler(nav.ToVec3(b.Rotation)).ToMat4()
	var points [8]pos
	for i := range points {
		v := b.Half
		for j := range v {
			if i&(1<<j) == 0 {
				v[j] = -v[j]
			}
		}
		points[i] = b.Center.Add(nav.PositionFromVec3(m.TransformPoint(nav.ToVec3(v))))
		for j := range 3 {
			if i&(1<<j) != 0 {
				p.line(points[i], points[i^(1<<j)], 2, c)
			}
		}
	}
	if fill {
		c[3] = .15
		for _, face := range [][4]int{{0, 1, 3, 2}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 3, 7, 6}, {0, 2, 6, 4}, {1, 3, 7, 5}} {
			a, b, d, e := points[face[0]], points[face[1]], points[face[2]], points[face[3]]
			p.tri(a, b, d, c)
			p.tri(a, d, e, c)
		}
	}
}
func (p *painter) route(a, b pos, r nav.Route, from int) {
	c := path
	if r.Status == nav.Pending || r.Status == nav.Partial {
		c = gold
	}
	for i := max(0, from); i < len(r.Points); i++ {
		q := r.Points[i]
		if a != q {
			p.stroke(lift(a, .14), lift(q, .14), c)
		}
		a = q
	}
	if r.Status == nav.Blocked || r.Status == nav.Unreachable {
		length := b.Subtract(a).Length()
		steps := max(1, int(min(200, length*2)))
		d := b.Subtract(a).Scale(1 / float32(steps))
		for range steps {
			p.stroke(lift(a, .14), lift(a.Add(d.Scale(.60)), .14), cut)
			a = a.Add(d)
		}
		return
	}
}
func (p *painter) agent(f Frame, a agents.Agent) {
	o := f.Options
	if a.Profile != "" && a.Profile != o.Profile {
		return
	}
	v := lift(a.Position, .1)
	if o.Agents {
		p.ring(v, .18, 3, violet)
		if a.Request != 0 {
			p.marker(a.Goal, violet)
		}
	}
	if o.Clearance && f.Runtime != nil {
		if profile, ok := f.Runtime.Profile(o.Profile); ok {
			top := lift(v, profile.Height)
			p.ring(v, profile.Radius, 2, edge)
			p.ring(top, profile.Radius, 2, edge)
			r := profile.Radius
			for _, off := range []pos{{r, 0, 0}, {-r, 0, 0}, {0, 0, r}, {0, 0, -r}} {
				p.line(v.Add(off), top.Add(off), 1, edge)
			}
		}
	}
	if a.Request == 0 {
		return
	}
	var s agents.SteeringSample
	if f.World != nil {
		s, _ = f.World.Steering(a.ID)
	}
	if o.Avoidance {
		v = lift(v, .3)
		p.arrow(v, v.Add(s.Desired), gold)
		p.arrow(v, v.Add(s.Avoided), violet)
		p.arrow(v, v.Add(a.Velocity), path)
	}
	if o.Paths && f.Runtime != nil && a.Status != nav.Arrived {
		p.route(a.Position, a.Goal, f.Runtime.Result(a.Request), max(s.Waypoint, 1))
	}
}

// Visit emits the same bounded primitives consumed by the Vulkan overlay.
// It reports whether the headless primitive budget truncated the output.
func Visit(f Frame, lo, hi nav.Position, visit func(Primitive)) bool {
	p := painter{limit: 500000, emit: visit}
	p.visitFrame(f, lo, hi, new(diagnosticCache))
	return p.truncated
}
func (p *painter) visitFrame(f Frame, lo, hi pos, cache *diagnosticCache) {
	o := f.Options
	if !o.Visible || p.emit == nil {
		return
	}
	if o.MinY != 0 || o.MaxY != 0 {
		lo[1] = max(o.MinY, lo[1])
		hi[1] = min(o.MaxY, hi[1])
	}
	for i := range lo {
		lo[i] = max(lo[i], -1e6)
		hi[i] = min(hi[i], 1e6)
		if lo[i] > hi[i] {
			return
		}
	}
	if f.Runtime == nil && f.World != nil {
		f.Runtime = f.World.Runtime()
	}
	if f.Source != nil {
		if f.Cuts == nil {
			f.Cuts = f.Source.Cuts
		}
		if f.Links == nil {
			f.Links = f.Source.Links
		}
	}
	p.lo, p.hi = lo, hi
	if o.Cuts {
		for _, b := range f.Cuts {
			p.box(b, cut, false)
		}
	}
	if o.Silhouettes {
		show := func(s agents.Silhouette) {
			if s.Blocking {
				p.box(s.Box, door, true)
			} else {
				p.box(s.Box, dormant, false)
			}
		}
		if f.Silhouettes == nil && f.World != nil {
			f.World.VisitSilhouettes(show)
		}
		for _, s := range f.Silhouettes {
			show(s)
		}
	}
	if o.Paths {
		if f.Probe == nil && f.Start == nil {
			ink := color{.68, .84, 1, .88}
			for _, r := range f.Routes {
				for i, stop := range r.Stops {
					a := lift(stop.Position, .105)
					p.ring(a, .12, 2, ink)
					if i < len(r.Legs) {
						for _, segment := range r.Legs[i] {
							b := lift(segment.End, .105)
							p.line(a, b, 2, ink)
							a = b
						}
					}
				}
			}
		}
		if f.Start != nil {
			p.marker(*f.Start, color{.15, 1, .04, 1})
		}
		if f.Goal != nil {
			p.marker(*f.Goal, gold)
		}
		if f.Probe != nil && f.Start != nil && f.Goal != nil {
			p.route(*f.Start, *f.Goal, *f.Probe, 0)
		}
		for _, l := range f.Links {
			a, b := lift(l.Start, .2), lift(l.End, .2)
			p.arrow(a, b, violet)
			if l.Bidirectional {
				p.arrow(b, a, violet)
			}
		}
	}
	if o.Agents || o.Clearance || o.Avoidance || o.Paths {
		if f.Agents == nil && f.World != nil {
			f.World.VisitAgents(func(a agents.Agent) { p.agent(f, a) })
		}
		for _, a := range f.Agents {
			p.agent(f, a)
		}
	}
	if f.Runtime == nil {
		return
	}
	if o.Walk || o.Swim || o.Edges {
		f.Runtime.VisitPolygons(o.Profile, lo, hi, func(poly []pos, area uint8) {
			if len(poly) < 3 {
				return
			}
			c := walk
			if area == nav.Swim {
				c = swim
			}
			if area == nav.Swim && o.Swim || area == nav.Walk && o.Walk {
				for i := 2; i < len(poly); i++ {
					p.tri(lift(poly[0], .045), lift(poly[i-1], .045), lift(poly[i], .045), c)
				}
			}
			if o.Edges {
				for i, a := range poly {
					p.line(lift(a, .058), lift(poly[(i+1)%len(poly)], .058), 1.35, edge)
				}
			}
		})
	}
	p.advanced(f, cache)
}
