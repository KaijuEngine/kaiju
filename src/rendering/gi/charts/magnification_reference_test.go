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
	"kaijuengine.com/tinybvh"
)

// Public development limit of the point-lamp split. Near is granted the
// actual cosine-reference contributions on the same rays, including every
// path seen from a lifted shadow origin but inaccessible from the lamp.
// Far uses the entire 2048-ray lamp set with exact connection visibility.
// Neither direction count depends on how many paths are retained.
const magnificationRepeat = 0x97a0c30e

var magnificationDenom = [2]float64{64, 256}

type magnificationProbe struct {
	near          [2]bundleSum
	far           [2][2]bundleSum // lamp stream, threshold
	lit, possible [2]int
	liftOnly      int
}

func magnificationPools(t *testing.T, w *areaWorld, l incident.Source) [2]bundlePool {
	pools := [2]bundlePool{newBundlePool(t, w, l), {}}
	if l.Radiance == (matrix.Vec3{}) {
		return pools
	}
	s := rand.NewPCG(areaSeed^magnificationRepeat, 0xf647b129).Uint64()
	jitter := (float64(uint32(s)) + .5) / 4294967296
	var h []areaSample
	for i := range bundleRays {
		y := 1 - 2*(float64(i)+jitter)/bundleRays
		r := math.Sqrt(1 - y*y)
		a, b := math.Sincos(2 * math.Pi * (float64(bits.Reverse32(uint32(i))^uint32(s>>32)) + .5) / 4294967296)
		p := sourceHit(w, l.Position, matrix.NewVec3(r*b, y, r*a))
		if p.face >= 0 {
			h = append(h, p)
		}
	}
	work := w.relight(t, h, l)
	pools[1] = bundlePool{slices.DeleteFunc(h, func(p areaSample) bool { return p.light == (matrix.Vec3{}) }), len(h), work.shadow}
	return pools
}

// One donor area element has cosine density pc at the receiver and
// uniform-sphere density pl at the lamp. Its projected mass per lamp
// sample is pc/(N*pl). Use exactly the same threshold in both directions.
func magnificationLocal(pc, pl, den float64) bool { return pc*den > bundleRays*pl }

func (p *magnificationProbe) distant(t *testing.T, w *areaWorld, l incident.Source, q chartref.Query, pools [2]bundlePool) {
	o, n := q.Position.Add(w.lifts[q.Face]), w.normals[q.Face]
	for seed, pool := range pools {
		for _, hit := range pool.lit {
			pc, pl := bundlePDF(w, o, n, l, hit, true)
			if pc <= 0 || !sourceNearest(w, o, hit) {
				continue
			}
			if !(pl > 0) {
				t.Fatal("invalid lamp density")
			}
			for j, den := range magnificationDenom {
				if !magnificationLocal(pc, pl, den) {
					p.far[seed][j].add(hit, pc/(bundleRays*pl))
				}
			}
		}
	}
}

// Reproduce chartref's eight scrambled cosine replicates. Verify the
// full sum against its independent API before using any partition.
// Count original triangle IDs once per query and cutoff. The lit count
// omits even tested shadowed candidates. Both are sampled lower bounds.
func (p *magnificationProbe) local(t *testing.T, w *areaWorld, l incident.Source, q chartref.Query, rays int, seed uint64, ref matrix.Vec3) {
	o, n := q.Position.Add(w.lifts[q.Face]), w.normals[q.Face]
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
	rng := rand.NewPCG(seed, key)
	mask := make(map[int]uint8)
	var mean contactPoint
	count := rays / 8
	for rep := range 8 {
		s := rng.Uint64()
		jitter := (float64(uint32(s)) + .5) / 4294967296
		var sum contactPoint
		for i := range count {
			z := (float64(i) + jitter) / float64(count)
			a := (float64(bits.Reverse32(uint32(i))^uint32(s>>32)) + .5) / 4294967296
			sin, cos := math.Sincos(2 * math.Pi * a)
			r := math.Sqrt(z)
			d := u.Scale(matrix.Float(r * cos)).Add(v.Scale(matrix.Float(r * sin))).Add(n.Scale(matrix.Float(math.Sqrt(1 - z))))
			h := sourceHit(w, o, d)
			if h.face < 0 || h.rho == (matrix.Vec3{}) {
				continue
			}
			delta := l.Position.Subtract(h.p)
			dist := delta.Length()
			if dist == 0 {
				continue
			}
			c := min(1, w.normals[h.face].Dot(delta.Shrink(dist)))
			if c <= 0 {
				continue
			}
			x := h.p.Add(w.lifts[h.face])
			lit := !w.tree.IsOccluded(tinybvh.Ray{Origin: x, Direction: l.Position.Subtract(x), Limit: 1})
			pc, pl := bundlePDF(w, o, n, l, h, true)
			if lit {
				falloff := 1 / max(.0001, l.Constant+l.Linear*dist+l.Quadratic*dist*dist)
				h.light = l.Radiance.Scale(c * falloff).Multiply(h.rho).Scale(1 / math.Pi)
				sum = sum.Add(visibleWorld(h.light))
				if !sourceNearest(w, l.Position, h) {
					pl = 0
					p.liftOnly++
				}
			}
			for j, den := range magnificationDenom {
				// Degenerate projected endpoints also have no usable lamp proposal.
				if pc > 0 && pl > 0 && !magnificationLocal(pc, pl, den) {
					continue
				}
				mask[h.face] |= 1 << j
				if lit {
					mask[h.face] |= 4 << j
					p.near[j].add(h, 1/float64(rays))
				}
			}
		}
		for k := range mean {
			mean[k] += (sum[k]/float64(count) - mean[k]) / float64(rep+1)
		}
	}
	if matrix.NewVec3(mean[0], mean[1], mean[2]) != ref {
		t.Fatal("chartref replay", q, mean, ref)
	}
	for _, m := range mask {
		for j := range magnificationDenom {
			if m&(1<<j) != 0 {
				p.possible[j]++
			}
			if m&(4<<j) != 0 {
				p.lit[j]++
			}
		}
	}
}

type magnificationScore struct {
	sourceScreen
	raw, near                                                 visibleError
	gain, mass, red, truthRed                                 float64
	pixels, lit, possible, peak, peakPossible, over, liftOnly int
}

func (s *magnificationScore) add(t *testing.T, p magnificationProbe, j, k int, ref chartref.Estimate, rho matrix.Vec3, weight int) matrix.Vec3 {
	near, far := p.near[j], p.far[k][j]
	g := near.gain + far.gain
	s.gain = max(s.gain, g)
	s.mass += float64(weight) * near.gain
	s.pixels += weight
	s.liftOnly += p.liftOnly
	s.lit += p.lit[j]
	s.possible += p.possible[j]
	s.peak = max(s.peak, p.lit[j])
	s.peakPossible = max(s.peakPossible, p.possible[j])
	vec := func(x contactPoint) matrix.Vec3 { return matrix.NewVec3(x[0], x[1], x[2]) }
	sum := near.rgb.Add(far.rgb)
	s.near.add(ref, chartref.Estimate{RGB: vec(near.rgb)}, rho, weight)
	s.raw.add(ref, chartref.Estimate{RGB: vec(sum)}, rho, weight)
	if g > 1 {
		s.over++
		sum = sum.Scale(1 / g)
	}
	for _, v := range sum {
		if !(v >= 0 && v <= 65504) {
			t.Fatal("invalid radiance", sum)
		}
	}
	got := vec(sum)
	s.sourceScreen.add(ref, got, rho, weight)
	s.red += float64(weight) * float64(got[0])
	s.truthRed += float64(weight) * float64(ref.RGB[0])
	return got
}

type magnificationView [2][2][2]magnificationScore // cutoff, reference seed, lamp seed
type magnificationOutput [2][2][2]matrix.Vec3

func (v *magnificationView) evaluate(t *testing.T, w *areaWorld, l incident.Source, q []chartref.Query, weights []int, rho []matrix.Vec3, rays int, seed uint64) []magnificationOutput {
	pools := magnificationPools(t, w, l)
	out := make([]magnificationOutput, len(q))
	for a, stream := range []uint64{seed, seed ^ magnificationRepeat} {
		ref, err := chartref.Evaluate(w.faces, []incident.Source{l}, w.rho, q, rays, stream)
		if err != nil {
			t.Fatal(err)
		}
		for i, query := range q {
			var p magnificationProbe
			if l.Radiance != (matrix.Vec3{}) {
				p.local(t, w, l, query, rays, stream, ref[i].RGB)
				p.distant(t, w, l, query, pools)
			} else if ref[i].RGB != (matrix.Vec3{}) {
				t.Fatal("blackout reference")
			}
			for j := range v {
				for k := range pools {
					out[i][j][a][k] = v[j][a][k].add(t, p, j, k, ref[i], rho[i], weights[i])
				}
			}
		}
	}
	return out
}

func (v *magnificationView) report(t *testing.T, label string) [2]bool {
	var reject [2]bool
	for j, den := range magnificationDenom {
		reject[j] = true
		for a, row := range v[j] {
			s := row[0]
			if s.err.truth <= 0 || s.truthRed <= 0 {
				t.Fatal("missing reference", label)
			}
			scale := 100 / s.err.truth
			t.Logf("%s 1/%.0f ref%d n=%d nearLitFacesMean/peak=%.2f/%d inclShadow=%.2f/%d nearMass=%.3f%% nearY=%.3f%% liftOnly=%d refSE=%.3f%%", label, den, a, s.points, float64(s.lit)/float64(s.points), s.peak, float64(s.possible)/float64(s.points), s.peakPossible, s.mass*100/float64(s.pixels), s.near.estimate*scale, s.liftOnly, s.err.noise*scale)
			for k, x := range row {
				miss := x.peak > 256 || x.lost+x.extra > 0 || x.err.absolute*scale > 15 || math.Abs(x.err.estimate*scale-100) > 5
				reject[j] = reject[j] && miss
				t.Logf(" lamp%d Yerr=%.3f%% brightness=%.3f%% red=%.3f%% lost=%d/%d extra=%d rawYerr=%.3f%% rawBrightness=%.3f%% over=%d maxGain=%.5g miss=%t", k, x.err.absolute*scale, x.err.estimate*scale, 100*x.red/x.truthRed, x.lost, x.positive, x.extra, x.raw.absolute*scale, x.raw.estimate*scale, x.over, x.gain, miss)
			}
		}
	}
	return reject
}

func magnificationControls(t *testing.T, dir string) {
	l := incident.Source{Position: matrix.Vec3{-.625, .375, 0}, Radiance: matrix.Vec3One(), Constant: 1, Linear: .05, Quadratic: .45}
	for _, sealed := range []bool{true, false} {
		var score magnificationView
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
			weights := slices.Repeat([]int{1}, len(q))
			rho := slices.Repeat([]matrix.Vec3{matrix.Vec3One()}, len(q))
			out := score.evaluate(t, w, l, q, weights, rho, 16384, 0xc5be3741)
			for i, p := range q {
				if sealed && p.Position[0] >= cut && out[i] != (magnificationOutput{}) {
					t.Fatal("partition leaked", phase, i)
				}
			}
			clear(d)
			var black magnificationView
			for _, p := range black.evaluate(t, w, l, q, weights, rho, 16384, 0xc5be3741) {
				if p != (magnificationOutput{}) {
					t.Fatal("black reflector")
				}
			}
		}
		score.report(t, fmt.Sprintf("sealed=%t", sealed))
	}
	// Isolate the reflector color change as in TestLampBundles.
	w := newReflectorWorld(t, dir)
	delta := *w.areaWorld
	delta.donors = slices.Clone(w.donors)
	for i, name := range w.names {
		if name != "Vermilion" {
			delta.donors[i] = visibleDonor{}
		}
	}
	var hidden magnificationView
	for _, sample := range [][2]int{{110, 4781}, {120, 5043}, {130, 5476}, {140, 7178}, {294, 4276}, {304, 3661}, {314, 3536}, {324, 3422}} {
		tick := sample[0]
		l, _ := visibleLamp("gallery", tick)
		q, weights := w.patch(t, tick, sample[1], l, false)
		rho := make([]matrix.Vec3, len(q))
		for i, p := range q {
			rho[i] = visibleAlbedo(p, w.faces[p.Face], &w.donors[p.Face])
		}
		hidden.evaluate(t, &delta, l, q, weights, rho, 4096, 0xbd651a4+uint64(tick))
	}
	if hidden[0][0][0].pixels != 37373 {
		t.Fatal("hidden coverage")
	}
	hidden.report(t, "hidden")
}

// A miss is research evidence. Fail Go on invalid inputs, reference
// disagreement, leakage, stale or non-finite output and changed returns.
func TestLampMagnification(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" || matrix.FloatBits != 32 {
		t.Skip("set KAIJU_GI_CHART_INPUT and KAIJU_GI_VISIBLE_REF=1")
	}
	magnificationControls(t, dir)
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
	var first []magnificationOutput
	var fails [2]int
	for _, tick := range []int{10, 213, 370, 12, 181, 214, 271, 325, 372} {
		l, power := visibleLamp(scene, tick)
		r.project(t, visibleTourView(scene, tick))
		s, h := *base, *detail
		s.detail = &h
		pairs, weights, _ := r.samples(t, &s)
		q := make([]chartref.Query, len(weights))
		rho := make([]matrix.Vec3, len(q))
		pixels := 0
		for i, n := range weights {
			p := pairs[2*i]
			q[i] = p
			rho[i] = visibleAlbedo(p, f[p.Face], &d[p.Face])
			pixels += n
		}
		if pixels == 0 || pixels != r.measure(tick).hits || tick == 12 && (pixels != 741804 || len(q) != 40) {
			t.Fatal("public probes", tick)
		}
		var v magnificationView
		out := v.evaluate(t, w, l, q, weights, rho, 16384, 0xc5be3741)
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
			for _, p := range out {
				if p != (magnificationOutput{}) {
					t.Fatal("blackout")
				}
			}
			t.Log("blackout exact")
			continue
		}
		for i, miss := range v.report(t, fmt.Sprintf("tick=%d", tick)) {
			if miss {
				fails[i]++
			}
		}
	}
	t.Logf("Nocturne poses missing in all 4 seed pairs: 1/64=%d/6 1/256=%d/6", fails[0], fails[1])
}
