// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"kaijuengine.com/matrix"
)

func coldFixture() ([]Triangle, []uint8) {
	// Split a large receiver and two small planar charts across different
	// windows. The middle strip blocks part of the upper rectangle.
	var faces []Triangle
	quad := func(a, u, v matrix.Vec3) {
		b, d := a.Add(u), a.Add(v)
		c := b.Add(v)
		faces = append(faces, Triangle{P: [3]matrix.Vec3{a, b, c}}, Triangle{P: [3]matrix.Vec3{a, c, d}})
	}
	quad(matrix.Vec3{-1, -1, 0}, matrix.Vec3{2, 0, 0}, matrix.Vec3{0, 2, 0})
	quad(matrix.Vec3{-1, -1, 1}, matrix.Vec3{0, 2, 0}, matrix.Vec3{2, 0, 0})
	quad(matrix.Vec3{-2, -2, .5}, matrix.Vec3{0, 4, 0}, matrix.Vec3{2, 0, 0})
	return faces, []uint8{22, 22, 8, 8, 1, 1}
}

func TestColdTraceOrder(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	faces, levels := coldFixture()
	material := func(face int, u, v matrix.Float) matrix.Vec3 {
		return matrix.Vec3{.2 + u*.4, .15 + v*.5, matrix.Float(face+1) / 8}
	}
	build := func(workers int) *Field {
		runtime.GOMAXPROCS(workers)
		f, err := NewGuidedPropagation(faces, levels, 168, material, .25, 16)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	for _, workers := range []int{2, 3, 4, 8} {
		want, got := build(1), build(workers)
		if got.Donors() == 0 || got.Bytes() != want.Bytes() || got.hits != nil || got.sampled != nil || got.counts != nil ||
			!reflect.DeepEqual(got.cache, want.cache) || !reflect.DeepEqual(got.padding, want.padding) || !slices.Equal(got.seams, want.seams) {
			t.Fatalf("construction differs at GOMAXPROCS=%d", workers)
		}
		lamp := Point{Position: matrix.Vec3{.6, .3, .45}, Radiance: matrix.Vec3One(), Constant: 1}
		moved := lamp
		moved.Position[0] += .07
		for i, lights := range [][]Point{{lamp}, {moved}, {moved}, nil, {lamp}} {
			a, ca, ea := got.Advance(lights)
			b, cb, eb := want.Advance(lights)
			if ea != nil || eb != nil || ca != cb || !slices.Equal(a, b) {
				t.Fatalf("update %d differs at GOMAXPROCS=%d", i, workers)
			}
		}
	}
}

func TestColdLimits(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(4))
	for d := 1; d <= 4096; d++ {
		w := coldRows(65536, d, 512, true)
		if w*d > 8192 || d <= 512 && w < 6 || d > 512 && w != 1 {
			t.Fatalf("invalid scratch window for %d directions", d)
		}
	}
	if coldRows(511, 168, 20, true) != 1 || coldRows(512, 168, 513, true) != 1 || coldRows(512, 168, 10, false) != 1 {
		t.Fatal("unexpected batched path")
	}
	// Exercise both error exits while other workers own pending slots.
	var calls atomic.Int32
	bad := func(int, matrix.Float, matrix.Float) matrix.Vec3 {
		if calls.Add(1) == 2500 {
			return matrix.Vec3{-1, 0, 0}
		}
		return matrix.Vec3One()
	}
	faces, levels := coldFixture()
	if f, err := NewGuidedPropagation(faces, levels, 168, bad, .25, 16); f != nil || err == nil || !strings.Contains(err.Error(), "invalid sampled") {
		t.Fatal("expected material rejection", err)
	}
	if f, err := NewGuidedPropagation(facing(), []uint8{44, 2}, 224, nil, .0001, 16); f != nil || err == nil || !strings.Contains(err.Error(), "donor capacity") {
		t.Fatal("expected donor overflow rejection", err)
	}
}

func TestColdEmissionWindows(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	faces, levels := coldFixture()
	emit := func(face int, u, v matrix.Float) matrix.Vec3 {
		return matrix.Vec3{matrix.Float(face + 1), u + .5, v + .1}
	}
	build := func() *Field {
		f, err := buildSources(faces, levels, 168, nil, true, true, .25, true, emit)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	a := build()
	runtime.GOMAXPROCS(4)
	b := build()
	if len(a.emitted) == 0 || !slices.Equal(a.emitted, b.emitted) || a.Bytes() != b.Bytes() {
		t.Fatal("parallel window changed per-site emission")
	}
}
