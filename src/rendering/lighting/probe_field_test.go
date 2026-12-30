// Copyright (c) 2015-present Brent Farris. MIT License.

package lighting

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

var noBlockers = [6]matrix.Float{1, 1, 1, 1, 1, 1}

func testProbeField(t *testing.T) *ProbeField {
	t.Helper()
	// A half-spacing region one cell inside the larger region. Distinct
	// colors expose incorrect normalization, packing and overlap order.
	grids := []ProbeGrid{
		{Origin: matrix.Vec3One(), Spacing: .5, Size: [3]int{5, 5, 5}},
		{Spacing: 1, Size: [3]int{5, 5, 5}},
	}
	f, err := NewProbeField(grids)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 250 {
		c := [4]matrix.Vec3{{0, 0, 2}}
		if i < 125 {
			c = [4]matrix.Vec3{{3, 1, 0}, {.5, 0, 0}, {-1, .25, 0}, {0, 0, 1}}
		}
		if err := f.SetProbe(i, c, noBlockers); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func TestProbeFieldRoundTrip(t *testing.T) {
	f := testProbeField(t)
	raw, err := f.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeProbeField(raw)
	if err != nil || !slices.Equal(got.Words, f.Words) {
		t.Fatalf("round-trip failed: %v", err)
	}
	raw2, err := got.MarshalBinary()
	if err != nil || !bytes.Equal(raw, raw2) {
		t.Fatalf("unstable encoding: %v", err)
	}
	dir, err := ProbeDirectory(raw[:16+2*probeEntryBytes])
	if err != nil {
		t.Fatal(err)
	}
	if len(dir) != 2 || dir[0].Key == dir[1].Key || dir[0].Grid().Spacing != .5 || dir[1].Grid().Spacing != 1 {
		t.Fatal("invalid region index")
	}
	// A later caller may load only the second payload.
	r := dir[1]
	dst := make([]uint32, r.Bytes/4)
	if err := r.Decode(dst, raw[r.Offset:r.Offset+r.Bytes]); err != nil || !slices.Equal(dst, f.Words[len(f.Words)-len(dst):]) {
		t.Fatalf("second region: %v", err)
	}
	for _, tc := range []struct {
		x        matrix.Float
		rgb      matrix.Vec3
		coverage matrix.Float
	}{
		{-1, matrix.Vec3{}, 0},
		{0, matrix.Vec3{}, 0},
		{.5, matrix.Vec3{0, 0, 1}, .5},
		{1, matrix.Vec3{0, 0, 2}, 1},
		{1.25, matrix.Vec3{1, .625, 1}, 1},
		{2, matrix.Vec3{2, 1.25, 0}, 1},
		{2.75, matrix.Vec3{1, .625, 1}, 1},
		{4, matrix.Vec3{}, 0},
	} {
		rgb, w := got.Sample(matrix.Vec3{tc.x, 2, 2}, matrix.Vec3Up())
		if rgb != tc.rgb || w != tc.coverage {
			t.Errorf("x=%v: rgb=%v w=%v", tc.x, rgb, w)
		}
	}
	for _, tc := range []struct{ n, rgb matrix.Vec3 }{
		{matrix.Vec3{1, 0, 0}, matrix.Vec3{3.5, 1, 0}},
		{matrix.Vec3{0, 0, 1}, matrix.Vec3{3, 1, 1}},
		{matrix.Vec3{0, -1, 0}, matrix.Vec3{4, .75, 0}},
	} {
		rgb, _ := got.Sample(matrix.Vec3{2, 2, 2}, tc.n)
		if rgb != tc.rgb {
			t.Errorf("direction %v: got %v want %v", tc.n, rgb, tc.rgb)
		}
	}
}

func TestProbeFieldRejectsAcrossWall(t *testing.T) {
	f, err := NewProbeField([]ProbeGrid{{Spacing: 1, Size: [3]int{4, 4, 4}}})
	if err != nil {
		t.Fatal(err)
	}
	// Red lamp to the left of a sealed wall at x=1.5. Normal tangent to
	// the wall so only visibility can prevent light leaking across it.
	for i := range 64 {
		x := i % 4
		vis := noBlockers
		var c [4]matrix.Vec3
		if x <= 1 {
			c[0][0] = 8
			vis[0] = 1.5 - matrix.Float(x)
		} else {
			vis[1] = matrix.Float(x) - 1.5
		}
		if err := f.SetProbe(i, c, vis); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []matrix.Vec3{{1.7, 1.3, 1.3}, {1.6, 1.7, 1.5}, {1.53, 1.3, 1.7}} {
		rgb, w := f.Sample(p, matrix.Vec3Up())
		if w != 1 || rgb[0] > .08 {
			t.Errorf("red leak at %v: %v coverage=%g", p, rgb, w)
		}
		p[0] = 3 - p[0]
		rgb, w = f.Sample(p, matrix.Vec3Up())
		if w != 1 || rgb[0] < 7.92 {
			t.Errorf("lit side dark at %v: %v coverage=%g", p, rgb, w)
		}
	}
}

func TestProbeFieldRejectsCorruption(t *testing.T) {
	f := testProbeField(t)
	raw, err := f.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	reject := func(buf []byte) {
		t.Helper()
		if _, err := DecodeProbeField(buf); err == nil {
			t.Fatal("accepted damaged GI field")
		}
	}
	for _, n := range []int{0, 4, 15, 16, 96, len(raw) - 1} {
		reject(raw[:n])
	}
	reject(append(slices.Clone(raw), 0))
	for _, n := range []int{0, 4, 8, 12, 16, 52, 96, len(raw) - 1} {
		b := slices.Clone(raw)
		b[n] ^= 0xff
		reject(b)
	}
	// Check that a self-consistent checksum cannot hide a bad dimension,
	// offset, invalid flag or nonfinite half.
	dir, err := ProbeDirectory(raw)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	for _, off := range []int{16, 28, 32, 44, 48, dir[0].Offset, dir[0].Offset + 28} {
		b := slices.Clone(raw)
		le.PutUint32(b[off:], math.MaxUint32)
		r := dir[0]
		le.PutUint32(b[52:], crc32.ChecksumIEEE(b[r.Offset:r.Offset+r.Bytes]))
		le.PutUint32(b[12:], crc32.ChecksumIEEE(b[16:dir[0].Offset]))
		reject(b)
	}
	if err := f.SetProbe(0, [4]matrix.Vec3{{matrix.NaN(), 0, 0}}, noBlockers); err == nil {
		t.Fatal("accepted NaN coefficient")
	}
	if err := f.SetProbe(0, [4]matrix.Vec3{{65505, 0, 0}}, noBlockers); err == nil {
		t.Fatal("accepted overflowing coefficient")
	}
}
