//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Gallery only. The allocation never sees material or light data. Compare
// exact panel weights, unlimited runs, and a fixed number of same-face runs.
// For the latter, redistribute mass within a primitive only. An optimistic
// upper bound for retaining unchanged positive weights allows arbitrary
// grouping of 64 members inside each connected run of visible panels.
type galleryRuns struct {
	rows, overflow, required, maxRequired, maxFaces int
	mass, upper                                     float64
}

type galleryPrimitive struct {
	start, end, slots, count int
	mass                     float64
}

func (s *galleryRuns) approximate(e *panelExchange, w []float64, light []matrix.Vec3) [3]matrix.Vec3 {
	const limit = 96
	var groups []galleryPrimitive
	var relaxed []float64
	var v [3]contactPoint
	emit := func(arm, start, end int, mass float64) {
		if start >= end || end-start > 64 {
			panic("invalid range")
		}
		var sum contactPoint
		for i := start; i < end; i++ {
			if w[i] <= 0 || e.basis[i].Face != e.basis[start].Face {
				panic("unproven member")
			}
			sum = sum.Add(cacheWorld(light[i]))
		}
		_, exponent := math.Frexp(mass)
		step := math.Ldexp(1, max(-30, exponent-1)-7)
		v[arm] = v[arm].Add(sum.Scale(math.Floor(mass/step) * step / float64(end-start)))
	}
	for i := 0; i < len(w); {
		g := galleryPrimitive{start: i, slots: 1}
		for i < len(w) && e.basis[i].Face == e.basis[g.start].Face {
			if w[i] == 0 {
				i++
				continue
			}
			a := i
			for i < len(w) && w[i] > 0 && e.basis[i].Face == e.basis[g.start].Face {
				v[0] = v[0].Add(cacheWorld(light[i]).Scale(w[i]))
				g.mass += w[i]
				g.count++
				i++
			}
			sorted := slices.Clone(w[a:i])
			slices.Sort(sorted)
			slices.Reverse(sorted)
			for j := a; j < i; j += 64 {
				var mass, upper float64
				for k := j; k < min(i, j+64); k++ {
					mass += w[k]
					upper += sorted[k-a]
				}
				emit(1, j, min(i, j+64), mass)
				relaxed = append(relaxed, upper)
			}
		}
		if g.mass > 0 {
			g.end = i
			groups = append(groups, g)
			s.mass += g.mass
		}
	}
	s.rows++
	s.maxFaces = max(s.maxFaces, len(groups))
	s.required += len(relaxed)
	s.maxRequired = max(s.maxRequired, len(relaxed))
	if len(relaxed) > limit {
		s.overflow++
	}
	slices.Sort(relaxed)
	for _, x := range relaxed[max(0, len(relaxed)-limit):] {
		s.upper += x
	}
	if len(groups) > limit {
		panic("primitive budget exceeded")
	}
	for used := len(groups); used < limit; used++ {
		best, score := -1, 0.
		for i, g := range groups {
			if g.slots >= g.count {
				continue
			}
			if value := g.mass * g.mass / float64(g.slots*(g.slots+1)); value > score {
				best, score = i, value
			}
		}
		if best < 0 {
			break
		}
		groups[best].slots++
	}
	for _, g := range groups {
		step := g.mass / float64(g.slots)
		var total float64
		j := g.start
		for slot := 0; slot < g.slots; slot++ {
			target := step * (float64(slot) + .5)
			for j < g.end && total+w[j] < target {
				total += w[j]
				j++
			}
			a, b := j, j+1
			// Keep the contiguous subrange nearest the mass midpoint.
			lo, hi := total, total+w[j]
			for b-a < 64 {
				left := a > g.start && w[a-1] > 0 && lo >= target-step*.5
				right := b < g.end && w[b] > 0 && hi <= target+step*.5
				if !left && !right {
					break
				}
				if left && (!right || target-lo < hi-target) {
					a--
					lo -= w[a]
				} else {
					hi += w[b]
					b++
				}
			}
			emit(2, a, b, step)
		}
	}
	var out [3]matrix.Vec3
	for j, rgb := range v {
		out[j] = matrix.NewVec3(rgb[0], rgb[1], rgb[2])
	}
	return out
}

func TestGalleryRunsChallenge(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires Gallery chart exports")
	}
	t.Setenv("KAIJU_GI_SPATIAL_PIECES", "1")
	t.Setenv("KAIJU_GI_FOOTPRINT", "four")
	t.Setenv("KAIJU_GI_RULED", "")
	parts := visibleParts(t, dir, "gallery")
	faces, donors := visibleDonors(t, dir, "gallery", parts)
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	b := newPieceField(t, parts, l)
	e := &panelExchange{faces: faces}
	e.basis, _, err = visitPieceDonors(parts, l, 16384, true, func(p exteriorPolygon) { e.poly = append(e.poly, slices.Clone(p)) })
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range e.basis {
		p, n, _ := e.data(q)
		e.positions = append(e.positions, p)
		e.normals = append(e.normals, n)
	}
	t.Logf("donors %d", len(e.basis))
	world := newReflectorWorld(t, dir)
	e.tree = world.tree
	if os.Getenv("KAIJU_GI_RUN_CENSUS") == "1" {
		galleryRunCensus(t, parts, l, e)
		return
	}
	mat := firstMaterials(donors)
	base, err := firsthit.NewPieceTransfer(faces, mat, e.basis[:1], e.basis)
	if err != nil {
		t.Fatal(err)
	}
	e.field, err = base.AttributionDonors(e.basis, mat)
	if err != nil {
		t.Fatal(err)
	}
	var stats [3]reflectorStats
	var census galleryRuns
	saved := map[[4]chartref.Query][]float64{}
	score := func(tick int, q []chartref.Query, weights []int, hidden bool) {
		lamp, _ := visibleLamp("gallery", tick)
		var black []visibleDonor
		rays, seed, rho := 16384, uint64(0xc5be3741), world.rho
		if hidden {
			black = world.black
			rays, seed, rho = 4096, 0xbd651a4+uint64(tick), world.delta
		}
		ref, err := chartref.Evaluate(faces, []incident.Source{lamp}, rho, q, rays, seed)
		if err != nil {
			t.Fatal(err)
		}
		light := e.signals(t, lamp, black)
		batch := b.samples(q)
		values := map[[4]chartref.Query][3]matrix.Vec3{}
		var current [3]reflectorStats
		for i, row := range batch.rows {
			var result [3]matrix.Vec3
			for j := 0; j < len(row); j += 4 {
				var key [4]chartref.Query
				for k := range key {
					key[k] = batch.points[row[j+k].id]
				}
				val, ok := values[key]
				if !ok {
					w := saved[key]
					if w == nil {
						w = make([]float64, len(e.basis))
						galleryRunFactors(e, transferBarycentrics(faces, key[:]), w, make([]float64, len(w)))
						if hidden {
							saved[key] = w
						}
					}
					val = census.approximate(e, w, light)
					values[key] = val
				}
				for k := range val {
					result[k] = result[k].Add(val[k].Scale(row[j].weight * 4))
				}
			}
			for j, v := range result {
				albedo := visibleAlbedo(q[i], faces[q[i].Face], &donors[q[i].Face])
				current[j].add(ref[i], v, albedo, weights[i], 0, 0)
				stats[j].add(ref[i], v, albedo, weights[i], 0, 0)
			}
		}
		for j, v := range current {
			t.Logf("tick=%d arm=%d Y NMAE=%.3f brightness=%.3f red=%.3f lost=%d/%d", tick, j, 100*v.err.absolute/v.err.truth, 100*v.err.estimate/v.err.truth, 100*v.got/v.ref, v.lost, v.positive)
		}
	}
	report := func() {
		t.Logf("row-visits %d full-support terms mean %.2f max %d over96 %d maxFaces %d retained mass ceiling %.3f%%", census.rows, float64(census.required)/float64(census.rows), census.maxRequired, census.overflow, census.maxFaces, 100*census.upper/census.mass)
		census = galleryRuns{}
		stats = [3]reflectorStats{}
	}
	r := newVisibleRaster(t, parts, l)
	s := newVisibleSupport(t, parts, l)
	s.detail = newVisibleDetail(t, parts, l)
	r.project(t, visibleTourView("gallery", 12))
	pairs, weights, _ := r.samples(t, s)
	probes := make([]chartref.Query, len(weights))
	for i := range probes {
		probes[i] = pairs[2*i]
	}
	score(12, probes, weights, false)
	report()
	for _, x := range [][2]int{{110, 4781}, {120, 5043}, {130, 5476}, {140, 7178}, {294, 4276}, {304, 3661}, {314, 3536}, {324, 3422}} {
		lamp, _ := visibleLamp("gallery", x[0])
		q, w := world.patch(t, x[0], x[1], lamp, false)
		score(x[0], q, w, true)
	}
	for j, v := range stats {
		t.Logf("hidden arm=%d Y NMAE=%.3f brightness=%.3f red=%.3f lost=%d/%d", j, 100*v.err.absolute/v.err.truth, 100*v.err.estimate/v.err.truth, 100*v.got/v.ref, v.lost, v.positive)
	}
	report()
}

func galleryRunFactors(e *panelExchange, qs []firsthit.Query, w, scratch []float64) (rawPeak float64) {
	clear(w)
	for _, x := range qs {
		p, n, lift := e.data(x)
		o := p.Add(lift)
		clear(scratch)
		var total float64
		for k, donor := range e.basis {
			d := e.positions[k].Subtract(o)
			if x.Face == donor.Face || n.Dot(d) <= 0 || e.normals[k].Dot(d) >= 0 {
				continue
			}
			hit, ok := e.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 1.0001})
			if !ok || hit.Prim != donor.Face {
				continue
			}
			scratch[k] = panelFactor(e.poly[k], cacheWorld(o), cacheWorld(n))
			total += scratch[k]
		}
		rawPeak = max(rawPeak, total)
		for k, mass := range scratch {
			w[k] += mass * .25 / max(1, total)
		}
	}
	return
}

func galleryRunCensus(t *testing.T, parts []Placement, l Layout, e *panelExchange) {
	a, err := BuildExposedPieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	n := 1024
	if os.Getenv("KAIJU_GI_RUN_FULL") == "1" {
		n = len(a.Queries)
	}
	counts := make([]int, n)
	w, tmp := make([]float64, len(e.basis)), make([]float64, len(e.basis))
	var terms, empty, over96, unlimited, gapBytes, zeroMass, rawOver int
	var maxRaw, maxGain float64
	var hist [5]int
	var hot [1 << 12]int
	var escapeBytes int
	var poses [len(visibleTourSparse)]frustumPose
	var visits [3][len(visibleTourSparse)]int
	var groups [3]int
	groups[0] = len(geo)
	for _, r := range a.Rects {
		if r.W == 0 {
			continue
		}
		groups[1]++
		groups[2] += ((r.W + 3) / 4) * ((r.H + 3) / 4)
	}
	for i, tick := range visibleTourSparse {
		_, view, proj := visibleCamera("gallery", tick)
		poses[i] = frustumPose{visibleTourView("gallery", tick).origin, view, proj}
	}
	for k := range counts {
		id := (2*k + 1) * len(a.Queries) / (2 * n)
		qs, err := a.packetSamples(geo, id)
		if err != nil {
			t.Fatal(err)
		}
		peak := galleryRunFactors(e, qs[:], w, tmp)
		maxRaw = max(maxRaw, peak)
		if peak > 1 {
			rawOver++
		}
		var gain float64
		last := 0
		for i := 0; i < len(w); {
			if w[i] == 0 {
				i++
				continue
			}
			unlimited++
			for face := e.basis[i].Face; i < len(w) && w[i] > 0 && e.basis[i].Face == face; {
				a := i
				var mass float64
				for i < len(w) && w[i] > 0 && e.basis[i].Face == face && i < a+64 {
					mass += w[i]
					i++
				}
				_, ex := math.Frexp(mass)
				step := math.Ldexp(1, max(-30, ex-1)-7)
				rounded := math.Floor(mass/step) * step
				if rounded == 0 {
					zeroMass++
				}
				gain += rounded
				gap, length := a-last, i-a
				last = i
				// Gap code 63 escapes. Extra byte 0..192 is gap-63.
				// Extra byte 193..255 stores the high byte plus 192,
				// followed by the low byte of a gap in 256..16383.
				if gap < 63 {
					hot[gap*64+length-1]++
					gapBytes += 3
				} else if gap < 256 {
					gapBytes += 4
				} else {
					gapBytes += 5
				}
				// 4-bit code after 12-bit mass. Ten frequent (gap,length)
				// pairs, four groups of 256, 16-bit and 24-bit escapes.
				if gap < 16 {
					escapeBytes += 3
				} else if gap < 1024 {
					escapeBytes += 4
				} else {
					escapeBytes += 5
				}
				switch {
				case length == 1:
					hist[0]++
				case length <= 4:
					hist[1]++
				case length <= 16:
					hist[2]++
				case length < 64:
					hist[3]++
				default:
					hist[4]++
				}
				counts[k]++
				terms++
			}
		}
		if counts[k] == 0 {
			empty++
		}
		if counts[k] > 96 {
			over96++
		}
		maxGain = max(maxGain, gain)
		if gain > 1 {
			t.Fatal("excess gain", id, gain)
		}
		if counts[k] > 0 {
			f := a.Queries[id].Face
			frame, err := makeCacheFrame(a.Axes[f], geo[f])
			if err != nil {
				t.Fatal(err)
			}
			p := frame.triangle
			pos, _, _ := e.data(a.Queries[id])
			key := a.owner(f, pos, &p)
			r := a.Rects[key]
			x, y := (int(a.Taps[id])%a.Width-r.X)&^3, (int(a.Taps[id])/a.Width-r.Y)&^3
			h := p
			if x > 0 {
				h = h.clip(cacheLine{1, 0, -float32(r.U + x - 1)}, false)
			}
			if x+4 < r.W {
				h = h.clip(cacheLine{1, 0, -float32(r.U + x + 4)}, true)
			}
			if y > 0 {
				h = h.clip(cacheLine{0, 1, -float32(r.V + y - 1)}, false)
			}
			if y+4 < r.H {
				h = h.clip(cacheLine{0, 1, -float32(r.V + y + 4)}, true)
			}
			if h.n < 3 {
				h = p
			}
			tri := exteriorFace(geo[f])
			normal := tri[1].Subtract(tri[0]).Cross(tri[2].Subtract(tri[0])).Normal()
			pad := 64*float64(matrix.FloatEpsilon)*max(8., frame.scale) + 8*spanEpsilon/4
			for variant, poly := range []cachePoly{frame.triangle, p, h} {
				var world [len(h.points)]contactPoint
				for j, uv := range poly.points[:poly.n] {
					world[j] = frame.o.Add(frame.u.Scale(uv[0])).Add(frame.v.Scale(uv[1]))
				}
				for j, pose := range poses {
					if _, ok := pose.classify(world[:poly.n], normal, pad); ok {
						visits[variant][j] += counts[k]
					}
				}
			}
		}
	}
	slices.Sort(counts)
	slices.Sort(hot[:16*64])
	saved := 0
	for _, hits := range hot[16*64-10 : 16*64] {
		saved += hits
	}
	scale := float64(len(a.Queries)) / float64(n)
	for i, variant := range []string{"face", "piece", "4x4"} {
		total := 0
		for _, v := range visits[i] {
			total += v
		}
		t.Logf("%s groups=%d extrapolated active terms over %d poses mean %.0f peak %.0f", variant, groups[i], len(poses), scale*float64(total)/float64(len(poses)), scale*float64(slices.Max(visits[i][:])))
	}
	t.Logf("taps=%d sampled=%d empty=%d over96=%d mean %.3f median %d p95 %d peak %d unrestricted %.3f lengths 1/2-4/5-16/17-63/64=%v", len(a.Queries), n, empty, over96, float64(terms)/float64(n), counts[n/2], counts[n*95/100], counts[n-1], float64(unlimited)/float64(n), hist)
	t.Logf("extrapolated bytes + offsets raw %.0f gap %.0f frequent %.0f raw>1 %d raw peak %.8g decoded peak %.8g underflows %d", scale*float64(4*terms)+float64(4*len(a.Queries)+4), scale*float64(gapBytes)+float64(4*len(a.Queries)+4), scale*float64(escapeBytes-saved)+float64(4*len(a.Queries)+4), rawOver, maxRaw, maxGain, zeroMass)
}
