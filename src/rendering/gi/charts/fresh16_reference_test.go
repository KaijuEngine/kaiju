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

// Match fresh.comp's 16 lane mapping and reduction. The position hash
// multiplies the complete XOR by 0x9e3779b9. No row or pose dependence.
// Geometry uses FP64 reference intersections, not GPU ray-query hit ties.
type fresh16Work struct{ front, shadow, lit int }

func fresh16Replay(a *nocturneArea, p matrix.Vec3, id int, work *fresh16Work) matrix.Vec3 {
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
	var lanes [16]matrix.Vec3
	for j := range lanes {
		z := (matrix.Float(j) + .5) / 16
		angle := matrix.Float((bits.Reverse32(uint32(j))^phase)>>8) * (2 * math.Pi / 16777216)
		d := u.Scale(matrix.Cos(angle)).Add(v.Scale(matrix.Sin(angle))).Scale(matrix.Sqrt(z)).Add(n.Scale(matrix.Sqrt(1 - z)))
		h, ok := a.trace.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 4e6}, false)
		if !ok || a.normals[h.Prim].Dot(d) >= 0 {
			continue
		}
		work.front++
		if a.rho(int(h.Prim), h.U, h.V) == (matrix.Vec3{}) {
			continue
		}
		lanes[j] = a.node(firsthit.Query{Face: h.Prim, U: h.U, V: h.V}, &work.shadow).light
		if lanes[j] != (matrix.Vec3{}) {
			work.lit++
		}
	}
	for k := 8; k > 0; k /= 2 {
		for j := range k {
			lanes[j].AddAssign(lanes[j+k])
		}
	}
	return lanes[0].Scale(1. / 16)
}

func TestFresh16Reference(t *testing.T) {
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
	t.Log("FP64 segment replay of fresh.comp on actual packed FP32 sites. No HW tie or transcendental parity assumed. Reference SE sums weighted channel errors, sampling only.")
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
		rows := map[int]matrix.Vec3{}
		var raw, display reflectorStats
		var work, unfiltered fresh16Work
		for i, q := range view.probes {
			for j, x := range truth[i].StdErr {
				truth[i].StdErr[j] = matrix.Sqrt(x)
			}
			rho := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
			q.Face = c.toPlayer[q.Face]
			est := fresh16Replay(&solver, q.Position, q.Face, &unfiltered)
			raw.add(truth[i], est, rho, view.weights[i], 0, 0)
			var support matrix.Float
			var value matrix.Vec3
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
					x = compactPublish(t, fresh16Replay(&solver, p, int(word[3]), &work))
					rows[row] = x
				}
				if opening {
					t.Logf("slit row=%d p=%v weight=%.8g half=%g", row, p, f, [3]matrix.Float(x))
				}
				value.AddAssign(x.Scale(f))
				support += f
			})
			if matrix.Abs(support-1) > 1e-6 {
				t.Fatal("unavailable support", view.tick, i, support)
			}
			display.add(truth[i], value, rho, view.weights[i], 0, 0)
			if opening || value[0] == 0 && truth[i].RGB[0] > 0 {
				t.Logf("tick=%d probe=%d face=%d p=%v ref=%g SE=%g raw=%g displayed=%g", view.tick, i, q.Face, q.Position, [3]matrix.Float(truth[i].RGB), [3]matrix.Float(truth[i].StdErr), [3]matrix.Float(est), [3]matrix.Float(value))
			}
		}
		base := display.err.truth
		t.Logf("tick=%d slit=%v probes=%d taps=%d front=%d/%d lit=%d/%d refSE=%.3f%% rawLost=%d/%d rawY=%.3f%% rawNMAE=%.3f%% displayedLost=%d/%d displayedY=%.3f%% displayedNMAE=%.3f%%", view.tick, opening, len(view.probes), len(rows), work.front, 16*len(rows), work.lit, work.shadow, 100*display.err.noise/base, raw.lost, raw.positive, 100*raw.err.estimate/base, 100*raw.err.absolute/base, display.lost, display.positive, 100*display.err.estimate/base, 100*display.err.absolute/base)
	}
	screen(compactView{181, []chartref.Query{c.openingProbe(t, dir)}, []int{1}}, true)
	for _, v := range c.views {
		if slices.Contains([]int{61, 91, 123, 124, 181, 213, 214}, v.tick) {
			screen(v, false)
		}
	}
}
