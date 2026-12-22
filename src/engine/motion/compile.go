package motion

import (
	"cmp"
	"errors"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

// A basis in target pixels. Keeping both axes handles shear from nested
// nonuniform scales and rotations, including reflected clip rectangles.
type basis struct{ origin, x, y matrix.Vec2 }

func (m basis) point(p matrix.Vec2) matrix.Vec2 {
	return matrix.Vec2{
		m.origin[0] + (m.x[0]*p[0] + m.y[0]*p[1]),
		m.origin[1] + (m.x[1]*p[0] + m.y[1]*p[1]),
	}
}
func (m basis) vector(p matrix.Vec2) matrix.Vec2 { return m.x.Scale(p[0]).Add(m.y.Scale(p[1])) }
func (m basis) local(s *Shape) basis {
	if s.rotation == 0 && s.pivot == (matrix.Vec2{}) {
		return basis{m.point(matrix.Vec2{s.x, s.y}), m.x.Scale(s.scale[0]), m.y.Scale(s.scale[1])}
	}
	a := matrix.Deg2Rad(s.rotation)
	x, y := matrix.Cos(a), matrix.Sin(a)
	n := basis{x: m.vector(matrix.Vec2{x, y}).Scale(s.scale[0]), y: m.vector(matrix.Vec2{-y, x}).Scale(s.scale[1])}
	n.origin = m.point(s.pivot.Add(matrix.Vec2{s.x, s.y})).Subtract(n.vector(s.pivot))
	return n
}

type plane struct {
	n matrix.Vec2
	d matrix.Float
}

func (p plane) distance(v vertex) matrix.Float { return matrix.Vec2Dot(p.n, v.pos) - p.d }
func clipRect(planes []plane, m basis, x, y, w, h matrix.Float) []plane {
	a, b := m.point(matrix.Vec2{x, y}), m.point(matrix.Vec2{x + w, y + h})
	for _, axis := range [2]matrix.Vec2{m.x, m.y} {
		n := matrix.Vec2{-axis[1], axis[0]}
		lo, hi := matrix.Vec2Dot(n, a), matrix.Vec2Dot(n, b)
		planes = append(planes, plane{n, min(lo, hi)}, plane{n.Scale(-1), -max(lo, hi)})
	}
	return planes
}

type frame struct {
	pick        *Geometry
	canvas      *Canvas
	host        *engine.Host
	planes      []plane
	in, out     []vertex
	err         error
	glowSamples int
	animated    bool
	time        float64
}

func (c *Canvas) compile(h *engine.Host, w, height int) error {
	return c.compileRoot(h, w, height, &c.root, nil)
}

func (c *Canvas) compileRoot(h *engine.Host, w, height int, root *Shape, t *float64) error {
	if !(c.width > 0 && c.height > 0 && w > 0 && height > 0) {
		return errors.New("motion: dimensions must be positive")
	}
	width, ht := matrix.Float(w), matrix.Float(height)
	k := min(width/c.width, ht/c.height)
	m := basis{matrix.Vec2{(width - k*c.width) / 2, (ht - k*c.height) / 2}, matrix.Vec2{k, 0}, matrix.Vec2{0, k}}
	if !validPathPoint(m.origin) || k == 0 {
		return errors.New("motion: invalid logical size")
	}
	previous := c.tris
	c.tris = c.tris[:0]
	f := frame{canvas: c, host: h, in: c.clipIn, out: c.clipOut}
	if t != nil {
		f.animated, f.time = true, *t
	}
	f.planes = clipRect(c.planes[:0], m, 0, 0, c.width, c.height)
	f.visit(root, m, 1)
	// Emitting overwrites whole triangles. Only a shortened frame can
	// retain old image references beyond the end of the new slice.
	if len(c.tris) < len(previous) {
		clear(previous[len(c.tris):])
	}
	c.planes, c.clipIn, c.clipOut = f.planes, f.in, f.out
	return f.err
}

func (f *frame) visit(s *Shape, parent basis, opacity matrix.Float) {
	if f.animated && len(s.tracks) > 0 {
		local := *s
		local.sampleTracks(f.time)
		s = &local
	}
	opacity *= s.opacity
	if f.err != nil || s.hidden || opacity <= 0 || s.scale[0] == 0 || s.scale[1] == 0 {
		return
	}
	m := parent.local(s)
	if !validPathPoint(m.origin) || !validPathPoint(m.x) || !validPathPoint(m.y) {
		f.err = errors.New("motion: non-finite transform")
		return
	}
	if f.pick != nil && s.id != "" {
		defer f.pick.record(s, parent, m, len(f.canvas.tris))
	}
	if r := s.clip; r != nil {
		if r[2] <= 0 || r[3] <= 0 {
			return
		}
		n := len(f.planes)
		f.planes = clipRect(f.planes, m, r[0], r[1], r[2], r[3])
		defer func() { f.planes = f.planes[:n] }()
	}
	if s.kind == iGroup {
		less := func(a, b *Shape) int { return cmp.Compare(a.order, b.order) }
		children := s.children
		if !slices.IsSortedFunc(children, less) {
			// Preserve original insertion order even if order values later change.
			children = slices.Clone(children)
			slices.SortStableFunc(children, less)
		}
		for _, child := range children {
			f.visit(child, m, opacity)
		}
		return
	}
	if err := errors.Join(s.fill.err, s.stroke.err, s.effect.err); err != nil {
		f.err = err
		return
	}
	if s.blend < Normal || s.blend > Multiply {
		f.err = errors.New("motion: unknown blend mode")
		return
	}
	if s.kind == iText || s.kind == iImage {
		f.media(s, m, opacity)
		return
	}
	if s.kind == iMesh && (s.path == nil || s.path.Truncated()) {
		f.err = errors.New("motion: nil or truncated path")
		return
	}
	if s.kind != iMesh && (s.w <= 0 || s.h <= 0) {
		return
	}
	fill := s.fill.visible()
	stroke := s.stroke.visible() && s.width > 0
	if f.pick == nil && s.effect.visible() && (fill || stroke) {
		shifted := m
		shifted.origin = m.point(s.offset)
		width := s.width
		if fill {
			width = 0
		}
		f.geometry(s, shifted, opacity, s.effect, width, s.blur)
	}
	if fill {
		f.geometry(s, m, opacity, s.fill, 0, 0)
	}
	if stroke {
		f.geometry(s, m, opacity, s.stroke, s.width, 0)
	}
}

func (p Paint) visible() bool { return p.a[3] > 0 || p.b[3] > 0 }
func (s *Shape) ink(p Paint, opacity matrix.Float) ink {
	a, b := p.a, p.b
	a[3] *= float32(opacity)
	b[3] *= float32(opacity)
	return ink{kind: s.kind, gradient: p.kind, a: a, b: b, blend: s.blend}
}
func (p *ink) vertex(m basis, at, uv, lo, hi matrix.Vec2, coverage matrix.Float) vertex {
	v := vertex{pos: m.point(at), uv: uv, coverage: coverage}
	if p.gradient != 0 {
		for i := range 2 {
			if hi[i] != lo[i] {
				v.grad[i] = (at[i] - lo[i]) / (hi[i] - lo[i])
			}
			if p.gradient == 2 {
				v.grad[i] = 2*v.grad[i] - 1
			}
		}
	}
	return v
}

// A convex clip contains the entire transformed path if all four
// corners of its padded local bounding box are inside every plane.
func (f *frame) contains(m basis, lo, hi matrix.Vec2, pad matrix.Float) bool {
	for _, v := range mediaCorners(matrix.Vec4{lo[0] - pad, lo[1] - pad, hi[0] + pad, hi[1] + pad}) {
		at := vertex{pos: m.point(v)}
		for _, pl := range f.planes {
			if !(pl.distance(at) >= 0) {
				return false
			}
		}
	}
	return true
}

func (f *frame) geometry(s *Shape, m basis, opacity matrix.Float, paint Paint, width, blur matrix.Float) {
	p := s.ink(paint, opacity)
	pixel := 1 / min(m.x.Length(), m.y.Length())
	if s.kind == iMesh {
		lo, hi := s.path.Bounds()
		convert := func(v PathVertex) vertex { return p.vertex(m, v.Position, matrix.Vec2{}, lo, hi, v.Coverage) }
		emit := func(a, b, c PathVertex) { f.triangle(p, convert(a), convert(b), convert(c)) }
		if width == 0 {
			if err := s.path.FillMesh(pixel, emit); err != nil {
				f.err = err
				return
			}
		}
		if blur > pixel/2 {
			f.pathGlow(s.path, m, p, width, blur)
		} else if width > 0 {
			// The stroke can extend beyond its path bounds by up to
			// sqrt(32) outer radii at a miter (see pathMiter).
			if s.path.Len() > 4 && f.contains(m, lo, hi, 6*max(pixel, (width+pixel)/2)) {
				// Each edge is shared by several triangles. Transform its
				// four vertices just once and keep the same painter order.
				s.path.strokeMesh(width, pixel, s.roundCaps, s.roundJoins, func(a, b, c PathVertex) {
					f.emit(p, convert(a), convert(b), convert(c))
				}, func(a, b strokeSection) {
					al, ar, bl, br := convert(a.left), convert(a.right), convert(b.left), convert(b.right)
					if width > pixel {
						f.emit(p, al, bl, br)
						f.emit(p, br, ar, al)
					}
					la, ra, lb, rb := convert(a.edgeL), convert(a.edgeR), convert(b.edgeL), convert(b.edgeR)
					f.emit(p, la, lb, bl)
					f.emit(p, bl, al, la)
					f.emit(p, ar, br, rb)
					f.emit(p, rb, ra, ar)
				})
			} else {
				s.path.StrokeMesh(width, pixel, s.roundCaps, s.roundJoins, emit)
			}
		}
		return
	}
	half := matrix.Vec2{s.w / 2, s.h / 2}
	center := half
	if s.kind == iEllipse {
		center = matrix.Vec2{}
	}
	p.half, p.radius, p.stroke, p.blur = half, min(s.radius, half[0], half[1]), width, blur
	pad := pixel + width/2 + 3*blur
	if f.pick != nil {
		pad = width / 2
	}
	x, y := half[0]+pad, half[1]+pad
	var vs [4]vertex
	for i, uv := range mediaCorners(matrix.Vec4{-x, -y, x, y}) {
		vs[i] = p.vertex(m, center.Add(uv), uv, center.Subtract(half), center.Add(half), 1)
	}
	f.quad(p, vs)
}

// A wide fringe folds over itself when the radius of curvature is smaller
// than the blur. Integrate a soft disk along the centerline instead. Sample
// at equal distances so the brightness is independent of curve subdivision.
func (f *frame) pathGlow(path *Path, m basis, p ink, width, blur matrix.Float) {
	radius := max(.001*blur, width/2-blur/2)
	p.kind, p.half, p.blur = iEllipse, matrix.Vec2{radius, radius}, blur
	pad := radius + 3*blur
	corners := mediaCorners(matrix.Vec4{-pad, -pad, pad, pad})
	alpha := p.a[3]
	for pts, closed := range path.contours {
		if len(pts) < 2 {
			continue
		}
		length := pts[len(pts)-1].distance - pts[0].distance
		if closed {
			length += pts[0].at.Distance(pts[len(pts)-1].at)
		}
		count := max(1, matrix.Ceil(length/blur))
		if count > matrix.Float(pathLimit-f.glowSamples) {
			f.err = errors.New("motion: path glow exceeds sample budget")
			return
		}
		f.glowSamples += int(count)
		step := length / count
		// The integral of the radial profile on a straight centerline is
		// the diameter plus sqrt(2*pi) times the Gaussian standard deviation.
		weight := float32(step / (2*radius + 2.506628*blur))
		p.a[3] = 1 - matrix.Pow(1-min(.98, alpha), weight)
		if p.blend == Additive {
			p.a[3] = alpha * weight
		}
		j := 1
		for i := range int(count) {
			at := (matrix.Float(i) + .5) * step
			for j < len(pts) && pts[j].distance-pts[0].distance < at {
				j++
			}
			a, b := pts[j-1], pts[j%len(pts)]
			d := at - (a.distance - pts[0].distance)
			center := matrix.Vec2Lerp(a.at, b.at, d/a.at.Distance(b.at))
			var vs [4]vertex
			for k, uv := range corners {
				vs[k] = vertex{pos: m.point(center.Add(uv)), uv: uv, coverage: 1}
			}
			f.quad(p, vs)
		}
	}
}

func (f *frame) media(s *Shape, m basis, opacity matrix.Float) {
	local := *s
	local.x, local.y = 0, 0
	quads, err := f.canvas.media.layout(f.host, &local)
	if err != nil {
		f.err = err
		return
	}
	if len(quads) == 0 {
		return
	}
	lo, hi := quads[0].pos[0], quads[0].pos[0]
	if s.fill.kind != 0 {
		for i := range quads {
			for _, v := range quads[i].pos {
				lo, hi = matrix.Vec2Min(lo, v), matrix.Vec2Max(hi, v)
			}
		}
	}
	for i := range quads {
		q := &quads[i]
		if q.opacity == 0 {
			continue
		}
		p := s.ink(s.fill, opacity*q.opacity)
		p.tex, p.pixels, p.half = q.tex, q.pixels, q.half
		var vs [4]vertex
		for j, v := range q.pos {
			vs[j] = p.vertex(m, v, q.uv[j], lo, hi, 1)
		}
		f.quad(p, vs)
	}
}
func (f *frame) quad(p ink, v [4]vertex) {
	f.triangle(p, v[0], v[1], v[2])
	f.triangle(p, v[2], v[3], v[0])
}
func interpolate(a, b vertex, t matrix.Float) vertex {
	return vertex{matrix.Vec2Lerp(a.pos, b.pos, t), matrix.Vec2Lerp(a.uv, b.uv, t), matrix.Vec2Lerp(a.grad, b.grad, t), matrix.Lerp(a.coverage, b.coverage, t)}
}

// Reject whole triangles first. Only intersecting triangles need polygon
// clipping, which interpolates texture, gradient and fringe coordinates.
func (f *frame) triangle(p ink, a, b, c vertex) {
	if f.err != nil {
		return
	}
	for j, pl := range f.planes {
		x, y, z := pl.distance(a), pl.distance(b), pl.distance(c)
		if x < 0 && y < 0 && z < 0 {
			return
		}
		if x >= 0 && y >= 0 && z >= 0 {
			continue
		}
		f.in = append(f.in[:0], a, b, c)
		for _, edge := range f.planes[j:] {
			prev := f.in[len(f.in)-1]
			d := edge.distance(prev)
			f.out = f.out[:0]
			for _, next := range f.in {
				e := edge.distance(next)
				if (e < 0) != (d < 0) {
					f.out = append(f.out, interpolate(prev, next, d/(d-e)))
				}
				if e >= 0 {
					f.out = append(f.out, next)
				}
				prev, d = next, e
			}
			if len(f.out) < 3 {
				return
			}
			f.in, f.out = f.out, f.in
		}
		for i := 2; i < len(f.in); i++ {
			f.emit(p, f.in[0], f.in[i-1], f.in[i])
		}
		return
	}
	f.emit(p, a, b, c)
}
func (f *frame) emit(p ink, a, b, c vertex) {
	if f.err != nil {
		return
	}
	if len(f.canvas.tris) >= maxRasterTriangles {
		f.err = errors.New("motion: triangle budget exceeded")
		return
	}
	f.canvas.tris = append(f.canvas.tris, triangle{[3]vertex{a, b, c}, p})
}
