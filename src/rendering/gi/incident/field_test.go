// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"math"
	"slices"
	"sync/atomic"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

func facing() []Triangle {
	// A black receiver at z=0 with a lattice site at the origin, a red
	// reflector at z=1 large enough to cover the entire sampled hemisphere.
	return []Triangle{
		{P: [3]matrix.Vec3{{-1, -1, 0}, {1, 0, 0}, {0, 1, 0}}},
		{P: [3]matrix.Vec3{{-512, -512, 1}, {0, 512, 1}, {512, -512, 1}}, Albedo: matrix.Vec3{.5, 0, 0}},
	}
}

func field(t *testing.T, faces []Triangle, dirs int) *Field {
	t.Helper()
	f, err := New(faces, 3, dirs)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func sample(t *testing.T, f *Field, lights []Point, expectChange bool) []matrix.Vec3 {
	t.Helper()
	v, changed, err := f.Update(lights)
	if err != nil || changed != expectChange || len(v) != gi.Stride(3)*len(f.surfaces) {
		t.Fatalf("changed=%v length=%d error=%v", changed, len(v), err)
	}
	return v
}

func dark(t *testing.T, v []matrix.Vec3) {
	t.Helper()
	for i, x := range v {
		if x != (matrix.Vec3{}) {
			t.Fatalf("unexpected contribution at %d: %v", i, x)
		}
	}
}

func TestLambertIntegral(t *testing.T) {
	f := field(t, facing(), 1024)
	// At the central site the donor cosine is cos(theta) and the distance
	// is sec(theta). Under cosine sampling E[cos^k] = 2/(k+2).
	for _, tc := range []struct{ c, l, q, want matrix.Float }{
		{1, 0, 0, 2.0 / 3}, {0, 1, 0, 1.0 / 2}, {0, 0, 1, 2.0 / 5},
	} {
		// Place the lamp 10 μm above the receiver to keep its endpoint
		// off the blocking plane. This changes the integral by < 0.00002.
		v := sample(t, f, []Point{{Position: matrix.Vec3{0, 0, .00001}, Radiance: matrix.Vec3One().Scale(2 * math.Pi), Constant: tc.c, Linear: tc.l, Quadratic: tc.q}}, true)
		x := v[gi.Index(3, 1, 1)]
		if !(matrix.Abs(x[0]-tc.want) < .00005) || x[1] != 0 || x[2] != 0 {
			t.Fatalf("got %v, expected red=%g", x, tc.want)
		}
		dark(t, v[gi.Stride(3):])
	}
}

func TestVisibilityAndRemoval(t *testing.T) {
	faces := facing()
	f := field(t, faces, 64)
	lights := []Point{{Position: matrix.Vec3{0, 0, .25}, Radiance: matrix.Vec3One(), Quadratic: 1}}
	v := sample(t, f, lights, true)
	before := slices.Clone(v)
	if !(v[0][0] > 0) {
		t.Fatal("no transfer through open path")
	}
	faces[1].Albedo = matrix.Vec3{}
	sample(t, f, lights, false)
	lights[0].Position[2] = -.1 // The receiver also blocks the donor's shadow ray.
	if slices.Equal(before, sample(t, f, lights, true)) {
		t.Fatal("moving lamp had no effect")
	}
	lights[0].Position[2] = .25
	if !slices.Equal(before, sample(t, f, lights, true)) {
		t.Fatal("changed despite matching light and immutable geometry")
	}
	dark(t, sample(t, f, nil, true))
	dark(t, sample(t, f, nil, false))
	if !slices.Equal(before, sample(t, f, lights, true)) {
		t.Fatal("stale blackout on reinsertion")
	}
	dark(t, sample(t, field(t, faces, 64), lights, true)) // black donor

	faces = facing()
	faces[1].P[1], faces[1].P[2] = faces[1].P[2], faces[1].P[1]
	dark(t, sample(t, field(t, faces, 64), lights, true)) // reflective side faces away
	for _, z := range []matrix.Float{.5, -.5} {
		wall := Triangle{P: [3]matrix.Vec3{{-512, -512, z}, {512, -512, z}, {0, 512, z}}}
		faces = append(facing(), wall)
		if z < 0 {
			// Keep donor-to-receiver links open. Only the lamp is sealed.
			lights[0].Position = matrix.Vec3{3, 0, -1}
			open := sample(t, f, lights, true)
			if !(open[0][0] > 0) {
				t.Fatal("missing positive donor shadow control")
			}
		}
		for range 2 {
			sealed := sample(t, field(t, faces, 64), lights, true)
			dark(t, sealed[:gi.Stride(3)])
			faces[2].P[1], faces[2].P[2] = faces[2].P[2], faces[2].P[1]
		}
	}
}

func TestSingleHitAndRange(t *testing.T) {
	f := field(t, facing(), 1)
	site := gi.Index(3, 1, 1)
	h := f.hits[site]
	light := Point{Position: h.position.Add(f.center).Subtract(matrix.Vec3{0, 0, .95}), Radiance: matrix.Vec3One().Scale(2 * math.Pi), Constant: 1, ClusterRange: 1}
	v := sample(t, f, []Point{light}, true)
	if !(matrix.Abs(v[site][0]-.5) < .00001) {
		t.Fatalf("half influence expected: %v", v[site])
	}
	v = sample(t, f, []Point{light, light}, true)
	if !(matrix.Abs(v[site][0]-1) < .00002) {
		t.Fatalf("two lamps: %v", v[site])
	}
	light.ClusterRange = .94
	dark(t, sample(t, f, []Point{light}, true))
}

func TestSampledDonor(t *testing.T) {
	faces := facing()
	const directions = 32
	var calls atomic.Int32
	f, err := NewSampled(faces, 3, directions, func(face int, u, v matrix.Float) matrix.Vec3 {
		calls.Add(1)
		if face != 1 || u < 0 || v < 0 || u+v > 1 {
			t.Errorf("invalid donor %d (%g,%g)", face, u, v)
		}
		return matrix.Vec3{0, u, v}
	})
	if err != nil {
		t.Fatal(err)
	}
	lights := []Point{{Position: matrix.Vec3{0, 0, .25}, Radiance: matrix.Vec3One(), Constant: 1}}
	v := sample(t, f, lights, true)
	if v[0][0] != 0 || !(v[0][1] > 0 && v[0][2] > 0) {
		t.Fatalf("missing sampled light: %v", v[0])
	}
	lights[0].Position[2] = .6
	sample(t, f, lights, true)
	var hits int
	for _, count := range f.counts {
		hits += int(count)
	}
	if int(calls.Load()) != hits {
		t.Fatalf("sampled %d times for %d front hits", calls.Load(), hits)
	}
	if _, err := NewSampled(faces, 3, directions, func(int, matrix.Float, matrix.Float) matrix.Vec3 { return matrix.Vec3{2, 0, 0} }); err == nil {
		t.Fatal("accepted invalid donor response")
	}
}

func TestInvalid(t *testing.T) {
	nan := matrix.Float(math.NaN())
	for _, p := range [][2]int{{0, 2}, {2, -1}, {128, 4096}, {100000, 1}, {1, 4097}} {
		if _, err := New(facing(), p[0], p[1]); err == nil {
			t.Errorf("accepted %v", p)
		}
	}
	if _, err := New(make([]Triangle, 22000), 1, 1); err == nil {
		t.Error("accepted site overflow")
	}
	for _, bad := range []Triangle{{}, {P: [3]matrix.Vec3{{nan, 0, 0}, {0, 1, 0}, {1, 0, 0}}}, {P: facing()[0].P, Albedo: matrix.Vec3{0, 0, 1.01}}} {
		if _, err := New([]Triangle{bad}, 1, 1); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
	f := field(t, facing(), 8)
	valid := []Point{{Radiance: matrix.Vec3One(), Constant: 1}}
	before := slices.Clone(sample(t, f, valid, true))
	for _, bad := range [][]Point{make([]Point, 33), {{Position: matrix.Vec3{nan, 0, 0}}}, {{Constant: -1}}, {{Quadratic: nan}}, {{Radiance: matrix.Vec3{0, 0, -1}}}, {{ClusterRange: nan}}} {
		if _, changed, err := f.Update(bad); changed || err == nil {
			t.Errorf("accepted %v", bad)
		}
		if !slices.Equal(before, sample(t, f, valid, false)) {
			t.Fatal("invalid input replaced valid result")
		}
	}
	if f.Bytes() < len(f.hits)*16 {
		t.Fatal("missing retained hit storage")
	}
	if allocs := testing.AllocsPerRun(100, func() { _, _, _ = f.Update(valid) }); allocs != 0 {
		t.Errorf("allocations during reuse: %g", allocs)
	}
}
