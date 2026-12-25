//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"math/bits"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

type transverseBand struct {
	v, lo, hi float64
	base, n   int
}
type transverseLeaf struct {
	axis, perp, origin contactPoint
	stations           []transverseBand
	edge, other        int
}

func transverseBuild(t *testing.T, c *compactFixture, geo []contactFace, flat [][3]bool, key int) transverseLeaf {
	a := &c.atlas
	id := a.Regions.Faces[key]
	frame, err := makeCacheFrame(a.Axes[id], geo[id])
	if err != nil {
		t.Fatal(err)
	}
	p := frame.triangle
	if int(a.owner(id, a.Regions.Anchors[key], &p)) != key {
		t.Fatal("bad owner")
	}
	var vertices []contactPoint
	var center contactPoint
	for _, v := range p.points[:p.n] {
		q := frame.o.Add(frame.u.Scale(v[0])).Add(frame.v.Scale(v[1]))
		vertices = append(vertices, q)
		center = center.Add(q)
	}
	center = center.Scale(1 / float64(len(vertices)))
	n := frame.u.Cross(frame.v).Normal()
	g := transverseLeaf{other: -1}
	best := math.Inf(1)
	var height float64
	// One edge per entire convex leaf. Select by finite distance to its
	// vertex mean; suppress internal flat triangulation edges.
	for j, f := range geo {
		if uint32(j) == id {
			continue
		}
		tri := exteriorFace(f)
		for k, x := range tri {
			y := tri[(k+1)%3]
			if flat[j][k] {
				continue
			}
			e := y.Subtract(x)
			tan := e.Subtract(n.Scale(n.Dot(e)))
			if tan.LengthSquared() < 1e-12 {
				continue
			}
			d := center.Subtract(x)
			dist := d.Subtract(e.Scale(max(0, min(1, d.Dot(e)/e.LengthSquared())))).LengthSquared()
			if dist >= best {
				continue
			}
			best = dist
			g.axis = tan.Normal()
			g.perp = n.Cross(g.axis)
			g.origin = x
			g.other, g.edge = j, k
			height = 0
			a, b := n.Dot(d), n.Dot(d.Subtract(e))
			if a*b > 0 {
				height = min(math.Abs(a), math.Abs(b))
			}
		}
	}
	if g.other < 0 {
		t.Fatal("no edge")
	}
	var cuts []float64
	var uv []cacheUV
	for _, p := range vertices {
		d := p.Subtract(g.origin)
		q := cacheUV{d.Dot(g.axis), d.Dot(g.perp)}
		cuts = append(cuts, q[1])
		uv = append(uv, q)
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)
	row := func(v float64) transverseBand {
		lo, hi := math.Inf(1), math.Inf(-1)
		u := uv[len(uv)-1]
		for _, w := range uv {
			if v == u[1] {
				lo, hi = min(lo, u[0]), max(hi, u[0])
			}
			if v > min(u[1], w[1]) && v < max(u[1], w[1]) {
				x := u[0] + (w[0]-u[0])*((v-u[1])/(w[1]-u[1]))
				lo, hi = min(lo, x), max(hi, x)
			}
			u = w
		}
		if hi < lo {
			t.Fatal("invalid span")
		}
		return transverseBand{v: v, lo: lo, hi: hi, n: 1 + int(math.Ceil((hi-lo)/.25))}
	}
	g.stations = []transverseBand{row(cuts[0])}
	var refine func(transverseBand, transverseBand)
	refine = func(a, b transverseBand) {
		// The supporting line gives a lower bound on distance to the
		// finite edge throughout this strip. Keep a 10 µm geometric
		// floor at true contacts. Include both ends of each full chord.
		d := math.Hypot(height, max(0, max(a.v, -b.v)))
		if b.v-a.v > max(1e-5, min(.25, .25*d)) || max(math.Abs(a.lo-b.lo), math.Abs(a.hi-b.hi)) > .25 {
			mid := row((a.v + b.v) / 2)
			if mid.v > a.v && mid.v < b.v {
				refine(a, mid)
				refine(mid, b)
				return
			}
		}
		last := g.stations[len(g.stations)-1]
		b.base = last.base + last.n
		g.stations = append(g.stations, b)
	}
	for _, v := range cuts[1:] {
		refine(g.stations[len(g.stations)-1], row(v))
	}
	return g
}

// Only accept representable sites in the original convex support.
func (g transverseLeaf) point(c *compactFixture, geo []contactFace, k int, r transverseBand, l int) (matrix.Vec3, bool) {
	id := c.atlas.Regions.Faces[k]
	tx := r.lo + (r.hi-r.lo)*float64(l)/float64(max(1, r.n-1))
	world := g.origin.Add(g.axis.Scale(tx)).Add(g.perp.Scale(r.v))
	anchor := cacheWorld(c.atlas.Regions.Anchors[k])
	for eps := 0x1p-22; eps <= 1; eps *= 2 {
		p := world.Add(anchor.Subtract(world).Scale(eps))
		req, valid := c.atlas.query(k, geo[id], matrix.NewVec3(p[0], p[1], p[2]))
		if valid {
			actual, _, _ := c.exchange.data(req)
			if c.atlas.owner(id, actual, nil) == uint32(k) {
				return actual, true
			}
		}
	}
	return matrix.Vec3{}, false
}

func TestTransverseReference(t *testing.T) {
	transverseScreen(t, false, false)
}

func TestTransverseSupport(t *testing.T) {
	transverseScreen(t, true, false)
}

func TestTransverseDiagnosis(t *testing.T) {
	transverseScreen(t, false, true)
}

func transverseScreen(t *testing.T, geometryOnly, diagnosis bool) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires original Nocturne placements")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
	geo, err := contactGeometry(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	trace := chartref.Geometry{Tree: c.exchange.tree, Faces: c.exchange.faces}
	flat := make([][3]bool, len(geo))
	for j, f := range geo {
		for k, h := range f.neighbor {
			if h == 0 {
				continue
			}
			flat[j][k] = true
			for _, q := range geo[h-1].p {
				if !slices.Contains(f.p[:], q) && solidOrientation(f.p, q) != 0 {
					flat[j][k] = false
					break
				}
			}
		}
	}
	sample := func(i int, u, v matrix.Float) matrix.Vec3 { return c.srcDonors[i].reflectance(u, v) }
	from := make([]int, len(c.toPlayer))
	for i, j := range c.toPlayer {
		from[j] = i
	}

	screen := func(v compactView, opening bool) {
		if diagnosis && (v.tick != 181 || opening) {
			return
		}
		lamp, _ := visibleLamp("nocturne", v.tick)
		type tap struct {
			at     int
			weight matrix.Float
		}
		weights := make([][]tap, len(v.probes))
		queries := slices.Clone(v.probes)

		type site struct{ k, i int }
		used := map[site]int{}
		grids := map[int]transverseLeaf{}
		cost, old, missing, stationCount := 0, 0, 0, 0
		var alias, invalid, blocked int
		for i, q := range v.probes {
			id := uint32(c.toPlayer[q.Face])
			k := int(c.atlas.owner(id, q.Position, nil))
			if k >= len(c.atlas.Rects) || c.atlas.Rects[k].W == 0 {
				missing++
				continue
			}
			g, ok := grids[k]
			if !ok {
				g = transverseBuild(t, c, geo, flat, k)
				grids[k] = g
				r := c.atlas.Rects[k]
				old += r.W * r.H
				points := map[matrix.Vec3]bool{}
				for _, s := range g.stations {
					cost += s.n
					stationCount++
					for l := range s.n {
						p, ok := g.point(c, geo, k, s, l)
						if !ok {
							invalid++
							continue
						}
						if points[p] {
							alias++
						}
						points[p] = true
					}
				}
			}
			d := cacheWorld(q.Position).Subtract(g.origin)
			x, v := d.Dot(g.axis), d.Dot(g.perp)
			s := g.stations
			j := 1
			for j < len(s)-1 && v > s[j].v {
				j++
			}
			h := max(0, min(1, (v-s[j-1].v)/(s[j].v-s[j-1].v)))
			if opening {
				t.Logf("key=%d face=%d edge=%d/%d blocker=%v at=%v v=%g interval=%g..%g", k, id, g.other, g.edge, geo[g.other].p, q.Position, v, s[j-1].v, s[j].v)
			}
			var support float64
			for a, b := range []float64{1 - h, h} {
				r := s[j-1+a]
				u := max(0, min(1, (x-r.lo)/max(1e-12, r.hi-r.lo))) * float64(r.n-1)
				for l := int(u); l <= min(int(u)+1, r.n-1); l++ {
					f := b * (1 - math.Abs(u-float64(l)))
					if f <= 0 {
						continue
					}
					label := site{k, r.base + l}
					at, ok := used[label]
					if !ok {
						if actual, valid := g.point(c, geo, k, r, l); valid {
							at = len(queries)
							queries = append(queries, chartref.Query{Face: from[id], Position: actual})
							used[label] = at
							ok = true
						}
					}
					if !ok {
						continue
					}
					// Check both displaced segments, including every original
					// face as a two-sided stop. Missing taps stay black.
					for _, lift := range []contactPoint{cacheLift(geo[id]), adaptiveContactLift(geo[id])} {
						o := q.Position.Add(bandVec(lift))
						d := queries[at].Position.Add(bandVec(lift)).Subtract(o)
						if _, hit := trace.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 1}, true); hit {
							blocked++
							ok = false
							break
						}
					}
					if !ok {
						continue
					}
					weights[i] = append(weights[i], tap{at, matrix.Float(f)})
					support += f
				}
			}
			if support < .999999 {
				missing++
			}
		}
		t.Logf("tick=%d opening=%v leaves=%d sites=%d oldSlots=%d aliasesWithinLeaf=%d invalidSites=%d blockedLinks=%d missing=%d", v.tick, opening, len(grids), cost, old, alias, invalid, blocked, missing)
		if geometryOnly {
			return
		}
		rays, reps := 16384, 1
		if opening || v.tick >= 213 {
			rays, reps = 65536, 16
		}
		mean := make([]chartref.Estimate, len(queries))
		for rep := range reps {
			ref, err := chartref.Evaluate(c.srcFaces, []incident.Source{lamp}, sample, queries, rays, 0xc5be3741+uint64(rep))
			if err != nil {
				t.Fatal(err)
			}
			for i, x := range ref {
				mean[i].RGB.AddAssign(x.RGB.Scale(1 / matrix.Float(reps)))
				a := x.StdErr.Scale(1 / matrix.Float(reps))
				mean[i].StdErr.AddAssign(a.Multiply(a))
			}
		}
		for i := range mean {
			for k, x := range mean[i].StdErr {
				mean[i].StdErr[k] = matrix.Sqrt(x)
			}
		}
		var stat, noise visibleError
		residual := make([]visibleError, len(v.probes))
		var lost int
		for i, q := range v.probes {
			var pred chartref.Estimate
			for _, p := range weights[i] {
				a := mean[p.at]
				pred.RGB.AddAssign(compactPublish(t, a.RGB).Scale(p.weight))
				pred.StdErr.AddAssign(a.StdErr.Scale(p.weight))
				if opening {
					t.Logf("p=%v weight=%g red=%g", queries[p.at].Position, p.weight, a.RGB[0])
				}
			}
			if mean[i].RGB[0] > 0 && pred.RGB[0] == 0 {
				lost++
			}
			rho := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
			stat.add(mean[i], chartref.Estimate{RGB: pred.RGB}, rho, v.weights[i])
			residual[i].add(mean[i], chartref.Estimate{RGB: pred.RGB}, rho, v.weights[i])
			noise.add(pred, chartref.Estimate{}, rho, v.weights[i])
		}
		if diagnosis {
			t.Logf("lamp=%v", lamp)
			w := newAreaWorld(t, c.exchange.faces, c.donors)
			for i, q := range v.probes {
				s := residual[i]
				if s.absolute < .002*stat.truth {
					continue
				}
				id := uint32(c.toPlayer[q.Face])
				k := int(c.atlas.owner(id, q.Position, nil))
				g := grids[k]
				rho := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
				measure := func(p matrix.Vec3, weight matrix.Float) {
					if s.absolute < .05*stat.truth {
						return
					}
					transversePaths(t, w, trace, lamp, int(id), rho, p, q.Position, 100*float64(v.weights[i])*float64(weight)/stat.truth)
				}
				t.Logf("probe=%d face=%d/%d key=%d p=%v w=%d refY=%.5f%% predY=%.5f%% residual=%+.5fpp incident=%v selected=%d/%d %v", i, id, q.Face, k, q.Position, v.weights[i], 100*s.truth/stat.truth, 100*s.estimate/stat.truth, 100*(s.estimate-s.truth)/stat.truth, mean[i].RGB, g.other, g.edge, geo[g.other].p)
				measure(q.Position, 1)
				for _, w := range weights[i] {
					p := queries[w.at].Position
					d := cacheWorld(p.Subtract(q.Position))
					t.Logf("tap=%d p=%v dt=%.6f dn=%.6f w=%.6f value=%v", w.at, p, d.Dot(g.axis), d.Dot(g.perp), w.weight, mean[w.at].RGB)
					measure(p, w.weight)
				}
			}
		}
		t.Logf("tick=%d opening=%v leaves=%d stations=%d sites=%d oldRectSlots=%d used=%d missing=%d lost=%d refSE=%.3f%% tapSE=%.3f%% Y=%.3f%% NMAE=%.3f%%", v.tick, opening, len(grids), stationCount, cost, old, len(used), missing, lost, 100*stat.noise/stat.truth, 100*noise.noise/stat.truth, 100*stat.estimate/stat.truth, 100*stat.absolute/stat.truth)
	}
	for _, v := range c.views {
		if slices.Contains([]int{61, 91, 123, 124, 181, 213, 214}, v.tick) {
			screen(v, false)
		}
	}
	screen(compactView{tick: 181, probes: []chartref.Query{c.openingProbe(t, dir)}, weights: []int{1}}, true)
}

// Attribute the largest discrepancies to occupied directions, donor distance
// and physical blockers. Re-test each positive path from the camera probe to
// the lifted donor. This last visibility fraction does not correct for the
// changed projected solid angle and is diagnostic only.
func transversePaths(t *testing.T, w *areaWorld, g chartref.Geometry, l incident.Source, face int, rho, p, camera matrix.Vec3, scale float64) {
	n := w.normals[face]
	o, origin := p.Add(w.lifts[face]), camera.Add(w.lifts[face])
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3Up()
	}
	u := axis.Cross(n).Normal()
	v := n.Cross(u)
	const count = 65536
	type part struct {
		y, dist float64
		count   int
	}
	donors := make([]part, len(w.faces))
	blockers := make([]part, len(w.faces))
	var total, near, blocked float64
	var close, npos int
	for j := range count {
		z := (float64(j) + .5) / count
		a := (float64(bits.Reverse32(uint32(j))^0x634591a2) + .5) * 0x1p-32
		s, c := math.Sincos(2 * math.Pi * a)
		d := u.Scale(matrix.Float(math.Sqrt(z) * c)).Add(v.Scale(matrix.Float(math.Sqrt(z) * s))).Add(n.Scale(matrix.Float(math.Sqrt(1 - z))))
		h, ok := g.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: matrix.FloatMax}, false)
		if !ok {
			continue
		}
		if h.T <= .25 {
			close++
		}
		if w.normals[h.Prim].Dot(d) >= 0 {
			continue
		}
		var x matrix.Vec3
		for k := range x {
			x[k] = matrix.Float(float64(o[k]) + h.T*float64(d[k]))
		}
		dr := l.Position.Subtract(x)
		r := dr.Length()
		if r == 0 {
			continue
		}
		cos := min(1, w.normals[h.Prim].Dot(dr.Shrink(r)))
		if cos <= 0 {
			continue
		}
		start := x.Add(w.lifts[h.Prim])
		if _, hit := g.Intersect(tinybvh.Ray{Origin: start, Direction: l.Position.Subtract(start), Limit: 1}, true); hit {
			continue
		}
		intensity := cos / max(.0001, l.Constant+l.Linear*r+l.Quadratic*r*r)
		b := l.Radiance.Scale(intensity).Multiply(w.rho(int(h.Prim), h.U, h.V)).Multiply(rho)
		y := (.2126*float64(b[0]) + .7152*float64(b[1]) + .0722*float64(b[2])) / (math.Pi * count)
		if y <= 0 {
			continue
		}
		npos++
		total += y
		if h.T <= .25 {
			near += y
		}
		add := func(p *part, dist float64) { p.count++; p.y += y; p.dist += y * dist }
		add(&donors[h.Prim], h.T)
		if p != camera {
			link := start.Subtract(origin)
			hit, occluded := g.Intersect(tinybvh.Ray{Origin: origin, Direction: link, Limit: 1}, false)
			if occluded {
				blocked += y
				add(&blockers[hit.Prim], hit.T*float64(link.Length()))
			}
		}
	}
	t.Logf("independent %d rays here=%#.9g receiver=%v origin=%#.9g positive=%d Y=%.8f pose=%.4fpp nearDirections=%.4f%% nearY=%.4f%% blockedFromProbeY=%.4f%%", count, [3]matrix.Float(p), w.faces[face].P, [3]matrix.Float(o), npos, total, total*scale, 100*float64(close)/count, 100*near/total, 100*blocked/total)
	for i, m := range [][]part{donors, blockers} {
		for f, s := range m {
			if s.y <= .05*total {
				continue
			}
			t.Logf("%s %d share=%.5f%% meanDistance=%.8fm n=%d vertices=%v", []string{"donor", "probeBlocker"}[i], f, s.y*100/total, s.dist/s.y, s.count, w.faces[f].P)
		}
	}
}
