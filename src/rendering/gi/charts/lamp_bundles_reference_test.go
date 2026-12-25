//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"fmt"
	"math"
	"math/bits"
	"math/rand/v2"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
)

// A public point-lamp screen, before packet construction. In addition to
// free demand and exact receiver positions, grant perfect visibility for
// choosing the 16 connections. Compare with pre-visibility selection and
// integration of the whole lamp pool. The pool is independent of the view.
// Omit sky and backfaces from the sum but never from the PDF denominator.
const bundleRays = 2048
const bundleDraws = 16

type bundlePool struct {
	lit          []areaSample
	hits, shadow int
}

func newBundlePool(t *testing.T, w *areaWorld, l incident.Source) bundlePool {
	if l.Radiance == (matrix.Vec3{}) {
		return bundlePool{}
	}
	// Same equal-solid-angle Hammersley rule and seed as sourcePoolSeed.
	s := rand.NewPCG(areaSeed, 0xf647b129).Uint64()
	jitter := (float64(uint32(s)) + .5) / 4294967296
	points := make([]areaSample, 0, bundleRays)
	for i := range bundleRays {
		y := 1 - 2*(float64(i)+jitter)/bundleRays
		r := math.Sqrt(1 - y*y)
		a, b := math.Sincos(2 * math.Pi * (float64(bits.Reverse32(uint32(i))^uint32(s>>32)) + .5) / 4294967296)
		p := sourceHit(w, l.Position, matrix.NewVec3(r*b, y, r*a))
		if p.face >= 0 {
			points = append(points, p)
		}
	}
	// Recheck the actual lifted shadow even for first hits from the lamp.
	work := w.relight(t, points, l)
	return bundlePool{slices.DeleteFunc(points, func(p areaSample) bool { return p.light == (matrix.Vec3{}) }), len(points), work.shadow}
}

// Densities with respect to donor area. A cosine-only sample may lie on
// a surface that the lamp can see from the lifted shadow origin but not
// on the original triangle. In this case the lamp PDF is zero.
func bundlePDF(w *areaWorld, x, n matrix.Vec3, l incident.Source, p areaSample, reachable bool) (pc, pl float64) {
	d := p.p.Subtract(x)
	if d.LengthSquared() == 0 {
		return 0, 0
	}
	dir := d.Normal()
	a, b := min(1, n.Dot(dir)), min(1, -w.normals[p.face].Dot(dir))
	if a <= 0 || b <= 0 {
		return 0, 0
	}
	pc = float64(a) * float64(b) / (math.Pi * float64(d.LengthSquared()))
	if reachable {
		v := l.Position.Subtract(p.p)
		c := max(0, min(1, w.normals[p.face].Dot(v.Normal())))
		pl = float64(c) / (4 * math.Pi * float64(v.LengthSquared()))
	}
	return
}

type bundleSum struct {
	rgb  contactPoint
	gain float64
}

func (s *bundleSum) add(p areaSample, weight float64) {
	s.rgb = s.rgb.Add(visibleWorld(p.light).Scale(weight))
	s.gain += weight
}

// One fresh receiver cosine sample with the same tangent construction
// and digital shift as sourceCosine. MIS uses 1 and 2048 as the counts.
func bundleNear(t *testing.T, w *areaWorld, x, n matrix.Vec3, l incident.Source) (sum bundleSum) {
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3{0, 1, 0}
	}
	u := axis.Cross(n).Normal()
	v := n.Cross(u)
	shift := uint32(29)
	shift *= 0x7feb352d
	shift ^= shift >> 15
	a := matrix.Float(shift) * 1.46291808e-9
	dir := u.Scale(matrix.Cos(a)).Add(v.Scale(matrix.Sin(a))).Add(n).Normal()
	h := []areaSample{sourceHit(w, x, dir)}
	if h[0].face >= 0 && w.relight(t, h, l).lit != 0 {
		p := h[0]
		pc, pl := bundlePDF(w, x, n, l, p, sourceNearest(w, l.Position, p))
		if pc > 0 {
			sum.add(p, pc/(pc+bundleRays*pl))
		}
	}
	return
}

type bundleCandidate struct {
	p            areaSample
	weight, mass float64
	visible      bool
}

// Keep lamp ordering to correlate nearby receivers. Allocate one midpoint
// per luminance quantile. Repeated selections retain their multiplicity.
// With pre-visibility selection a blocked draw contributes exactly zero.
func bundleSelect(c []bundleCandidate, oracle bool, base bundleSum) bundleSum {
	var total float64
	for _, v := range c {
		if !oracle || v.visible {
			total += v.mass
		}
	}
	if total == 0 {
		return base
	}
	step := total / bundleDraws
	var end float64
	j := 0
	for _, v := range c {
		if oracle && !v.visible {
			continue
		}
		end += v.mass
		for j < bundleDraws && (float64(j)+.5)*step < end {
			if v.visible {
				base.add(v.p, v.weight*step/v.mass)
			}
			j++
		}
	}
	return base
}

type bundleResult [2][3]matrix.Vec3 // without/with cosine × blind/oracle/full
type bundleWork struct {
	candidates, visible, over int
	maxGain                   float64
}

func (pool bundlePool) solve(t *testing.T, w *areaWorld, l incident.Source, probes []chartref.Query) ([]bundleResult, bundleWork) {
	var stats bundleWork
	out := make([]bundleResult, len(probes))
	if l.Radiance == (matrix.Vec3{}) {
		return out, stats
	}
	var c [2][]bundleCandidate
	for i, q := range probes {
		x, n := q.Position.Add(w.lifts[q.Face]), w.normals[q.Face]
		start := [2]bundleSum{{}, bundleNear(t, w, x, n, l)}
		all := start
		for k := range c {
			c[k] = c[k][:0]
		}
		for _, p := range pool.lit {
			pc, pl := bundlePDF(w, x, n, l, p, true)
			if pc <= 0 {
				continue
			}
			if !(pl > 0) {
				t.Fatal("invalid lamp PDF", pl)
			}
			y := .2126*float64(p.light[0]) + .7152*float64(p.light[1]) + .0722*float64(p.light[2])
			seen := sourceNearest(w, x, p)
			stats.candidates++
			if seen {
				stats.visible++
			}
			for k := range c {
				weight := pc / (float64(k)*pc + bundleRays*pl)
				c[k] = append(c[k], bundleCandidate{p, weight, y * weight, seen})
				if seen {
					all[k].add(p, weight)
				}
			}
		}
		for k, b := range start {
			for arm, s := range [3]bundleSum{bundleSelect(c[k], false, b), bundleSelect(c[k], true, b), all[k]} {
				if s.gain > 1 {
					stats.over++
					s.rgb = s.rgb.Scale(1 / s.gain)
				}
				stats.maxGain = max(stats.maxGain, s.gain)
				for _, v := range s.rgb {
					if !(v >= 0 && v <= 65504) {
						t.Fatal("invalid integral", s)
					}
				}
				out[i][k][arm] = matrix.NewVec3(s.rgb[0], s.rgb[1], s.rgb[2])
			}
		}
	}
	return out, stats
}

type bundleScore struct {
	s      [3][2]sourceScreen
	cosine [3]int
}

func (b *bundleScore) add(r bundleResult, ref chartref.Estimate, rho matrix.Vec3, weight int) {
	for arm, v := range r[0] {
		b.s[arm][0].add(ref, v, rho, weight)
		// A deliberately impossible advantage: choose one cosine draw or
		// none per probe using reference Y, with no 1-in-32 quota. The
		// resulting absolute error is a lower bound for those two choices.
		var e [2]visibleError
		for k := range e {
			e[k].add(ref, chartref.Estimate{RGB: r[k][arm]}, rho, weight)
		}
		if e[1].absolute < e[0].absolute {
			v = r[1][arm]
			b.cosine[arm]++
		}
		b.s[arm][1].add(ref, v, rho, weight)
	}
}

func (b *bundleScore) report(t *testing.T, name string) bool {
	for i, label := range []string{"blind16", "visible16", "all"} {
		a, h := b.s[i][0], b.s[i][1]
		if !(a.err.truth > 0) {
			t.Fatal("no truth", name)
		}
		scale := 100 / a.err.truth
		t.Logf("%s %s n=%d Yerr=%.3f%% brightness=%.3f%% lost=%d/%d extra=%d refSE=%.3f%% bestYerr=%.3f%% bestBrightness=%.3f%% bestLost=%d extra=%d near=%d",
			name, label, a.points, a.err.absolute*scale, a.err.estimate*scale, a.lost, a.positive, a.extra, a.err.noise*scale, h.err.absolute*scale, h.err.estimate*scale, h.lost, h.extra, b.cosine[i])
	}
	h := b.s[1][1]
	return h.err.absolute > .15*h.err.truth || h.lost > 0
}

func bundleDivider(t *testing.T) {
	l := incident.Source{Position: matrix.Vec3{-.625, .375, 0}, Radiance: matrix.Vec3One(), Constant: 1, Linear: .05, Quadratic: .45}
	for _, sealed := range []bool{true, false} {
		var b bundleScore
		for _, phase := range []matrix.Float{1, 2, 4, 6, 7} {
			cut := phase / 32
			_, f, q := worldEmitter(cut, sealed)
			d := make([]visibleDonor, len(f))
			for _, i := range []int{2, 3} {
				d[i].tint = matrix.Vec3One()
				for k := range 3 {
					d[i].paint[k] = matrix.Vec3One()
				}
			}
			w := newAreaWorld(t, f, d)
			ref, err := chartref.Evaluate(f, []incident.Source{l}, w.rho, q, 16384, 0xc5be3741)
			if err != nil {
				t.Fatal(err)
			}
			out, _ := newBundlePool(t, w, l).solve(t, w, l, q)
			for i, p := range q {
				want := !sealed || p.Position[0] < cut
				if (ref[i].RGB[0] > 0) != want || !want && out[i] != (bundleResult{}) {
					t.Fatal("divider leakage", phase, i)
				}
				b.add(out[i], ref[i], matrix.Vec3One(), 1)
			}
			clear(d)
			black, _ := newBundlePool(t, w, l).solve(t, w, l, q)
			for _, v := range black {
				if v != (bundleResult{}) {
					t.Fatal("black reflector")
				}
			}
		}
		b.report(t, fmt.Sprintf("sealed=%t", sealed))
	}
}

func bundleHidden(t *testing.T, dir string) {
	w := newReflectorWorld(t, dir)
	// Further advantage: give the isolated donor its own entire selection
	// budget while retaining all other geometry for both visibility tests.
	delta := *w.areaWorld
	delta.donors = slices.Clone(w.donors)
	for i, name := range w.names {
		if name != "Vermilion" {
			delta.donors[i] = visibleDonor{}
		}
	}
	var b bundleScore
	var pixels int
	for _, p := range [][2]int{{110, 4781}, {120, 5043}, {130, 5476}, {140, 7178}, {294, 4276}, {304, 3661}, {314, 3536}, {324, 3422}} {
		l, _ := visibleLamp("gallery", p[0])
		q, weights := w.patch(t, p[0], p[1], l, false)
		ref, err := chartref.Evaluate(w.faces, []incident.Source{l}, w.delta, q, 4096, 0xbd651a4+uint64(p[0]))
		if err != nil {
			t.Fatal(err)
		}
		pool := newBundlePool(t, &delta, l)
		out, _ := pool.solve(t, &delta, l, q)
		var red, got float64
		for i, v := range q {
			pixels += weights[i]
			b.add(out[i], ref[i], visibleAlbedo(v, w.faces[v.Face], &w.donors[v.Face]), weights[i])
			red += float64(weights[i]) * float64(ref[i].RGB[0])
			got += float64(weights[i]) * float64(out[i][0][1][0])
		}
		if !(red > 0) {
			t.Fatal("no hidden signal")
		}
		t.Logf("hidden tick=%d lit=%d red=%.3f%%", p[0], len(pool.lit), 100*got/red)
	}
	if pixels != 37373 {
		t.Fatal("hidden coverage", pixels)
	}
	b.report(t, "hidden")
}

// A rejected approximation is evidence. Fail Go on a broken fixture,
// leakage, invalid radiance, stale lighting or nondeterministic returns.
func TestLampBundles(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" || matrix.FloatBits != 32 {
		t.Skip("set KAIJU_GI_CHART_INPUT and KAIJU_GI_VISIBLE_REF=1")
	}
	bundleDivider(t)
	bundleHidden(t, dir)
	const scene = "nocturne"
	parts := visibleParts(t, dir, scene)
	f, d := visibleDonors(t, dir, scene, parts)
	layout, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(f) != 36308 || len(parts) != 14 {
		t.Fatal("Nocturne inputs")
	}
	w := newAreaWorld(t, f, d)
	r := newVisibleRaster(t, parts, layout)
	base, detail := newVisibleSupport(t, parts, layout), newVisibleDetail(t, parts, layout)
	var first []bundleResult
	var rejected int
	for _, tick := range []int{10, 213, 370, 12, 181, 214, 271, 325, 372} {
		l, power := visibleLamp(scene, tick)
		r.project(t, visibleTourView(scene, tick))
		s, h := *base, *detail
		s.detail = &h
		pairs, weights, _ := r.samples(t, &s)
		q := make([]chartref.Query, len(weights))
		pixels := 0
		for i, weight := range weights {
			q[i] = pairs[2*i]
			pixels += weight
		}
		if pixels == 0 || pixels != r.measure(tick).hits || tick == 12 && (pixels != 741804 || len(q) != 40) {
			t.Fatal("public probes", tick, pixels, len(q))
		}
		pool := newBundlePool(t, w, l)
		out, work := pool.solve(t, w, l, q)
		switch tick {
		case 10, 12:
			first = out
		case 370, 372:
			if !slices.Equal(out, first) {
				t.Fatal("fast return", tick)
			}
			t.Logf("tick=%d exact return", tick)
			continue
		case 325:
			if power != 0 {
				t.Fatal("blackout input")
			}
			for _, v := range out {
				if v != (bundleResult{}) {
					t.Fatal("blackout")
				}
			}
			t.Log("blackout exact")
			continue
		}
		ref, err := chartref.Evaluate(f, []incident.Source{l}, w.rho, q, 16384, 0xc5be3741)
		if err != nil {
			t.Fatal(err)
		}
		var b bundleScore
		for i, v := range q {
			b.add(out[i], ref[i], visibleAlbedo(v, f[v.Face], &d[v.Face]), weights[i])
		}
		t.Logf("tick=%d pixels=%d lampFront=%d/%d shadow=%d lit=%d visible=%d/%d preCapOver=%d/%d maxGain=%.5g", tick, pixels, pool.hits, bundleRays, pool.shadow, len(pool.lit), work.visible, work.candidates, work.over, len(q)*6, work.maxGain)
		if b.report(t, fmt.Sprintf("tick=%d", tick)) {
			rejected++
		}
	}
	t.Logf("Nocturne visible16 even with best per-probe near choice, absolute error or positive failures=%d/6", rejected)
}
