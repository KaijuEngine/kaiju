//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Preserve the six original draws of 300 strata and isolate each approximation
// at the *same* final bilinear weights. Child illumination on parent links
// is a diagnostic only. It does not certify receiver visibility to a child.
func TestTexturedBias241(t *testing.T) {
	path := os.Getenv("KAIJU_GI_TEXTURED_INTERVAL")
	if path == "" {
		t.Skip("set KAIJU_GI_TEXTURED_INTERVAL to the prepared textured intervals")
	}
	x := newTexturedIntervalFixture(t)
	x.read(t, path)
	e := &x.e
	lamp, _ := visibleLamp("textured", 241)
	lights := []incident.Source{lamp}
	field, err := firsthit.NewIntervalRanges(e.faces, x.materials, x.a.Queries, e.basis, slices.Clone(x.offsets), slices.Clone(x.words))
	if err != nil {
		t.Fatal(err)
	}
	e.field = field
	actual := intervalReferenceUpdate(t, e, field, x.materials, x.offsets, x.words, lights, 241)
	signals := field.AttributionSignals()
	pixels := x.publish(t, 241, signals, actual)
	l, err := BuildCompact(x.source, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, x.source, l)
	r.project(t, visibleTourView("textured", 241))
	var hits []int
	for at, f := range r.owner {
		if f != 0 {
			hits = append(hits, at)
		}
	}
	rows := map[int]int{}
	for i, at := range x.a.Taps {
		rows[int(at)] = i
	}
	used := make([]bool, len(rows))
	walk := func(q chartref.Query, visit func(int, matrix.Float)) {
		q.Face = x.faceID[q.Face]
		pieceTransferTaps(&x.a, q, func(at int, w matrix.Float) {
			if w > 0 {
				j, ok := rows[at]
				if !ok {
					t.Fatal("missing", at)
				}
				visit(j, w)
			}
		})
	}
	rho := func(i int, u, v matrix.Float) matrix.Vec3 { return x.donors[i].reflectance(u, v) }
	reference := func(q []chartref.Query, seed uint64) []chartref.Estimate {
		var out []chartref.Estimate
		for len(q) > 0 {
			n := min(3000, len(q))
			v, err := chartref.Evaluate(x.original, lights, rho, q[:n], pairedRays, seed)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, v...)
			q = q[n:]
		}
		return out
	}
	var probes []chartref.Query
	var ref []chartref.Estimate
	for rep := range pairedSeeds {
		seed := uint64(0x19552de + rep)
		rng := rand.New(rand.NewPCG(0x5671f, seed))
		for i := range pairedStrata {
			lo, hi := i*len(hits)/pairedStrata, (i+1)*len(hits)/pairedStrata
			at := hits[lo+rng.IntN(hi-lo)]
			p := r.view.origin.Add(r.view.ray(at%visibleWidth, at/visibleWidth).Scale(r.depth[at]))
			q := chartref.Query{Face: int(r.owner[at] - 1), Position: matrix.NewVec3(p[0], p[1], p[2])}
			walk(q, func(i int, _ matrix.Float) { used[i] = true })
			probes = append(probes, q)
		}
		ref = append(ref, reference(probes[rep*pairedStrata:], seed)...)
	}
	l, err = BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	var vertices []matrix.Vec3
	for _, f := range e.faces {
		vertices = append(vertices, f.P[:]...)
	}
	tree, err := tinybvh.New(vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8, Workers: 4})
	if err != nil {
		t.Fatal(err)
	}
	generated, _, err := visitPieceDonors(x.parts, l, 16384, true, func(p exteriorPolygon) { e.poly = append(e.poly, slices.Clone(p)) })
	if err != nil || !slices.Equal(generated, e.basis) {
		t.Fatal("basis", err)
	}
	var sites []chartref.Query
	add := func(q incident.SurfaceQuery) {
		p, _, _ := e.data(q)
		sites = append(sites, chartref.Query{Face: x.publicID[q.Face], Position: p})
	}
	for i, ok := range used {
		if ok {
			add(x.a.Queries[i])
			set, err := x.a.packetSamples(geo, i)
			if err != nil {
				t.Fatal(err)
			}
			for _, q := range set {
				add(q)
			}
		}
	}
	t.Log("dense and unique taps", len(ref), len(sites)/5)
	oracle := reference(sites, 0xb153)
	e.refine(t, x.materials)
	child := make([]matrix.Vec3, len(signals))
	partial := make([]matrix.Vec3, len(signals))
	for _, c := range e.children {
		for j, v := range c.signals(t, lamp, nil) {
			child[j].AddAssign(v.Scale(.25))
			if (v == matrix.Vec3{}) != (signals[j] == matrix.Vec3{}) {
				partial[j].AddAssign(v.Subtract(signals[j]).Scale(.25))
			}
		}
	}
	for j, q := range e.basis {
		p, n, _ := e.data(q)
		e.positions = append(e.positions, p)
		e.normals = append(e.normals, n)
		partial[j].AddAssign(signals[j])
	}
	// Only packed uses the real half-float publication. The three partition
	// alternatives use the existing 12-bit masses and FP32 sums. The
	// intervals on Y describe variation over pixel draws conditional on
	// this one shared sample of the tap oracle.
	names := [...]string{"idealTap", "idealFoot", "panel", "equal", "packed", "childSignals", "childSwitch", "unclamped", "extra", "sameCount", "samePlusOne"}
	type stages [len(names)]matrix.Vec3
	vals := make([]stages, len(rows))
	weights := make([]float64, len(signals))
	tmp := make([]float64, len(signals))
	for i, ok := range used {
		if ok {
			v := &vals[i]
			v[0] = oracle[0].RGB
			for _, e := range oracle[1:5] {
				v[1].AddAssign(e.RGB.Scale(.25))
			}
			oracle = oracle[5:]
			set, _ := x.a.packetSamples(geo, i)
			clear(weights)
			for _, q := range set {
				p, n, lift := e.data(q)
				o := p.Add(lift)
				clear(tmp)
				sum := 0.
				for j, b := range e.basis {
					d := e.positions[j].Subtract(o)
					if b.Face == q.Face || n.Dot(d) <= 0 || e.normals[j].Dot(d) >= 0 {
						continue
					}
					h, ok := tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 1.0001})
					if !ok || h.Prim != b.Face {
						continue
					}
					tmp[j] = panelFactor(e.poly[j], cacheWorld(o), cacheWorld(n))
					sum += tmp[j]
					v[7].AddAssign(signals[j].Scale(matrix.Float(.25 * tmp[j])))
				}
				for j, w := range tmp {
					weights[j] += .25 * w / max(1, sum)
				}
			}
			for _, w := range x.words[x.offsets[i]:x.offsets[i+1]] {
				b, z, m := intervalReferenceDecode(w)
				var avg matrix.Vec3
				sum := 0.
				for j := b; j < z; j++ {
					k := matrix.Float(weights[j])
					v[2].AddAssign(signals[j].Scale(k))
					v[5].AddAssign(child[j].Scale(k))
					v[6].AddAssign(partial[j].Scale(k))
					avg.AddAssign(signals[j])
					sum += weights[j]
				}
				if !(m <= sum+1e-14 && sum-m < max(0x1p-37, sum/128)+1e-14) {
					t.Fatal("mass", i, w, m, sum)
				}
				v[3].AddAssign(avg.Scale(matrix.Float(sum / float64(z-b))))
			}
			v[4] = packetPublished(pixels, int(x.a.Taps[i]))
			v[8], v[9], v[10] = biasSchedule(weights, signals, e.basis, x.words[x.offsets[i]:x.offsets[i+1]])
		}
	}
	for k, name := range names {
		var total, face56, wall reflectorStats
		var y [pairedSeeds]float64
		for rep := range pairedSeeds {
			var s reflectorStats
			for i := range pairedStrata {
				j := rep*pairedStrata + i
				q := probes[j]
				wt := (i+1)*len(hits)/pairedStrata - i*len(hits)/pairedStrata
				a := visibleAlbedo(q, x.original[q.Face], &x.donors[q.Face])
				var v matrix.Vec3
				walk(q, func(row int, w matrix.Float) { v.AddAssign(vals[row][k].Scale(w)) })
				s.add(ref[j], v, a, wt, 0, 0)
				total.add(ref[j], v, a, wt, 0, 0)
				switch q.Face {
				case 56:
					face56.add(ref[j], v, a, wt, 0, 0)
				case 38, 39:
					wall.add(ref[j], v, a, wt, 0, 0)
				}
			}
			y[rep] = 100 * s.err.estimate / s.err.truth
		}
		b, h := pairedInterval(y)
		bias := func(s reflectorStats) float64 { return 100 * (s.err.estimate - s.err.truth) / total.err.truth }
		t.Logf("%s Y=%.4f±%.4f NMAE=%.4f red=%.4f lost=%d biasPP(56)=%.4f biasPP(38+39)=%.4f", name, b, h, 100*total.err.absolute/total.err.truth, 100*total.got/total.ref, total.lost, bias(face56), bias(wall))
	}
}

// Optimize only adjacent, positive members within each original face's
// bisection order. Score L1 against the absolute uncompressed mass of
// each donor. No light, view, probe or material enters the decision.
func biasSchedule(w []float64, signals []matrix.Vec3, basis []firsthit.Query, words []uint32) (matrix.Vec3, matrix.Vec3, matrix.Vec3) {
	type candidate struct {
		loss  float64
		value matrix.Vec3
	}
	var flat, splitGain, balanced, rebalanceGain candidate
	for i := 0; i < len(words); {
		start, end, _ := intervalReferenceDecode(words[i])
		j := i + 1
		for ; j < len(words); j++ {
			b, z, _ := intervalReferenceDecode(words[j])
			if b != end || basis[b].Face != basis[start].Face {
				break
			}
			end = z
		}
		n := end - start
		costs := make([][65]candidate, n)
		for lo := 0; lo < n; lo++ {
			var sum float64
			var rgb matrix.Vec3
			for length := 1; length <= min(64, n-lo); length++ {
				at := start + lo + length - 1
				sum += w[at]
				rgb.AddAssign(signals[at])
				_, _, m := intervalReferenceDecode(intervalWord(start+lo, length, sum))
				var loss float64
				for _, v := range w[start+lo : at+1] {
					loss += math.Abs(v - sum/float64(length))
				}
				costs[lo][length] = candidate{loss, rgb.Scale(matrix.Float(m / float64(length)))}
			}
		}
		for _, word := range words[i:j] {
			lo, hi, _ := intervalReferenceDecode(word)
			old := costs[lo-start][hi-lo]
			flat.value.AddAssign(old.value)
			for z := lo + 1; z < hi; z++ {
				a, b := costs[lo-start][z-lo], costs[z-start][hi-z]
				if gain := old.loss - (a.loss + b.loss); gain > splitGain.loss {
					splitGain = candidate{gain, a.value.Add(b.value).Subtract(old.value)}
				}
			}
		}
		// A span with k runs leaves <=63 spare member slots, or <=127
		// allowing one extra cut. Keep only reachable endpoints.
		prev := make([]candidate, n+1)
		next := make([]candidate, n+1)
		count := j - i
		var base candidate
		for k := 1; k <= min(n, count+1); k++ {
			for z := max(k, n-64*(count+1-k)); z <= min(n, k*64); z++ {
				best := candidate{loss: math.Inf(1)}
				for b := max(k-1, z-64); b <= min(z-1, 64*(k-1)); b++ {
					left, right := prev[b], costs[b][z-b]
					if v := left.loss + right.loss; v < best.loss {
						best = candidate{v, left.value.Add(right.value)}
					}
				}
				next[z] = best
			}
			prev, next = next, prev
			if k == count {
				base = prev[n]
				balanced.value.AddAssign(base.value)
			} else if k > count && base.loss-prev[n].loss > rebalanceGain.loss {
				rebalanceGain = candidate{base.loss - prev[n].loss, prev[n].value.Subtract(base.value)}
			}
		}
		i = j
	}
	return flat.value.Add(splitGain.value), balanced.value, balanced.value.Add(rebalanceGain.value)
}
