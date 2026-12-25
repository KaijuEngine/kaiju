//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestFreshInputs(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("requires FP32")
	}
	f, m, q := transferRoom()
	rows := []Query{q[0], q[len(q)-1]}
	taps := []uint32{2, 0}
	var block []uint32
	alloc := func(n int) []uint32 {
		block = make([]uint32, n)
		for i := range block {
			block[i] = ^uint32(0)
		}
		return block
	}
	const addr = 0x123456789abcde00
	if err := PackFresh(addr, f, m, rows, taps, 2, 2, alloc); err != nil {
		t.Fatal(err)
	}
	h := block[8:20]
	data := block[h[7]:h[8]]
	if h[0] != 0 || h[1] != 2 || h[10] != 16 || h[11] != 11 || data[0] != 0x9abcde00 || data[1] != 0x12345678 || data[2] > 1 || data[6] != rows[0].Face || data[10] != rows[1].Face || !slices.Equal(taps, block[h[8]:h[9]]) {
		t.Fatal(h)
	}
	mat, err := PackMaterials(m)
	if err != nil || !slices.Equal(data[h[11]:], mat) {
		t.Fatal("misplaced material", err)
	}
	for _, v := range block[:8] {
		if v != 0 {
			t.Fatal("stale output")
		}
	}
	for _, invalid := range []uint64{0, addr + 1} {
		if PackFresh(invalid, f, m, rows, taps, 2, 2, alloc) == nil {
			t.Fatal("invalid address")
		}
	}
	if PackFresh(addr, f, m, rows, taps, 2, 2, func(int) []uint32 { return nil }) == nil || PackFresh(addr, f, m, rows, []uint32{1, 1}, 2, 2, alloc) == nil {
		t.Fatal("missing allocation or alias accepted")
	}
	if err := PackStrata(addr, f, m, rows, taps, 2, 2, alloc); err != nil {
		t.Fatal(err)
	}
	h = block[8:20]
	data = block[h[7]:h[8]]
	if h[11] != 11+2*16*3 || !slices.Equal(data[h[11]:], mat) || !slices.Equal(taps, block[h[8]:h[9]]) {
		t.Fatal("overlap of cached hits with material or output")
	}
	rows[0].Face = ^uint32(0)
	if PackFresh(addr, f, m, rows, taps, 2, 2, alloc) == nil {
		t.Fatal("invalid face accepted")
	}
}
