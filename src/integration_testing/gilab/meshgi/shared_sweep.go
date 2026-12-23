package meshgi

import (
	"cmp"
	"math"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Each orthographic beam column partitions a line into ordered intervals.
// A gap carries projected area pitch² in either direction: each endpoint
// sees exactly its neighbor. End gaps can supply one-sided illumination
// to arbitrary receivers but never bring in exterior light. Four nearby
// columns reconstruct each direction. There are no camera-dependent rows.
type sharedSweep struct {
	w        *Scene
	screen   Screen
	revision uint64
	axes     []sweepAxis
	stats    sharedStats
}

// Normal faces the negative end of the beam. With a point light only
// one side can have nonzero direct radiance. Store both directional
// responses in one RGB with a side bit. No dependence on the receiver.
type sweepLayer struct {
	p, n, rho vec
	depth     scalar
	light     vec
	positive  bool
}

type sweepAxis struct {
	u, v, d vec
	origin  vec
	pitch   scalar
	width   int
	starts  []uint32
	layers  []sweepLayer
}

func newSharedSweep(w *Scene, s Screen, n int) sharedWorld {
	if n <= 0 {
		panic("empty sweep")
	}
	b := &sharedSweep{w: w, screen: s, revision: w.revision, axes: make([]sweepAxis, n)}
	f := newAreaField(w, s, Light{})
	width := int(math.Round(20 * math.Sqrt(float64(n)/8)))
	// A fixed spatial budget at high angular density isolates angular aliasing.
	if n > 128 {
		width = 40
	}
	checks := make([]int, n)
	// Equal solid angle, one axis per antipodal pair. Each projection
	// is centered on the world bounds, independent of lamp and camera.
	parallel(n, func(i int) {
		z := (float64(i) + .5) / float64(n)
		r := math.Sqrt(1 - z*z)
		sn, cs := math.Sincos(2 * math.Pi * .6180339887498949 * float64(i))
		a := &b.axes[i]
		a.d = vec{scalar(r * cs), scalar(r * sn), scalar(z)}
		a.u = vec{scalar(-sn), scalar(cs), 0}
		a.v = a.d.Cross(a.u)
		a.origin = w.Min.Add(w.Max).Scale(.5)
		extent := w.Max.Subtract(w.Min)
		span := func(v vec) scalar {
			return matrix.Abs(v[0])*extent[0] + matrix.Abs(v[1])*extent[1] + matrix.Abs(v[2])*extent[2]
		}
		a.width = width
		a.pitch = max(offset, max(span(a.u), span(a.v))/scalar(width))
		checks[i] = a.raster(f)
	})
	b.stats.Bytes = int(unsafe.Sizeof(*b)) + size(b.axes)
	for i := range b.axes {
		a := &b.axes[i]
		b.stats.Bytes += size(a.layers) + size(a.starts)
		b.stats.Sites += len(a.layers)
		b.stats.Checks += checks[i]
		for j := 1; j < len(a.starts); j++ {
			b.stats.Links += 2 * max(0, int(a.starts[j]-a.starts[j-1])-1)
		}
	}
	b.stats.Shadows = b.stats.Sites
	return b
}

func (a *sweepAxis) project(p vec) (scalar, scalar, scalar) {
	v := p.Subtract(a.origin)
	c := scalar(a.width-1) * .5
	return v.Dot(a.u)/a.pitch + c, v.Dot(a.v)/a.pitch + c, v.Dot(a.d)
}

func (a *sweepAxis) raster(f *areaField) int {
	// Temporary per-beam linked lists. Only the sorted contiguous layers
	// and their prefix offsets survive the sweep.
	type node struct {
		layer sweepLayer
		next  uint32
	}
	starts := make([]uint32, a.width*a.width+1)
	nodes := make([]node, 1, len(starts))
	checks := 0
	for i := range f.Faces {
		tri := &f.Faces[i]
		ax, ay, az := a.project(tri.A)
		bx, by, bz := a.project(tri.B)
		cx, cy, cz := a.project(tri.C)
		det := (bx-ax)*(cy-ay) - (by-ay)*(cx-ax)
		if matrix.Abs(det) < 1e-10 {
			continue
		}
		n := tri.N
		if n.Dot(a.d) > 0 {
			n = n.Scale(-1)
		}
		x0, x1 := max(0, int(math.Ceil(float64(min(ax, bx, cx))))), min(a.width-1, int(math.Floor(float64(max(ax, bx, cx)))))
		y0, y1 := max(0, int(math.Ceil(float64(min(ay, by, cy))))), min(a.width-1, int(math.Floor(float64(max(ay, by, cy)))))
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				checks++
				dx, dy := scalar(x)-ax, scalar(y)-ay
				u := (dx*(cy-ay) - dy*(cx-ax)) / det
				v := (dy*(bx-ax) - dx*(by-ay)) / det
				if u < 0 || v < 0 || u+v > 1 {
					continue
				}
				h := f.Hit(i, u, v)
				cell := y*a.width + x
				layer := sweepLayer{p: h.Position, n: n, rho: h.Albedo, depth: az + u*(bz-az) + v*(cz-az)}
				nodes = append(nodes, node{layer, starts[cell]})
				starts[cell] = uint32(len(nodes) - 1)
			}
		}
	}
	layers := make([]sweepLayer, 0, len(nodes)-1)
	for i, id := range starts {
		first := len(layers)
		starts[i] = uint32(first)
		for id != 0 {
			layers = append(layers, nodes[id].layer)
			id = nodes[id].next
		}
		if len(layers)-first > 1 {
			slices.SortFunc(layers[first:], func(x, y sweepLayer) int { return cmp.Compare(x.depth, y.depth) })
			// The common edge of two adjacent triangles may be rasterized twice.
			// Coalesce coincident depths, retaining one visible endpoint.
			end := first + 1
			for k := first + 1; k < len(layers); k++ {
				if layers[k].depth-layers[end-1].depth > 1e-6 {
					layers[end] = layers[k]
					end++
				}
			}
			layers = layers[:end]
		}
	}
	a.starts = starts
	a.layers = layers
	return checks
}

func (b *sharedSweep) Stats() sharedStats { return b.stats }

func (b *sharedSweep) Relight(l Light) {
	if b.w.revision != b.revision {
		panic("stale sweep")
	}
	if l.U.Cross(l.V).LengthSquared() != 0 {
		panic("sweep requires point lighting")
	}
	solver := Solver{scene: b.w, Screen: b.screen}
	// Chunk even the low-axis counts so all four workers can relight.
	const blocks = 32
	parallel(len(b.axes)*blocks, func(i int) {
		a := &b.axes[i/blocks]
		start := len(a.layers) * (i % blocks) / blocks
		end := len(a.layers) * (i%blocks + 1) / blocks
		for j := start; j < end; j++ {
			p := &a.layers[j]
			n := p.n
			p.positive = n.Dot(l.Position.Subtract(p.p)) < 0
			if p.positive {
				n = n.Scale(-1)
			}
			p.light = solver.direct(p.p, n, p.rho, l, 1)
		}
	})
}

func (b *sharedSweep) Query(h Hit) vec { rgb, _ := b.QueryWork(h); return rgb }

func (b *sharedSweep) QueryWork(h Hit) (vec, int) {
	if b.w.revision != b.revision {
		panic("stale sweep")
	}
	p := h.Position.Add(h.Normal.Scale(offset))
	var sum vec
	var weight scalar
	var guards int
	for i := range b.axes {
		a := &b.axes[i]
		cosine := h.Normal.Dot(a.d)
		if matrix.Abs(cosine) < 1e-6 {
			continue
		}
		// Normalize the full quadrature, including escapes, rejected samples
		// and gaps that see only the dark side. No replacement of missing light.
		weight += matrix.Abs(cosine)
		x, y, z := a.project(p)
		ix, iy := int(math.Floor(float64(x))), int(math.Floor(float64(y)))
		// Carry the receiver plane over to each neighboring column to locate
		// the right gap on oblique surfaces. At a rasterized surface this
		// chooses the immediately adjacent depth in the outward direction.
		sx := -a.pitch * h.Normal.Dot(a.u) / cosine
		sy := -a.pitch * h.Normal.Dot(a.v) / cosine
		for j := range 4 {
			u, v := ix+(j&1), iy+(j>>1)
			if u < 0 || v < 0 || u >= a.width || v >= a.width {
				continue
			}
			k := v*a.width + u
			dx, dy := scalar(u)-x, scalar(v)-y
			from := z + sx*dx + sy*dy
			layers := a.layers[a.starts[k]:a.starts[k+1]]
			k = 0
			for k < len(layers) && layers[k].depth < from {
				k++
			}
			if cosine < 0 {
				k--
			}
			if k < 0 || k >= len(layers) {
				continue
			}
			q := &layers[k]
			if q.positive != (cosine < 0) || q.light == (vec{}) {
				continue
			}
			// Both material sides and the actual segment must agree. A coarse
			// cell may straddle an opaque divider or a razor-thin occluder.
			d := q.p.Subtract(p)
			if d.Dot(h.Normal) <= 0 || (q.n.Dot(d) < 0) == q.positive {
				continue
			}
			guards++
			if b.screen.blocks(p, q.p) || b.w.Occluded(p, d, .99999) {
				continue
			}
			w := matrix.Abs(cosine) * (1 - matrix.Abs(dx)) * (1 - matrix.Abs(dy))
			sum.AddAssign(q.light.Scale(w))
		}
	}
	if weight == 0 {
		return vec{}, guards
	}
	return h.Albedo.Multiply(sum.Scale(1 / weight)), guards
}
