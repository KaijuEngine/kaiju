// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"math"
	"slices"
	"sync/atomic"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func TestDonorCellKeyRange(t *testing.T) {
	seen := make(map[uint64]bool)
	for _, x := range []int64{-32769, -32768, -1, 0, 32767, 32768, 1 << 35} {
		for axis := range 3 {
			k := donorKey{face: 65535, xyz: [3]int64{3, 3, 3}}
			k.xyz[axis] = x
			key, ok := k.compact()
			if ok != (x >= -32768 && x < 32768) || ok && seen[key] {
				t.Fatal("invalid packed cell", k, key, ok)
			}
			if ok {
				seen[key] = true
			}
		}
	}
	b := newDonorBuilder(&Field{surfaces: make([]surface, 1)}, &donorCache{}, 1)
	for i, x := range []matrix.Float{0, 65536, -65536, 65536, 0} {
		if got := b.representative(hit{position: matrix.Vec3{x, 0, 0}}); got != []uint16{0, 1, 2, 1, 0}[i] {
			t.Fatalf("unexpected cell identity for %g: %d", x, got)
		}
	}
}

func TestCompactWindowStorage(t *testing.T) {
	// Three rows from the middle of the field, including an empty one.
	// Reuse the first representative in the last row.
	f := &Field{directions: 4, counts: []uint16{4, 1, 0, 3, 4}, surfaces: make([]surface, 1)}
	c := &donorCache{rows: make([]donorRow, len(f.counts))}
	b := newDonorBuilder(f, c, .5)
	hits := make([]hit, 12)
	hits[8].position[0], hits[10].position[0] = 1, 2
	samples := make([]matrix.Vec3, 12)
	for i := range samples {
		samples[i] = matrix.Vec3{matrix.Float(i), .25, .375}
	}
	if !b.storeRows(1, 4, hits, samples) {
		t.Fatal(b.err)
	}
	clear(samples)
	clear(hits)
	if c.links != 4 || len(c.donors) != 3 || !slices.Equal(c.rows[1].indices, []uint16{0}) ||
		!slices.Equal(c.rows[3].indices, []uint16{1, 0, 2}) ||
		!slices.Equal(c.rows[3].reflectance, []matrix.Vec3{{8, .25, .375}, {9, .25, .375}, {10, .25, .375}}) {
		t.Fatal("window packing changed link identity, weights or order")
	}
	for i, n := range []int{0, 1, 0, 3, 0} {
		r := &c.rows[i]
		if len(r.indices) != n || cap(r.indices) != n || len(r.reflectance) != n || cap(r.reflectance) != n {
			t.Fatalf("row %d shares spare capacity or retains unused directions", i)
		}
	}
	want := int(unsafe.Sizeof(*c)) + cap(c.rows)*int(unsafe.Sizeof(donorRow{})) +
		cap(c.donors)*int(unsafe.Sizeof(hit{})) + 4*(int(unsafe.Sizeof(matrix.Vec3{}))+2)
	if got := c.bytes(); got != want {
		t.Fatalf("retained %d bytes, want %d", got, want)
	}
}

func TestCompactWorkCoverage(t *testing.T) {
	c := donorCache{rows: make([]donorRow, 1)}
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
		if !slices.Equal(f.cache.donors, dense.cache.donors) {
			t.Fatal("compact donor identity differs")
		}
		for site, row := range f.cache.rows {
			start := site * dense.directions
			end := start + int(dense.counts[site])
			if !slices.Equal(row.indices, dense.cache.indices[start:end]) || !slices.Equal(row.reflectance, dense.sampled[start:end]) {
				t.Fatalf("compact links differ at site %d", site)
			}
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
