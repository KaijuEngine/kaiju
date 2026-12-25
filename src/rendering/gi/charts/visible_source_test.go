// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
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

// Point-light first bounce only. Mix in donor area measure, then compare
// sixteen receiver connections to an exhaustive sum over the SAME lamp rays.
// Exhaustive visibility is a diagnostic, never a 32-sample result.
const (
	sourceLampRays = 4096
	sourceCosines  = 16
	sourceDraws    = 16
)

type sourceWork struct {
	hits, lit, shadow, cosineShadow, reverse, unsupported int
	candidates, selected, accepted, visible, empty        int
}

func sourceHit(w *areaWorld, origin, dir matrix.Vec3) areaSample {
	h, ok := w.tree.Intersect(tinybvh.Ray{Origin: origin, Direction: dir, Limit: matrix.FloatMax})
	if !ok || w.normals[h.Prim].Dot(dir) >= 0 {
		return areaSample{face: -1}
	}
	f := w.faces[h.Prim].P
	p := f[0].Add(f[1].Subtract(f[0]).Scale(h.U)).Add(f[2].Subtract(f[0]).Scale(h.V))
	return areaSample{face: int(h.Prim), p: p, rho: w.rho(int(h.Prim), h.U, h.V)}
}

func sourceNearest(w *areaWorld, x matrix.Vec3, s areaSample) bool {
	h, ok := w.tree.Intersect(tinybvh.Ray{Origin: x, Direction: s.p.Subtract(x).Normal(), Limit: matrix.FloatMax})
	return ok && int(h.Prim) == s.face
}

// One uniform solid angle stratum per ray, including sky, backfaces and
// black donors. Randomize the Hammersley pair independently of resampling.
func sourcePool(t *testing.T, w *areaWorld, l incident.Source, work *sourceWork) []areaSample {
	return sourcePoolSeed(t, w, l, work, areaSeed)
}
func sourcePoolSeed(t *testing.T, w *areaWorld, l incident.Source, work *sourceWork, seed uint64) []areaSample {
	out := make([]areaSample, sourceLampRays)
	scramble := rand.NewPCG(seed, 0xf647b129).Uint64()
	jitter := (float64(uint32(scramble)) + .5) / 4294967296
	for i := range out {
		y := 1 - 2*(float64(i)+jitter)/sourceLampRays
		r := math.Sqrt(1 - y*y)
		s, c := math.Sincos(2 * math.Pi * (float64(bits.Reverse32(uint32(i))^uint32(scramble>>32)) + .5) / 4294967296)
		out[i] = sourceHit(w, l.Position, matrix.NewVec3(r*c, y, r*s))
		if out[i].face >= 0 {
			work.hits++
		}
	}
	// The reference measures lighting from a lifted donor. A sphere hit
	// proves support of the proposal, not the lifted shadow segment.
	a := w.relight(t, out, l)
	work.lit, work.shadow = a.lit, a.shadow
	return out
}

// pC is the cosine density at the receiver converted to donor area.
// pL is the uniform sphere density converted to the same area. With B
// outgoing donor radiance, the integrand before visibility is B*pC.
// Each original proposal contributes B*pC/(Nc*pC+Nl*pL), including
// sample counts. Resampling below estimates the SUM of the lamp terms.
func sourceTerm(w *areaWorld, x, n matrix.Vec3, l incident.Source, s areaSample, lampSupport bool) contactPoint {
	d := s.p.Subtract(x)
	r2 := d.LengthSquared()
	if r2 == 0 {
		return contactPoint{}
	}
	dir := d.Scale(1 / matrix.Sqrt(r2))
	a, b := min(1, n.Dot(dir)), min(1, -w.normals[s.face].Dot(dir))
	if a <= 0 || b <= 0 {
		return contactPoint{}
	}
	pc := float64(a) * float64(b) / (math.Pi * float64(r2))
	pl := 0.
	if lampSupport {
		v := l.Position.Subtract(s.p)
		c := min(1, max(0, w.normals[s.face].Dot(v.Normal())))
		pl = float64(c) / (4 * math.Pi * float64(v.LengthSquared()))
	}
	return visibleWorld(s.light).Scale(pc / (sourceCosines*pc + sourceLampRays*pl))
}

// Match the packet's common receiver scramble (seed 29), radial strata
// and tangent basis. CPU arithmetic and hit ties need not match SPIR-V.
func sourceCosine(t *testing.T, w *areaWorld, x, n matrix.Vec3, l incident.Source, work *sourceWork) contactPoint {
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3{0, 1, 0}
	}
	u := axis.Cross(n).Normal()
	v := n.Cross(u)
	shift := uint32(29)
	shift ^= shift >> 16
	shift *= 0x7feb352d
	shift ^= shift >> 15
	var hits [sourceCosines]areaSample
	for i := range hits {
		z := (matrix.Float(i) + .5) / sourceCosines
		angle := matrix.Float(bits.Reverse32(uint32(i))^shift) * 1.46291808e-9
		dir := u.Scale(matrix.Cos(angle)).Add(v.Scale(matrix.Sin(angle))).Scale(matrix.Sqrt(z)).Add(n.Scale(matrix.Sqrt(1 - z)))
		hits[i] = sourceHit(w, x, dir)
	}
	work.cosineShadow += w.relight(t, hits[:], l).shadow
	var sum contactPoint
	for _, s := range hits {
		if s.light == (matrix.Vec3{}) {
			continue
		}
		// A clear lifted shadow is not necessarily reachable from the
		// lamp on the unlifted triangle. Never assign MIS weight there
		// to a strategy which cannot generate the point.
		work.reverse++
		ok := sourceNearest(w, l.Position, s)
		if !ok {
			work.unsupported++
		}
		sum = sum.Add(sourceTerm(w, x, n, l, s, ok))
	}
	return sum
}

type sourceChoice struct {
	index, draws, sector int
	value                contactPoint
	mass, end            float64
}

// The selection CDF is built before ANY visibility checks. Stratify the
// full luminance CDF, using fixed random jitters independent of lamp hits
// and receiver order. Repeated selections retain multiplicity. Neither
// rejected connections nor zero terms are redistributed.
func sourceGather(t *testing.T, w *areaWorld, l incident.Source, q chartref.Query, pool []areaSample, choices []sourceChoice, work *sourceWork, repair *sourceRepair) [2]matrix.Vec3 {
	if repair != nil {
		return repair.gather(t, w, l, q, pool, work)
	}
	x, n := q.Position.Add(w.lifts[q.Face]), w.normals[q.Face]
	base := sourceCosine(t, w, x, n, l, work)
	choices = choices[:0]
	sectorMode := os.Getenv("KAIJU_GI_SOURCE_SECTORS") == "1"
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3{0, 1, 0}
	}
	u := axis.Cross(n).Normal()
	v := n.Cross(u)
	for i, s := range pool {
		if s.light == (matrix.Vec3{}) {
			continue
		}
		h := sourceTerm(w, x, n, l, s, true)
		mass := .2126*h[0] + .7152*h[1] + .0722*h[2]
		if mass == 0 {
			continue
		}
		if !(mass > 0 && mass < math.MaxFloat64) {
			t.Fatal("invalid source probability", i, mass)
		}
		sector := 0
		if sectorMode {
			delta := s.p.Subtract(x)
			a, b := delta.Dot(u), delta.Dot(v)
			if a < 0 {
				sector |= 1
			}
			if b < 0 {
				sector |= 2
			}
			if matrix.Abs(a) < matrix.Abs(b) {
				sector |= 4
			}
		}
		choices = append(choices, sourceChoice{index: i, value: h, mass: mass, sector: sector})
	}
	// Build from small weights upward so even grazing positive terms
	// advance the floating-point CDF. This grants a free sort in the
	// quality screen. It is not a proposal for per-site GPU sorting.
	slices.SortStableFunc(choices, func(a, b sourceChoice) int {
		if a.sector != b.sector {
			return cmp.Compare(a.sector, b.sector)
		}
		return cmp.Compare(a.mass, b.mass)
	})
	var total [8]float64
	var quota [8]int
	spare := sourceDraws
	for i := range choices {
		s := choices[i].sector
		if quota[s] == 0 {
			quota[s] = 1
			spare--
		}
		end := total[s] + choices[i].mass
		if !(end > total[s] && end < math.MaxFloat64) {
			t.Fatal("invalid source CDF", total[s], end)
		}
		choices[i].end = end
		total[s] = end
	}
	work.candidates += len(choices)
	if len(choices) == 0 {
		work.empty++
	} else {
		// Cover every occupied azimuth sector. Each extra draw goes
		// to the largest remaining mass per allocated draw.
		for range spare {
			best := -1
			for s, count := range quota {
				if count > 0 && (best < 0 || total[s]*float64(quota[best]) > total[best]*float64(count)) {
					best = s
				}
			}
			quota[best]++
		}
		rng := rand.NewPCG(areaSeed, 0x8b047d53)
		k := 0
		for s, count := range quota {
			if count == 0 {
				continue
			}
			for k < len(choices) && choices[k].sector < s {
				k++
			}
			for j := range count {
				jitter := (float64(uint32(rng.Uint64())) + .5) / 4294967296
				target := (float64(j) + jitter) * total[s] / float64(count)
				for k < len(choices) && choices[k].sector == s && target >= choices[k].end {
					k++
				}
				if k == len(choices) || choices[k].sector != s {
					t.Fatal("invalid sector draw", s, j)
				}
				choices[k].draws++
				work.selected++
			}
		}
	}
	sums := [2]contactPoint{base, base}
	for _, c := range choices {
		// Exact first-hit visibility for the exhaustive arm is reused
		// only for this identical endpoint in the resampled arm.
		if !sourceNearest(w, x, pool[c.index]) {
			continue
		}
		work.visible++
		work.accepted += c.draws
		sums[1] = sums[1].Add(c.value)
		if c.draws > 0 {
			sums[0] = sums[0].Add(c.value.Scale(float64(c.draws) * total[c.sector] / (float64(quota[c.sector]) * c.mass)))
		}
	}
	var out [2]matrix.Vec3
	for i, v := range sums {
		for _, a := range v {
			if !(a >= 0 && a <= 65504) {
				t.Fatal("invalid source output", v)
			}
		}
		out[i] = matrix.NewVec3(v[0], v[1], v[2])
	}
	return out
}

func sourceSolve(t *testing.T, w *areaWorld, l incident.Source, queries []chartref.Query) ([][2]matrix.Vec3, sourceWork) {
	if len(queries) == 0 || len(queries) > 32768 {
		t.Fatal("source capacity", len(queries))
	}
	var work sourceWork
	pool := sourcePool(t, w, l, &work)
	repair := beginSourceRepair(w, pool, l)
	choices := make([]sourceChoice, 0, len(pool))
	out := make([][2]matrix.Vec3, len(queries))
	for i, q := range queries {
		out[i] = sourceGather(t, w, l, q, pool, choices, &work, repair)
	}
	repair.report(t)
	return out, work
}

type sourceScreen struct {
	err                           visibleError
	lost, extra, positive, points int
}

func (s *sourceScreen) add(ref chartref.Estimate, v, rho matrix.Vec3, weight int) {
	s.err.add(ref, chartref.Estimate{RGB: v}, rho, weight)
	s.points++
	if ref.RGB != (matrix.Vec3{}) {
		s.positive++
		if v == (matrix.Vec3{}) {
			s.lost++
		}
	} else if v != (matrix.Vec3{}) {
		s.extra++
	}
}

func sourceMode() string {
	if os.Getenv("KAIJU_GI_SOURCE_TREE") == "1" {
		return "tree + repair"
	}
	if os.Getenv("KAIJU_GI_SOURCE_SECTORS") == "1" {
		return "16 draws sectors"
	}
	return "16 draws"
}
func (s sourceScreen) report(t *testing.T, arm int) {
	e := s.err
	if !(e.truth > 0 && e.estimate >= 0 && e.estimate < math.MaxFloat64) {
		t.Fatal("invalid integration")
	}
	miss := s.lost+s.extra != 0 || e.absolute/e.truth > .15 || math.Abs(1-e.estimate/e.truth) > .05
	t.Logf("%s points %d error %.4f%% brightness %.4f%% ref SE %.4f%% lost %d/%d nonzero on reference zero %d/%d reject %v",
		[2]string{sourceMode(), "exhaustive"}[arm], s.points, 100*e.absolute/e.truth, 100*e.estimate/e.truth, 100*e.noise/e.truth,
		s.lost, s.positive, s.extra, s.points-s.positive, miss)
}

func sourceChanges(t *testing.T, w *areaWorld, l incident.Source, q []chartref.Query, initial [][2]matrix.Vec3) {
	moved, off := l, l
	moved.Position[2] += .125
	off.Radiance = matrix.Vec3{}
	changed, _ := sourceSolve(t, w, moved, q)
	dark, _ := sourceSolve(t, w, off, q)
	restored, _ := sourceSolve(t, w, l, q)
	if !slices.Equal(restored, initial) {
		t.Fatal("inexact lamp return")
	}
	var response [2]int
	for i := range q {
		if dark[i] != ([2]matrix.Vec3{}) {
			t.Fatal("blackout", i)
		}
		for arm := range 2 {
			if changed[i][arm] != initial[i][arm] {
				response[arm]++
			}
		}
	}
	if response[0] == 0 || response[1] == 0 {
		t.Fatal("stale lamp", response)
	}
}

func TestVisibleSource(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("set KAIJU_GI_CHART_INPUT and KAIJU_GI_VISIBLE_REF=1")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			layout, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, layout)
			support := newVisibleSupport(t, parts, layout)
			support.detail = newVisibleDetail(t, parts, layout)
			r.project(t, visibleTourView(name, 12))
			pairs, weights, _ := r.samples(t, support)
			q := make([]chartref.Query, len(weights))
			var covered int
			for i, k := range weights {
				q[i] = pairs[2*i]
				covered += k
			}
			l, power := visibleLamp(name, 12)
			if power <= 0 || covered != r.measure(12).hits {
				t.Fatal("incomplete source inputs")
			}
			w := newAreaWorld(t, faces, donors)
			ref, err := chartref.Evaluate(faces, []incident.Source{l}, w.rho, q, 16384, 0xc5be3741)
			if err != nil {
				t.Fatal(err)
			}
			results, work := sourceSolve(t, w, l, q)
			var checks [2]sourceScreen
			for i, p := range q {
				rho := visibleAlbedo(p, faces[p.Face], &donors[p.Face])
				for arm, v := range results[i] {
					checks[arm].add(ref[i], v, rho, weights[i])
					if v == (matrix.Vec3{}) && ref[i].RGB != (matrix.Vec3{}) {
						var detail sourceWork
						single := sourcePool(t, w, l, &detail)
						values := sourceGather(t, w, l, p, single, make([]sourceChoice, 0, len(single)), &detail, beginSourceRepair(w, single, l))
						t.Logf("lost arm %d point %d weight %d face %d p %v n %v ref %v exhaustive %v visible %d/%d, selected %d/%d", arm, i, weights[i], p.Face, p.Position, w.normals[p.Face], ref[i].RGB, values[1], detail.visible, detail.candidates, detail.accepted, detail.selected)
					}
				}
			}
			t.Logf("covered %d lamp first hits %d/%d lifted shadows %d lit %d cosine rays %d shadows %d reverse checks %d unsupported %d connections %d/%d visible all %d/%d empty %d",
				covered, work.hits, sourceLampRays, work.shadow, work.lit, sourceCosines*len(q), work.cosineShadow, work.reverse, work.unsupported, work.accepted, work.selected, work.visible, work.candidates, work.empty)
			for arm, s := range checks {
				s.report(t, arm)
			}
			sourceChanges(t, w, l, q, results)
		})
	}
}

// Repeat the public area control's six disjoint RNG streams. Re-evaluate
// the source proposal as well as the camera strata and reference rays.
func TestVisibleSourceDense(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" || os.Getenv("KAIJU_GI_AREA_DENSE") != "1" {
		t.Skip("requires public chartcheck and dense comparison")
	}
	for _, name := range []string{"nocturne", "gallery", "textured"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			w := newAreaWorld(t, faces, donors)
			layout, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, layout)
			support := newVisibleSupport(t, parts, layout)
			support.detail = newVisibleDetail(t, parts, layout)
			r.project(t, visibleTourView(name, 12))
			l, _ := visibleLamp(name, 12)
			var hits []int
			for j, h := range r.owner {
				if h != 0 {
					hits = append(hits, j)
				}
			}
			for rep := range pairedSeeds {
				seed := uint64(0x19552de + rep)
				rng := rand.New(rand.NewPCG(0x5671f, seed))
				var q []chartref.Query
				var weights []int
				for i := range pairedStrata {
					lo, hi := i*len(hits)/pairedStrata, (i+1)*len(hits)/pairedStrata
					p, _, _, _ := r.visibleSamples(t, support, hits[lo+rng.IntN(hi-lo)])
					q = append(q, p)
					weights = append(weights, hi-lo)
				}
				ref, err := chartref.Evaluate(faces, []incident.Source{l}, w.rho, q, pairedRays, seed)
				if err != nil {
					t.Fatal(err)
				}
				var work sourceWork
				pool := sourcePoolSeed(t, w, l, &work, areaSeed+uint64(1+rep))
				repair := beginSourceRepair(w, pool, l)
				choices := make([]sourceChoice, 0, len(pool))
				var checks [2]sourceScreen
				for i, p := range q {
					rho := visibleAlbedo(p, faces[p.Face], &donors[p.Face])
					for arm, v := range sourceGather(t, w, l, p, pool, choices, &work, repair) {
						checks[arm].add(ref[i], v, rho, weights[i])
					}
				}
				repair.report(t)
				t.Logf("repeat %d lit %d selected %d/%d exhaustive %d/%d", rep, work.lit, work.accepted, work.selected, work.visible, work.candidates)
				for arm, s := range checks {
					s.report(t, arm)
				}
			}
		})
	}
}

func TestVisibleSourceDivider(t *testing.T) {
	l := incident.Source{Position: matrix.Vec3{-.625, .375, 0}, Radiance: matrix.Vec3One(), Constant: 1, Linear: .05, Quadratic: .45}
	for _, sealed := range []bool{true, false} {
		var checks [2]sourceScreen
		for _, phase := range []matrix.Float{1, 2, 4, 6, 7} {
			cut := phase / 32
			_, faces, q := worldEmitter(cut, sealed)
			donors := make([]visibleDonor, len(faces))
			for _, id := range []int{2, 3} {
				donors[id].tint = matrix.Vec3One()
				for k := range 3 {
					donors[id].paint[k] = matrix.Vec3One()
				}
			}
			w := newAreaWorld(t, faces, donors)
			ref, err := chartref.Evaluate(faces, []incident.Source{l}, w.rho, q, 16384, 0xc5be3741)
			if err != nil {
				t.Fatal(err)
			}
			results, _ := sourceSolve(t, w, l, q)
			for i, p := range q {
				want := !sealed || p.Position[0] < cut
				for arm, v := range results[i] {
					if (ref[i].RGB[0] > 0) != want || (v[0] > 0) != want || v[0] != v[1] || v[1] != v[2] {
						t.Errorf("sealed %v phase %g point %d arm %d ref %v got %v", sealed, phase, i, arm, ref[i].RGB, v)
					}
					checks[arm].add(ref[i], v, matrix.Vec3One(), 1)
				}
			}
			sourceChanges(t, w, l, q, results)
			clear(w.donors)
			black, _ := sourceSolve(t, w, l, q)
			for i, v := range black {
				if v != ([2]matrix.Vec3{}) {
					t.Fatal("black reflector", i)
				}
			}
		}
		t.Logf("sealed %v", sealed)
		for arm, s := range checks {
			s.report(t, arm)
		}
	}
}
