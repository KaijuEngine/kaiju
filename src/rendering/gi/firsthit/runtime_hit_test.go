//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestRuntimeHitCache(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("requires FP32")
	}
	if len(RuntimeHitShader) < 20 || len(RuntimeHitShader)%4 != 0 || binary.LittleEndian.Uint32(RuntimeHitShader) != 0x07230203 {
		t.Fatal("missing hit kernel")
	}
	f, m, q := transferRoom()
	var block []uint32
	allocate := func(n int) []uint32 {
		block = make([]uint32, n)
		for i := range block {
			block[i] = ^uint32(0)
		}
		return block
	}
	taps := []uint32{2, 0}
	rows := []Query{q[0], q[len(q)-1]}
	if err := PackRuntimeHits(f, m, rows, taps, 2, 2, allocate); err != nil {
		t.Fatal(err)
	}
	h := block[8:20]
	links := block[h[7]:h[8]]
	if h[1] != 2 || h[10] != 32 || h[11] != 392 || !slices.Equal(taps, block[h[8]:h[9]]) || links[3] != rows[0].Face || links[7] != rows[1].Face {
		t.Fatal(h)
	}
	for i, v := range links[8:h[11]] {
		if v != 0 {
			t.Fatal("stale hit", i, v)
		}
	}
	materials, err := PackMaterials(m)
	if err != nil || !slices.Equal(links[h[11]:], materials) {
		t.Fatal("misplaced material data", err)
	}
	if PackRuntimeHits(f, m, rows, taps, 2, 2, func(int) []uint32 { return nil }) == nil || PackRuntimeHits(f, m, rows, []uint32{1, 1}, 2, 2, allocate) == nil {
		t.Fatal("missing allocation or alias accepted")
	}
	rows[0].Face = ^uint32(0)
	if PackRuntimeHits(f, m, rows, taps, 2, 2, allocate) == nil {
		t.Fatal("invalid face accepted")
	}
}

func TestBalanceCache(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("requires FP32")
	}
	f, m, q := transferRoom()
	var block []uint32
	alloc := func(n int) []uint32 {
		block = make([]uint32, n)
		for i := range block {
			block[i] = ^uint32(0)
		}
		return block
	}
	taps := []uint32{0, 2}
	rows := []Query{q[0], q[0]}
	if err := PackBalance(f, m, rows, taps, 2, 2, alloc); err != nil {
		t.Fatal(err)
	}
	h := block[8:20]
	if h[0] != 1984 || h[1] != 2 || h[3] != uint32(len(f)) || h[11] != uint32(164*2+len(f)) {
		t.Fatal(h)
	}
	for i, x := range block[h[7]+8 : h[7]+328] {
		if x != 0 {
			t.Fatal("dirty angular hit or mask", i)
		}
	}
	counts := make([]int, len(f))
	for i := range BalanceDonors {
		p := block[int(h[6])+15*i:]
		id := p[3]
		u, v := math.Float32frombits(p[4]), math.Float32frombits(p[5])
		if !(u >= 0 && v >= 0 && u+v <= 1) || p[6] != block[h[7]+328+id] {
			t.Fatal("invalid sample", i, id, u, v)
		}
		counts[id]++
	}
	for i, n := range counts {
		p := f[i].P
		area := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Length() * .5
		density := math.Float32frombits(block[int(h[7])+328+i])
		if n == 0 || density != float32(float64(n)/float64(area)) {
			t.Fatal("unbalanced proposals", i, n, density)
		}
	}
	if PackBalance(f, m, rows, []uint32{0, 0}, 2, 2, alloc) == nil {
		t.Fatal("aliased output")
	}
	if PackBalance(f, m, rows, taps, 2, 2, func(int) []uint32 { return nil }) == nil {
		t.Fatal("missing storage")
	}
}

func TestFlexiblePoolStorage(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("requires FP32")
	}
	f, m, q := transferRoom()
	rows := make([]Query, FlexibleRows+1)
	taps := make([]uint32, len(rows))
	for i := range rows {
		rows[i], taps[i] = q[0], uint32(i)
	}
	var block []uint32
	alloc := func(n int) []uint32 {
		block = make([]uint32, n)
		for i := range block {
			block[i] = ^uint32(0)
		}
		return block
	}
	if PackFlexible(f, m, rows, taps, 256, 256, alloc) == nil || block != nil {
		t.Fatal("over-capacity pool accepted")
	}
	for _, n := range []int{1, 40000, 40001, FlexibleRows} {
		if err := PackFlexible(f, m, rows[:n], taps[:n], 256, 256, alloc); err != nil {
			t.Fatal(n, err)
		}
		h := block[2*256*256:]
		limit := int(h[11] - h[3])
		if limit != 164*min(n, 40000) || limit-102*n-1 <= 0 {
			t.Fatal("invalid cursor payload", n, limit)
		}
		for i, x := range block[int(h[7])+4*n : int(h[7])+limit] {
			if x != 0 {
				t.Fatal("dirty pool", n, i)
			}
		}
	}
}

func TestTriangleCubature(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("requires FP32")
	}
	f, m, q := transferRoom()
	for _, n := range []int{1, 3, 17, CubatureDonors / 3} {
		count := 0
		var u, v, uu, uv, vv float64
		integrateCells(f[0], 7, n, func(x Query) {
			a, b := float64(x.U), float64(x.V)
			if x.Face != 7 || !(a > 0 && b > 0 && a+b < 1) {
				t.Fatal("invalid interior node", n, x)
			}
			count++
			u += a
			v += b
			uu += a * a
			uv += a * b
			vv += b * b
		})
		if count != 3*n {
			t.Fatal(n, count)
		}
		for i, value := range []float64{u, v, uu, uv, vv} {
			want := [...]float64{1.0 / 3, 1.0 / 3, 1.0 / 6, 1.0 / 12, 1.0 / 6}
			if math.Abs(value/float64(count)-want[i]) > 1e-7 {
				t.Fatal(n, i, value/float64(count))
			}
		}
	}
	var data []uint32
	allocate := func(n int) []uint32 {
		data = make([]uint32, n)
		for i := range data {
			data[i] = ^uint32(0)
		}
		return data
	}
	if err := PackCubature(f, m, q[:1], []uint32{0}, 1, 1, allocate); err != nil {
		t.Fatal(err)
	}
	h := data[2:14]
	if h[0] != 6144 || h[7]-h[6] != 15*6144 || h[11] != 164+h[3] {
		t.Fatal(h)
	}
	for i, word := range data[h[7]+4 : h[7]+164] {
		if word != 0 {
			t.Fatal("stale angular or sparse mask word", i)
		}
	}
	for i := range 6144 {
		p := data[int(h[6])+i*15:]
		if p[3] >= h[3] || p[6] != data[h[7]+164+p[3]] || !(math.Float32frombits(p[6]) > 0) {
			t.Fatal("mismatched source density", i)
		}
	}
}
