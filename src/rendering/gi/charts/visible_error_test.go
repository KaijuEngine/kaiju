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

type visibleError struct {
	truth, estimate, absolute, noise float64
}

func (e *visibleError) add(a, b chartref.Estimate, rho matrix.Vec3, weight int) {
	var want, got, sigma float64
	for k, w := range [3]float64{.2126, .7152, .0722} {
		f := float64(weight) * float64(rho[k]) * w
		want += f * float64(a.RGB[k])
		got += f * float64(b.RGB[k])
		// Channels are correlated. Sum their standard errors rather than
		// assuming independent RGB. Identical queries cancel exactly.
		if a != b {
			sigma += f * math.Hypot(float64(a.StdErr[k]), float64(b.StdErr[k]))
		}
	}
	e.truth += want
	e.estimate += got
	e.absolute += math.Abs(want - got)
	e.noise += sigma
}

// Apply exactly the same receiver BRDF at the original pixel in both
// images. Only incoming diffuse light changes position.
func visibleAlbedo(q chartref.Query, f incident.Triangle, d *visibleDonor) matrix.Vec3 {
	a := visibleWorld(f.P[0])
	u, v := visibleWorld(f.P[1]).Subtract(a), visibleWorld(f.P[2]).Subtract(a)
	w := visibleWorld(q.Position).Subtract(a)
	n := u.Cross(v)
	x, y := w.Cross(v).Dot(n)/n.LengthSquared(), u.Cross(w).Dot(n)/n.LengthSquared()
	return d.reflectance(matrix.Float(x), matrix.Float(y))
}

// One occupied pixel per 160x120 stratum, weighted by the number of
// foreground pixels in the stratum. Reset the deterministic public sample
// sequence per view. Empty strata contribute zero, with no resampling.
func (r *visibleRaster) samples(t *testing.T, s *visibleSupport) ([]chartref.Query, []int, []float32) {
	rng := rand.New(rand.NewPCG(0x3d725, 0x82814))
	var queries []chartref.Query
	var weights []int
	var fractions []float32
	var ids [160 * 120]int
	for y := 0; y < visibleHeight; y += 120 {
		for x := 0; x < visibleWidth; x += 160 {
			row := ids[:0]
			for j := y; j < y+120; j++ {
				for i := x; i < x+160; i++ {
					k := j*visibleWidth + i
					if r.owner[k] != 0 {
						row = append(row, k)
					}
				}
			}
			if len(row) == 0 {
				continue
			}
			k := row[rng.IntN(len(row))]
			a, b, c, u := r.visibleSamples(t, s, k)
			queries = append(queries, a, b)
			if s.ramp != nil {
				queries = append(queries, c)
				fractions = append(fractions, u)
			}
			weights = append(weights, len(row))
		}
	}
	return queries, weights, fractions
}

func (r *visibleRaster) visibleSamples(t *testing.T, s *visibleSupport, k int) (chartref.Query, chartref.Query, chartref.Query, float32) {
	face := r.owner[k] - 1
	i0, j0 := k%visibleWidth&^15, k/visibleWidth&^15
	var p [256]matrix.Vec3
	var assignment [256]int
	n, id := 0, -1
	for j := j0; j < j0+16; j++ {
		for i := i0; i < i0+16; i++ {
			h := j*visibleWidth + i
			if r.owner[h] != face+1 {
				continue
			}
			if h == k {
				id = n
			}
			v := r.view.origin.Add(r.view.ray(i, j).Scale(r.depth[h]))
			p[n] = matrix.NewVec3(v[0], v[1], v[2])
			n++
		}
	}
	s.group(t, face, p[:n], assignment[:n])
	if id < 0 || s.validationBlocked != 0 {
		t.Fatal("missing or blocked pixel")
	}
	q := func(i int) chartref.Query { return chartref.Query{Face: int(face), Position: p[i]} }
	if s.ramp != nil {
		b := s.ramp.blend[id]
		return q(id), q(b.a), q(b.b), b.u
	}
	return q(id), q(assignment[id]), q(assignment[id]), 0
}

func TestVisibleError(t *testing.T) {
	checkVisibleError(t, false)
}

func TestVisibleRampError(t *testing.T) { checkVisibleError(t, true) }

func checkVisibleError(t *testing.T, ramp bool) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("set KAIJU_GI_CHART_INPUT and KAIJU_GI_VISIBLE_REF=1 with the saved textured project")
	}
	const rays = 4096
	stride := 2
	if ramp {
		stride = 3
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			sample := func(face int, u, v matrix.Float) matrix.Vec3 { return donors[face].reflectance(u, v) }
			r := newVisibleRaster(t, parts, l)
			base, detail := newVisibleSupport(t, parts, l), newVisibleDetail(t, parts, l)
			var total, incidentTotal visibleError
			var peak, brightness float64
			var worst, dimmest, miss, black, dark, lit, pairs, covered, work int
			for _, tick := range visibleTourSparse {
				r.project(t, visibleTourView(name, tick))
				s, d := *base, *detail
				s.detail = &d
				if ramp {
					s.ramp = &visibleRamp{}
				}
				queries, weights, fractions := r.samples(t, &s)
				if len(queries) == 0 {
					t.Fatal("no covered stratum", tick)
				}
				light, power := visibleLamp(name, tick)
				var lights []incident.Source
				if power > 0 {
					lights = []incident.Source{light}
					work += len(queries) * rays * 2
				}
				values, err := chartref.Evaluate(faces, lights, sample, queries, rays, 0xc5be3741)
				if err != nil {
					t.Fatal(tick, err)
				}
				var frame visibleError
				var pixels int
				for i, weight := range weights {
					q := queries[i*stride]
					rho := visibleAlbedo(q, faces[q.Face], &donors[q.Face])
					a, b := values[i*stride], values[i*stride+1]
					if ramp {
						u := matrix.Float(fractions[i])
						c := values[i*stride+2]
						if power == 0 && c != (chartref.Estimate{}) {
							t.Fatal("nonzero ramp blackout")
						}
						b.RGB = b.RGB.Scale(1 - u).Add(c.RGB.Scale(u))
						b.StdErr = b.StdErr.Scale(1 - u).Add(c.StdErr.Scale(u))
					}
					if power == 0 && (a != (chartref.Estimate{}) || b != (chartref.Estimate{})) {
						t.Fatal("nonzero blackout")
					}
					frame.add(a, b, rho, weight)
					total.add(a, b, rho, weight)
					incidentTotal.add(a, b, matrix.Vec3One(), weight)
					pixels += weight
				}
				if pixels != r.measure(tick).hits {
					t.Fatal("sample weight mismatch", tick)
				}
				pairs += len(weights)
				covered += pixels
				if power == 0 {
					black++
					continue
				}
				if frame.truth == 0 {
					dark++
					t.Logf("tick %d zero estimated truth, estimate %g", tick, frame.estimate)
					continue
				}
				lit++
				abs, energy := frame.absolute/frame.truth, frame.estimate/frame.truth
				if abs > peak {
					peak, worst = abs, tick
				}
				if math.Abs(1-energy) > math.Abs(1-brightness) || lit == 1 {
					brightness, dimmest = energy, tick
				}
				if abs > .15 || energy < .95 || energy > 1.05 {
					miss++
					t.Logf("tick %d / %d strata: %.3f%% absolute %.3f%% brightness %.3f%% weighted paired stderr", tick, len(weights), 100*abs, 100*energy, 100*frame.noise/frame.truth)
				}
			}
			if total.truth <= 0 || black != 3 || work > stride*10_000_000 {
				t.Fatal("incomplete reference", black, work)
			}
			t.Logf("%d ticks %d pairs weighted to %d hits <=%d rays, lit %d miss %d, dark %d, blackout %d. Outgoing %.3f%% absolute, %.3f%% light, %.3f%% weighted paired stderr, peak error %.3f%%@%d, worst brightness %.3f%%@%d. Incident %.3f%% absolute, %.3f%% light", len(visibleTourSparse), pairs, covered, work, lit, miss, dark, black, 100*total.absolute/total.truth, 100*total.estimate/total.truth, 100*total.noise/total.truth, 100*peak, worst, 100*brightness, dimmest, 100*incidentTotal.absolute/incidentTotal.truth, 100*incidentTotal.estimate/incidentTotal.truth)
		})
	}
}
