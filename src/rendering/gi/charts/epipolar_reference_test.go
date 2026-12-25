//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
)

// Public angular screen only. Every receiver stays at its original pixel.
// Replace the proposed 2D envelopes by exact nearest hits and lifted lamp
// tests along dense polar quadrature. This grants free azimuth-specific
// visibility, no representation change, no history and no contact reuse.
const (
	epipolarPolar = 512
	epipolarSites = 30860 // earlier active ramp count, not full atlas residency
)

type epipolarWork struct {
	cuts, touches, peak, neighborPairs, nearPlane int
	rays, shadows, lit                            int
}

// Count straddling original triangles, including back faces and occluded
// layers. A mere touch is reported separately. This is input work for a
// complete plane sweep, not a lower bound for algorithms with early culls.
func (e *epipolarWork) count(plane contactPoint, triangles [][3]contactPoint, neighbors []contactPoint) {
	cuts := 0
	for i := range triangles {
		p := &triangles[i]
		a, b, c := p[0].Dot(plane), p[1].Dot(plane), p[2].Dot(plane)
		lo, hi := min(a, b, c), max(a, b, c)
		if lo < 0 && hi > 0 {
			cuts++
		} else if lo == 0 || hi == 0 {
			e.touches++
		}
	}
	e.cuts += cuts
	e.peak = max(e.peak, cuts)
	for _, d := range neighbors {
		e.neighborPairs++
		// A deliberately generous necessary condition only. Even if
		// the adjacent origin is close, its orientation may not match.
		if math.Abs(d.Dot(plane)) <= 1e-5 {
			e.nearPlane++
		}
	}
}

// Return displacements to the four immediate same-face screen neighbors.
// They have the same lift. Never substitute one receiver for another.
func epipolarNeighbors(t *testing.T, r *visibleRaster, q chartref.Query) []contactPoint {
	v := r.view
	p := visibleWorld(q.Position)
	d := p.Subtract(v.origin)
	// Invert demandView.ray even when right includes an aspect correction.
	scale := v.focal / d.Dot(v.right.Cross(v.down))
	x := int(math.Floor(d.Dot(v.down.Cross(v.forward))*scale + float64(v.width)/2))
	y := int(math.Floor(d.Dot(v.forward.Cross(v.right))*scale + float64(v.height)/2))
	if x < 0 || y < 0 || x >= v.width || y >= v.height || int(r.owner[y*v.width+x]) != q.Face+1 {
		t.Fatal("epipolar probe reprojection changed owner", x, y, q.Face)
	}
	var offsets []contactPoint
	for _, delta := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		i, j := x+delta[0], y+delta[1]
		k := j*v.width + i
		if i < 0 || j < 0 || i >= v.width || j >= v.height || int(r.owner[k]) != q.Face+1 {
			continue
		}
		offsets = append(offsets, v.origin.Add(v.ray(i, j).Scale(r.depth[k])).Subtract(p))
	}
	return offsets
}

// With the polar axis pointing at the lamp, a plane contributes two
// antipodal azimuths. dOmega = sin(theta) dtheta dazimuth. Both blocked
// directions and misses keep their original weight in the denominator.
// Return the full midpoint integral and its even/odd subgrids. The latter
// expose sensitivity to polar aliasing independently of azimuth count.
func epipolarProbe(t *testing.T, w *areaWorld, l incident.Source, q chartref.Query, planes int,
	triangles [][3]contactPoint, neighbors []contactPoint, work *epipolarWork) [3]matrix.Vec3 {
	origin := q.Position.Add(w.lifts[q.Face])
	n := visibleWorld(w.normals[q.Face])
	axis := visibleWorld(l.Position).Subtract(visibleWorld(origin))
	if axis.LengthSquared() == 0 {
		t.Fatal("receiver at lamp")
	}
	axis = axis.Normal()
	up := contactPoint{0, 1, 0}
	if math.Abs(axis[1]) > .9 {
		up = contactPoint{1, 0, 0}
	}
	u := up.Cross(axis).Normal()
	v := axis.Cross(u)
	var sums [2]contactPoint
	var samples [epipolarPolar]areaSample
	var weights [epipolarPolar]float64
	for j := range planes {
		s, c := math.Sincos((float64(j) + .5) * math.Pi / float64(planes))
		across := u.Scale(c).Add(v.Scale(s))
		work.count(axis.Cross(across).Normal(), triangles, neighbors)
		for _, sign := range [2]float64{1, -1} {
			for i := range samples {
				sin, cos := math.Sincos((float64(i) + .5) * math.Pi / epipolarPolar)
				d := axis.Scale(cos).Add(across.Scale(sign * sin))
				cosine := n.Dot(d)
				if cosine <= 0 {
					samples[i] = areaSample{}
					continue
				}
				samples[i] = sourceHit(w, origin, matrix.NewVec3(d[0], d[1], d[2]))
				weights[i] = cosine * sin
				work.rays++
			}
			lighting := w.relight(t, samples[:], l)
			work.shadows += lighting.shadow
			work.lit += lighting.lit
			for i := range samples {
				if samples[i].light != (matrix.Vec3{}) {
					sums[i&1] = sums[i&1].Add(visibleWorld(samples[i].light).Scale(weights[i]))
				}
			}
		}
	}
	factor := math.Pi / float64(planes*epipolarPolar)
	var out [3]matrix.Vec3
	for k := range 3 {
		out[0][k] = matrix.Float((sums[0][k] + sums[1][k]) * factor)
		out[1][k] = matrix.Float(2 * sums[0][k] * factor)
		out[2][k] = matrix.Float(2 * sums[1][k] * factor)
	}
	return out
}

func epipolarMiss(a sourceScreen) bool {
	e := a.err
	return a.lost+a.extra > 0 || e.absolute > .15*e.truth || math.Abs(e.estimate-e.truth) > .05*e.truth
}

// Run with KAIJU_GI_CHART_INPUT and KAIJU_GI_VISIBLE_REF=1. A negative
// result is research evidence. Only broken inputs or invariants fail Go.
func TestEpipolarCoverage(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" || matrix.FloatBits != 32 {
		t.Skip("set KAIJU_GI_CHART_INPUT and KAIJU_GI_VISIBLE_REF=1")
	}
	const scene = "nocturne"
	parts := visibleParts(t, dir, scene)
	faces, donors := visibleDonors(t, dir, scene, parts)
	layout, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 14 || len(faces) != 36308 {
		t.Fatal("wrong Nocturne inputs")
	}
	w := newAreaWorld(t, faces, donors)
	r := newVisibleRaster(t, parts, layout)
	base, detail := newVisibleSupport(t, parts, layout), newVisibleDetail(t, parts, layout)
	triangles := make([][3]contactPoint, len(faces))
	ticks := [...]int{12, 61, 121, 124, 213, 214}
	var misses [2]int
	for _, tick := range ticks {
		lamp, power := visibleLamp(scene, tick)
		r.project(t, visibleTourView(scene, tick))
		s, d := *base, *detail
		s.detail = &d
		pairs, weights, _ := r.samples(t, &s)
		queries := make([]chartref.Query, len(weights))
		neighbors := make([][]contactPoint, len(weights))
		pixels := 0
		for i, weight := range weights {
			queries[i] = pairs[2*i]
			neighbors[i] = epipolarNeighbors(t, r, queries[i])
			pixels += weight
		}
		if power <= 0 || pixels == 0 || pixels != r.measure(tick).hits ||
			tick == 12 && (pixels != 741804 || len(queries) != 40) {
			t.Fatal("wrong public probes", tick, pixels, len(queries))
		}
		ref, err := chartref.Evaluate(faces, []incident.Source{lamp}, w.rho, queries, 16384, 0xc5be3741)
		if err != nil {
			t.Fatal(err)
		}
		for i := range faces {
			for k, p := range faces[i].P {
				triangles[i][k] = visibleWorld(p).Subtract(visibleWorld(lamp.Position))
			}
		}
		for arm, planes := range [2]int{4, 8} {
			var work epipolarWork
			var scores [3]sourceScreen
			for i, q := range queries {
				v := epipolarProbe(t, w, lamp, q, planes, triangles, neighbors[i], &work)
				rho := visibleAlbedo(q, faces[q.Face], &donors[q.Face])
				for j := range scores {
					scores[j].add(ref[i], v[j], rho, weights[i])
				}
				if (ref[i].RGB == (matrix.Vec3{})) != (v[0] == (matrix.Vec3{})) {
					t.Logf("tick=%d planes=%d query=%d face=%d ref=%v SE=%v polar=%v", tick, planes, i, q.Face, ref[i].RGB, ref[i].StdErr, v)
				}
			}
			a := scores[0]
			e := a.err
			if !(e.truth > 0 && e.estimate >= 0 && e.estimate < math.MaxFloat64) {
				t.Fatal("invalid angular integral", tick, planes)
			}
			if epipolarMiss(a) {
				misses[arm]++
			}
			scale := 100 / e.truth
			t.Logf("tick=%d planes=%d probes=%d Yerr=%.4f%% brightness=%.4f%% refSE=%.4f%% lost=%d/%d extra=%d reject=%v polarHalfErr=[%.4f,%.4f] polarHalfBrightness=[%.4f,%.4f] polarHalfReject=[%v,%v]",
				tick, planes, len(queries), e.absolute*scale, e.estimate*scale, e.noise*scale, a.lost, a.positive, a.extra, epipolarMiss(a),
				scores[1].err.absolute*scale, scores[2].err.absolute*scale, scores[1].err.estimate*scale, scores[2].err.estimate*scale,
				epipolarMiss(scores[1]), epipolarMiss(scores[2]))
			// One origin, no sharing and no culls beyond the plane test.
			// A 24-byte event written once, no reads or sorting charged.
			events := float64(work.cuts) * epipolarSites / float64(len(queries))
			t.Logf("tick=%d planes=%d cuts=%d touches=%d meanPerPlane=%.2f maxPerPlane=%d neighborNear10um=%d/%d probeRays=%d shadow=%d lit=%d extrapolated30860Events=%.0f singleWriteMB=%.2f batches64k=%.0f requiredGEventsPerSecRTX=%.2f requiredGEventsPerSecDuo=%.2f",
				tick, planes, work.cuts, work.touches, float64(work.cuts)/float64(len(queries)*planes), work.peak,
				work.nearPlane, work.neighborPairs, work.rays, work.shadows, work.lit,
				events, events*24e-6, math.Ceil(events/65536), events/400000, events/550000)
		}
	}
	t.Logf("public original probes only, rejected poses 4 planes=%d/%d 8 planes=%d/%d", misses[0], len(ticks), misses[1], len(ticks))
}
