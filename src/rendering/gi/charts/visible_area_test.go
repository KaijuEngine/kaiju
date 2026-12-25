// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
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

// Optimistic source-side comparison. Every receiver sees all the light
// samples and exact first-hit geometry, without any clustering error.
// This is a point lamp only. No self-emission or second bounce.
type areaWorld struct {
	faces          []incident.Triangle
	donors         []visibleDonor
	cdf            []float64
	normals, lifts []matrix.Vec3
	tree           *tinybvh.BVH
}

func newAreaWorld(t *testing.T, faces []incident.Triangle, donors []visibleDonor) *areaWorld {
	t.Helper()
	if len(faces) == 0 || len(faces) > 65536 || len(donors) != len(faces) {
		t.Fatal("area scene")
	}
	w := &areaWorld{faces: faces, donors: donors}
	vertices := make([]matrix.Vec3, 0, len(faces)*3)
	var total float64
	for _, f := range faces {
		a, b, c := f.P[0], f.P[1], f.P[2]
		p := visibleWorld(a)
		size := .5 * visibleWorld(b).Subtract(p).Cross(visibleWorld(c).Subtract(p)).Length()
		if !(size > 0 && total+size > total) {
			t.Fatal("degenerate area")
		}
		total += size
		w.cdf = append(w.cdf, total)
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

func (w *areaWorld) rho(i int, u, v matrix.Float) matrix.Vec3 {
	return w.donors[i].reflectance(u, v)
}

type areaSample struct {
	face          int
	p, rho, light matrix.Vec3
}

// One randomized Hammersley pair per equal-area stratum. Partition
// cumulative area in original rendering order, including backfaces,
// occluded faces and black surfaces. Sample locations are independent
// of lamp and camera, and do not move between relights.
func (w *areaWorld) samples(count int, seed uint64) []areaSample {
	out := make([]areaSample, count)
	s := rand.NewPCG(seed, 0xf647b129).Uint64()
	shift := (float64(uint32(s)) + .5) / 4294967296
	area := w.cdf[len(w.cdf)-1] / float64(count)
	face := 0
	start := 0.
	for i := range out {
		at := (float64(i) + shift) * area
		for at >= w.cdf[face] {
			start = w.cdf[face]
			face++
		}
		a := math.Sqrt((at - start) / (w.cdf[face] - start))
		b := (float64(bits.Reverse32(uint32(i))^uint32(s>>32)) + .5) / 4294967296
		u, v := matrix.Float(a*(1-b)), matrix.Float(a*b)
		tri := w.faces[face].P
		p := tri[0].Add(tri[1].Subtract(tri[0]).Scale(u)).Add(tri[2].Subtract(tri[0]).Scale(v))
		out[i] = areaSample{face: face, p: p, rho: w.rho(face, u, v)}
	}
	return out
}

type areaWork struct {
	shadow, lit, segments, seen int
	peak                        float64
}

// Same endpoint lift, two-sided lamp visibility, authored attenuation,
// and donor diffuse factor as chartref. Recompute even previously dark
// samples. Use no post-occlusion weight normalization.
func (w *areaWorld) relight(t *testing.T, samples []areaSample, l incident.Source) (work areaWork) {
	t.Helper()
	if l.Kind != incident.PointSource || l.ClusterRange != 0 {
		t.Fatal("only unbounded point sources in this comparison")
	}
	for i := range samples {
		s := &samples[i]
		s.light = matrix.Vec3{}
		if s.rho == (matrix.Vec3{}) || l.Radiance == (matrix.Vec3{}) {
			continue
		}
		d := l.Position.Subtract(s.p)
		dist := d.Length()
		if dist == 0 {
			continue
		}
		cosine := min(1, w.normals[s.face].Dot(d.Shrink(dist)))
		if cosine <= 0 {
			continue
		}
		work.shadow++
		o := s.p.Add(w.lifts[s.face])
		if w.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: l.Position.Subtract(o), Limit: 1}) {
			continue
		}
		scale := 1 / max(.0001, l.Constant+l.Linear*dist+l.Quadratic*dist*dist)
		s.light = l.Radiance.Scale(cosine * scale).Multiply(s.rho).Scale(1 / math.Pi)
		work.lit++
	}
	return
}

func (w *areaWorld) gather(q chartref.Query, samples []areaSample, work *areaWork) matrix.Vec3 {
	origin := q.Position.Add(w.lifts[q.Face])
	n := w.normals[q.Face]
	factor := w.cdf[len(w.cdf)-1] / (math.Pi * float64(len(samples)))
	var sum [3]float64
	var mass float64
	for i := range samples {
		s := &samples[i]
		if s.light == (matrix.Vec3{}) {
			continue
		}
		d := s.p.Subtract(origin)
		sq := d.LengthSquared()
		if sq == 0 {
			continue
		}
		dir := d.Scale(1 / matrix.Sqrt(sq))
		x, y := min(1, n.Dot(dir)), min(1, -w.normals[s.face].Dot(dir))
		if x <= 0 || y <= 0 {
			continue
		}
		work.segments++
		// Ask for the actual first face. A nearer back face also blocks.
		hit, ok := w.tree.Intersect(tinybvh.Ray{Origin: origin, Direction: dir, Limit: matrix.FloatMax})
		if !ok || int(hit.Prim) != s.face {
			continue
		}
		work.seen++
		weight := factor * float64(x) * float64(y) / float64(sq)
		mass += weight
		for k := range sum {
			sum[k] += weight * float64(s.light[k])
		}
	}
	// A lower bound on the geometric row sum, since only positive
	// lit samples were visited. Do not cap singular near connections.
	work.peak = max(work.peak, mass)
	return matrix.NewVec3(sum[0], sum[1], sum[2])
}

const areaSeed = 0x32268945

// Use the original sealed/open divider queries with the emitting panel
// replaced by a white diffuse reflector. Only it reflects the point
// source. Measure incident light at a unit receiver, as in TestFirstEmitter.
func TestVisibleAreaDivider(t *testing.T) {
	l := incident.Source{Position: matrix.Vec3{-.625, .375, 0}, Radiance: matrix.Vec3One(), Constant: 1, Linear: .05, Quadratic: .45}
	for _, sealed := range []bool{true, false} {
		var errs [2]visibleError
		var positives [2]int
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
			for k, count := range []int{2048, 4096} {
				pool := w.samples(count, areaSeed)
				work := w.relight(t, pool, l)
				original := slices.Clone(pool)
				for i, p := range q {
					rgb := w.gather(p, pool, &work)
					want := !sealed || p.Position[0] < cut
					if (ref[i].RGB[0] > 0) != want || (rgb[0] > 0) != want || rgb[0] != rgb[1] || rgb[1] != rgb[2] {
						t.Fatalf("incorrect divider support sealed=%v phase=%g point=%d ref=%v area=%v", sealed, phase, i, ref[i].RGB, rgb)
					}
					if want {
						positives[k]++
					}
					errs[k].add(ref[i], chartref.Estimate{RGB: rgb}, matrix.Vec3One(), 1)
				}
				off := l
				off.Radiance = matrix.Vec3{}
				work = w.relight(t, pool, off)
				for _, p := range q {
					if w.gather(p, pool, &work) != (matrix.Vec3{}) {
						t.Fatal("stale blackout")
					}
				}
				moved := l
				moved.Position[2] += .125
				w.relight(t, pool, moved)
				if slices.Equal(pool, original) {
					t.Fatal("stale point source")
				}
				w.relight(t, pool, l)
				if !slices.Equal(pool, original) {
					t.Fatal("changed point source on return")
				}
				for i := range pool {
					pool[i].rho = matrix.Vec3{}
				}
				if w.relight(t, pool, l).lit != 0 {
					t.Fatal("black reflector emitted light")
				}
			}
		}
		for k, e := range errs {
			t.Logf("sealed=%v samples=%d positive=%d/120 error %.3f%% brightness %.3f%% ref SE %.3f%%", sealed, 2048<<k, positives[k], 100*e.absolute/e.truth, 100*e.estimate/e.truth, 100*e.noise/e.truth)
			if !(e.truth > 0 && e.absolute/e.truth <= .15 && math.Abs(1-e.estimate/e.truth) <= .05) {
				t.Error("point-lit divider regression")
			}
		}
	}
}

func TestVisibleArea(t *testing.T) { checkVisibleArea(t, false) }
func TestVisibleAreaDense(t *testing.T) {
	if os.Getenv("KAIJU_GI_AREA_DENSE") != "1" {
		t.Skip("set KAIJU_GI_AREA_DENSE=1 for independent repeats")
	}
	checkVisibleArea(t, true)
}

func checkVisibleArea(t *testing.T, dense bool) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("set KAIJU_GI_CHART_INPUT and KAIJU_GI_VISIBLE_REF=1")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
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
			l, power := visibleLamp(name, 12)
			if power <= 0 {
				t.Fatal("missing source")
			}
			var hits []int
			for j, h := range r.owner {
				if h != 0 {
					hits = append(hits, j)
				}
			}
			seeds := 1
			if dense {
				seeds = pairedSeeds
			}
			var errors, energy, noise [2][pairedSeeds]float64
			for rep := range seeds {
				var q []chartref.Query
				var weights []int
				rays, refSeed, donorSeed := 16384, uint64(0xc5be3741), uint64(areaSeed)
				if dense {
					rays, refSeed = pairedRays, uint64(0x19552de+rep)
					donorSeed += uint64(1 + rep)
					rng := rand.New(rand.NewPCG(0x5671f, refSeed))
					for i := range pairedStrata {
						lo, hi := i*len(hits)/pairedStrata, (i+1)*len(hits)/pairedStrata
						p, _, _, _ := r.visibleSamples(t, support, hits[lo+rng.IntN(hi-lo)])
						q = append(q, p)
						weights = append(weights, hi-lo)
					}
				} else {
					pairs, counts, _ := r.samples(t, support)
					weights = counts
					for j := range weights {
						q = append(q, pairs[2*j])
					}
				}
				ref, err := chartref.Evaluate(faces, []incident.Source{l}, w.rho, q, rays, refSeed)
				if err != nil {
					t.Fatal(err)
				}
				for k, count := range []int{2048, 4096} {
					pool := w.samples(count, donorSeed)
					work := w.relight(t, pool, l)
					var e visibleError
					var lost, positive, covered int
					for i, p := range q {
						rgb := w.gather(p, pool, &work)
						if ref[i].RGB != (matrix.Vec3{}) {
							positive++
							if rgb == (matrix.Vec3{}) {
								lost++
							}
						}
						e.add(ref[i], chartref.Estimate{RGB: rgb}, visibleAlbedo(p, faces[p.Face], &donors[p.Face]), weights[i])
						covered += weights[i]
					}
					if e.truth <= 0 || covered != len(hits) || math.IsNaN(e.estimate) || math.IsInf(e.estimate, 0) {
						t.Fatal("invalid area integration")
					}
					errors[k][rep], energy[k][rep], noise[k][rep] = 100*e.absolute/e.truth, 100*e.estimate/e.truth, 100*e.noise/e.truth
					t.Logf("seed %d samples %d points %d hits %d error %.4f%% brightness %.4f%% ref SE %.4f%% lost incident %d/%d lamp tests %d lit %d segment tests %d visible %d peak lit mass %.6g", rep, count, len(q), covered, errors[k][rep], energy[k][rep], noise[k][rep], lost, positive, work.shadow, work.lit, work.segments, work.seen, work.peak)
				}
			}
			if dense {
				for k := range 2 {
					e, de := pairedInterval(errors[k])
					b, db := pairedInterval(energy[k])
					n, _ := pairedInterval(noise[k])
					t.Logf("samples %d mean error %.3f +/- %.3f%% brightness %.3f +/- %.3f%% mean reference SE %.3f%%, mean-only rejection with 2 SE margin %v", 2048<<k, e, de, b, db, n, e-de-2*n > 15 || b+db+2*n < 95 || b-db-2*n > 105)
				}
			}
		})
	}
}
