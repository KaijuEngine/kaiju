// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"os"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Repeat only the suspect Nocturne poses. Use the same directions on the
// pixel and its same-face anchor. This reduces variance on smooth surfaces
// without hiding ray pairs which disagree on the donor or its visibility.
const (
	pairedSeeds   = 6
	pairedStrata  = 300
	pairedRays    = 8192
	pairedBatches = 8
)

type pairedWorld struct {
	tree           *tinybvh.BVH
	faces          []incident.Triangle
	donors         []visibleDonor
	normals, lifts []matrix.Vec3
	object         []int
	light          incident.Source
}

func newPairedWorld(t *testing.T, dir string, parts []Placement) *pairedWorld {
	w := &pairedWorld{}
	w.faces, w.donors = visibleDonors(t, dir, "nocturne", parts)
	for i, p := range parts {
		for range len(p.Indices) / 3 {
			w.object = append(w.object, i)
		}
	}
	vertices := make([]matrix.Vec3, 0, len(w.faces)*3)
	for _, f := range w.faces {
		a, b, c := f.P[0], f.P[1], f.P[2]
		n := b.Subtract(a).Cross(c.Subtract(a)).Normal()
		scale := n.Abs().Dot(matrix.Vec3Max(a.Abs(), b.Abs(), c.Abs()))
		w.normals = append(w.normals, n)
		w.lifts = append(w.lifts, n.Scale(max(1e-6, 16*matrix.FloatEpsilon*scale)))
		vertices = append(vertices, f.P[:]...)
	}
	var err error
	w.tree, err = tinybvh.New(vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8, Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// The point-source subset of chartref.bounce. Keep the actual first-hit
// ID even for backfaces and unlit surfaces. Check results against chartref
// at the original world positions every seed and pose.
func (w *pairedWorld) bounce(o, d matrix.Vec3) (matrix.Vec3, int, bool) {
	geom := chartref.Geometry{Tree: w.tree, Faces: w.faces}
	h, ok := geom.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: matrix.FloatMax}, false)
	if !ok {
		return matrix.Vec3{}, -1, false
	}
	i := h.Prim
	object, near := w.object[i], h.T <= .25
	n := w.normals[i]
	if n.Dot(d) >= 0 {
		return matrix.Vec3{}, object, near
	}
	l := w.light
	var p matrix.Vec3
	for k := range p {
		p[k] = matrix.Float(float64(o[k]) + h.T*float64(d[k]))
	}
	delta := l.Position.Subtract(p)
	dist := delta.Length()
	if dist == 0 {
		return matrix.Vec3{}, object, near
	}
	cosine := min(1, n.Dot(delta.Shrink(dist)))
	o = p.Add(w.lifts[i])
	if cosine <= 0 {
		return matrix.Vec3{}, object, near
	}
	if _, blocked := geom.Intersect(tinybvh.Ray{Origin: o, Direction: l.Position.Subtract(o), Limit: 1}, true); blocked {
		return matrix.Vec3{}, object, near
	}
	scale := 1 / max(.0001, l.Constant+l.Linear*dist+l.Quadratic*dist*dist)
	rho := w.donors[i].reflectance(h.U, h.V)
	return l.Radiance.Scale(cosine * scale).Multiply(rho).Scale(1 / math.Pi), object, near
}

type pairedPixel struct {
	a, b, c                                    chartref.Query
	fraction                                   float32
	weight                                     int
	rgb                                        matrix.Vec3
	x, y, pairedSE, unpairedSE, turnover, near float64
	// Variance over individual cosine-weighted directions at one point.
	// Separate this from uncertainty after averaging ray batches.
	originalVar, anchorVar, differenceVar float64
}

func (w *pairedWorld) trace(p *pairedPixel, seed uint64) {
	q := p.a
	n := w.normals[q.Face]
	a, b := q.Position.Add(w.lifts[q.Face]), p.b.Position.Add(w.lifts[q.Face])
	end := p.c.Position.Add(w.lifts[q.Face])
	rho := visibleAlbedo(q, w.faces[q.Face], &w.donors[q.Face])
	luma := func(v matrix.Vec3) float64 {
		return .2126*float64(rho[0])*float64(v[0]) + .7152*float64(rho[1])*float64(v[1]) + .0722*float64(rho[2])*float64(v[2])
	}
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3{0, 1, 0}
	}
	u := axis.Cross(n).Normal()
	v := n.Cross(u)
	key := uint64(q.Face)
	for _, x := range q.Position {
		key = (key ^ math.Float64bits(float64(x))) * 0x9e3779b97f4a7c15
		key ^= key >> 32
	}
	rng := rand.NewPCG(seed, key)
	var mu [3]float64
	var varX, varY, varDelta float64
	const count = pairedRays / pairedBatches
	for batch := range pairedBatches {
		scramble := rng.Uint64()
		jitter := (float64(uint32(scramble)) + .5) / 4294967296
		var sx, sy [3]float64
		for j := range count {
			z := (float64(j) + jitter) / count
			angle := (float64(bits.Reverse32(uint32(j))^uint32(scramble>>32)) + .5) / 4294967296
			s, c := math.Sincos(2 * math.Pi * angle)
			r := math.Sqrt(z)
			d := u.Scale(matrix.Float(r * c)).Add(v.Scale(matrix.Float(r * s))).Add(n.Scale(matrix.Float(math.Sqrt(1 - z))))
			x, i, _ := w.bounce(a, d)
			y, k, near := w.bounce(b, d)
			if p.fraction > 0 {
				z, _, _ := w.bounce(end, d)
				fraction := matrix.Float(p.fraction)
				y = y.Scale(1 - fraction).Add(z.Scale(fraction))
			}
			lx, ly := luma(x), luma(y)
			p.originalVar += lx * lx
			p.anchorVar += ly * ly
			p.differenceVar += (lx - ly) * (lx - ly)
			if i != k {
				p.turnover += 1. / pairedRays
			}
			if near {
				p.near += 1. / pairedRays
			}
			for h := range 3 {
				sx[h] += float64(x[h])
				sy[h] += float64(y[h])
			}
		}
		var x, y float64
		div := float64(batch + 1)
		for h, lum := range [3]float64{.2126, .7152, .0722} {
			mu[h] += (sx[h]/count - mu[h]) / div
			f := float64(rho[h]) * lum / count
			x += f * sx[h]
			y += f * sy[h]
		}
		dx, dy := x-p.x, y-p.y
		p.x += dx / div
		p.y += dy / div
		varX += dx * (x - p.x)
		varY += dy * (y - p.y)
		varDelta += (dx - dy) * ((x - y) - (p.x - p.y))
	}
	p.rgb = matrix.NewVec3(mu[0], mu[1], mu[2])
	p.originalVar = max(0, p.originalVar/pairedRays-p.x*p.x)
	p.anchorVar = max(0, p.anchorVar/pairedRays-p.y*p.y)
	p.differenceVar = max(0, p.differenceVar/pairedRays-(p.x-p.y)*(p.x-p.y))
	const denom = pairedBatches * (pairedBatches - 1)
	p.pairedSE = math.Sqrt(max(0, varDelta/denom))
	p.unpairedSE = math.Sqrt(max(0, (varX+varY)/denom))
}

type pairedMetric struct {
	hits, truth, error float64
}

func (m *pairedMetric) add(p pairedPixel) {
	m.hits += float64(p.weight)
	m.truth += float64(p.weight) * p.x
	m.error += float64(p.weight) * math.Abs(p.x-p.y)
}

func pairedInterval(values [pairedSeeds]float64) (mean, halfWidth float64) {
	// An approximate 95% interval across the six independent pixel/ray
	// replicates. It excludes material, geometry and absolute-value bias.
	var m2 float64
	for i, x := range values {
		d := x - mean
		mean += d / float64(i+1)
		m2 += d * (x - mean)
	}
	return mean, 2.571 * math.Sqrt(m2/(pairedSeeds*(pairedSeeds-1)))
}

type pairedReport struct {
	all, far, changed, near               pairedMetric
	objects                               [14]pairedMetric
	abs, energy                           [pairedSeeds]float64
	paired, unpaired, turnover            float64
	originalVar, anchorVar, differenceVar float64
}

func (a *pairedReport) add(w *pairedWorld, p pairedPixel) {
	a.all.add(p)
	a.objects[w.object[p.a.Face]].add(p)
	if p.a.Position.Subtract(p.b.Position).Length() > .10 {
		a.far.add(p)
	}
	if p.turnover > .10 {
		a.changed.add(p)
	}
	if p.near > .125 {
		a.near.add(p)
	}
	a.turnover += p.turnover * float64(p.weight)
	a.paired += p.pairedSE * float64(p.weight)
	a.unpaired += p.unpairedSE * float64(p.weight)
	a.originalVar += p.originalVar * float64(p.weight)
	a.anchorVar += p.anchorVar * float64(p.weight)
	a.differenceVar += p.differenceVar * float64(p.weight)
}

func TestVisiblePaired(t *testing.T) {
	checkVisiblePaired(t, false, []int{12, 372, 121, 214})
}

// A positive with a very small opening must survive the same change of
// intersection convention that removes spurious light at sealed contacts.
// Compare the independently sampled paired paths at their original count.
func TestPairedOpeningReference(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("set KAIJU_GI_CHART_INPUT and KAIJU_GI_VISIBLE_REF=1")
	}
	parts := visibleParts(t, dir, "nocturne")
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	w := newPairedWorld(t, dir, parts)
	w.light, _ = visibleLamp("nocturne", 181)
	r := newVisibleRaster(t, parts, l)
	r.project(t, visibleTourView("nocturne", 181))
	const x, y = 778, 679
	at := y*visibleWidth + x
	if r.owner[at] != 12042 {
		t.Fatal("public witness changed", r.owner[at])
	}
	p := r.view.origin.Add(r.view.ray(x, y).Scale(r.depth[at]))
	q := chartref.Query{Face: int(r.owner[at] - 1), Position: matrix.NewVec3(p[0], p[1], p[2])}
	sample := func(i int, u, v matrix.Float) matrix.Vec3 { return w.donors[i].reflectance(u, v) }
	for _, count := range []int{pairedRays, 65536} {
		const seed = 0xc5be3741
		ref, err := chartref.Evaluate(w.faces, []incident.Source{w.light}, sample, []chartref.Query{q}, count, seed)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("181 (%d,%d) face=%d rays=%d ref=%g SE=%g", x, y, q.Face, count, [3]matrix.Float(ref[0].RGB), [3]matrix.Float(ref[0].StdErr))
		if count == pairedRays {
			pair := pairedPixel{a: q, b: q}
			w.trace(&pair, seed)
			if pair.rgb != ref[0].RGB || pair.x != pair.y {
				t.Fatal("paired mismatch", pair.rgb, ref[0].RGB)
			}
		} else if ref[0].RGB == (matrix.Vec3{}) {
			t.Fatal("small opening lost")
		}
	}
}

func TestVisibleRampPaired(t *testing.T) {
	// All original coarse failures, including the three returns.
	checkVisiblePaired(t, true, []int{10, 11, 12, 121, 123, 181, 213, 214, 370, 371, 372})
}

func TestVisibleRampMisses(t *testing.T) {
	// The three additional misses in TestVisibleRampError.
	checkVisiblePaired(t, true, []int{31, 211, 271})
}

func checkVisiblePaired(t *testing.T, ramp bool, ticks []int) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("set KAIJU_GI_CHART_INPUT and KAIJU_GI_VISIBLE_REF=1")
	}
	const name = "nocturne"
	parts := visibleParts(t, dir, name)
	w := newPairedWorld(t, dir, parts)
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, parts, l)
	base, detail := newVisibleSupport(t, parts, l), newVisibleDetail(t, parts, l)
	sample := func(i int, u, v matrix.Float) matrix.Vec3 { return w.donors[i].reflectance(u, v) }
	strata := pairedStrata
	if ramp {
		// Three positions cost at most 58,982,400 rays per pose
		// with 200 strata, 6 seeds, 8,192 directions and shadow checks.
		strata = 200
	}
	var first [3]pairedReport
	for _, tick := range ticks {
		w.light, _ = visibleLamp(name, tick)
		r.project(t, visibleTourView(name, tick))
		var hits []int
		for j, h := range r.owner {
			if h != 0 {
				hits = append(hits, j)
			}
		}
		if len(hits) < strata {
			t.Fatal("too few hits", tick, len(hits))
		}
		var report pairedReport
		for rep := range pairedSeeds {
			seed := uint64(0x19552de) + uint64(rep)
			rng := rand.New(rand.NewPCG(0x5671f, seed))
			s, d := *base, *detail
			s.detail = &d
			if ramp {
				s.ramp = &visibleRamp{}
			}
			pixels := make([]pairedPixel, strata)
			var check []chartref.Query
			for i := range pixels {
				lo, hi := i*len(hits)/strata, (i+1)*len(hits)/strata
				p := &pixels[i]
				p.a, p.b, p.c, p.fraction = r.visibleSamples(t, &s, hits[lo+rng.IntN(hi-lo)])
				p.weight = hi - lo
				if i%30 == 0 {
					check = append(check, p.a)
				}
			}
			refs, err := chartref.Evaluate(w.faces, []incident.Source{w.light}, sample, check, pairedRays, seed)
			if err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			for worker := range 2 {
				wg.Go(func() {
					for i := worker; i < len(pixels); i += 2 {
						w.trace(&pixels[i], seed)
					}
				})
			}
			wg.Wait()
			var m pairedMetric
			var estimate float64
			for i, p := range pixels {
				if i%30 == 0 && p.rgb != refs[i/30].RGB {
					t.Fatal("reference mismatch", tick, rep, i, p.rgb, refs[i/30].RGB)
				}
				report.add(w, p)
				m.add(p)
				estimate += float64(p.weight) * p.y
			}
			if m.truth <= 0 || int(m.hits) != len(hits) {
				t.Fatal("invalid reference coverage")
			}
			report.abs[rep], report.energy[rep] = 100*m.error/m.truth, 100*estimate/m.truth
		}
		if tick <= 12 {
			first[tick-10] = report
		}
		if tick >= 370 && report != first[tick-370] {
			t.Fatal("changed return")
		}
		e, de := pairedInterval(report.abs)
		b, db := pairedInterval(report.energy)
		m := report.all
		if ramp {
			t.Logf("tick %d foreground %d mean %.9g, absolute %.3f +/- %.3f%% brightness %.3f +/- %.3f%% weighted paired SE %.3f%%. Confirmed rejection %v", tick, len(hits), m.truth/m.hits, e, de, b, db, 100*report.paired/m.truth, e-de > 15 || b+db < 95 || b-db > 105)
			continue
		}
		t.Logf("tick %d foreground-weighted first-hit luminance variance original %.8g anchor %.8g paired difference %.8g", tick, report.originalVar/m.hits, report.anchorVar/m.hits, report.differenceVar/m.hits)
		t.Logf("tick %d foreground %d/921600 mean %.9g, absolute %.3f +/- %.3f%% brightness %.3f +/- %.3f%%. Weighted SE paired %.3f%% unpaired %.3f%%, first-hit placement changed %.3f%%. Seed errors %.3f brightness %.3f", tick, len(hits), m.truth/m.hits, e, de, b, db, 100*report.paired/m.truth, 100*report.unpaired/m.truth, 100*report.turnover/m.hits, report.abs, report.energy)
		printMetric := func(label string, m1 pairedMetric) {
			t.Logf("%s: %.2f%% area %.2f%% light %.2f%% error", label, 100*m1.hits/m.hits, 100*m1.truth/m.truth, 100*m1.error/m.error)
		}
		printMetric("radius >10cm", report.far)
		printMetric(">10% first-hit changes", report.changed)
		printMetric(">12.5% hits within 25cm of anchor", report.near)
		names := []string{"Gallery", "Marble", "Plinth1", "Opal", "Plinth2", "Ruby", "Plinth3", "Key", "Palm1", "Palm2", "Sentry", "Bullion", "Velvet1", "Velvet2"}
		for i, object := range report.objects {
			if object.error > m.error*.05 {
				printMetric(names[i], object)
			}
		}
	}
}
