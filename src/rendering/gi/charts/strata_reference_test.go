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

// Form the ordered hit list before testing any material or lighting. Black
// surfaces still occupy ranks. Rejected directions contribute zero light
// and retain their 1/1024 weight in both averages.
func strataReplay(a *nocturneArea, p matrix.Vec3, id int, work *[2]fresh16Work) [2]matrix.Vec3 {
	n, o := a.normals[id], p.Add(a.lifts[id])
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
	phase := (key(p[0]) ^ key(p[1])*0x85ebca6b ^ key(p[2])*0xc2b2ae35) * 0x9e3779b9
	var storage [1024]firsthit.Query
	hits := storage[:0]
	for j := range storage {
		z := (matrix.Float(j) + .5) / 1024
		angle := matrix.Float((bits.Reverse32(uint32(j))^phase)>>8) * (2 * math.Pi / 16777216)
		d := u.Scale(matrix.Cos(angle)).Add(v.Scale(matrix.Sin(angle))).Scale(matrix.Sqrt(z)).Add(n.Scale(matrix.Sqrt(1 - z)))
		h, ok := a.trace.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 4e6}, false)
		if !ok || a.normals[h.Prim].Dot(d) >= 0 {
			continue
		}
		hits = append(hits, firsthit.Query{Face: h.Prim, U: h.U, V: h.V})
	}
	light := func(q firsthit.Query, i int) matrix.Vec3 {
		w := &work[i]
		w.front++
		if a.rho(int(q.Face), q.U, q.V) == (matrix.Vec3{}) {
			return matrix.Vec3{}
		}
		x := a.node(q, &w.shadow).light
		if x != (matrix.Vec3{}) {
			w.lit++
		}
		return x
	}
	var full matrix.Vec3
	for _, q := range hits {
		full.AddAssign(light(q, 0))
	}
	// The final 1/16 is applied after tree reduction as in fresh.comp.
	var lanes [16]matrix.Vec3
	for j := range lanes {
		lo, hi := len(hits)*j/16, len(hits)*(j+1)/16
		if hi == lo {
			continue
		}
		hash := (phase ^ (uint32(j+1) * 0x9e3779b9)) * 0x85ebca6b
		rank := lo + int(hash>>16)%(hi-lo)
		lanes[j] = light(hits[rank], 1).Scale(matrix.Float(hi-lo) / 64)
	}
	for k := 8; k > 0; k /= 2 {
		for j := range k {
			lanes[j].AddAssign(lanes[j+k])
		}
	}
	return [2]matrix.Vec3{full.Scale(1. / 1024), lanes[0].Scale(1. / 16)}
}

func TestStrataReference(t *testing.T) {
	dir, path, input := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS"), os.Getenv("KAIJU_GI_PREPARED")
	if dir == "" || path == "" || input == "" || matrix.FloatBits != 32 {
		t.Skip("requires compact Nocturne stream and placements")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
	// Verify that the regenerated atlas is byte-identical before packing
	// fresh world positions. No old lighting or links enter this solve.
	c.packed(t, input, "0583edd2d34ee9f58ace629f3eba7dd4a6186c49167864f7757a71aa614c573f")
	a := &c.atlas
	var words []uint32
	allocate := func(n int) []uint32 { words = make([]uint32, n); return words }
	// Placeholder aligned address only. No device is accessed.
	err := firsthit.PackFresh(256, c.exchange.faces, firstMaterials(c.donors), a.Queries, a.Taps, a.Width, a.Height, allocate)
	if err != nil {
		t.Fatal(err)
	}
	h := words[2*a.Width*a.Height:]
	if h[10] != 16 || words[h[7]+2] != 0 || int(h[1]) != len(a.Taps) {
		t.Fatal("unexpected sample count, emission or sites", h[:12])
	}
	table := words[h[7]+3 : h[8]]
	lut := make([]int, a.Width*a.Height)
	for i, tap := range a.Taps {
		if words[int(h[8])+i] != tap {
			t.Fatal("tap changed", i)
		}
		lut[tap] = i + 1
	}
	w := newAreaWorld(t, c.exchange.faces, c.donors)
	for i, n := range w.normals {
		if n.Scale(matrix.Float(math.Float32frombits(words[int(h[5])+12*i+3]))) != w.lifts[i] {
			t.Fatal("different lift", i)
		}
	}
	b := &balanceReplay{areaWorld: w}
	solver := nocturneArea{balanceReplay: b, trace: chartref.Geometry{Tree: w.tree, Faces: w.faces}}
	sample := func(i int, u, v matrix.Float) matrix.Vec3 { return c.srcDonors[i].reflectance(u, v) }
	t.Log("FP64 segment replay of fresh.comp STRATA, dense 1024 and 16 selected from stable front-hit compact on actual packed FP32 sites. No HW tie or transcendental parity assumed. Reference SE sums weighted channel errors, sampling only.")
	screen := func(view compactView, opening bool) {
		lamp, _ := visibleLamp("nocturne", view.tick)
		if lamp.ClusterRange != 0 || lamp.Kind != incident.PointSource {
			t.Fatal("expected unbounded point")
		}
		solver.lamp = lamp
		count, reps := 16384, 1
		if opening || view.tick >= 213 {
			count, reps = 65536, 16
		}
		truth := make([]chartref.Estimate, len(view.probes))
		for j := range reps {
			x, err := chartref.Evaluate(c.srcFaces, []incident.Source{lamp}, sample, view.probes, count, 0xc5be3741+uint64(j))
			if err != nil {
				t.Fatal(err)
			}
			for i, e := range x {
				truth[i].RGB.AddAssign(e.RGB.Scale(1 / matrix.Float(reps)))
				se := e.StdErr.Scale(1 / matrix.Float(reps))
				truth[i].StdErr.AddAssign(se.Multiply(se))
			}
		}

		rows := map[int][2]matrix.Vec3{}
		var raw, display [2]reflectorStats
		var work, unfiltered [2]fresh16Work
		arms := [2]string{"dense", "selected"}
		for i, q := range view.probes {
			for j, x := range truth[i].StdErr {
				truth[i].StdErr[j] = matrix.Sqrt(x)
			}
			rho := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
			q.Face = c.toPlayer[q.Face]
			est := strataReplay(&solver, q.Position, q.Face, &unfiltered)
			var support matrix.Float
			var value [2]matrix.Vec3
			pieceTransferTaps(a, q, func(at int, f matrix.Float) {
				if f <= 0 {
					return
				}
				row := lut[at] - 1
				if row < 0 {
					t.Fatal("missing published address", view.tick, i, at)
				}
				word := table[4*row:][:4]
				p := matrix.NewVec3(math.Float32frombits(word[0]), math.Float32frombits(word[1]), math.Float32frombits(word[2]))
				x, found := rows[row]
				if !found {
					x = strataReplay(&solver, p, int(word[3]), &work)
					for k := range x {
						x[k] = compactPublish(t, x[k])
					}
					rows[row] = x
				}
				if opening {
					t.Logf("slit row=%d p=%v weight=%.8g halfDense=%g halfSelected=%g", row, p, f, [3]matrix.Float(x[0]), [3]matrix.Float(x[1]))
				}
				for k := range x {
					value[k].AddAssign(x[k].Scale(f))
				}
				support += f
			})
			if matrix.Abs(support-1) > 1e-6 {
				t.Fatal("unavailable support", view.tick, i, support)
			}

			for k, label := range arms {
				raw[k].add(truth[i], est[k], rho, view.weights[i], 0, 0)
				display[k].add(truth[i], value[k], rho, view.weights[i], 0, 0)
				if opening || truth[i].RGB[0] > 0 && (value[k][0] == 0 || est[k][0] == 0) {
					t.Logf("tick=%d probe=%d arm=%s face=%d p=%v ref=%g SE=%g raw=%g displayed=%g", view.tick, i, label, q.Face, q.Position, [3]matrix.Float(truth[i].RGB), [3]matrix.Float(truth[i].StdErr), [3]matrix.Float(est[k]), [3]matrix.Float(value[k]))
				}
			}
		}
		for k, label := range arms {
			x, y := raw[k], display[k]
			u, w := unfiltered[k], work[k]
			base := y.err.truth
			t.Logf("tick=%d slit=%v arm=%s probes=%d taps=%d rawFront=%d rawLit=%d/%d tapFront=%d tapLit=%d/%d refSE=%.3f%% rawLost=%d/%d rawY=%.3f%% rawNMAE=%.3f%% displayedLost=%d/%d displayedY=%.3f%% displayedNMAE=%.3f%%", view.tick, opening, label, len(view.probes), len(rows), u.front, u.lit, u.shadow, w.front, w.lit, w.shadow, 100*y.err.noise/base, x.lost, x.positive, 100*x.err.estimate/base, 100*x.err.absolute/base, y.lost, y.positive, 100*y.err.estimate/base, 100*y.err.absolute/base)
		}
	}
	screen(compactView{181, []chartref.Query{c.openingProbe(t, dir)}, []int{1}}, true)
	for _, v := range c.views {
		if slices.Contains([]int{61, 91, 123, 124, 181, 213, 214}, v.tick) {
			screen(v, false)
		}
	}
}
