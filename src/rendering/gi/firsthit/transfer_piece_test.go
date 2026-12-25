// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"math"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func TestPieceTransferPartition(t *testing.T) {
	f, m, q := transferRoom()
	// Both the receiver and the only donor are on triangles that span
	// the divider. A valid hit on the left cannot borrow from the right.
	q[0].U -= 1. / 64
	donors := []Query{{Face: 1, U: .5, V: .25 + 1./64}}
	lamp := incident.Source{Position: matrix.Vec3{1, 0, .5}, Radiance: matrix.Vec3One(), Constant: 1}
	for _, sealed := range []bool{false, true} {
		if sealed {
			f = append(f,
				incident.Triangle{P: [3]matrix.Vec3{{0, -32, 0}, {0, 32, 0}, {0, 32, 1}}},
				incident.Triangle{P: [3]matrix.Vec3{{0, -32, 0}, {0, 32, 1}, {0, -32, 1}}})
			m = append(m, m[0], m[0])
		}
		x, err := NewPieceTransfer(f, m, q, donors)
		if err != nil {
			t.Fatal(err)
		}
		if x.Donors() != 1 || len(x.links) != 32 || (x.Unsupported() > 0) != sealed {
			t.Fatal(x.Donors(), x.links, x.Unsupported())
		}
		apply := func(change bool, lights ...incident.Source) matrix.Vec3 {
			t.Helper()
			v, updated, err := x.Update(lights)
			if err != nil || updated != change || len(v) != 1 {
				t.Fatal(v, updated, err)
			}
			return v[0]
		}
		lit := apply(true, lamp)
		if sealed && lit != (matrix.Vec3{}) || !sealed && (lit[0] <= 0 || lit[0] != 2*lit[1] || lit[2] != 0) {
			t.Fatal(sealed, lit)
		}
		moved := lamp
		moved.Position[2] = -1
		if apply(false, lamp) != lit || apply(true, moved) != (matrix.Vec3{}) || apply(true, lamp) != lit ||
			apply(true) != (matrix.Vec3{}) || apply(true, lamp) != lit {
			t.Fatal("lamp shadow, reuse, blackout or restoration")
		}
	}
}

func TestPieceTransferLimits(t *testing.T) {
	f, m, q := transferRoom()
	donor := Query{Face: 1, U: .5, V: .25}
	for _, bad := range [][]Query{nil, make([]Query, pieceDonors+1), {{Face: 2}}, {{U: .75, V: .5}}, {{V: matrix.Float(math.NaN())}}} {
		if x, err := NewPieceTransfer(f, m, q, bad); x != nil || err == nil {
			t.Fatal("accepted invalid basis")
		}
	}
	if x, err := NewPieceTransfer(f, m, make([]Query, pieceRows+1), []Query{donor}); x != nil || err == nil {
		t.Fatal("accepted excess rows")
	}
	if _, err := DevicePieceTransferPush(nil, 1024, 1025); err == nil {
		t.Fatal("accepted excess pixels")
	}
	// Only the very last donor is on the lit face. Every ray must carry
	// ID 65535, including both halves of the last pair on the last row.
	basis := slices.Repeat(q, pieceDonors)
	basis[len(basis)-1] = donor
	rows := slices.Repeat(q, MaxQueries+1)
	start := time.Now()
	x, err := NewPieceTransfer(f, m, rows, basis)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("faces=%d donors=%d rows=%d bytes=%d construction=%v", len(f), x.Donors(), len(rows), x.Bytes(), time.Since(start))
	if x.Donors() != pieceDonors || x.Unsupported() != 0 || len(x.links) != 32*len(rows) {
		t.Fatal(x.Donors(), x.Unsupported(), len(x.links))
	}
	for i, id := range x.links {
		if id != 65535 {
			t.Fatalf("link %d = %d", i, id)
		}
	}
	lights := []incident.Source{{Position: matrix.Vec3{0, 0, .5}, Radiance: matrix.Vec3One(), Constant: 1}}
	if v, changed, err := x.Update(lights); err != nil || !changed || len(v) != len(rows) || v[len(rows)-1][0] <= 0 {
		t.Fatal("failed CPU update", err)
	}
	if matrix.FloatBits != 32 {
		return
	}
	const width, height = 1024, 1024
	taps := make([]uint32, len(rows))
	for i := range taps {
		taps[i] = uint32(width*height - len(rows) + i)
	}
	data, err := NewDeviceTransfer(x, f, taps, width, height)
	if err != nil {
		t.Fatal(err)
	}
	p, err := DevicePieceTransferPush(lights, width, height)
	if err != nil || p[1] != 2*width*height || p[2] != 1 {
		t.Fatal(p, err)
	}
	h := data[p[1]:][:12]
	if h[0] != 65535 || int(h[1]) != len(rows) || data[h[8]-1] != 0xffffffff ||
		data[h[9]-1] != width*height-1 || len(data) != int(h[9])+4*65536 {
		t.Fatal("invalid large field", h)
	}
}

func TestPackDeviceTransfer(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("device transfer requires FP32")
	}
	f, m, q := transferRoom()
	x, err := NewPieceTransfer(f, m, q, []Query{{Face: 1, U: .5, V: .25}})
	if err != nil {
		t.Fatal(err)
	}
	taps := []uint32{5}
	want, err := NewDeviceTransfer(x, f, taps, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	pack := func(allocate func(int) []uint32) error {
		return PackDeviceTransfer(x, f, taps, 2, 3, allocate)
	}
	var got []uint32
	err = pack(func(n int) []uint32 {
		got = slices.Repeat([]uint32{0xdeadbeef}, n)
		return got
	})
	if err != nil || !slices.Equal(got, want) {
		t.Fatal("dirty destination disagrees with zeroed storage", err)
	}
	if pack(nil) == nil || pack(func(int) []uint32 { return nil }) == nil ||
		pack(func(n int) []uint32 { return got[:n-1] }) == nil {
		t.Fatal("accepted invalid allocation")
	}
	x.links[len(x.links)-1] = 2
	if err := pack(func(int) []uint32 {
		t.Fatal("allocated before validating links")
		return nil
	}); err == nil {
		t.Fatal("accepted invalid link")
	}
}
