//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
)

// Separate two optimistic controls. The first has fresh dense light at
// the original taps with half publication and ordinary interpolation. The
// other grants the sparse estimator a distinct unfiltered row per probe.
func TestAreaAttribution(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires original Nocturne placements")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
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
	seeds := []uint32{0xc5be3741, 0x3a41c8be}
	t.Log("Ideal uses dense tap lighting, half publication and actual interpolation. Raw is unfiltered AreaSamples at each receiver. Values are percentages of weighted reference Y. SE is summed per-channel and per-point (allows fully correlated errors), excludes geometry and spatial sampling uncertainty.")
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
		var ideal, noise visibleError
		var losses, npos int
		for i, q := range v.probes {
			var pred chartref.Estimate
			for _, k := range weights[i] {
				x := mean[k.at]
				pred.RGB.AddAssign(compactPublish(t, x.RGB).Scale(k.weight))
				pred.StdErr.AddAssign(x.StdErr.Scale(k.weight))
				if opening {
					t.Logf("opening tap weight=%.7g position=%v mean=%g SE=%g", k.weight, queries[k.at].Position, [3]matrix.Float(x.RGB), [3]matrix.Float(x.StdErr))
				}
			}
			rho := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
			ideal.add(mean[i], chartref.Estimate{RGB: pred.RGB}, rho, v.weights[i])
			noise.add(pred, chartref.Estimate{}, rho, v.weights[i])
			if mean[i].RGB[0] > 0 {
				npos++
				if pred.RGB[0] == 0 {
					losses++
				}
			}
			if reps > 1 {
				t.Logf("tick=%d opening=%v probe=%d face=%d ref=%g SE=%g ideal=%g tapSE=%g", v.tick, opening, i, q.Face, [3]matrix.Float(mean[i].RGB), [3]matrix.Float(mean[i].StdErr), [3]matrix.Float(pred.RGB), [3]matrix.Float(pred.StdErr))
			}
		}
		base := ideal.truth
		t.Logf("tick=%d opening=%v probes=%d taps=%d rays=%dx%d refSE=%.4f%% tapSE=%.4f%% idealY=%.4f%% NMAE=%.4f%% lost=%d/%d", v.tick, opening, len(v.probes), len(addr), rays, reps, 100*ideal.noise/base, 100*noise.noise/base, 100*ideal.estimate/base, 100*ideal.absolute/base, losses, npos)
		for _, seed := range seeds {
			points, pdf, err := firsthit.AreaSamples(w.faces, seed)
			if err != nil || len(points) != 6144 {
				t.Fatal("area proposal", err)
			}
			b := &balanceReplay{areaWorld: w, density: make([]matrix.Float, len(w.faces))}
			for i := range b.density {
				b.density[i] = pdf
			}
			s := nocturneArea{balanceReplay: b, trace: chartref.Geometry{Tree: w.tree, Faces: w.faces}, lamp: lamp, donors: make([]nocturneNode, len(points))}
			n := 0
			for i, p := range points {
				s.donors[i] = s.node(p, &n)
			}
			var raw reflectorStats
			for i, q := range v.probes {
				r := s.solve(c.toPlayer[q.Face], q.Position)
				rho := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
				raw.add(mean[i], r.value, rho, v.weights[i], 0, 0)
				if opening || mean[i].RGB[0] > 0 && r.value[0] == 0 {
					t.Logf("raw tick=%d probe=%d face=%d opening=%v seed=%08x value=%g ref=%g", v.tick, i, q.Face, opening, seed, [3]matrix.Float(r.value), [3]matrix.Float(mean[i].RGB))
				}
			}
			t.Logf("tick=%d opening=%v seed=%08x rawY=%.4f%% NMAE=%.4f%% lost=%d/%d", v.tick, opening, seed, 100*raw.err.estimate/base, 100*raw.err.absolute/base, raw.lost, raw.positive)
		}
	}
	for _, v := range c.views {
		if slices.Contains([]int{61, 91, 123, 124, 181, 213, 214}, v.tick) {
			screen(v, false)
		}
	}
	screen(compactView{tick: 181, probes: []chartref.Query{c.openingProbe(t, dir)}, weights: []int{1}}, true)
}
