//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
)

type pieceField struct {
	r    CacheRegions
	axes []CacheAxes
	geo  []contactFace
	t    *testing.T
}

func newPieceField(t *testing.T, parts []Placement, l Layout) *pieceField {
	geo, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	axes := make([]CacheAxes, len(geo))
	for i, f := range geo {
		a := newPrimitiveAddress(f)
		axes[i] = CacheAxes{a.o, a.u.Scale(4), a.v.Scale(4), a.cols, a.rows}
	}
	r, err := buildRegionPartition(parts, l, axes, cacheLifted, &pieceStats{spatial: os.Getenv("KAIJU_GI_SPATIAL_PIECES") == "1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Roots) != len(geo) {
		t.Fatal("require a single root per face")
	}
	return &pieceField{r, axes, geo, t}
}

// Recover the same continuous region as the native comparison's half-plane
// decisions. A field sample may only contribute from this convex polygon.
func (b *pieceField) region(q chartref.Query) (cacheFrame, cachePoly, uint32) {
	a := b.axes[q.Face]
	frame, err := makeCacheFrame(a, b.geo[q.Face])
	if err != nil {
		b.t.Fatal(err)
	}
	d := q.Position.Subtract(a.Origin)
	u, v := d.Dot(a.U), d.Dot(a.V)
	poly := frame.triangle
	key := b.r.Roots[q.Face]
	for key != cacheUnknown && key&cacheBranch != 0 {
		node := b.r.Nodes[key&^cacheBranch:]
		l := cacheLine{math.Float32frombits(node[0]), math.Float32frombits(node[1]), math.Float32frombits(node[2])}
		left := u*matrix.Float(l[0])+v*matrix.Float(l[1])+matrix.Float(l[2]) < 0
		poly = poly.clip(l, left)
		key = node[4]
		if left {
			key = node[3]
		}
	}
	return frame, poly, key
}

type pieceTap struct {
	id     int
	weight matrix.Float
}
type pieceBatch struct {
	points             []chartref.Query
	index              map[chartref.Query]int
	rows               [][]pieceTap
	stranded, fallback int
}

func (b *pieceField) samples(probes []chartref.Query) pieceBatch {
	ruled := os.Getenv("KAIJU_GI_RULED") == "1"
	out := pieceBatch{index: map[chartref.Query]int{}, rows: make([][]pieceTap, len(probes))}
	for i, p := range probes {
		f, poly, key := b.region(p)
		if key == cacheUnknown || poly.n < 3 {
			out.stranded++
			continue
		}
		add := func(point matrix.Vec3, weight matrix.Float) {
			q := chartref.Query{Face: p.Face, Position: point}
			_, _, owner := b.region(q)
			if owner != key {
				b.t.Fatal("sample escaped piece")
			}
			id, found := out.index[q]
			if !found {
				id = len(out.points)
				out.points = append(out.points, q)
				out.index[q] = id
			}
			out.rows[i] = append(out.rows[i], pieceTap{id, weight})
		}
		foot := os.Getenv("KAIJU_GI_FOOTPRINT")
		average := func(h cachePoly, w matrix.Float) {
			table := PieceAtlas{Regions: b.r, Axes: b.axes}
			verts := make(exteriorPolygon, 0, h.n)
			for _, a := range h.points[:h.n] {
				verts = append(verts, f.o.Add(f.u.Scale(a[0])).Add(f.v.Scale(a[1])))
			}
			integrate := func(v exteriorPolygon, scale matrix.Float) {
				c, area := panelCentroid(v)
				point := matrix.NewVec3(c[0], c[1], c[2])
				_, valid := table.query(int(key), b.geo[p.Face], point)
				if area == 0 || !valid || table.owner(uint32(p.Face), point, nil) != key {
					out.fallback++
					point = b.r.Anchors[key]
					if _, ok := table.query(int(key), b.geo[p.Face], point); !ok {
						b.t.Fatal("footprint fallback")
					}
				}
				add(point, w*scale)
			}
			if foot == "four" {
				l, r := bisectPanel(b.t, verts)
				for _, v := range []exteriorPolygon{l, r} {
					a, c := bisectPanel(b.t, v)
					integrate(a, .25)
					integrate(c, .25)
				}
			} else {
				integrate(verts, 1)
			}
		}
		if ruled {
			g, err := newRuledGrid(poly)
			if err != nil {
				b.t.Fatal(err)
			}
			d := p.Position.Subtract(f.axes.Origin)
			uv := g.mapPoint(cacheUV{float64(d.Dot(f.axes.U)), float64(d.Dot(f.axes.V))})
			x, y := int(math.Floor(uv[0])), int(math.Floor(uv[1]))
			if x < 0 || y < 0 || x >= g.width || y >= g.height {
				b.t.Fatal("ruled address", uv, g.width, g.height)
			}
			table := PieceAtlas{Regions: b.r, Axes: b.axes}
			for j := range 4 {
				u, v := x+j%2, y+j/2
				w := (1 - math.Abs(uv[0]-float64(u))) * (1 - math.Abs(uv[1]-float64(v)))
				if w <= 0 {
					continue
				}
				u, v = min(u, g.width-1), min(v, g.height-1)
				a := g.sample(u, v)
				anchor := f.o.Add(f.u.Scale(a[0])).Add(f.v.Scale(a[1]))
				point := matrix.NewVec3(anchor[0], anchor[1], anchor[2])
				_, ok := table.query(int(key), b.geo[p.Face], point)
				if !ok || table.owner(uint32(p.Face), point, nil) != key {
					out.fallback++
					point = b.r.Anchors[key]
					if _, ok = table.query(int(key), b.geo[p.Face], point); !ok {
						b.t.Fatal("ruled fallback escaped")
					}
				}
				add(point, matrix.Float(w))
			}
			continue
		}
		var span float64
		for j, x := range poly.points[:poly.n] {
			for _, y := range poly.points[:j] {
				d := x.Subtract(y)
				span = max(span, matrix.Vec2Dot(d, d))
			}
		}
		if span <= 1 && foot != "" {
			average(poly, 1)
			continue
		}
		if span <= 1 {
			add(b.r.Anchors[key], 1)
			continue
		}
		d := p.Position.Subtract(f.axes.Origin)
		uv := cacheUV{float64(d.Dot(f.axes.U)), float64(d.Dot(f.axes.V))}
		x, y := math.Floor(uv[0]), math.Floor(uv[1])
		// Clip the support to this piece before choosing a limiting value.
		// Work on the 25 cm lattice, one cell on each side of each tap.
		for j := range 4 {
			a, c := x+float64(j%2), y+float64(j/2)
			w := (1 - math.Abs(uv[0]-a)) * (1 - math.Abs(uv[1]-c))
			if w <= 0 {
				continue
			}
			h := poly.clip(cacheLine{1, 0, -float32(a - 1)}, false)
			h = h.clip(cacheLine{1, 0, -float32(a + 1)}, true)
			h = h.clip(cacheLine{0, 1, -float32(c - 1)}, false)
			h = h.clip(cacheLine{0, 1, -float32(c + 1)}, true)
			if foot != "" && h.n >= 3 {
				// Average the part of this texel owned by the receiver.
				// Beyond the boundary use the supported part of its filter.
				g := h.clip(cacheLine{1, 0, -float32(a - .5)}, false)
				g = g.clip(cacheLine{1, 0, -float32(a + .5)}, true)
				g = g.clip(cacheLine{0, 1, -float32(c - .5)}, false)
				g = g.clip(cacheLine{0, 1, -float32(c + .5)}, true)
				if g.n < 3 {
					g = h
				}
				average(g, matrix.Float(w))
				continue
			}
			point, ok := matrix.Vec3{}, false
			if h.n >= 3 {
				point, ok = f.anchor(&h, cacheUV{a, c})
			}
			if !ok {
				out.fallback++
				point = b.r.Anchors[key]
			}
			add(point, matrix.Float(w))
		}
	}
	return out
}

func TestPieceLight(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart exports")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			b := newPieceField(t, parts, l)
			control, axes, base := cacheFixture(t, parts, l)
			r := newVisibleRaster(t, parts, l)
			s := newVisibleSupport(t, parts, l)
			s.detail = newVisibleDetail(t, parts, l)
			r.project(t, visibleTourView(name, 12))
			pairs, weights, _ := r.samples(t, s)
			probes := make([]chartref.Query, len(weights))
			for i := range probes {
				probes[i] = pairs[2*i]
			}
			type stats struct {
				reflectorStats
				stranded, fallback, points int
			}
			var black []visibleDonor
			var losses [5]reflectorStats
			var dense reflectorStats
			mode := os.Getenv("KAIJU_GI_EXPOSED")
			var exchange *panelExchange
			if os.Getenv("KAIJU_GI_EXCHANGE") == "1" {
				exchange = newPanelExchange(t, parts, l, faces, donors)
			}
			var basis []firsthit.Query
			if mode == "area" || mode == "cover" {
				basis = exposedBasis(t, parts, l, 65535, mode == "cover")
			}
			score := func(tick int, probes []chartref.Query, weight []int, rho func(int, matrix.Float, matrix.Float) matrix.Vec3, rays int, seed uint64, e *stats) {
				lamp, _ := visibleLamp(name, tick)
				batch := b.samples(probes)
				e.points += len(batch.points)
				e.stranded += batch.stranded
				e.fallback += batch.fallback
				evaluate := func(q []chartref.Query, seed uint64) []chartref.Estimate {
					if len(q) == 0 {
						return nil
					}
					v, err := chartref.Evaluate(faces, []incident.Source{lamp}, rho, q, rays, seed)
					if err != nil {
						t.Fatal(err)
					}
					return v
				}
				ref := evaluate(probes, seed)
				var values []chartref.Estimate
				if exchange != nil {
					if cut := os.Getenv("KAIJU_GI_PANEL_CUT"); cut != "" {
						values = exchange.cut(t, &batch, exchange.signals(t, lamp, black), cut == "represent")
					} else {
						values = exchange.integrate(t, transferBarycentrics(faces, batch.points), lamp, black)
					}
				} else if os.Getenv("KAIJU_GI_PIECE_SHARED") == "1" {
					// Optimistic 128-link limit on queried taps. Keep the
					// physical donor distribution independent of this subset.
					queries := transferBarycentrics(faces, batch.points)
					for i, q := range queries {
						f := faces[q.Face].P
						p := f[0].Add(f[1].Subtract(f[0]).Scale(q.U)).Add(f[2].Subtract(f[0]).Scale(q.V))
						a := batch.points[i]
						_, _, old := b.region(a)
						a.Position = p
						if _, _, k := b.region(a); k != old {
							t.Fatal("reconstructed sample escaped piece", i)
						}
					}
					perTap := make([][5]matrix.Vec3, len(queries))
					update := func(m []visibleDonor, sign matrix.Float) []matrix.Vec3 {
						field, err := firsthit.NewSharedTransfer(faces, firstMaterials(m), queries, 32)
						if err != nil {
							t.Fatal(err)
						}
						v, _, err := field.Update([]incident.Source{lamp})
						if err != nil {
							t.Fatal(err)
						}
						rows := make([]int, len(queries))
						for i := range rows {
							rows[i] = i
						}
						var result []firsthit.VariableLoss
						if mode != "" {
							result, err = field.ReplayExposedRows(queries, firstMaterials(m), rows, basis)
						} else {
							result, err = field.ReplayVariableRows(queries, firstMaterials(m), rows)
						}
						if err != nil {
							t.Fatal(err)
						}
						for i, a := range result {
							for k, value := range [...]matrix.Vec3{a.Exact, a.ExactAtFace, a.ExactAtGuard, a.Substituted, a.NearestFour} {
								perTap[i][k].AddAssign(value.Scale(sign))
							}
						}
						return v
					}
					lit := update(donors, 1)
					if black != nil {
						for i, v := range update(black, -1) {
							lit[i] = lit[i].Subtract(v)
						}
					}
					for i, q := range probes {
						for k := range losses {
							var sum matrix.Vec3
							for _, tap := range batch.rows[i] {
								sum.AddAssign(perTap[tap.id][k].Scale(tap.weight))
							}
							losses[k].add(ref[i], sum, visibleAlbedo(q, faces[q.Face], &donors[q.Face]), weight[i], 0, 0)
						}
					}
					values = make([]chartref.Estimate, len(lit))
					for i, v := range lit {
						values[i].RGB = v
					}
				} else {
					values = evaluate(batch.points, seed+0xe571)
				}
				for i, q := range probes {
					if tick == 12 {
						_, poly, key := b.region(q)
						if key == cacheUnknown || poly.n < 3 {
							a := axes[q.Face]
							old, depth := control.locateDepth(t, a, base[q.Face], q.Position)
							a.Cols, a.Rows = 1, 1
							_, d := b.r.locateDepth(t, a, q.Face, q.Position)
							t.Logf("missing probe=%d face=%d depth=%d vertices=%d grid=%dx%d old=%d oldDepth=%d", i, q.Face, d, poly.n, axes[q.Face].Cols, axes[q.Face].Rows, old, depth)
						}
					}
					var sum matrix.Vec3
					for _, tap := range batch.rows[i] {
						sum.AddAssign(values[tap.id].RGB.Scale(tap.weight))
					}
					if exchange != nil && exchange.pack != nil {
						var full matrix.Vec3
						for _, tap := range batch.rows[i] {
							full.AddAssign(exchange.dense[tap.id].Scale(tap.weight))
						}
						dense.add(ref[i], full, visibleAlbedo(q, faces[q.Face], &donors[q.Face]), weight[i], 0, 0)
					}
					prev := e.err
					e.add(ref[i], sum, visibleAlbedo(q, faces[q.Face], &donors[q.Face]), weight[i], 0, 0)
					if os.Getenv("KAIJU_GI_ERRORS") == "1" && tick == 12 {
						_, poly, key := b.region(q)
						t.Logf("probe %d face %d leaf %d extent %v true %.7g got %.7g diff %.7g taps %d", i, q.Face, key, pieceBounds(&poly), e.err.truth-prev.truth, e.err.estimate-prev.estimate, (e.err.estimate-prev.estimate)-(e.err.truth-prev.truth), len(batch.rows[i]))
					}
				}
			}
			report := func(label string, e stats) {
				if dense.err.truth > 0 {
					t.Logf("%s all packets Y NMAE=%.3f%% brightness=%.3f%% red=%.3f%% lost=%d/%d", label, 100*dense.err.absolute/dense.err.truth, 100*dense.err.estimate/dense.err.truth, 100*dense.got/dense.ref, dense.lost, dense.positive)
					dense = reflectorStats{}
				}
				for i, kind := range []string{"exact", "represented", "guarded", "substitute", "nearest4"} {
					a := losses[i]
					if a.err.truth > 0 {
						t.Logf("%s %s Y NMAE=%.3f%% brightness=%.3f%% red=%.3f%% lost=%d/%d", label, kind, 100*a.err.absolute/a.err.truth, 100*a.err.estimate/a.err.truth, 100*a.got/a.ref, a.lost, a.positive)
					}
					losses[i] = reflectorStats{}
				}
				if mode != "" {
					label += " original shared control"
				}
				if e.ref <= 0 || e.err.truth <= 0 {
					t.Fatal("missing reference")
				}
				t.Logf("%s points=%d fallback=%d stranded=%d/%d Y NMAE=%.3f%% brightness=%.3f%% red=%.3f%% lost=%d/%d", label, e.points, e.fallback, e.stranded, e.queries, 100*e.err.absolute/e.err.truth, 100*e.err.estimate/e.err.truth, 100*e.got/e.ref, e.lost, e.positive)
			}
			var view, hidden stats
			score(12, probes, weights, func(i int, u, v matrix.Float) matrix.Vec3 { return donors[i].reflectance(u, v) }, 16384, 0xc5be3741, &view)
			report("tick12", view)
			if name != "gallery" {
				return
			}
			patch := newReflectorWorld(t, dir)
			black = patch.black
			for _, x := range [][2]int{{110, 4781}, {120, 5043}, {130, 5476}, {140, 7178}, {294, 4276}, {304, 3661}, {314, 3536}, {324, 3422}} {
				lamp, _ := visibleLamp(name, x[0])
				q, weights := patch.patch(t, x[0], x[1], lamp, false)
				score(x[0], q, weights, patch.delta, 4096, 0xbd651a4+uint64(x[0]), &hidden)
			}
			report("hidden", hidden)
		})
	}
}
