//go:build gireference && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"math/rand/v2"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
)

type lampDenseMetric struct {
	y, got, absolute, se, truthR, gotR, near, weight, peakGain               float64
	n, lost, extra, positive, over, lit, maxlit, possible, maxpossible, only int
}

func (m *lampDenseMetric) add(r chartref.Estimate, rho, estimate, near matrix.Vec3, w int, p magnificationProbe, gain float64) bool {
	var y, q, err, n float64
	for k, c := range [3]float64{.2126, .7152, .0722} {
		f := c * float64(rho[k]) * float64(w)
		y += f * float64(r.RGB[k])
		q += f * float64(estimate[k])
		err += f * float64(r.StdErr[k])
		n += f * float64(near[k])
	}
	m.n++
	m.y += y
	m.got += q
	m.se += err
	m.absolute += math.Abs(y - q)
	m.near += n
	m.weight += float64(w)
	m.truthR += float64(w) * float64(r.RGB[0])
	m.gotR += float64(w) * float64(estimate[0])
	if r.RGB != (matrix.Vec3{}) {
		m.positive++
		if estimate == (matrix.Vec3{}) {
			m.lost++
		}
	} else if estimate != (matrix.Vec3{}) {
		m.extra++
	}
	m.lit += p.lit[0]
	m.maxlit = max(m.maxlit, p.lit[0])
	m.possible += p.possible[0]
	m.maxpossible = max(m.maxpossible, p.possible[0])
	m.only += p.liftOnly
	m.peakGain = max(m.peakGain, gain)
	if gain > 1 {
		m.over++
	}
	return y <= 5*err
}

type lampDenseResult struct{ all, dark, bright lampDenseMetric }

func TestLampDenseIndependent(t *testing.T) {
	if os.Getenv("KAIJU_GI_LAMP_DENSE") != "1" {
		t.Skip("set KAIJU_GI_LAMP_DENSE=1 with public Nocturne charts")
	}
	if bundleRays != 2048 || magnificationDenom[0] != 64 || pairedSeeds != 6 || pairedStrata != 300 {
		t.Fatal("unexpected setup")
	}
	const scene = "nocturne"
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	parts := visibleParts(t, dir, scene)
	faces, donors := visibleDonors(t, dir, scene, parts)
	layout, err := BuildCompact(parts, 512, 256, 4)
	if err != nil || len(faces) != 36308 || len(parts) != 14 {
		t.Fatal(err)
	}
	w := newAreaWorld(t, faces, donors)
	r := newVisibleRaster(t, parts, layout)
	t.Logf("Nocturne public 1/64 ideal local, exact visibility, lamp pools both original (2048 each), six independent occupied stratifications, paired positions and equal reference rays. 95%% t half-width over six replicates excludes lamp-seed and shared-estimator bias. Dark = truthY <=5 times summed channel SE, diagnostic only. No exclusions.")
	for _, tick := range []int{181, 213, 214} {
		l, power := visibleLamp(scene, tick)
		if power <= 0 {
			t.Fatal("dark")
		}
		pools := magnificationPools(t, w, l)
		r.project(t, visibleTourView(scene, tick))
		var hits []int
		for i, f := range r.owner {
			if f != 0 {
				hits = append(hits, i)
			}
		}
		if len(hits) < pairedStrata || len(hits) != r.measure(tick).hits {
			t.Fatal("occupancy", tick, len(hits))
		}
		t.Logf("tick=%d occupied=%d/%d lampLit=%d/%d", tick, len(hits), len(r.owner), len(pools[0].lit), len(pools[1].lit))
		var out [2][pairedSeeds]lampDenseResult
		var agg [2]lampDenseResult
		for rep := range pairedSeeds {
			seed := uint64(0x19552de + rep)
			rng := rand.New(rand.NewPCG(0x5671f, seed))
			queries := make([]chartref.Query, pairedStrata)
			var weights, ids [pairedStrata]int
			for i := range queries {
				lo, hi := i*len(hits)/pairedStrata, (i+1)*len(hits)/pairedStrata
				at := hits[lo+rng.IntN(hi-lo)]
				p := r.view.origin.Add(r.view.ray(at%visibleWidth, at/visibleWidth).Scale(r.depth[at]))
				queries[i] = chartref.Query{Face: int(r.owner[at]) - 1, Position: matrix.NewVec3(p[0], p[1], p[2])}
				weights[i] = hi - lo
				ids[i] = at
			}
			const rays = 65536
			refs, err := chartref.Evaluate(w.faces, []incident.Source{l}, w.rho, queries, rays, seed)
			if err != nil {
				t.Fatal(err)
			}
			var p [pairedStrata]magnificationProbe
			for i := range queries {
				p[i].local(t, w, l, queries[i], rays, seed, refs[i].RGB)
				p[i].distant(t, w, l, queries[i], pools)
			}
			if tick == 181 && rep == 1 {
				i := 238
				q := queries[i]
				t.Logf("witness tick=%d rep=%d pixel=(%d,%d) face=%d position=%v weight=%d near=%v far0=%v far1=%v", tick, rep, ids[i]%visibleWidth, ids[i]/visibleWidth, q.Face, [3]float32(q.Position), weights[i], p[i].near[0].rgb, p[i].far[0][0].rgb, p[i].far[1][0].rgb)
				for _, checkSeed := range []uint64{0xc5be3741, 0xc5be3741 ^ magnificationRepeat, 0x19552de, 0x19552df, 0x19552e0, 0x19552e1, 0x19552e2, 0x19552e3} {
					witness, err := chartref.Evaluate(w.faces, []incident.Source{l}, w.rho, []chartref.Query{q}, 65536, checkSeed)
					if err != nil {
						t.Fatal(err)
					}
					var z magnificationProbe
					z.local(t, w, l, q, 65536, checkSeed, witness[0].RGB)
					t.Logf("witness independent ref seed=%x 65536 rays rgb=%v se=%v near=%v nearLit=%d", checkSeed, [3]float32(witness[0].RGB), [3]float32(witness[0].StdErr), z.near[0].rgb, z.lit[0])
				}
			}
			var official [2]magnificationScore
			for i, q := range queries {
				rho := visibleAlbedo(q, faces[q.Face], &donors[q.Face])
				near := p[i].near[0]
				a := matrix.NewVec3(near.rgb[0], near.rgb[1], near.rgb[2])
				for k := range pools {
					far := p[i].far[k][0]
					g := far.gain + near.gain
					C := near.rgb.Add(far.rgb).Scale(1 / max(g, 1))
					result := matrix.NewVec3(C[0], C[1], C[2])
					if result != official[k].add(t, p[i], 0, k, refs[i], rho, weights[i]) {
						t.Fatal("method mismatch")
					}
					for _, d := range []*lampDenseResult{&agg[k], &out[k][rep]} {
						isDark := d.all.add(refs[i], rho, result, a, weights[i], p[i], g)
						m := &d.bright
						if isDark {
							m = &d.dark
						}
						m.add(refs[i], rho, result, a, weights[i], p[i], g)
					}
					if result == (matrix.Vec3{}) && refs[i].RGB != (matrix.Vec3{}) {
						t.Logf("lost tick=%d rep=%d query=%d lamp=%d face=%d ref=%v se=%v", tick, rep, i, k, q.Face, refs[i].RGB, refs[i].StdErr)
					}
				}
			}
			for k := range pools {
				m := out[k][rep].all
				ref := official[k]
				if math.Abs(m.y-ref.err.truth)+math.Abs(m.got-ref.err.estimate)+math.Abs(m.absolute-ref.err.absolute) > 1e-9 || m.positive != ref.positive || m.lost != ref.lost || m.weight != float64(len(hits)) || !(m.y > 0) {
					t.Fatal("metric mismatch")
				}
				t.Logf("tick=%d rep=%d pixelsSeed=%x rays=%d lamp=%d brightness=%.4f%% NMAE=%.4f%% red=%.4f%% refSE=%.4f%% lost=%d/%d extra=%d nearPeak=%d", tick, rep, seed, rays, k, 100*m.got/m.y, 100*m.absolute/m.y, 100*m.gotR/m.truthR, 100*m.se/m.y, m.lost, m.positive, m.extra, m.maxlit)
			}
		}
		var paired [pairedSeeds]float64
		for k := range pools {
			var by, ay, br [pairedSeeds]float64
			for rep, row := range out[k] {
				m := row.all
				by[rep] = 100 * m.got / m.y
				ay[rep] = 100 * m.absolute / m.y
				br[rep] = 100 * m.gotR / m.truthR
				paired[rep] += float64(2*k-1) * by[rep]
			}
			b, db := pairedInterval(by)
			e, de := pairedInterval(ay)
			red, dr := pairedInterval(br)
			m := agg[k].all
			t.Logf("RESULT tick=%d lamp=%d brightness=%.4f ±%.4f%% NMAE=%.4f ±%.4f%% red=%.4f ±%.4f%% pooledY=%.4f%% pooledNMAE=%.4f%% refSE=%.3f%% refY/occupied=%.8g refY/frame=%.8g Yabs/occupied=%.8g nearY=%.3f%% lost=%d/%d extra=%d over=%d maxGain=%.6g nearLitMeanPeak=%.3f/%d possible=%.3f/%d liftOnly=%d", tick, k, b, db, e, de, red, dr, 100*m.got/m.y, 100*m.absolute/m.y, 100*m.se/m.y, m.y/m.weight, m.y/float64(pairedSeeds*len(r.owner)), m.absolute/m.weight, 100*m.near/m.y, m.lost, m.positive, m.extra, m.over, m.peakGain, float64(m.lit)/float64(m.n), m.maxlit, float64(m.possible)/float64(m.n), m.maxpossible, m.only)
			for j, split := range []lampDenseMetric{agg[k].bright, agg[k].dark} {
				t.Logf("split tick=%d lamp=%d dark=%t n=%d occupiedW=%.4f%% Yshare=%.4f%% Ybrightness=%.4f%% NMAE=%.4f%% lost=%d/%d extra=%d", tick, k, j != 0, split.n, 100*split.weight/m.weight, 100*split.y/m.y, 100*split.got/max(1e-80, split.y), 100*split.absolute/max(1e-80, split.y), split.lost, split.positive, split.extra)
			}
		}
		d, hw := pairedInterval(paired)
		t.Logf("tick=%d paired lamp1-lamp0 brightness=%.4f ±%.4f pp", tick, d, hw)
	}
}
