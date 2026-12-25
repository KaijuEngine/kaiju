//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// A test grants a full *finite* swept prism, not an unbounded chord.
// The first separating facet selects one of five convex regions. Within
// the slab, the three edge facets can still recover both finite ends.
func analyticSide(prism cachePrism, u, v matrix.Float) int {
	for k, l := range prism {
		if matrix.Float(l[0])*u+matrix.Float(l[1])*v+matrix.Float(l[2]) > 0 {
			return k
		}
	}
	return -1
}

func analyticClip(p cachePoly, prism cachePrism) cachePoly {
	for _, line := range prism {
		p = p.clip(line, true)
		if p.n < 3 {
			break
		}
	}
	return p
}

// Units remain 25 cm throughout the projection. Subdivide each UV unit
// twice for the finer test. Rephase the dominant segment to the center
// of a row so the two opposing margins don't occupy two rows by design.
func alignedAxes(f contactFace, contacts []uint32, geo []contactFace, step float64) CacheAxes {
	var axis, point contactPoint
	for _, id := range contacts {
		p, q := intersectFaces(f, geo[id])
		if p.count != 2 || q.count != 2 || !clipContact(&p, &q) {
			continue
		}
		d := p.points[1].Subtract(p.points[0])
		if d.LengthSquared() > axis.LengthSquared() {
			axis, point = d, p.points[0]
		}
	}
	if axis.LengthSquared() == 0 {
		return pieceAxes(f)
	}
	p := exteriorFace(f)
	n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Normal()
	v := n.Cross(axis).Normal()
	u := v.Cross(n).Normal()
	var lo, hi cacheUV
	for _, pt := range p[1:] {
		d := pt.Subtract(p[0])
		for i, z := range (cacheUV{u.Dot(d), v.Dot(d)}) {
			lo[i], hi[i] = min(lo[i], z), max(hi[i], z)
		}
	}
	s := step * .25
	phase := (point.Subtract(p[0]).Dot(v)-lo[1])/s - .5
	lo[1] -= s * (math.Ceil(phase) - phase)
	o := p[0].Add(u.Scale(lo[0])).Add(v.Scale(lo[1]))
	vec := func(x contactPoint) matrix.Vec3 { return matrix.NewVec3(x[0], x[1], x[2]) }
	return CacheAxes{vec(o), vec(u.Scale(4)), vec(v.Scale(4)), max(1, int(math.Ceil(4*(hi[0]-lo[0])))), max(1, int(math.Ceil(4*(hi[1]-lo[1]))))}
}

type analyticFace struct {
	axes       CacheAxes
	cols, rows int
	offset     int
}
type analyticCell struct {
	// Only id and a non-empty region's base/mask are used in lookup.
	ids                          [2]int
	count                        int
	base, mask, narrow, conflict uint32
}
type analyticGrid struct {
	step                                      float64
	limit                                     int
	faces                                     []analyticFace
	cells                                     []analyticCell
	planes                                    []cachePrism
	points                                    []matrix.Vec3
	active                                    [4]int
	split                                     [3]int
	used                                      map[int]bool
	thin, failed, occupied, buried, conflicts int
}

// A narrow region has a caliper width below 1 mm in receiver space.
func analyticThin(p *cachePoly) bool {
	for i, a := range p.points[:p.n] {
		d := p.points[(i+1)%p.n].Subtract(a)
		if d == (cacheUV{}) {
			continue
		}
		width := 0.
		for _, v := range p.points[:p.n] {
			width = max(width, math.Abs(d[0]*(v[1]-a[1])-d[1]*(v[0]-a[0])))
		}
		if width < .004*math.Sqrt(matrix.Vec2Dot(d, d)) {
			return true
		}
	}
	return false
}

func (g *analyticGrid) lookup(id uint32, p matrix.Vec3) (int, int, bool) {
	f := g.faces[id]
	d := p.Subtract(f.axes.Origin)
	u, v := d.Dot(f.axes.U), d.Dot(f.axes.V)
	x := max(0, min(f.cols-1, int(u/matrix.Float(g.step))))
	y := max(0, min(f.rows-1, int(v/matrix.Float(g.step))))
	cell := g.cells[f.offset+f.cols*y+x]
	key := 0
	for _, i := range cell.ids[:cell.count] {
		side := analyticSide(g.planes[i], u, v)
		if side < 0 {
			return -1, 1, false
		}
		key = 5*key + side
	}
	bit := uint32(1) << key
	if bit&cell.conflict != 0 {
		return -1, 2, false
	}
	if bit&cell.mask == 0 {
		return -1, 3, false
	}
	return int(cell.base) + bits.OnesCount32(cell.mask&(bit-1)), 0, bit&cell.narrow != 0
}

func (g *analyticGrid) certify(f *cacheFrame, face contactFace, id uint32, at int, p cachePoly, center cacheUV, active []int) {
	c := &g.cells[at]
	c.count = min(g.limit, len(active))
	copy(c.ids[:], active)
	c.base = uint32(len(g.points))
	g.active[min(len(active), 3)]++
	var partition func(cachePoly, int, int)
	partition = func(poly cachePoly, depth, key int) {
		if poly.n < 3 {
			return
		}
		if depth < c.count {
			for j, l := range g.planes[c.ids[depth]] {
				partition(poly.clip(l, false), depth+1, 5*key+j)
				poly = poly.clip(l, true)
				if poly.n < 3 {
					break
				}
			}
			return
		}
		bit := uint32(1) << key
		// Never drop a further blocker. Any region intersecting one needs
		// a fallback which is charged separately as unresolved coverage.
		for _, ix := range active[c.count:] {
			if analyticClip(poly, g.planes[ix]).n >= 3 {
				c.conflict |= bit
				return
			}
		}
		point, ok := f.anchor(&poly, center)
		if !ok {
			g.failed++
			return
		}
		_, q, ok := pieceQuery(id, face, point)
		if !ok || !f.interior(&poly, q) {
			g.failed++
			return
		}
		c.mask |= bit
		if analyticThin(&poly) {
			c.narrow |= bit
			g.thin++
		}
		g.points = append(g.points, q)
	}
	partition(p, 0, 0)
	if c.conflict != 0 {
		g.conflicts++
	}
	if c.mask != 0 {
		g.split[c.count]++
		for _, i := range c.ids[:c.count] {
			g.used[i] = true
		}
	}
}

func newAnalyticGrid(t *testing.T, parts []Placement, l Layout, geo []contactFace, step float64, align bool, limit int) *analyticGrid {
	report, err := FindContacts(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	rows := make([][]uint32, len(geo))
	sides := make([]int, len(rows))
	for _, s := range report.Segments {
		rows[s.Face] = append(rows[s.Face], s.Other)
	}
	for _, pairs := range [][][2]uint32{report.Ambiguous, report.Coplanar} {
		for _, p := range pairs {
			if cacheLiftAxis(geo[p[0]], geo[p[1]]) < 0 {
				for i, v := range p {
					rows[v] = append(rows[v], p[1-i])
					sides[v]++
				}
			}
		}
	}
	for _, adaptive := range []bool{false, true} {
		if err := cacheLiftContactsFor(geo, rows, sides, adaptive); err != nil {
			t.Fatal(err)
		}
	}
	var proof burialProof
	if err := proof.prepare(parts, geo); err != nil {
		t.Fatal(err)
	}
	g := &analyticGrid{step: step, limit: limit, used: map[int]bool{}}
	var active []int
	for i, face := range geo {
		proof.beginFace(uint32(i), face)
		ordinary := len(rows[i]) - sides[i]
		axes := pieceAxes(face)
		if align {
			axes = alignedAxes(face, rows[i][:ordinary], geo, step)
		}
		frame, err := makeCacheFrame(axes, face)
		if err != nil {
			t.Fatal("frame", i, err)
		}
		first := len(g.planes)
		for j, other := range rows[i] {
			marker := other & (cacheLiftedFace | cacheAdaptiveFace)
			g.planes = append(g.planes, frame.sweptContact(face, geo[other&^marker], marker, j < ordinary))
		}
		cols, height := 1, 1
		for _, v := range frame.triangle.points[:3] {
			cols = max(cols, int(math.Ceil(v[0]/step)))
			height = max(height, int(math.Ceil(v[1]/step)))
		}
		g.faces = append(g.faces, analyticFace{axes, cols, height, len(g.cells)})
		for y := range height {
			h := frame.triangle.clip(cacheLine{0, 1, -float32(float64(y) * step)}, false)
			h = h.clip(cacheLine{0, 1, -float32(float64(y+1) * step)}, true)
			for x := range cols {
				at := len(g.cells)
				g.cells = append(g.cells, analyticCell{})
				p := h.clip(cacheLine{1, 0, -float32(float64(x) * step)}, false)
				p = p.clip(cacheLine{1, 0, -float32(float64(x+1) * step)}, true)
				if p.n < 3 {
					continue
				}
				g.occupied++
				buried, err := proof.buried(&frame, &p)
				if err != nil {
					t.Fatal(err)
				}
				if buried {
					g.buried++
					continue
				}
				active = active[:0]
				var spans [2]float64
				for k := first; k < len(g.planes); k++ {
					cut := analyticClip(p, g.planes[k])
					if cut.n < 3 {
						continue
					}
					// Select longest clipped footprints. Additional active prisms
					// still disqualify every conflicting sector in certify.
					var span float64
					for j, v := range cut.points[:cut.n] {
						for _, w := range cut.points[:j] {
							d := v.Subtract(w)
							span = max(span, matrix.Vec2Dot(d, d))
						}
					}
					active = append(active, k)
					for j := 0; j < min(2, len(active)-1); j++ {
						if span > spans[j] {
							spans[j], span = span, spans[j]
							active[j], active[len(active)-1] = active[len(active)-1], active[j]
						}
					}
					if len(active) <= 2 {
						spans[len(active)-1] = span
					}
				}
				g.certify(&frame, face, uint32(i), at, p, cacheUV{(float64(x) + .5) * step, (float64(y) + .5) * step}, active)
			}
		}
	}
	return g
}

func (g *analyticGrid) replay(t *testing.T, c *compactFixture, geo []contactFace, r *visibleRaster) {
	// 48 bytes per face including dimensions and rectangle offset, 4 per
	// cell including holes. Unsplit cells inline their base. Split records
	// hold one or two prism references, a valid-sector mask and a base.
	// Each prism uses five FP32 triples shared across cells on the same face.
	// Single, unfiltered point taps grant tightly packed one-word radiance.
	address := 48*len(g.faces) + 4*len(g.cells) + 12*g.split[1] + 16*g.split[2] + 60*len(g.used)
	t.Logf("cells=%d occupied=%d buried=%d active[0 1 2 >2]=%v served[0 1 2]=%v conflictCells=%d noAnchor=%d planesets=%d taps=%d width<1mm=%d", len(g.cells), g.occupied, g.buried, g.active, g.split, g.conflicts, g.failed, len(g.used), len(g.points), g.thin)
	t.Logf("address=%d display4=%d display8=%d total4=%d total8=%d", address, len(g.points)*4, len(g.points)*8, address+len(g.points)*4, address+len(g.points)*8)
	var kind [4]int
	var dense [4]int
	var sparse [4]int
	var visits, thin, far, blocked, liftBlocked, peak, endpoint int
	lifts := make([][2]matrix.Vec3, len(geo))
	for i, f := range geo {
		n := f.p[1].Subtract(f.p[0]).Cross(f.p[2].Subtract(f.p[0])).Normal()
		ext := matrix.Vec3Max(f.p[0].Abs(), f.p[1].Abs(), f.p[2].Abs())
		lifts[i] = [2]matrix.Vec3{n.Scale(1e-5), n.Scale(max(1e-6, 16*matrix.FloatEpsilon*n.Abs().Dot(ext)))}
	}
	var hits []int
	for _, v := range c.views {
		r.project(t, visibleTourView("nocturne", v.tick))
		hits = hits[:0]
		missing := 0
		for at, id := range r.owner {
			if id == 0 {
				continue
			}
			hits = append(hits, at)
			face := uint32(c.toPlayer[id-1])
			x := r.view.origin.Add(r.x[at%visibleWidth].Add(r.y[at/visibleWidth]).Scale(r.depth[at]))
			p := matrix.NewVec3(x[0], x[1], x[2])
			slot, reason, narrow := g.lookup(face, p)
			kind[reason]++
			if slot < 0 {
				missing++
				continue
			}
			q := g.points[slot]
			if narrow {
				thin++
			}
			if p.Subtract(q).LengthSquared() > .0625 {
				far++
			}
			if c.exchange.tree.IsOccluded(tinybvh.Ray{Origin: q.Add(lifts[face][0]), Direction: p.Subtract(q), Limit: 1}) {
				blocked++
			}
			if c.exchange.tree.IsOccluded(tinybvh.Ray{Origin: q.Add(lifts[face][1]), Direction: p.Subtract(q), Limit: 1}) {
				liftBlocked++
			}
			f := g.faces[face]
			d := p.Subtract(f.axes.Origin)
			u, w := d.Dot(f.axes.U), d.Dot(f.axes.V)
			cell := g.cells[f.offset+max(0, min(f.cols-1, int(u/matrix.Float(g.step))))+f.cols*max(0, min(f.rows-1, int(w/matrix.Float(g.step))))]
			visits += cell.count
			for _, i := range cell.ids[:cell.count] {
				if analyticSide(g.planes[i], u, w) >= 2 {
					endpoint++
					break
				}
			}
		}
		peak = max(peak, missing)
		for _, q := range v.probes {
			_, reason, _ := g.lookup(uint32(c.toPlayer[q.Face]), q.Position)
			sparse[reason]++
		}
		for rep := range pairedSeeds {
			rng := rand.New(rand.NewPCG(0x5671f, uint64(0x19552de+rep)))
			for i := range pairedStrata {
				lo, hi := i*len(hits)/pairedStrata, (i+1)*len(hits)/pairedStrata
				at := hits[lo+rng.IntN(hi-lo)]
				x := r.view.origin.Add(r.view.ray(at%visibleWidth, at/visibleWidth).Scale(r.depth[at]))
				_, reason, _ := g.lookup(uint32(c.toPlayer[r.owner[at]-1]), matrix.NewVec3(x[0], x[1], x[2]))
				dense[reason]++
			}
		}
	}
	t.Logf("views=%d [served guard conflict unproved] all=%v dense=%v sparse=%v peakMissing=%d width<1mm=%d finiteEndpoint=%d servedPrismVisits=%d beyond25cm=%d blocked=%d adaptiveBlocked=%d", len(c.views), kind, dense, sparse, peak, thin, endpoint, visits, far, blocked, liftBlocked)
	if blocked+liftBlocked+far > 0 {
		t.Error("invalid reachability")
	}
}

func TestAnalyticContactGrid(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires Nocturne chart exports and player placements")
	}
	c := newCompactFixture(t, dir, path)
	geo, err := contactGeometry(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	parts := visibleParts(t, dir, "nocturne")
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, parts, l)
	for _, step := range []float64{1, .5} {
		for _, align := range []bool{true, false} {
			for _, limit := range []int{2, 1} {
				t.Logf("pitch=%.1fcm contactAligned=%v analytic limit=%d", 25*step, align, limit)
				g := newAnalyticGrid(t, c.parts, c.layout, geo, step, align, limit)
				g.replay(t, c, geo, r)
			}
		}
	}
}

func TestAnalyticContactDivider(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	for _, z := range []matrix.Float{-1, 5e-6} {
		for _, limit := range []int{1, 2} {
			parts := []Placement{{[]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {.5, .75, 0}}, []uint32{0, 1, 2}}}
			for j := range limit {
				x := matrix.Float(.375) + matrix.Float(j)*.0005
				parts = append(parts, Placement{[]matrix.Vec3{{x, .03, z}, {x, .23, z}, {x, .13, 1}}, []uint32{0, 1, 2}})
			}
			l, _ := contactFixture(t, parts)
			geo, err := contactGeometry(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			w := newVisibleSupport(t, parts, l)
			for _, step := range []float64{1, .5} {
				for _, align := range []bool{false, true} {
					g := newAnalyticGrid(t, parts, l, geo, step, align, limit)
					check := func(x, y matrix.Float) int {
						p := matrix.Vec3{x, y, 0}
						i, _, _ := g.lookup(0, p)
						if i < 0 || secondaryBlocked(w, 0, p, g.points[i]) || p.Subtract(g.points[i]).LengthSquared() > .0625 {
							t.Fatal("unsupported side", limit, step, align, z, p, i)
						}
						return i
					}
					left, right := check(.3749, .13), check(.3756, .13)
					if left == right {
						t.Fatal("shared across divider")
					}
					if limit == 2 {
						middle := check(.37525, .13)
						if middle == left || middle == right {
							t.Fatal("lost half-millimeter strip")
						}
					}
					for j := range limit {
						x := matrix.Float(.375) + matrix.Float(j)*.0005
						if i, _, _ := g.lookup(0, matrix.Vec3{x, .13, 0}); i >= 0 {
							t.Fatal("uncertain chord accepted")
						}
						check(x, .42)
					}
				}
			}
		}
	}
}
