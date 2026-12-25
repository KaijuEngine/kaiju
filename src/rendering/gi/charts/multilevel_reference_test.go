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

type multilevelWork struct{ front, shadow, lit, reverse, common int }

// The symmetric alternative evaluates the area-measure difference
// I(child)-I(parent) from both sets of 16 cosine hits. If the other
// receiver cannot reach this same point, its PDF is zero. Disjoint support
// then contributes the full signed term. Equal densities cancel exactly.
func multilevelCorrection(w *freshPool, id int, child, parent matrix.Vec3, work *multilevelWork) (parallel, reproject matrix.Vec3) {
	n := w.normals[id]
	origins := [2]matrix.Vec3{child.Add(w.lifts[id]), parent.Add(w.lifts[id])}
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3Up()
	}
	u := axis.Cross(n).Normal()
	v := n.Cross(u)
	key := func(x matrix.Float) uint32 {
		if x == 0 {
			return 0
		}
		return math.Float32bits(float32(x))
	}
	phase := (key(child[0]) ^ key(child[1])*0x85ebca6b ^ key(child[2])*0xc2b2ae35) * 0x9e3779b9
	solver := nocturneArea{balanceReplay: &balanceReplay{areaWorld: w.areaWorld}, lamp: w.l, trace: w.geometry}
	var common, weighted contactPoint
	for j := range 16 {
		z := (matrix.Float(j) + .5) / 16
		angle := matrix.Float((bits.Reverse32(uint32(j))^phase)>>8) * (2 * math.Pi / 16777216)
		d := u.Scale(matrix.Cos(angle)).Add(v.Scale(matrix.Sin(angle))).Scale(matrix.Sqrt(z)).Add(n.Scale(matrix.Sqrt(1 - z)))
		for i, o := range origins {
			h, ok := w.geometry.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 4e6}, false)
			if !ok || w.normals[h.Prim].Dot(d) >= 0 {
				continue
			}
			work.front++
			if w.rho(int(h.Prim), h.U, h.V) == (matrix.Vec3{}) {
				continue
			}
			a := solver.node(firsthit.Query{Face: h.Prim, U: h.U, V: h.V}, &work.shadow)
			if a.light == (matrix.Vec3{}) {
				continue
			}
			work.lit++
			sign := 1. - 2*float64(i)
			c := visibleWorld(a.light).Scale(sign / 16)
			common = common.Add(c)
			p := areaSample{face: a.id, p: a.p}
			this, _ := bundlePDF(w.areaWorld, o, n, w.l, p, false)
			other, _ := bundlePDF(w.areaWorld, origins[1-i], n, w.l, p, false)
			weight := 1.
			if this > 0 && other > 0 {
				work.reverse++
				if w.visible(origins[1-i], p) {
					work.common++
					weight = (this - other) / (this + other)
				}
			}
			weighted = weighted.Add(c.Scale(weight))
		}
	}
	return bandVec(common), bandVec(weighted)
}

type multilevelScore struct {
	raw, clamped                   visibleError
	negative, zero, lost, positive int
	peak                           matrix.Float
}

func (s *multilevelScore) add(ref chartref.Estimate, v, rho matrix.Vec3, weight int) {
	s.raw.add(ref, chartref.Estimate{RGB: v}, rho, weight)
	if min(v[0], v[1], v[2]) < 0 {
		s.negative++
		s.peak = max(s.peak, -min(v[0], v[1], v[2]))
	}
	clipped := matrix.Vec3Max(v, matrix.Vec3{})
	s.clamped.add(ref, chartref.Estimate{RGB: clipped}, rho, weight)
	if ref.RGB[0] > 0 {
		s.positive++
		if clipped[0] == 0 {
			s.lost++
		}
		if clipped == (matrix.Vec3{}) {
			s.zero++
		}
	}
}

func TestMultilevelReference(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || os.Getenv("KAIJU_GI_PREPARED") == "" || matrix.FloatBits != 32 {
		t.Skip("requires original Nocturne placements")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
	c.packed(t, os.Getenv("KAIJU_GI_PREPARED"), "0583edd2d34ee9f58ace629f3eba7dd4a6186c49167864f7757a71aa614c573f")
	w := newAreaWorld(t, c.exchange.faces, c.donors)
	lut := make([]int, c.atlas.Width*c.atlas.Height)
	for i, j := range c.atlas.Taps {
		lut[j] = i + 1
	}
	from := make([]int, len(c.toPlayer))
	for i, j := range c.toPlayer {
		from[j] = i
	}
	sample := func(i int, u, v matrix.Float) matrix.Vec3 { return c.srcDonors[i].reflectance(u, v) }
	t.Log("Dense FP32 atlas values. Parent is largest positive bilinear weight. Difference uses 16 common fresh.comp child-keyed directions at both lifted positions. Reprojection reuses their hits but checks the other position against the actual donor. Reference SE includes directional sampling only.")
	screen := func(v compactView, opening bool) {
		lamp, _ := visibleLamp("nocturne", v.tick)
		type tap struct {
			at     int
			weight matrix.Float
		}
		weights := make([][]tap, len(v.probes))
		queries := slices.Clone(v.probes)
		addr := map[int]int{}
		for i, q := range v.probes {
			q.Face = c.toPlayer[q.Face]
			var support matrix.Float
			pieceTransferTaps(&c.atlas, q, func(at int, f matrix.Float) {
				if f <= 0 || lut[at] == 0 {
					return
				}
				k, ok := addr[at]
				if !ok {
					req := c.atlas.Queries[lut[at]-1]
					p, _, _ := c.exchange.data(req)
					k = len(queries)
					addr[at] = k
					queries = append(queries, chartref.Query{Face: from[req.Face], Position: p})
				}
				weights[i] = append(weights[i], tap{k, f})
				support += f
			})
			if matrix.Abs(support-1) > 1e-6 {
				t.Fatal("missing support", v.tick, i, support)
			}
		}
		rays, reps := 16384, 1
		if opening || v.tick == 213 || v.tick == 214 {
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
				se := x.StdErr.Scale(1 / matrix.Float(reps))
				mean[i].StdErr.AddAssign(se.Multiply(se))
			}
		}
		for i := range mean {
			for k, x := range mean[i].StdErr {
				mean[i].StdErr[k] = matrix.Sqrt(x)
			}
		}

		pool := &freshPool{areaWorld: w, l: lamp, geometry: chartref.Geometry{Tree: w.tree, Faces: w.faces}}
		var scores [4]multilevelScore
		var work multilevelWork
		var noise visibleError
		for i, q := range v.probes {
			var bilinear matrix.Vec3
			parent := weights[i][0]
			for _, k := range weights[i] {
				bilinear.AddAssign(mean[k.at].RGB.Scale(k.weight))
				if k.weight > parent.weight {
					parent = k
				}
			}
			p := queries[parent.at]
			if p.Face != q.Face {
				t.Fatal("parent switched faces", q.Face, p.Face)
			}
			val := mean[parent.at].RGB
			rho := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
			noise.add(mean[parent.at], chartref.Estimate{}, rho, v.weights[i])
			common, weighted := multilevelCorrection(pool, c.toPlayer[q.Face], q.Position, p.Position, &work)
			if opening {
				t.Logf("slit face=%d receiver=%v parent=%v weight=%.7g truth=%g parentValue=%g diff=%g reproj=%g", q.Face, q.Position, p.Position, parent.weight, [3]matrix.Float(mean[i].RGB), [3]matrix.Float(val), [3]matrix.Float(common), [3]matrix.Float(weighted))
			}
			for j, y := range [...]matrix.Vec3{bilinear, val, val.Add(common), val.Add(weighted)} {
				scores[j].add(mean[i], y, rho, v.weights[i])
			}
		}
		base := scores[0].raw.truth
		t.Logf("tick=%d slit=%v probes=%d grantedTaps=%d denseRaysPerPoint=%d refSE=%.3f%% parentSE=%.3f%% primary=%d front=%d shadow=%d lit=%d extraChecks=%d commonHits=%d", v.tick, opening, len(v.probes), len(addr), rays*reps, 100*scores[0].raw.noise/base, 100*noise.noise/base, 32*len(v.probes), work.front, work.shadow, work.lit, work.reverse, work.common)
		for j, s := range scores {
			t.Logf("tick=%d slit=%v arm=%s signedY=%.3f%% signedNMAE=%.3f%% negativeRGB=%d peakNegative=%g negativeMagnitudeY=%.3f%% clampedY=%.3f%% clampedNMAE=%.3f%% deltaVsParent=%+.3fpp black=%d lostRed=%d/%d", v.tick, opening, []string{"bilinear", "parent", "difference", "reproject"}[j], 100*s.raw.estimate/base, 100*s.raw.absolute/base, s.negative, s.peak, 100*(s.clamped.estimate-s.raw.estimate)/base, 100*s.clamped.estimate/base, 100*s.clamped.absolute/base, 100*(s.clamped.absolute-scores[1].clamped.absolute)/base, s.zero, s.lost, s.positive)
		}
	}
	screen(compactView{181, []chartref.Query{c.openingProbe(t, dir)}, []int{1}}, true)
	for _, v := range c.views {
		if slices.Contains([]int{61, 91, 123, 124, 181, 213, 214}, v.tick) {
			screen(v, false)
		}
	}
}
