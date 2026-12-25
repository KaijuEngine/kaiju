//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// A single equal-area spiral across the four strata, splitting successive
// samples across origins. The orientation is fixed in world space and
// does not depend on the light, resident set or traversal order.
func (c *compactFixture) hitPilot(qs [4]incident.SurfaceQuery, l incident.Source, rays int) (matrix.Vec3, int, int) {
	e := c.exchange
	var origins [4]matrix.Vec3
	var n matrix.Vec3
	for j, q := range qs {
		p, normal, lift := e.data(q)
		n = normal
		origins[j] = p.Add(lift)
	}
	axis := matrix.Vec3Up()
	if matrix.Abs(n[1]) > .95 {
		axis = matrix.Vec3Right()
	}
	u := n.Cross(axis).Normal()
	v := n.Cross(u)
	var hits, shadows int
	var g matrix.Vec3
	for j := range rays {
		r := (float64(j) + .5) / float64(rays)
		sy, cx := math.Sincos(float64(j) * 2.399963229728653)
		dir := n.Scale(matrix.Float(math.Sqrt(1 - r))).Add(u.Scale(matrix.Float(cx * math.Sqrt(r)))).Add(v.Scale(matrix.Float(sy * math.Sqrt(r))))
		h, ok := e.tree.Intersect(tinybvh.Ray{Origin: origins[j%4], Direction: dir, Limit: matrix.FloatMax})
		if !ok {
			continue
		}
		p, m, lift := e.data(incident.SurfaceQuery{Face: h.Prim, U: h.U, V: h.V})
		if m.Dot(dir) >= 0 {
			continue
		}
		hits++
		delta := l.Position.Subtract(p)
		d := delta.Length()
		if d == 0 || m.Dot(delta) <= 0 || l.ClusterRange > 0 && d >= l.ClusterRange {
			continue
		}
		shadows++
		o := p.Add(lift)
		if e.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: l.Position.Subtract(o), Limit: 1}) {
			continue
		}
		weight := min(1, m.Dot(delta.Shrink(d))) / max(.0001, l.Constant+l.Linear*d+l.Quadratic*d*d)
		if l.ClusterRange > 0 && d > .9*l.ClusterRange {
			w := min(1, (d/l.ClusterRange-.9)*10)
			weight *= 1 - w*w*(3-2*w)
		}
		g.AddAssign(c.donors[h.Prim].reflectance(h.U, h.V).Multiply(l.Radiance).Scale(weight / math.Pi))
	}
	return g.Shrink(matrix.Float(rays)), hits, shadows
}

func TestFiniteHitScreen(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires original Nocturne placement export")
	}
	c := newCompactFixture(t, dir, path)
	a, err := BuildFinitePieceAtlas(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	slots := make(map[int]int, len(a.Taps))
	for i, tap := range a.Taps {
		slots[int(tap)] = i
	}
	toSource := make([]int, len(c.toPlayer))
	for i, j := range c.toPlayer {
		toSource[j] = i
	}
	rho := func(i int, u, v matrix.Float) matrix.Vec3 { return c.srcDonors[i].reflectance(u, v) }
	var totals [2]reflectorStats
	var failed [2]int
	var sampled, hits, shadows, missing int
	const rays = 192
	for _, v := range c.views {
		lamp, power := visibleLamp("nocturne", v.tick)
		if power == 0 {
			continue
		}
		sources := []incident.Source{lamp}
		ref, err := chartref.Evaluate(c.srcFaces, sources, rho, v.probes, 16384, 0xc5be3741)
		if err != nil {
			t.Fatal(err)
		}
		var queries []chartref.Query
		var pilot []matrix.Vec3
		ids := map[int]int{}
		for _, q := range v.probes {
			q.Face = c.toPlayer[q.Face]
			pieceTransferTaps(&a, q, func(at int, w matrix.Float) {
				if _, ok := ids[at]; w <= 0 || ok {
					return
				}
				row, ok := slots[at]
				if !ok {
					return
				}
				qs, err := a.packetSamples(geo, row)
				if err != nil {
					t.Fatal(row, err)
				}
				ids[at] = len(pilot)
				rgb, h, s := c.hitPilot(qs, lamp, rays)
				hits += h
				shadows += s
				sampled++
				pilot = append(pilot, rgb)
				for _, p := range qs {
					pos, _, _ := c.exchange.data(p)
					queries = append(queries, chartref.Query{Face: toSource[p.Face], Position: pos})
				}
			})
		}
		oracle, err := chartref.Evaluate(c.srcFaces, sources, rho, queries, 4096, 0xc5bf1cb3)
		if err != nil {
			t.Fatal(err)
		}
		var stats [2]reflectorStats
		for i, q := range v.probes {
			albedo := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
			q.Face = c.toPlayer[q.Face]
			var values [2]matrix.Vec3
			var total matrix.Float
			pieceTransferTaps(&a, q, func(at int, w matrix.Float) {
				index, ok := ids[at]
				if !ok || w == 0 {
					return
				}
				total += w
				values[0].AddAssign(pilot[index].Scale(w))
				for j := range 4 {
					values[1].AddAssign(oracle[4*index+j].RGB.Scale(w * .25))
				}
			})
			if matrix.Abs(total-1) > 1e-6 {
				missing++
			}
			for k, x := range values {
				stats[k].add(ref[i], x, albedo, v.weights[i], 0, 0)
				totals[k].add(ref[i], x, albedo, v.weights[i], 0, 0)
			}
		}
		for k, s := range stats {
			if s.err.truth == 0 {
				continue
			}
			b, y := 100*s.err.estimate/s.err.truth, 100*s.err.absolute/s.err.truth
			if s.lost > 0 || b < 95 || b > 105 || y > 15 {
				failed[k]++
			}
			t.Logf("tick=%d arm=%d brightness=%.3f Yerr=%.3f lost=%d", v.tick, k, b, y, s.lost)
		}
	}
	for i, s := range totals {
		t.Logf("arm=%d failed=%d missing=%d brightness=%.3f Yerr=%.3f lost=%d", i, failed[i], missing, 100*s.err.estimate/s.err.truth, 100*s.err.absolute/s.err.truth, s.lost)
	}
	t.Logf("taps=%d sampled=%d front=%d/%d shadow=%d optimistic projected records=%.2f MB shadow queries=%.0f", len(a.Taps), sampled, hits, sampled*rays, shadows, 3e-6*float64(len(a.Taps))*float64(hits)/float64(sampled), float64(len(a.Taps))*float64(shadows)/float64(sampled))
	if failed[0] != 0 || missing != 0 {
		t.Error("finite first-hit screen missed")
	}
}
