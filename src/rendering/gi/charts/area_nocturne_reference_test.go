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
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Grant the sampler double-precision visibility and evaluate only the
// actual footprint of each public probe. Work counts are for those taps,
// never an estimate of full-frame throughput or of a page hit rate.
type nocturneArea struct {
	*balanceReplay
	trace  chartref.Geometry
	lamp   incident.Source
	donors []nocturneNode
}

type nocturneNode struct {
	id       int
	p, light matrix.Vec3
}

func (a *nocturneArea) node(q firsthit.Query, traces *int) nocturneNode {
	id := int(q.Face)
	v := a.faces[id].P
	p := v[0].Add(v[1].Subtract(v[0]).Scale(q.U)).Add(v[2].Subtract(v[0]).Scale(q.V))
	x := nocturneNode{id: id, p: p}
	d := a.lamp.Position.Subtract(p)
	r := d.Length()
	if r == 0 {
		return x
	}
	cos := min(1, a.normals[id].Dot(d.Scale(1/r)))
	if cos <= 0 {
		return x
	}
	o := p.Add(a.lifts[id])
	*traces++
	if _, hit := a.trace.Intersect(tinybvh.Ray{Origin: o, Direction: a.lamp.Position.Subtract(o), Limit: 1}, true); hit {
		return x
	}
	l := a.lamp
	scale := 1 / max(.0001, l.Constant+r*(l.Linear+r*l.Quadratic))
	x.light = l.Radiance.Scale(cos * scale * (1 / math.Pi)).Multiply(a.rho(id, q.U, q.V))
	return x
}

type nocturneAreaRow struct {
	value                                               matrix.Vec3
	blocks, first, visible, shadow, areaLit, angularLit int
}

func (a *nocturneArea) solve(id int, p matrix.Vec3) nocturneAreaRow {
	var row nocturneAreaRow
	var rgb [64]matrix.Vec3
	var gain [64]matrix.Float
	o, n := p.Add(a.lifts[id]), a.normals[id]
	add := func(i int, x nocturneNode) {
		w := a.weight(x.p.Subtract(o), n, x.id)
		rgb[i].AddAssign(x.light.Scale(w))
		gain[i] += w
	}
	// Stable compact block order, no visibility truncation.
	prev := -1
	for i, x := range a.donors {
		d := x.p.Subtract(o)
		if n.Dot(d) <= 0 || a.normals[x.id].Dot(d) >= 0 {
			continue
		}
		row.first++
		h, hit := a.trace.Intersect(tinybvh.Ray{Origin: o, Direction: d.Normal(), Limit: 4e6}, false)
		if !hit || int(h.Prim) != x.id {
			continue
		}
		if i/24 != prev {
			row.blocks++
			prev = i / 24
		}
		row.visible++
		add((row.blocks-1)%64, x)
		if x.light[0] > 0 {
			row.areaLit++
		}
	}
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3Up()
	}
	u := axis.Cross(n).Normal()
	v := n.Cross(u)
	phase := cubaturePhase(p)
	for j := range 32 {
		z := (matrix.Float(j) + .5) / 32
		angle := matrix.Float((bits.Reverse32(uint32(j))^phase)>>8) * (2 * math.Pi / (1 << 24))
		d := u.Scale(matrix.Cos(angle)).Add(v.Scale(matrix.Sin(angle))).Scale(matrix.Sqrt(z)).Add(n.Scale(matrix.Sqrt(1 - z)))
		h, hit := a.trace.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 4e6}, false)
		if !hit || a.normals[h.Prim].Dot(d) >= 0 {
			continue
		}
		x := a.node(firsthit.Query{Face: h.Prim, U: h.U, V: h.V}, &row.shadow)
		add(j, x)
		if x.light[0] > 0 {
			row.angularLit++
		}
	}
	for half := 32; half > 0; half /= 2 {
		for j := range half {
			rgb[j].AddAssign(rgb[j+half])
			gain[j] += gain[j+half]
		}
	}
	row.value = rgb[0].Shrink(max(1, gain[0]))
	return row
}

func (c *compactFixture) openingProbe(t *testing.T, dir string) chartref.Query {
	parts := visibleParts(t, dir, "nocturne")
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, parts, l)
	r.project(t, visibleTourView("nocturne", 181))
	const x, y = 778, 679
	at := y*visibleWidth + x
	if r.owner[at] != 12042 {
		t.Fatal("opening probe changed")
	}
	p := r.view.origin.Add(r.view.ray(x, y).Scale(r.depth[at]))
	return chartref.Query{Face: int(r.owner[at] - 1), Position: matrix.NewVec3(p[0], p[1], p[2])}
}

func TestAreaNocturneReference(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires public Nocturne charts and placement order")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
	w := newAreaWorld(t, c.exchange.faces, c.donors)
	rowFor := make([]int, c.atlas.Width*c.atlas.Height)
	for i, k := range c.atlas.Taps {
		rowFor[k] = i + 1
	}
	sample := func(i int, u, v matrix.Float) matrix.Vec3 { return c.srcDonors[i].reflectance(u, v) }
	ticks := []int{61, 91, 123, 124, 181, 213, 214}
	const truthSeed = 0xc5be3741
	witness := c.openingProbe(t, dir)
	for _, seed := range []uint32{0xc5be3741, 0x3a41c8be} {
		points, pdf, err := firsthit.AreaSamples(w.faces, seed)
		if err != nil || len(points) != 6144 || !(pdf > 0) {
			t.Fatal("proposal", len(points), pdf, err)
		}
		b := &balanceReplay{areaWorld: w, density: make([]matrix.Float, len(w.faces))}
		for i := range b.density {
			b.density[i] = pdf
		}
		s := nocturneArea{balanceReplay: b, trace: chartref.Geometry{Tree: w.tree, Faces: w.faces}, donors: make([]nocturneNode, len(points))}
		sampled := map[uint32]bool{}
		for _, p := range points {
			sampled[p.Face] = true
		}
		t.Logf("areaSeed=%08x truthSeed=%08x pointCount=%d density=%g sampledFaces=%d/%d", seed, truthSeed, len(points), pdf, len(sampled), len(w.faces))
		var total reflectorStats
		views, failed := 0, 0
		for _, v := range c.views {
			if !slices.Contains(ticks, v.tick) {
				continue
			}
			views++
			s.lamp, _ = visibleLamp("nocturne", v.tick)
			if s.lamp.Kind != incident.PointSource || s.lamp.ClusterRange != 0 || s.lamp.Radiance == (matrix.Vec3{}) {
				t.Fatal("unexpected light", v.tick)
			}
			shared := 0
			for i, p := range points {
				s.donors[i] = s.node(p, &shared)
			}
			ref, err := chartref.Evaluate(c.srcFaces, []incident.Source{s.lamp}, sample, v.probes, 16384, truthSeed)
			if err != nil {
				t.Fatal(err)
			}
			taps := map[int]nocturneAreaRow{}
			var stats reflectorStats
			var blocks, peak, shadow, cold, hits, missing int
			reconstruct := func(q chartref.Query) (matrix.Vec3, matrix.Float) {
				q.Face = c.toPlayer[q.Face]
				var sum matrix.Vec3
				var support matrix.Float
				pieceTransferTaps(&c.atlas, q, func(at int, f matrix.Float) {
					if f <= 0 || rowFor[at] == 0 {
						return
					}
					k := rowFor[at] - 1
					r, ok := taps[k]
					if !ok {
						query := c.atlas.Queries[k]
						p, _, _ := c.exchange.data(query)
						r = s.solve(int(query.Face), p)
						taps[k] = r
						blocks += r.blocks
						peak = max(peak, r.blocks)
						shadow += r.shadow
						cold += r.first
						hits += r.visible
					}
					sum.AddAssign(compactPublish(t, r.value).Scale(f))
					support += f
				})
				return sum, support
			}
			for i, q := range v.probes {
				got, support := reconstruct(q)
				rho := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
				stats.add(ref[i], got, rho, v.weights[i], 0, 0)
				total.add(ref[i], got, rho, v.weights[i], 0, 0)
				if matrix.Abs(support-1) > 1e-6 {
					missing++
				}
				if ref[i].RGB[0] > 0 && got[0] == 0 {
					t.Logf("lost tick=%d i=%d face=%d support=%g ref=%g SE=%g", v.tick, i, q.Face, support, [3]matrix.Float(ref[i].RGB), [3]matrix.Float(ref[i].StdErr))
				}
			}
			y, e := stats.err.estimate/stats.err.truth, stats.err.absolute/stats.err.truth
			miss := missing > 0 || stats.lost > 0 || !(y >= .95 && y <= 1.05 && e <= .15)
			if miss {
				failed++
			}
			t.Logf("tick=%d lost=%d/%d missing=%d Y=%.4f%% NMAE=%.4f%% meanSE=%.4f%% reject=%v footprintTaps=%d blocks=%d peak=%d coldAreaTraces=%d visible=%d coldAngular=%d sharedLamp=%d angularLamp=%d", v.tick, stats.lost, stats.positive, missing, 100*y, 100*e, 100*stats.err.noise/stats.err.truth, miss, len(taps), blocks, peak, cold, hits, 32*len(taps), shared, shadow)
			if v.tick == 181 {
				gt, err := chartref.Evaluate(c.srcFaces, []incident.Source{s.lamp}, sample, []chartref.Query{witness}, 65536, truthSeed)
				if err != nil {
					t.Fatal(err)
				}
				raw := s.solve(c.toPlayer[witness.Face], witness.Position)
				got, support := reconstruct(witness)
				t.Logf("181 (778,679) face=%d ref=%g SE=%g raw=%g areaLit=%d/%d angularLit=%d/%d blocks=%d publishedFootprint=%g support=%g", witness.Face, [3]matrix.Float(gt[0].RGB), [3]matrix.Float(gt[0].StdErr), [3]matrix.Float(raw.value), raw.areaLit, raw.visible, raw.angularLit, raw.shadow, raw.blocks, [3]matrix.Float(got), support)
			}
		}
		if views != len(ticks) {
			t.Fatal("missing views", views)
		}
		t.Logf("areaSeed=%08x misses=%d/%d lost=%d/%d Y=%.4f%% NMAE=%.4f%%", seed, failed, views, total.lost, total.positive, 100*total.err.estimate/total.err.truth, 100*total.err.absolute/total.err.truth)
	}
}
