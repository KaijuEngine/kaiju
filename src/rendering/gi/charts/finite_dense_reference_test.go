//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"os"
	"sync"
	"testing"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
)

// Each direction is paired with the same direction from one of the four
// points in a bilinear tap. Draw the point from the exact mixture, never
// selecting by brightness, lamp position or visibility. The separate
// random stream leaves chartref's eight scrambles unchanged. This grants
// fresh random rays for each pixel, an estimate of the spatial ceiling,
// without assuming the production pilot can afford the same angular work.
type finitePair struct {
	pairedPixel
	origins     [16]matrix.Vec3
	cdf         [16]float64
	count       int
	pilot       matrix.Vec3
	pilotY      float64
	xSE         float64
	unsupported bool
	radius      matrix.Float
	region      bool
}

func (p *finitePair) traceMixture(w *pairedWorld, seed uint64) {
	q := p.a
	n, o := w.normals[q.Face], q.Position.Add(w.lifts[q.Face])
	rho := visibleAlbedo(q, w.faces[q.Face], &w.donors[q.Face])
	lum := func(x matrix.Vec3) float64 {
		return .2126*float64(rho[0])*float64(x[0]) + .7152*float64(rho[1])*float64(x[1]) + .0722*float64(rho[2])*float64(x[2])
	}
	p.pilotY = lum(p.pilot)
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
	site := rand.NewPCG(seed^0xabc41e71, key)
	var mean [3]float64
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
			x, id, near := w.bounce(o, d)
			a := float64(site.Uint64()>>11) * 0x1p-53
			at := 0
			for at < p.count && a >= p.cdf[at] {
				at++
			}
			var y matrix.Vec3
			selected := -1
			if at < p.count {
				y, selected, _ = w.bounce(p.origins[at], d)
			}
			if id != selected {
				p.turnover += 1. / pairedRays
			}
			if near {
				p.near += 1. / pairedRays
			}
			for k := range 3 {
				sx[k] += float64(x[k])
				sy[k] += float64(y[k])
			}
		}
		div := float64(batch + 1)
		var x, y float64
		for k, l := range [3]float64{.2126, .7152, .0722} {
			mean[k] += (sx[k]/count - mean[k]) / div
			f := l * float64(rho[k]) / count
			x += sx[k] * f
			y += sy[k] * f
		}
		dx, dy := x-p.x, y-p.y
		p.x += dx / div
		p.y += dy / div
		varX += dx * (x - p.x)
		varY += dy * (y - p.y)
		varDelta += (dx - dy) * ((x - y) - (p.x - p.y))
	}
	p.rgb = matrix.NewVec3(mean[0], mean[1], mean[2])
	const denom = pairedBatches * (pairedBatches - 1)
	p.xSE = math.Sqrt(max(0, varX/denom))
	p.pairedSE = math.Sqrt(max(0, varDelta/denom))
	p.unpairedSE = math.Sqrt(max(0, (varX+varY)/denom))
}

type finiteDenseFixture struct {
	c      *compactFixture
	w      *pairedWorld
	raster *visibleRaster
	a      PieceAtlas
	geo    []contactFace
	slots  []int
}

func (f *finiteDenseFixture) sample(t *testing.T, at, width int, p *finitePair) {
	r := f.raster
	x := r.view.origin.Add(r.view.ray(at%visibleWidth, at/visibleWidth).Scale(r.depth[at]))
	p.a = chartref.Query{Face: int(r.owner[at] - 1), Position: matrix.NewVec3(x[0], x[1], x[2])}
	p.weight = width
	q := p.a
	q.Face = f.c.toPlayer[q.Face]
	p.region = f.a.Regions.Roots[q.Face] != cacheUnknown && f.a.Regions.Roots[q.Face]&cacheBranch != 0
	var mass float64
	pieceTransferTaps(&f.a, q, func(texel int, weight matrix.Float) {
		if weight <= 0 || f.slots[texel] == 0 {
			return
		}
		row := f.slots[texel] - 1
		qs, err := f.a.packetSamples(f.geo, row)
		if err != nil {
			t.Fatal(row, err)
		}
		rgb, _, _ := f.c.hitPilot(qs, f.w.light, 192)
		p.pilot.AddAssign(rgb.Scale(weight))
		for _, sample := range qs {
			if int(sample.Face) != q.Face {
				t.Fatal("tap escaped its receiving face")
			}
			point, n, lift := f.c.exchange.data(sample)
			if n != f.w.normals[p.a.Face] {
				t.Fatal("face normal changed")
			}
			mass += .25 * float64(weight)
			p.origins[p.count], p.cdf[p.count] = point.Add(lift), mass
			p.count++
			p.radius = max(p.radius, point.Subtract(p.a.Position).Length())
		}
	})
	p.unsupported = math.Abs(mass-1) > 1e-6
	if p.count != 0 && !p.unsupported {
		p.cdf[p.count-1] = 1
	}
}

type finiteDenseMetric struct{ pixels, truth, err, bias float64 }

func (m *finiteDenseMetric) add(p *finitePair) {
	z := float64(p.weight)
	m.pixels += z
	m.truth += z * p.x
	m.err += z * math.Abs(p.y-p.x)
	m.bias += z * (p.y - p.x)
}

func (f *finiteDenseFixture) view(t *testing.T, tick int) {
	r, w := f.raster, f.w
	w.light, _ = visibleLamp("nocturne", tick)
	r.project(t, visibleTourView("nocturne", tick))
	var hits []int
	for i, h := range r.owner {
		if h != 0 {
			hits = append(hits, i)
		}
	}
	if len(hits) < pairedStrata {
		t.Fatal("insufficient hits", tick)
	}
	var all, near, changed, split, wide finiteDenseMetric
	var object [14]finiteDenseMetric
	var errY, energy, pilotErr, pilotEnergy [pairedSeeds]float64
	var positive, lost, pilotLost, missing int
	var paired, unpaired, rmsX, rmsDiff float64
	var peak float64
	var worst finitePair
	for rep := range pairedSeeds {
		seed := uint64(0x19552de) + uint64(rep)
		rng := rand.New(rand.NewPCG(0x5671f, seed))
		pixels := make([]finitePair, pairedStrata)
		var check []chartref.Query
		for i := range pixels {
			lo, hi := i*len(hits)/pairedStrata, (i+1)*len(hits)/pairedStrata
			f.sample(t, hits[lo+rng.IntN(hi-lo)], hi-lo, &pixels[i])
			if i%30 == 0 {
				check = append(check, pixels[i].a)
			}
		}
		ref, err := chartref.Evaluate(w.faces, []incident.Source{w.light}, func(i int, u, v matrix.Float) matrix.Vec3 { return w.donors[i].reflectance(u, v) }, check, pairedRays, seed)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for k := range 8 {
			wg.Go(func() {
				for i := k; i < len(pixels); i += 8 {
					pixels[i].traceMixture(w, seed)
				}
			})
		}
		wg.Wait()
		var m finiteDenseMetric
		var pd, pe, x2, d2 float64
		for i, p := range pixels {
			if i%30 == 0 && p.rgb != ref[i/30].RGB {
				t.Fatal("chartref mismatch", tick, rep, i, p.rgb, ref[i/30].RGB)
			}
			if p.unsupported {
				missing++
				face := f.c.toPlayer[p.a.Face]
				r := f.a.Regions.Roots[face]
				leaf := f.a.owner(uint32(face), p.a.Position, nil)
				t.Logf("missing tick=%d rep=%d stratum=%d sourceFace=%d playerFace=%d point=%v root=%08x leaf=%08x endpoints=%d", tick, rep, i, p.a.Face, face, p.a.Position, r, leaf, p.count)
			}
			if p.x > 0 {
				positive++
				if p.y == 0 {
					if lost < 3 {
						t.Logf("lost tick=%d rep=%d stratum=%d face=%d x=%g xSE=%g near=%.3f support=%d", tick, rep, i, p.a.Face, p.x, p.xSE, p.near, p.count)
					}
					lost++
				}
				if p.pilotY == 0 {
					pilotLost++
				}
			}
			z := float64(p.weight)
			all.add(&p)
			m.add(&p)
			object[w.object[p.a.Face]].add(&p)
			if p.near > .125 {
				near.add(&p)
			}
			if p.turnover > .10 {
				changed.add(&p)
			}
			if p.region {
				split.add(&p)
			}
			if p.radius > .1 {
				wide.add(&p)
			}
			paired += z * p.pairedSE
			unpaired += z * p.unpairedSE
			x2 += z * z * p.xSE * p.xSE
			d2 += z * z * p.pairedSE * p.pairedSE
			pd += z * p.pilotY
			pe += z * math.Abs(p.x-p.pilotY)
			if d := math.Abs(p.x - p.y); d > peak {
				peak = d
				worst = p
			}
		}
		if m.truth <= 0 || int(m.pixels) != len(hits) {
			t.Fatal("bad weights", tick)
		}
		errY[rep] = 100 * m.err / m.truth
		energy[rep] = 100 * (1 + m.bias/m.truth)
		pilotErr[rep] = 100 * pe / m.truth
		pilotEnergy[rep] = 100 * pd / m.truth
		rmsX += x2
		rmsDiff += d2
	}
	e, de := pairedInterval(errY)
	b, db := pairedInterval(energy)
	pe, dpe := pairedInterval(pilotErr)
	pb, dpb := pairedInterval(pilotEnergy)
	t.Logf("tick=%d pixels=%d referenceY=%.9g NMAE=%.3f±%.3f%% brightness=%.3f±%.3f%% paired/independent meanSE=%.3f/%.3f%% RMS aggregate reference/difference SE=%.3f/%.3f%% lost=%d/%d missing=%d seedErr=%.3f seedBrightness=%.3f", tick, len(hits), all.truth/all.pixels, e, de, b, db, 100*paired/all.truth, 100*unpaired/all.truth, 100*math.Sqrt(rmsX)/all.truth, 100*math.Sqrt(rmsDiff)/all.truth, lost, positive, missing, errY, energy)
	t.Logf("pilot tick=%d NMAE=%.3f±%.3f%% brightness=%.3f±%.3f%% lost=%d/%d worst accurate face=%d object=%d truth=%.7g got=%.7g pairedSE=%.4g max span=%.4g near=%.3g", tick, pe, dpe, pb, dpb, pilotLost, positive, worst.a.Face, w.object[worst.a.Face], worst.x, worst.y, worst.pairedSE, worst.radius, worst.near)
	report := func(label string, m finiteDenseMetric) {
		t.Logf("tick=%d %s area=%.2f%% energy=%.2f%% errorShare=%.2f%% biasPP=%+.3f", tick, label, 100*m.pixels/all.pixels, 100*m.truth/all.truth, 100*m.err/all.err, 100*m.bias/all.truth)
	}
	report(">12.5% first hits within 25cm", near)
	report(">10% object turnover", changed)
	report("contact-split", split)
	report("support extends >10cm", wide)
	names := [14]string{"Gallery", "Marble", "Plinth1", "Opal", "Plinth2", "Ruby", "Plinth3", "Key", "Palm1", "Palm2", "Sentry", "Bullion", "Velvet1", "Velvet2"}
	for i, m := range object {
		if m.err > .1*all.err {
			report(names[i], m)
		}
	}
	if missing != 0 || lost != 0 || e-de > 15 || b+db < 95 || b-db > 105 {
		t.Error("dense finite screen miss", tick)
	}
}

func TestFiniteDenseFlight(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("requires public Nocturne inputs and opt-in dense reference")
	}
	start := time.Now()
	f := finiteDenseFixture{c: newCompactFixture(t, dir, path)}
	var err error
	f.a, err = BuildFinitePieceAtlas(f.c.parts, f.c.layout)
	if err != nil || len(f.a.Taps) != 261988 {
		t.Fatal("unexpected finite atlas", len(f.a.Taps), err)
	}
	f.geo, err = contactGeometry(f.c.parts, f.c.layout)
	if err != nil {
		t.Fatal(err)
	}
	f.slots = make([]int, f.a.Width*f.a.Height)
	for i, at := range f.a.Taps {
		f.slots[at] = i + 1
	}
	parts := visibleParts(t, dir, "nocturne")
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	f.raster = newVisibleRaster(t, parts, l)
	f.w = newPairedWorld(t, dir, parts)
	// Three repeated sparse failures are bit-identical lamp/camera returns.
	for _, tick := range []int{10, 11, 12} {
		l1, _ := visibleLamp("nocturne", tick)
		l2, _ := visibleLamp("nocturne", tick+360)
		if visibleTourView("nocturne", tick) != visibleTourView("nocturne", tick+360) || l1 != l2 {
			t.Fatal("changed return")
		}
	}
	// All nine distinct accurate misses first, then every other unique
	// lit pose (including failures specific to the 192-direction pilot).
	ticks := []int{12, 123, 214, 271, 10, 11, 31, 91, 211, 151, 181, 213, 241, 361, 61, 121, 124, 301, 303, 304, 324, 362}
	t.Logf("Finite 261988 rows, %d foreground strata × %d rays × %d independent seeds; %d chartref checks per view; repeats 370–372 identical inputs to 10–12", pairedStrata, pairedRays, pairedSeeds, pairedSeeds*pairedStrata/30)
	for i, tick := range ticks {
		if i >= 4 && time.Since(start) > 320*time.Second {
			t.Logf("out of time, untested=%v", ticks[i:])
			break
		}
		f.view(t, tick)
		t.Logf("completed=%d elapsed=%s", i+1, time.Since(start))
	}
}
