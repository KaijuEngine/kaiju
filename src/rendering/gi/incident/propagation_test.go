// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

func TestPropagationOrders(t *testing.T) {
	lower := Triangle{P: [3]matrix.Vec3{{-2, -2, 0}, {2, -2, 0}, {0, 4, 0}}, Albedo: matrix.Vec3{.8, .5, 0}}
	upper := Triangle{P: [3]matrix.Vec3{{-2, -2, 1}, {0, 4, 1}, {2, -2, 1}}, Albedo: matrix.Vec3{.8, .5, 0}}
	wall := lower
	wall.Albedo = matrix.Vec3{}
	for i := range wall.P {
		wall.P[i][2] = .25
	}
	lamp := []Point{{Position: matrix.Vec3{0, 0, .6}, Radiance: matrix.Vec3One(), Constant: 1}}
	build := func(depth int, faces ...Triangle) *Field {
		t.Helper()
		levels := make([]uint8, len(faces))
		for i := range levels {
			levels[i] = 3
		}
		f, err := NewPropagation(faces, levels, 128, nil, .15, depth)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	for _, n := range []int{0, 17} {
		if _, err := NewPropagation([]Triangle{lower}, []uint8{3}, 128, nil, .15, n); err == nil {
			t.Fatal("accepted invalid order")
		}
	}
	one := build(1, lower, upper)
	compact, err := NewCompactLevels([]Triangle{lower, upper}, []uint8{3, 3}, 128, nil, .15, true)
	if err != nil {
		t.Fatal(err)
	}
	prev := sample(t, one, lamp, true)
	if !slices.Equal(prev, sample(t, compact, lamp, true)) {
		t.Fatal("first order differs")
	}
	for _, depth := range []int{2, 4, 16} {
		f := build(depth, lower, upper)
		if f.Bytes() <= one.Bytes() {
			t.Fatal("missing propagation ledger")
		}
		got := slices.Clone(sample(t, f, lamp, true))
		center := gi.Index(3, 1, 1)
		if !(got[center][0] > prev[center][0]) {
			t.Fatalf("order %d: no extra energy: %v", depth, got[center])
		}
		for i, v := range got {
			if v[2] != 0 || v[0] < prev[i][0] || v[1] < prev[i][1] || !within(v, 0, matrix.Float(depth)/math.Pi*2) {
				t.Fatalf("bad output %v", v)
			}
		}
		for _, tap := range f.cache.propagation.taps {
			sum := tap.weight[0] + tap.weight[1] + tap.weight[2]
			if !(sum >= 0 && sum <= 1.000001) {
				t.Fatalf("invalid gain %v", tap)
			}
		}
		if !slices.Equal(got, sample(t, f, lamp, false)) {
			t.Fatal("stationary drift")
		}
		if _, _, err := f.Update([]Point{{Constant: -1}}); err == nil {
			t.Fatal("accepted invalid light")
		}
		if !slices.Equal(got, sample(t, f, lamp, false)) {
			t.Fatal("invalid light damaged field")
		}
		dark(t, sample(t, f, nil, true))
		if !slices.Equal(got, sample(t, f, lamp, true)) {
			t.Fatal("stale return")
		}
		sealed := build(depth, lower, upper, wall)
		dark(t, sample(t, sealed, lamp, true)[:gi.Stride(3)])
		t.Logf("depth %d, center %v, retained bytes %d", depth, got[center], f.Bytes())
		prev = got
	}
}

// A unity-gain closed row cannot use unbounded temporal feedback. A
// contractive one can retain the approximation without periodic resets.
func TestPropagationDecay(t *testing.T) {
	p := propagation{taps: []donorTap{{weight: matrix.Vec3{1, 0, 0}}}, scratch: make([]matrix.Vec3, 1), scale: []matrix.Vec3{matrix.Vec3One()}}
	c := donorCache{rows: [][]weightedDonor{{{reflectance: matrix.Vec3{1, .5, .3}}}}, donors: make([]hit, 1), radiance: make([]matrix.Vec3, 1)}
	if p.decays(&c) {
		t.Fatal("accepted a non-decaying channel")
	}
	c.rows[0][0].reflectance[0] = .95
	if !p.decays(&c) {
		t.Fatal("missed decay after several transfers")
	}
}

func TestOpeningClipsOnlySupportedStrips(t *testing.T) {
	p := areaPatch{a: matrix.Vec3{-2, -2, 2}, u: matrix.Vec3{4, 0, 0}, v: matrix.Vec3{0, 4, 0}, area: 16, rect: true}
	b := areaPatch{a: matrix.Vec3{-1, -1, 1}, u: matrix.Vec3{1.6, 0, 0}, v: matrix.Vec3{0, 2, 0}, rect: true}
	guided := throughOpening(p, matrix.Vec3{}, []areaPatch{b})
	if matrix.Abs(guided.area-3.2) > 1e-5 || matrix.Abs(guided.a[0]-1.2) > 1e-5 {
		t.Fatal(guided)
	}
	b.v[1] = 1.99
	if throughOpening(p, matrix.Vec3{}, []areaPatch{b}) != p {
		t.Fatal("removed a partially visible strip")
	}
	b.v[1] = 2
	b.u[2] = .05
	if throughOpening(p, matrix.Vec3{}, []areaPatch{b}) != p {
		t.Fatal("removed a tilted strip")
	}
	b.u[2] = 0
	b.a[2] = 3
	if throughOpening(p, matrix.Vec3{}, []areaPatch{b}) != p {
		t.Fatal("removed a strip behind the donor")
	}
}
