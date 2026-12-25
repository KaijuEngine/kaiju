// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"math"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func TestIntervalMass(t *testing.T) {
	for i := range 1 << 12 {
		exponent, fraction := i>>7, i&127
		want := math.Ldexp(float64(fraction), -37)
		if exponent != 0 {
			want = math.Ldexp(float64(128+fraction), exponent-38)
		}
		if got := intervalMass(uint32(i)<<20 | 0xfffff); got != want {
			t.Fatalf("code %d: got %g want %g", i, got, want)
		}
	}
}

func TestIntervalTransfer(t *testing.T) {
	f, m, q := transferRoom()
	// The first 16320 donors are very bright but have no links. A
	// float32 cumulative sum loses the entire signal under test.
	m[0] = ConstantFace(matrix.Vec3{}, matrix.Vec3{8192, 8192, 8192})
	basis := slices.Repeat(q, transferDonors)
	start := len(basis) - 64
	for i := range 64 {
		basis[start+i] = Query{Face: 1, U: .5, V: .25 + matrix.Float(i-32)/4096}
	}
	const half, quarter = 30 << 27, 29 << 27
	receivers := slices.Repeat(q, 513)
	words := make([]uint32, len(receivers)*intervalStride)
	for i := range receivers {
		row := words[i*intervalStride:][:intervalStride]
		switch i % 3 {
		case 0:
			row[0] = half | 63<<14 | uint32(start)
			row[95] = quarter | 16383
		case 1:
			row[17] = 1<<20 | 2<<14 | uint32(start)
		}
	}
	x, err := NewIntervalTransfer(f, m, receivers, basis, words)
	if err != nil {
		t.Fatal(err)
	}
	bare := *x
	bare.intervals = nil
	if x.Donors() != len(basis) || x.EdgeCount() != len(words) || x.Unsupported() != 0 ||
		x.Bytes()-bare.Bytes() != 4*cap(words)+24*(len(basis)+1)+int(unsafe.Sizeof(intervalRows{})) {
		t.Fatal("storage", x.Donors(), x.EdgeCount(), x.Bytes())
	}
	lamp := incident.Source{Position: matrix.Vec3{.3, 0, .5}, Radiance: matrix.Vec3One(), Constant: 1}
	apply := func(change bool, lights ...incident.Source) []matrix.Vec3 {
		t.Helper()
		v, changed, err := x.Update(lights)
		if err != nil || change != changed || len(v) != len(receivers) {
			t.Fatal("update", changed, len(v), err)
		}
		return v
	}
	lit := slices.Clone(apply(true, lamp))
	for i, got := range lit {
		var want matrix.Vec3
		for c := range 3 {
			var sum float64
			switch i % 3 {
			case 0:
				for _, s := range x.radiance[1+start:] {
					sum += float64(s[c]) * .5 / 64
				}
				sum += float64(x.radiance[16384][c]) * .25
			case 1:
				for _, s := range x.radiance[1+start:][:3] {
					sum += float64(s[c]) * 0x1p-37 / 3
				}
			}
			want[c] = matrix.Float(sum)
			if math.Abs(float64(got[c])-sum) > sum*2e-6 {
				t.Fatalf("row %d channel %d got %g want %g", i, c, got[c], sum)
			}
		}
		if i%3 != 2 && want[0] <= 0 {
			t.Fatal("missing donor signal", i)
		}
	}
	if !slices.Equal(lit, apply(false, lamp)) {
		t.Fatal("changed during reuse")
	}
	dark := make([]matrix.Vec3, len(receivers))
	moved := lamp
	moved.Position[2] = -1 // the original receiver blocks all donor-to-lamp segments
	if !slices.Equal(dark, apply(true, moved)) || !slices.Equal(lit, apply(true, lamp)) ||
		!slices.Equal(dark, apply(true)) || !slices.Equal(lit, apply(true, lamp)) {
		t.Fatal("occlusion, blackout, or restoration")
	}
	moved = lamp
	moved.Radiance[0] = 1e9
	if v, _, err := x.Update([]incident.Source{moved}); err == nil || v != nil || !slices.Equal(lit, apply(true, lamp)) {
		t.Fatal("publication overflow or stale result after failed update")
	}
}

func TestIntervalTransferRejects(t *testing.T) {
	f, m, q := transferRoom()
	d := Query{Face: 1, U: .5, V: .25}
	basis := []Query{d, q[0], d}
	words := make([]uint32, intervalStride)
	reject := func(receivers, donors []Query, w []uint32) {
		t.Helper()
		if x, err := NewIntervalTransfer(f, m, receivers, donors, w); err == nil || x != nil {
			t.Fatal("accepted invalid interval transfer")
		}
	}
	reject(q, nil, words)
	reject(q, make([]Query, transferDonors+1), words)
	reject(q, []Query{{Face: 2}}, words)
	reject(q, []Query{{U: .6, V: .6}}, words)
	reject([]Query{{V: matrix.Float(math.NaN())}}, basis, words)
	reject(q, basis, words[:95])
	reject(nil, basis, nil)
	const one = 31 << 27
	for _, w := range []uint32{1, one | 3, one | 1<<14 | 2, one | 2<<14, one | 1<<20} {
		words[0] = w
		reject(q, basis, words)
	}
	words[0], words[95] = one, 1<<20
	reject(q, basis, words) // one subnormal over the unit bound
	words[95] = 0
	if _, err := NewIntervalTransfer(f, m, q, basis, words); err != nil {
		t.Fatal("unit gain", err)
	}
}

func TestIntervalPages(t *testing.T) {
	f, m, q := transferRoom()
	m[1] = ConstantFace(matrix.Vec3{}, matrix.Vec3{1, 0, 1})
	basis := slices.Repeat([]Query{{Face: 1, U: .5, V: .25}}, 600)
	receivers := slices.Repeat(q, 513)
	offsets := make([]uint32, 514)
	words := make([]uint32, 257)
	for i := range words {
		words[i] = 31<<27 | uint32(i)
		offsets[i] = uint32(i)
	}
	for i := 257; i <= 512; i++ {
		offsets[i] = 256
	}
	offsets[513] = 257
	pages := [][]uint32{words[:256:256], nil, words[256:]}
	test := func(pages [][]uint32) (*Transfer, error) {
		return NewIntervalPages(f, m, receivers, basis, offsets, pages)
	}
	for _, bad := range [][][]uint32{nil, pages[:2], {words[:255], nil, words[255:]}, {words[:256], words[256:], nil}} {
		if _, err := test(bad); err == nil {
			t.Fatal("invalid page extent")
		}
	}
	a, err := test(pages)
	if err != nil || a.EdgeCount() != len(words) {
		t.Fatal(err)
	}
	b, err := NewIntervalRanges(f, m, receivers, basis, offsets, words)
	if err != nil {
		t.Fatal(err)
	}
	for _, changed := range []bool{true, false} {
		x, c, e := a.Update(nil)
		y, d, z := b.Update(nil)
		if e != nil || z != nil || c != changed || d != changed || !slices.Equal(x, y) || x[256] != (matrix.Vec3{}) || x[512][0] != 1 {
			t.Fatal(c, d, e, z)
		}
	}
}

func TestIntervalRanges(t *testing.T) {
	f, m, q := transferRoom()
	receivers := slices.Repeat(q, 4)
	m[1] = ConstantFace(matrix.Vec3{}, matrix.Vec3{1, 0, 1})
	basis := []Query{{Face: 1, U: .5, V: .25}}
	const unit = 31 << 27
	words := make([]uint32, 200)
	for i := range words {
		words[i] = 23 << 27 // 1/256
	}
	words[199] = unit
	build := func(offsets []uint32) (*Transfer, error) {
		return NewIntervalRanges(f, m, receivers, basis, offsets, words)
	}
	for _, offsets := range [][]uint32{nil, {0}, {0, 0, 200, 200}, {1, 1, 1, 200, 200}, {0, 0, 199, 200, 201},
		{0, 100, 100, 100, 199}, {0, 0, 201, 200, 200}, {0, 0, 0, 0, 200}} {
		if v, err := build(offsets); err == nil || v != nil {
			t.Fatal("invalid offsets or excess mass", offsets)
		}
	}
	offsets := []uint32{0, 0, 199, 199, 200}
	x, err := build(offsets)
	if err != nil {
		t.Fatal(err)
	}
	bare := *x
	bare.offsets = nil
	if x.Bytes()-bare.Bytes() != 4*len(offsets) || x.EdgeCount() != len(words) {
		t.Fatal("interval directory accounting")
	}
	got, changed, err := x.Update(nil)
	want := []matrix.Vec3{{}, {199. / 256, 0, 199. / 256}, {}, {1, 0, 1}}
	if err != nil || !changed || !slices.Equal(got, want) {
		t.Fatal("interval ranges", got, changed, err)
	}
	allEmpty, err := NewIntervalRanges(f, m, receivers, basis, make([]uint32, 5), nil)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok, err := allEmpty.Update(nil); err != nil || !ok || !slices.Equal(v, make([]matrix.Vec3, 4)) {
		t.Fatal("empty table", v, ok, err)
	}
}
