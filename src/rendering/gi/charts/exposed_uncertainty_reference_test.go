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

// TestNocturneReferenceUncertainty repeats only the denominator of the
// TestPieceLight tick 12 comparison. Keep the same pixel in each occupied
// stratum, its actual coverage and its original diffuse response. No piece,
// donor substitution or production lighting result enters this reference.
func TestNocturneReferenceUncertainty(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart exports")
	}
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
		t.Fatal("unexpected tick 12 probe set", len(weights), len(pairs))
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
	lamp, _ := visibleLamp(name, 12)
	rho := func(i int, u, v matrix.Float) matrix.Vec3 { return donors[i].reflectance(u, v) }
	reference := func(rays int, seed uint64) float64 {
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
			t.Fatal("invalid reference luminance", y)
		}
		// This is the historical sum of weighted channel errors. Use
		// between-seed variation below for the aggregate standard error.
		t.Logf("seed=%#x rays=%d pixels=%d mean Y=%.12g summed SE/Y=%.5f%%", seed, rays, pixels, y, 100*e.noise/e.truth)
		return y
	}
	original := reference(16384, 0xc5be3741)
	const n = 6
	seeds := rand.NewPCG(0x61d97ca3, 0x49ea0221)
	var mean, m2 float64
	for i := range n {
		y := reference(65536, seeds.Uint64())
		delta := y - mean
		mean += delta / float64(i+1)
		m2 += delta * (y - mean)
	}
	// Student t(5), two-sided 95%. Invert the positive interval to
	// rescale a fixed estimate reported relative to the old reference.
	// This excludes spatial sampling, solver noise and systematic bias.
	se := math.Sqrt(m2 / (n * (n - 1)))
	half := 2.5705818366 * se
	if !(mean > half) {
		t.Fatal("reference interval includes zero")
	}
	t.Logf("six-seed mean Y=%.12g SE=%.12g 95%%=[%.12g, %.12g] mean/original=%.8f%%",
		mean, se, mean-half, mean+half, 100*mean/original)
	t.Logf("multiply original fixed brightness ratios by %.10f 95%%=[%.10f, %.10f]",
		original/mean, original/(mean+half), original/(mean-half))
}
