// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"math"
	"slices"
	"sync/atomic"
	"testing"

	"kaijuengine.com/matrix"
)

func TestCompactWorkCoverage(t *testing.T) {
	c := donorCache{rows: make([][]weightedDonor, 1)}
	for _, n := range []int{0, 1, 127, 128, 129, 256, 6228, 10026} {
		seen := make([]atomic.Uint32, n)
		c.execute(n, func(start, end int) {
			for i := start; i < end; i++ {
				seen[i].Add(1)
			}
		})
		for i := range seen {
			if seen[i].Load() != 1 {
				t.Fatalf("size %d, item %d ran %d times", n, i, seen[i].Load())
			}
		}
	}
}

func TestSharedEmptyHemisphere(t *testing.T) {
	faces := facing()[:1]
	levels := []uint8{3}
	dense, err := NewAreaLevels(faces, levels, 32, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := dense.ShareDonors(.35); err != nil {
		t.Fatal(err)
	}
	compact, err := NewCompactLevels(faces, levels, 32, nil, .35, true)
	if err != nil {
		t.Fatal(err)
	}
	lights := []Point{{Position: matrix.Vec3{0, 0, .5}, Radiance: matrix.Vec3One(), Constant: 1}}
	for _, f := range []*Field{dense, compact} {
		if f.Donors() != 0 {
			t.Fatal("an isolated triangle must have no donors")
		}
		for _, changed := range []bool{true, false} {
			for _, value := range sample(t, f, lights, changed) {
				if value != (matrix.Vec3{}) {
					t.Fatalf("unexpected light from an empty hemisphere %v", value)
				}
			}
		}
	}
}

func TestCompactVisibility(t *testing.T) {
	faces := facing()
	levels := []uint8{3, 3}
	material := func(face int, u, v matrix.Float) matrix.Vec3 {
		return matrix.Vec3{u, v, matrix.Float(face)}
	}
	for _, refined := range []bool{false, true} {
		dense, err := newField(faces, levels, 168, material, true, refined)
		if err != nil {
			t.Fatal(err)
		}
		if err := dense.ShareDonors(.35); err != nil {
			t.Fatal(err)
		}
		f, err := NewCompactLevels(faces, levels, 168, material, .35, refined)
		if err != nil {
			t.Fatal(err)
		}
		if f.Donors() != dense.Donors() || f.Bytes() >= dense.Bytes() || f.hits != nil || f.sampled != nil {
			t.Fatalf("unexpected compact field: donors=%d bytes=%d dense=%d", f.Donors(), f.Bytes(), dense.Bytes())
		}
		if f.ShareDonors(0) == nil || !math.IsNaN(f.DonorError()) {
			t.Fatal("exact hits are unavailable")
		}
		lamp := Point{Position: matrix.Vec3{0, 0, .25}, Radiance: matrix.Vec3One(), Constant: 1}
		moved := lamp
		moved.Position[0] = .6
		for i, lights := range [][]Point{{lamp}, {moved}, {moved}, nil, {lamp}} {
			got := sample(t, f, lights, i != 2)
			want := sample(t, dense, lights, i != 2)
			if !slices.Equal(got, want) || (lights != nil && got[0][2] <= 0) {
				t.Fatalf("compact mismatch refined=%v step=%d", refined, i)
			}
		}
	}
	for _, cell := range []matrix.Float{0, -1, matrix.Float(math.NaN())} {
		if _, err := NewCompactLevels(faces, levels, 168, material, cell, false); err == nil {
			t.Fatalf("invalid cell %v", cell)
		}
	}
}
