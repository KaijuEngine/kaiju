//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// All counts are for a geometry-driven display pass. No scene connectivity,
// off-screen donor evaluation, or pixel readback is included in the model.
// Depth and winner tests use the original raster, never the clipped proxy.
type spanPiece struct {
	polygon []contactPoint
	path    int
	lines   []contactPoint
}

func spanPieces(t *testing.T, a *PieceAtlas, r *visibleRaster) []spanPiece {
	out := make([]spanPiece, len(a.Rects))
	var corners, live, maxEdges int
	for j, rect := range a.Rects {
		if rect.W == 0 {
			continue
		}
		id := a.Regions.Faces[j]
		f, err := makeCacheFrame(a.Axes[id], r.faces[id])
		if err != nil {
			t.Fatal(err)
		}
		p := f.triangle
		q := a.Regions.Anchors[j]
		if a.owner(id, q, &p) != uint32(j) || p.n < 3 {
			t.Fatal("invalid polygon", j)
		}
		s := &out[j]
		s.polygon = make([]contactPoint, p.n)
		for i, uv := range p.points[:p.n] {
			s.polygon[i] = f.o.Add(f.u.Scale(uv[0])).Add(f.v.Scale(uv[1]))
		}
		axis := a.Axes[id]
		d := q.Subtract(axis.Origin)
		u, v := d.Dot(axis.U), d.Dot(axis.V)
		key := a.Regions.Roots[id]
		for key&cacheBranch != 0 && key != cacheUnknown {
			node := a.Regions.Nodes[key&^cacheBranch:]
			x, y, z := math.Float32frombits(node[0]), math.Float32frombits(node[1]), math.Float32frombits(node[2])
			side := x*u + y*v + z
			line := contactPoint{float64(x), float64(y), float64(z)}
			key = node[4]
			if side < 0 {
				key = node[3]
				line = line.Negative()
			}
			s.lines = append(s.lines, line)
			s.path++
		}
		if key != uint32(j) {
			t.Fatal("wrong owner path")
		}
		corners += p.n
		maxEdges = max(maxEdges, p.n)
		live++
	}
	t.Logf("live convex leaves=%d corners=%d max edges=%d compact FP32 local vertices+8B directory=%d B, full packed tree+frames=%d B (separate)", live, corners, maxEdges, 8*(corners+live), 4*len(a.Regions.Nodes)+48*len(a.Axes))
	return out
}

// Independent alternative: the original winner already enforces the
// triangle edges. Only the packed contact decisions remain. For a ray q,
// distance=k/(-N.q). Multiply each chart inequality by its positive
// denominator. Both uncertainty limits become affine in screen x and y.
// Evaluate those limits in FP64. The band prices error converting the
// ideal world hit to FP32 and evaluating the packed cuts, not a guarantee
// for a mobile depth reconstruction, vertex interpolation or FP32 clipper.
type spanLimit struct{ outer, inner contactPoint }

func spanLimits(p spanPiece, axis CacheAxes, f [3]contactPoint, eye contactPoint, out []spanLimit) []spanLimit {
	n := f[1].Subtract(f[0]).Cross(f[2].Subtract(f[0]))
	k := n.Dot(eye.Subtract(f[0]))
	u, v, o := cacheWorld(axis.U), cacheWorld(axis.V), cacheWorld(axis.Origin)
	for _, line := range p.lines {
		w := u.Scale(line[0]).Add(v.Scale(line[1]))
		m := w.Scale(k).Subtract(n.Scale(w.Dot(eye.Subtract(o)) + line[2]))
		scale := 1. + math.Abs(line[2])
		for i := range w {
			extent := math.Abs(o[i]) + max(math.Abs(f[0][i]), math.Abs(f[1][i]), math.Abs(f[2][i]))
			scale += extent * (math.Abs(u[i]*line[0]) + math.Abs(v[i]*line[1]))
		}
		pad := n.Scale(32 * float64(matrix.FloatEpsilon) * scale)
		out = append(out, spanLimit{m.Subtract(pad), m.Add(pad)})
	}
	return out
}

func spanClip(lo, hi int, plane, ray, dx contactPoint) (int, int) {
	if hi <= lo {
		return lo, lo
	}
	e, m := plane.Dot(ray), plane.Dot(dx)
	if m == 0 {
		if e < 0 {
			return lo, lo
		}
		return lo, hi
	}
	cut := min(float64(hi), max(float64(lo-1), -e/m))
	if m > 0 {
		return max(lo, int(math.Ceil(cut))), hi
	}
	return lo, min(hi, 1+int(math.Floor(cut)))
}

// Coordinates use integer pixel centres. Clip only at near, retaining any
// far-plane overdraw to be rejected by the original owner pass.
type spanProjection struct {
	p         [32]cacheUV
	n         int
	y0, y1, z float64
}

func (s *spanProjection) project(v demandView, poly []contactPoint) bool {
	s.n = 0
	s.y0, s.y1, s.z = math.Inf(1), math.Inf(-1), math.Inf(1)
	add := func(p contactPoint, d float64) {
		u := p.Dot(v.right)*v.focal/d + float64(v.width-1)*.5
		w := p.Dot(v.down)*v.focal/d + float64(v.height-1)*.5
		s.p[s.n] = cacheUV{u, w}
		s.n++
		s.z, s.y0, s.y1 = min(s.z, d), min(s.y0, w), max(s.y1, w)
	}
	a := poly[len(poly)-1].Subtract(v.origin)
	da := a.Dot(v.forward)
	for _, p := range poly {
		b := p.Subtract(v.origin)
		db := b.Dot(v.forward)
		if (da < v.near) != (db < v.near) {
			add(a.Add(b.Subtract(a).Scale((v.near-da)/(db-da))), v.near)
		}
		if db >= v.near {
			add(b, db)
		}
		a, da = b, db
	}
	return s.n >= 3 && s.z <= v.far
}

// Project a convex polygon widened by an L-infinity pixel in both axes.
// The outer span contains any possible hit in this band. The inner span
// contains only centres whose entire +/-1 pixel square is inside the leaf.
// Price *every* other candidate for exact boundary classification. One pixel
// is an engineering margin, not a driver precision or clipping guarantee.
func (s *spanProjection) row(y int) (lo, hi, left, right int) {
	top, bottom := float64(y-1), float64(y+1)
	x0, x1 := math.Inf(1), math.Inf(-1)
	t0, t1, b0, b1 := x0, x1, x0, x1
	a := s.p[s.n-1]
	for _, b := range s.p[:s.n] {
		if b[1] >= top && b[1] <= bottom {
			x0, x1 = min(x0, b[0]), max(x1, b[0])
		}
		if b[1] != a[1] {
			m, n := min(a[1], b[1]), max(a[1], b[1])
			if top >= m && top <= n {
				x := a[0] + (b[0]-a[0])*((top-a[1])/(b[1]-a[1]))
				t0, t1 = min(t0, x), max(t1, x)
			}
			if bottom >= m && bottom <= n {
				x := a[0] + (b[0]-a[0])*((bottom-a[1])/(b[1]-a[1]))
				b0, b1 = min(b0, x), max(b1, x)
			}
		}
		a = b
	}
	x0, x1 = min(x0, t0, b0), max(x1, t1, b1)
	if x1 < x0 {
		return 0, 0, 0, 0
	}
	lo = max(0, int(math.Ceil(x0-1)))
	hi = min(visibleWidth, int(math.Floor(x1+1))+1)
	if t0 <= t1 && b0 <= b1 {
		left = max(lo, int(math.Ceil(max(t0, b0)+1)))
		right = min(hi, int(math.Floor(min(t1, b1)-1))+1)
	}
	return
}

type spanDemand struct {
	pieces, spans, candidates, edges int
}

func (c *spanDemand) add(lo, hi, left, right int) {
	c.spans++
	c.candidates += hi - lo
	c.edges += hi - lo - max(0, min(right, hi)-max(left, lo))
}

func (c *spanDemand) peak(x spanDemand) {
	c.pieces = max(c.pieces, x.pieces)
	c.spans = max(c.spans, x.spans)
	c.candidates = max(c.candidates, x.candidates)
	c.edges = max(c.edges, x.edges)
}

type spanExtent struct {
	lo, hi matrix.Vec3
	n      int
}

func (e *spanExtent) add(p matrix.Vec3) {
	if e.n == 0 {
		e.lo, e.hi = p, p
	}
	e.lo, e.hi = matrix.Vec3Min(e.lo, p), matrix.Vec3Max(e.hi, p)
	e.n++
}

// Optimistic two-site ramps use the visible endpoints on the widest
// world axis only. The alternate 25 cm interval count is also one-dimensional.
// Neither includes transverse variation, shared anchors, or fitting errors.
func (e *spanExtent) sites() (int, int) {
	d := e.hi.Subtract(e.lo)
	span := max(d[0], d[1], d[2])
	if span <= .08 {
		return 1, 1
	}
	return 2, min(e.n, 1+int(math.Ceil(4*float64(span))))
}

type spanFrame struct {
	clipped                                                                                      spanDemand
	limits, repairs, invalid                                                                     int
	raw, depth, marked, exact                                                                    spanDemand
	foreground, unknown, hidden, miss, wrong, edgeChecks, edgeAccepted, pathChecks, ramps, sites int
}

func scanFiniteSpans(t *testing.T, a *PieceAtlas, r *visibleRaster, pieces []spanPiece) spanFrame {
	var c spanFrame
	visible := make([]bool, len(r.faces))
	keys := make([]uint32, len(r.owner))
	covered := make([]bool, len(keys))
	extent := make([]spanExtent, len(pieces))
	z := make([]float32, visibleWidth*visibleHeight/(depthBlock*depthBlock))
	for i, id := range r.owner {
		x, y := i%visibleWidth, i/visibleWidth
		slot := y/depthBlock*(visibleWidth/depthBlock) + x/depthBlock
		if id == 0 {
			z[slot] = math.MaxFloat32
			continue
		}
		z[slot] = max(z[slot], float32(r.depth[i]))
		c.foreground++
		visible[id-1] = true
		p := r.view.origin.Add(r.x[x].Add(r.y[y]).Scale(r.depth[i]))
		w := matrix.NewVec3(p[0], p[1], p[2])
		k := a.owner(id-1, w, nil)
		if k == cacheUnknown {
			c.unknown++
			continue
		}
		if len(pieces[k].polygon) == 0 {
			c.hidden++
			continue
		}
		keys[i] = k + 1
		extent[k].add(w)
		if x == 0 || keys[i-1] != k+1 {
			c.exact.spans++
		}
		c.exact.candidates++
	}
	for i, piece := range pieces {
		if len(piece.polygon) == 0 {
			continue
		}
		if e := &extent[i]; e.n != 0 {
			c.exact.pieces++
			u, v := e.sites()
			c.ramps += u
			c.sites += v
		}
		face := a.Regions.Faces[i]
		f := exteriorFace(r.faces[face])
		if f[1].Subtract(f[0]).Cross(f[2].Subtract(f[0])).Dot(r.view.origin.Subtract(f[0])) <= 0 {
			continue
		}
		var s spanProjection
		if !s.project(r.view, piece.polygon) {
			continue
		}
		var tmp [cacheMaxDepth]spanLimit
		limits := spanLimits(piece, a.Axes[face], f, r.view.origin, tmp[:0])
		dx := r.view.right.Scale(1 / r.view.focal)
		anyClip := false
		anyRaw, anyDepth := false, false
		for y := max(0, int(math.Ceil(s.y0-1))); y < min(visibleHeight, int(math.Floor(s.y1+1))+1); y++ {
			lo, hi, l, h := s.row(y)
			if hi <= lo {
				continue
			}
			anyRaw = true
			c.raw.add(lo, hi, l, h)
			// Crop only the two outer ends using farthest 4x4 depth.
			// Interior holes still cost owner comparisons.
			possible := func(x int) bool {
				far := z[y/depthBlock*(visibleWidth/depthBlock)+x/depthBlock]
				return float64(far)+.0001*max(1, s.z) >= s.z
			}
			for lo < hi && !possible(lo) {
				lo = (lo/depthBlock + 1) * depthBlock
			}
			for lo < hi && !possible(hi-1) {
				hi = (hi - 1) / depthBlock * depthBlock
			}
			if hi <= lo {
				continue
			}
			anyDepth = true
			c.depth.add(lo, hi, l, h)
			if !visible[face] {
				continue
			}
			c.marked.add(lo, hi, l, h)
			x0, x1, left, right := lo, hi, lo, hi
			ray := r.x[0].Add(r.y[y])
			for _, p := range limits {
				c.limits++
				x0, x1 = spanClip(x0, x1, p.outer, ray, dx)
				if x0 >= x1 {
					break
				}
				left, right = spanClip(left, right, p.inner, ray, dx)
			}
			if x1 > x0 {
				c.clipped.add(x0, x1, left, right)
				anyClip = true
			}
			for x := lo; x < hi; x++ {
				index := y*visibleWidth + x
				if r.owner[index] != face+1 {
					continue
				}
				edge := x < l || x >= h
				same := keys[index] == uint32(i+1)
				if x < x0 || x >= x1 {
					if same {
						c.invalid++
					}
				} else if x < left || x >= right {
					c.repairs++
				} else if !same {
					c.invalid++
				}
				if edge {
					c.edgeChecks++
					c.pathChecks += piece.path
					if same {
						c.edgeAccepted++
					}
				} else if !same {
					c.wrong++
				}
				if same {
					covered[index] = true
				}
			}
		}
		if anyRaw {
			c.raw.pieces++
		}
		if anyClip {
			c.clipped.pieces++
		}
		if anyDepth {
			c.depth.pieces++
			if visible[face] {
				c.marked.pieces++
			}
		}
	}
	for i, k := range keys {
		if k != 0 && !covered[i] {
			c.miss++
		}
	}
	return c
}

func TestFiniteSpanDemand(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires Nocturne export and placements")
	}
	fixture := newCompactFixture(t, dir, path)
	a, err := BuildFinitePieceAtlas(fixture.parts, fixture.layout)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, fixture.parts, fixture.layout)
	pieces := spanPieces(t, &a, r)
	var peak spanFrame
	var unknown, hidden, miss, wrong, total, edge, peakBytes, peakTraffic int
	var first [3]spanFrame
	t.Log("columns: raw, depth-trimmed, depth+perfect face bitset, exact visible runs. Each is {leaves spans candidates uncertainCandidates}.")
	for j, tick := range visibleTourSparse {
		r.project(t, visibleTourView("nocturne", tick))
		c := scanFiniteSpans(t, &a, r, pieces)
		if j < 3 {
			first[j] = c
		}
		if tick >= 370 && tick <= 372 && first[tick-370] != c {
			t.Error("return differs", tick)
		}
		peak.raw.peak(c.raw)
		peak.clipped.peak(c.clipped)
		peak.limits = max(peak.limits, c.limits)
		peak.repairs = max(peak.repairs, c.repairs)
		peak.invalid += c.invalid
		peak.depth.peak(c.depth)
		peak.marked.peak(c.marked)
		peak.exact.peak(c.exact)
		peak.ramps = max(peak.ramps, c.ramps)
		peak.sites = max(peak.sites, c.sites)
		peak.edgeChecks = max(peak.edgeChecks, c.edgeChecks)
		peak.pathChecks = max(peak.pathChecks, c.pathChecks)
		peak.edgeAccepted = max(peak.edgeAccepted, c.edgeAccepted)
		total += c.foreground
		edge += c.edgeAccepted
		unknown += c.unknown
		hidden += c.hidden
		wrong += c.wrong
		miss += c.miss
		// One shared scratch lifetime. Optimistically grant free bitset
		// generation, original depth, projection, edge data, fitting and
		// no barriers. 16 B/span, 48 B/site, R16 winners and 32-bit light.
		const pixels = visibleWidth * visibleHeight
		bytes := 6*pixels + 4*pixels/16 + 16*c.marked.spans + 48*c.sites
		traffic := 6*pixels + 2*c.marked.candidates + 4*c.foreground + 32*c.marked.spans
		peakBytes = max(peakBytes, bytes)
		peakTraffic = max(peakTraffic, traffic)
		t.Logf("tick=%d %v %v %v %v edge checks/accept/path=%d/%d/%d sites 8cmRamp/25cmIntervals=%d/%d unknown/miss/wrong=%d/%d/%d scratch=%d logical traffic=%d", tick, c.raw, c.depth, c.marked, c.exact, c.edgeChecks, c.edgeAccepted, c.pathChecks, c.ramps, c.sites, c.unknown, c.miss, c.wrong, bytes, traffic)
	}
	t.Logf("peaks by column %v %v %v %v edge checks/accept/path=%d/%d/%d sites=%d/%d scratch=%d traffic=%d", peak.raw, peak.depth, peak.marked, peak.exact, peak.edgeChecks, peak.edgeAccepted, peak.pathChecks, peak.ramps, peak.sites, peakBytes, peakTraffic)
	t.Logf("28 poses foreground=%d known boundary pixels=%d unknown=%d buried=%d missed known pixels=%d wrong interior=%d", total, edge, unknown, hidden, miss, wrong)
	t.Logf("contact-only interval peaks %v signed limit pairs=%d exact boundary checks after face test=%d, total disagreements=%d", peak.clipped, peak.limits, peak.repairs, peak.invalid)
	if total == 0 || miss+wrong+hidden+peak.invalid != 0 {
		t.Error("span coverage not established")
	}
}
