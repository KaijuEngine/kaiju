//go:build gireference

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

// TestPanelReferenceUncertainty holds both panel estimates fixed. Only
// the independent reference rays change. The denominator is shared across
// both estimates and includes the original pixel weights and reflectance.
func TestPanelReferenceUncertainty(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart exports")
	}
	t.Setenv("KAIJU_GI_SPATIAL_PIECES", "1")
	t.Setenv("KAIJU_GI_RULED", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	const name = "nocturne"
	parts := visibleParts(t, dir, name)
	faces, donors := visibleDonors(t, dir, name, parts)
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, parts, l)
	s := newVisibleSupport(t, parts, l)
	s.detail = newVisibleDetail(t, parts, l)
	r.project(t, visibleTourView(name, 12))
	pairs, weights, _ := r.samples(t, s)
	if len(weights) != 40 || len(pairs) != 2*len(weights) {
		t.Fatal("changed probe set", len(weights), len(pairs))
	}
	probes := make([]chartref.Query, len(weights))
	albedo := make([]matrix.Vec3, len(weights))
	pixels := 0
	for i, weight := range weights {
		q := pairs[2*i]
		probes[i] = q
		albedo[i] = visibleAlbedo(q, faces[q.Face], &donors[q.Face])
		pixels += weight
	}
	batch := newPieceField(t, parts, l).samples(probes)
	if pixels != 741804 || len(batch.points) != 125 || batch.stranded != 0 || batch.fallback != 0 {
		t.Fatal("private rectangle fixture changed", pixels, len(batch.points), batch.stranded, batch.fallback)
	}
	lamp, _ := visibleLamp(name, 12)
	rho := func(i int, u, v matrix.Float) matrix.Vec3 { return donors[i].reflectance(u, v) }
	reference := func(rays int, seed uint64) ([]chartref.Estimate, float64) {
		ref, err := chartref.Evaluate(faces, []incident.Source{lamp}, rho, probes, rays, seed)
		if err != nil {
			t.Fatal(err)
		}
		var e visibleError
		for i, value := range ref {
			e.add(value, chartref.Estimate{}, albedo[i], weights[i])
		}
		y := e.truth / float64(pixels)
		if !(y > 0) || math.IsInf(y, 0) {
			t.Fatal("invalid reference", y)
		}
		return ref, y
	}
	base, original := reference(16384, 0xc5be3741)
	t.Logf("original probes=%d pixels=%d taps=%d rays=16384 seed=0xc5be3741 denominator Y=%.12g", len(probes), pixels, len(batch.points), original)
	queries := transferBarycentrics(faces, batch.points)
	geometry := newPanelExchange(t, parts, l, faces, donors)
	modes := [...]string{"parent", "four children"}
	var numerator [2]float64
	for k, mode := range modes {
		if k == 1 {
			geometry.refine(t, firstMaterials(donors))
		}
		values := geometry.integrate(t, queries, lamp, nil)
		var e reflectorStats
		for i, row := range batch.rows {
			var rgb matrix.Vec3
			for _, tap := range row {
				rgb.AddAssign(values[tap.id].RGB.Scale(tap.weight))
			}
			e.add(base[i], rgb, albedo[i], weights[i], 0, 0)
		}
		numerator[k] = e.err.estimate / float64(pixels)
		if !(numerator[k] > 0) || math.IsInf(numerator[k], 0) || e.err.truth/float64(pixels) != original {
			t.Fatal("invalid fixed estimate", mode, numerator[k])
		}
		t.Logf("%s fixed numerator Y=%.12g original brightness=%.6f%% NMAE=%.6f%% lost=%d/%d", mode, numerator[k], 100*numerator[k]/original, 100*e.err.absolute/e.err.truth, e.lost, e.positive)
	}
	// Reuse the independently frozen six seeds from the exposed-surface
	// denominator check. The historical 16384-ray result is excluded.
	const n = 6
	seeds := rand.NewPCG(0x61d97ca3, 0x49ea0221)
	var sum float64
	var ys [n]float64
	for i := range ys {
		seed := seeds.Uint64()
		_, y := reference(65536, seed)
		ys[i] = y
		sum += y
		t.Logf("seed=%#x rays=65536 denominator Y=%.12g parent=%.6f%% children=%.6f%%", seed, y, 100*numerator[0]/y, 100*numerator[1]/y)
	}
	mean := sum / n
	var squares float64
	for _, y := range ys {
		squares += (y - mean) * (y - mean)
	}
	se := math.Sqrt(squares / (n * (n - 1)))
	half := 2.5705818366 * se // Student t(5), two-sided 95%
	if !(mean > half) {
		t.Fatal("invalid denominator interval")
	}
	t.Logf("reference denominator mean Y=%.12g SE=%.12g 95%%=[%.12g, %.12g]", mean, se, mean-half, mean+half)
	// Invert the shared positive interval. This measures only reference
	// direction uncertainty at these fixed probes, not scene generality,
	// panel approximation error, or uncertainty from selecting pixels.
	for k, mode := range modes {
		y := 100 * numerator[k]
		t.Logf("%s brightness=%.6f%% 95%%=[%.6f%%, %.6f%%] margin vs 95%%=%+.6f pp", mode, y/mean, y/(mean+half), y/(mean-half), y/mean-95)
	}
	t.Logf("child minus parent=%+.6f pp, fixed numerator change=%+.6f%%", 100*(numerator[1]-numerator[0])/mean, 100*(numerator[1]/numerator[0]-1))
}
