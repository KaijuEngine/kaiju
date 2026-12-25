//go:build gireference && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"cmp"
	"math"
	"math/bits"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

const (
	conditionalRays  = 65536
	conditionalDraws = 8
)

type conditionalHit struct {
	key        uint64
	start, rgb matrix.Vec3
	weight     float64
}

func conditionalMorton(x matrix.Float) uint32 {
	v := uint32(min(65535, max(0, x*65536)))
	v = (v | v<<8) & 0x00ff00ff
	v = (v | v<<4) & 0x0f0f0f0f
	v = (v | v<<2) & 0x33333333
	return (v | v<<1) & 0x55555555
}

type conditionalResult struct {
	pool, visible int
	full          matrix.Vec3
	value         [2][conditionalDraws]matrix.Vec3
	black         [2]float64
	trace         *conditionalTrace
	filter        *conditionalBarrier
	archive       []uint64
}

// Grant the full cosine-distributed pool and exact unoccluded response
// at each hit for free. Rejecting misses and backfaces in the CDF never
// removes them from the cosine denominator. The lamp is a point source.
func (out *conditionalResult) evaluate(w *pairedWorld, q chartref.Query, scratch []conditionalHit) {
	n := w.normals[q.Face]
	o := q.Position.Add(w.lifts[q.Face])
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3Up()
	}
	u := axis.Cross(n).Normal()
	v := n.Cross(u)
	key := uint64(q.Face)
	for _, x := range q.Position {
		key = (key ^ math.Float64bits(float64(x))) * 0x9e3779b97f4a7c15
		key ^= key >> 32
	}
	rng := rand.NewPCG(0x83be1734, key)
	l := w.light
	pool := scratch[:0]
	const count = conditionalRays / 8
	for batch := range 8 {
		scramble := rng.Uint64()
		jitter := (float64(uint32(scramble)) + .5) * 0x1p-32
		for j := range count {
			z := (float64(j) + jitter) / count
			a := (float64(bits.Reverse32(uint32(j))^uint32(scramble>>32)) + .5) * 0x1p-32
			s, c := math.Sincos(2 * math.Pi * a)
			r := math.Sqrt(z)
			d := u.Scale(matrix.Float(r * c)).Add(v.Scale(matrix.Float(r * s))).Add(n.Scale(matrix.Float(math.Sqrt(1 - z))))
			h, ok := w.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: matrix.FloatMax})
			if out.trace != nil && ok {
				out.trace.first++
				if h.T <= .25 {
					out.trace.firstNear++
				}
			}
			if !ok || w.normals[h.Prim].Dot(d) >= 0 {
				continue
			}
			f := w.faces[h.Prim].P
			p := f[0].Add(f[1].Subtract(f[0]).Scale(h.U)).Add(f[2].Subtract(f[0]).Scale(h.V))
			delta := l.Position.Subtract(p)
			dist := delta.Length()
			if dist == 0 {
				continue
			}
			cosine := min(1, w.normals[h.Prim].Dot(delta.Shrink(dist)))
			if cosine <= 0 {
				continue
			}
			scale := 1 / max(.0001, l.Constant+l.Linear*dist+l.Quadratic*dist*dist)
			rho := w.donors[h.Prim].reflectance(h.U, h.V)
			rgb := l.Radiance.Scale(cosine * scale).Multiply(rho).Scale(1 / math.Pi)
			y := .2126*float64(rgb[0]) + .7152*float64(rgb[1]) + .0722*float64(rgb[2])
			if y > 0 {
				if out.trace != nil {
					out.trace.record(w, q, d, h, p, cosine, y)
				}
				code := uint64(h.Prim)<<32 | uint64(conditionalMorton(h.U)|conditionalMorton(h.V)<<1)
				if out.archive != nil {
					start := p.Add(w.lifts[h.Prim])
					query := tinybvh.Ray{Origin: start, Direction: l.Position.Subtract(start), Limit: 1}
					// Zero marks a missing candidate. Sort the original key
					// independently of the visibility bit in this archive.
					entry := (code + 1) << 1
					if !w.tree.IsOccluded(query) {
						entry++
						out.visible++
					}
					out.archive[batch*count+j] = entry
					out.pool++
					continue
				}
				pool = append(pool, conditionalHit{code, p.Add(w.lifts[h.Prim]), rgb, y})
			}
		}
	}
	if out.archive != nil {
		return
	}
	if out.filter != nil {
		pool = out.filter.prune(w, q, pool)
	}
	out.pool = len(pool)
	slices.SortFunc(pool, func(a, b conditionalHit) int { return cmp.Compare(a.key, b.key) })
	var total float64
	for _, h := range pool {
		total += h.weight
	}
	clear := func(p matrix.Vec3) bool {
		return !w.tree.IsOccluded(tinybvh.Ray{Origin: p, Direction: l.Position.Subtract(p), Limit: 1})
	}
	// Independent CDF jitters. Only the selected points get shadow tests.
	// Each trial pays exactly k tests when the pool is nonempty.
	for mode, k := range [2]int{2, 16} {
		out.black[mode] = 1
		if len(pool) == 0 {
			continue
		}
		for trial := range conditionalDraws {
			draw := rand.New(rand.NewPCG(0xab312319+uint64(2*trial+mode), key))
			var sum [3]float64
			i, upper := 0, pool[0].weight
			for s := range k {
				target := total * (float64(s) + draw.Float64()) / float64(k)
				for upper <= target && i+1 < len(pool) {
					i++
					upper += pool[i].weight
				}
				h := pool[i]
				if clear(h.start) {
					for j, z := range h.rgb {
						sum[j] += float64(z) * total / (float64(k) * h.weight * conditionalRays)
					}
				}
			}
			out.value[mode][trial] = matrix.NewVec3(sum[0], sum[1], sum[2])
		}
	}
	if total == 0 {
		return
	}
	// Exhaustive diagnostic only. Also integrate exact probability of a
	// black draw under independent uniform jitter in each CDF stratum.
	var bins [16]float64
	var rgb [3]float64
	var lower float64
	for _, h := range pool {
		upper := lower + h.weight
		if clear(h.start) {
			out.visible++
			for j, z := range h.rgb {
				rgb[j] += float64(z) / conditionalRays
			}
			a, b := 16*lower/total, 16*upper/total
			for j := int(a); j < 16 && float64(j) < b; j++ {
				bins[j] += min(b, float64(j+1)) - max(a, float64(j))
			}
		}
		lower = upper
	}
	out.full = matrix.NewVec3(rgb[0], rgb[1], rgb[2])
	for mode, k := range [2]int{2, 16} {
		for part := range slices.Chunk(bins[:], 16/k) {
			var lit float64
			for _, v := range part {
				lit += v / float64(len(part))
			}
			out.black[mode] *= max(0, 1-lit)
		}
	}
}

type conditionalScore struct {
	err                         visibleError
	positive, lost, zero, extra int
}

func (s *conditionalScore) add(r chartref.Estimate, v, rho matrix.Vec3, weight int) {
	s.err.add(r, chartref.Estimate{RGB: v}, rho, weight)
	if r.RGB == (matrix.Vec3{}) {
		s.zero++
		if v != (matrix.Vec3{}) {
			s.extra++
		}
	} else {
		s.positive++
		if v == (matrix.Vec3{}) {
			s.lost++
		}
	}
}

// Fixed subset of TestLampDenseIndependent replicate 1. Take every
// fifth public stratum starting at 3, including #238. Keep original
// occupancy weights. The 8 draws share receiver positions and pool,
// so their spread does not measure the uncertainty of the whole frame.
func TestConditionalEndpoints(t *testing.T) {
	conditionalReplay(t, false, nil)
}

func conditionalReplay(t *testing.T, barriers bool, oracle func(*testing.T, int, []conditionalResult)) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || os.Getenv("KAIJU_GI_CONDITIONAL") != "1" || matrix.FloatBits != 32 {
		t.Skip("requires public Nocturne FP32 export and KAIJU_GI_CONDITIONAL=1")
	}
	parts := visibleParts(t, dir, "nocturne")
	layout, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	w := newPairedWorld(t, dir, parts)
	var windows *tinybvh.BVH
	if barriers {
		windows = conditionalWindows(t, w)
	}
	r := newVisibleRaster(t, parts, layout)
	if len(w.faces) != 36308 || len(parts) != 14 || pairedStrata != 300 {
		t.Fatal("public fixture changed")
	}
	material := func(i int, u, v matrix.Float) matrix.Vec3 { return w.donors[i].reflectance(u, v) }
	t.Log("Nocturne replay: public strata 3:300:5, pixel seed 19552df, pool 83be1734, 65536 cosine paths each. No dark exclusions. Finite zero is not proof of geometric occlusion.")
	if oracle == nil {
		t.Log("Reference c5be3741, eight independent CDF jitters on one shared pool.")
	}
	for _, tick := range []int{12, 61, 124, 181, 213, 214, 271} {
		w.light, _ = visibleLamp("nocturne", tick)
		if w.light.Kind != incident.PointSource || w.light.ClusterRange != 0 || w.light.Radiance == (matrix.Vec3{}) {
			t.Fatal("unexpected lamp")
		}
		r.project(t, visibleTourView("nocturne", tick))
		var hits []int
		for i, f := range r.owner {
			if f != 0 {
				hits = append(hits, i)
			}
		}
		if len(hits) < pairedStrata {
			t.Fatal("insufficient hits")
		}
		rng := rand.New(rand.NewPCG(0x5671f, 0x19552df))
		var probes []chartref.Query
		var weights []int
		for i := range pairedStrata {
			lo, hi := i*len(hits)/pairedStrata, (i+1)*len(hits)/pairedStrata
			k := hits[lo+rng.IntN(hi-lo)]
			if i%5 != 3 {
				continue
			}
			if tick == 181 && i == 238 && (k != 679*visibleWidth+778 || r.owner[k] != 12042) {
				t.Fatal("lost witness", k, r.owner[k])
			}
			p := r.view.origin.Add(r.view.ray(k%visibleWidth, k/visibleWidth).Scale(r.depth[k]))
			probes = append(probes, chartref.Query{Face: int(r.owner[k] - 1), Position: matrix.NewVec3(p[0], p[1], p[2])})
			weights = append(weights, hi-lo)
		}
		results := make([]conditionalResult, len(probes))
		if oracle != nil {
			for i := range results {
				results[i].archive = make([]uint64, conditionalRays)
			}
		}
		if barriers {
			for i := range results {
				results[i].filter = &conditionalBarrier{tree: windows}
			}
		}
		var wg sync.WaitGroup
		n := min(runtime.GOMAXPROCS(0), 3)
		for worker := range n {
			wg.Go(func() {
				scratch := make([]conditionalHit, 0, conditionalRays)
				for i := worker; i < len(results); i += n {
					results[i].evaluate(w, probes[i], scratch)
				}
			})
		}
		wg.Wait()
		if oracle != nil {
			oracle(t, tick, results)
			continue
		}
		ref, err := chartref.Evaluate(w.faces, []incident.Source{w.light}, material, probes, conditionalRays, 0xc5be3741)
		if err != nil {
			t.Fatal(err)
		}
		if barriers {
			conditionalWindowReport(t, tick, results, probes)
		}
		var full conditionalScore
		var sparse [2]conditionalScore
		var expected [2]float64
		var pool, vis int
		for i, p := range results {
			q := probes[i]
			rho := visibleAlbedo(q, w.faces[q.Face], &w.donors[q.Face])
			full.add(ref[i], p.full, rho, weights[i])
			pool += p.pool
			vis += p.visible
			for mode := range sparse {
				if ref[i].RGB != (matrix.Vec3{}) {
					expected[mode] += p.black[mode]
				}
				for _, v := range p.value[mode] {
					sparse[mode].add(ref[i], v, rho, weights[i])
				}
			}
			if tick == 181 && i == 238/5 {
				t.Logf("witness (778,679) face=%d ref=%v SE=%v full=%v visible=%d/%d blackProbability[2,16]=%v samples=%v", q.Face, ref[i].RGB, ref[i].StdErr, p.full, p.visible, p.pool, p.black, p.value)
			}
		}
		t.Logf("tick=%d occupied=%d visible=%d/%d", tick, len(hits), vis, pool)
		for j, s := range [3]conditionalScore{full, sparse[0], sparse[1]} {
			if !(s.err.truth > 0 && s.err.estimate >= 0 && s.err.absolute >= 0) {
				t.Fatal("invalid metric", s)
			}
			t.Logf("tick=%d K=%d Y=%.4f%% NMAE=%.4f%% refSE=%.3f%% lost=%d/%d extra=%d/%d expectedLostPerDraw=%.4f", tick, [3]int{conditionalRays, 2, 16}[j], 100*s.err.estimate/s.err.truth, 100*s.err.absolute/s.err.truth, 100*s.err.noise/s.err.truth, s.lost, s.positive, s.extra, s.zero, [3]float64{float64(full.lost), expected[0], expected[1]}[j])
		}
	}
}
