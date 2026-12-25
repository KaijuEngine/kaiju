// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestPacketTransferMass(t *testing.T) {
	// Compare exact row accounting to the shader's binary32 expansion,
	// including the smallest subnormal and exponent 31.
	for code := range uint32(2048) {
		word := code<<21 | 0x1fffff
		e, m := code>>6, code&63
		v := math.Float32frombits((e+96)<<23 | m<<17)
		if e == 0 {
			v = float32(m) * 0x1p-36
		}
		if float64(v) != float64(packetUnits(word))*0x1p-36 {
			t.Fatal(code, v, packetUnits(word))
		}
	}
}

func TestPacketTransfer(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("device transfer requires FP32")
	}
	if len(PacketTransferShader)%4 != 0 || len(PacketTransferShader) < 20 ||
		binary.LittleEndian.Uint32(PacketTransferShader) != 0x07230203 || bytes.Equal(PacketTransferShader, DeviceTransferShader) {
		t.Fatal("invalid packet shader")
	}
	f, m, _ := transferRoom()
	basis := make([]Query, 9)
	for i := range basis {
		basis[i] = Query{Face: uint32(1 - i%2), U: matrix.Float(i) / 16, V: .25}
	}
	m[1].Paint[1] = matrix.Vec3{}
	taps := []uint32{2, 0}
	for _, stride := range []int{128, 384} {
		m[0] = ConstantFace(matrix.Vec3{}, matrix.Vec3{0, 0, matrix.Float(stride)})
		var words []uint32
		allocate := func(n int) []uint32 {
			words = make([]uint32, n)
			for i := range words {
				words[i] = ^uint32(0)
			}
			return words
		}
		// A half-weight mean of donors 0 and 7 plus half of donor 8.
		// Row two exercises the extreme code for unit weight.
		const a, b, c = uint32(30<<27 | 129<<13), uint32(30<<27 | 1<<13 | 1), uint32(31<<27 | 1<<13)
		fill := func(dst []uint32) error {
			if len(dst) != len(taps)*stride || cap(dst) != len(dst) {
				t.Fatal("exposed adjacent storage")
			}
			for _, x := range dst {
				if x != 0 {
					t.Fatal("uninitialized padding")
				}
			}
			dst[0], dst[stride-1], dst[stride] = a, b, c
			return nil
		}
		if err := PackPacketTransfer(f, m, basis, taps, 3, 1, stride, fill, allocate); err != nil {
			t.Fatal(err)
		}
		push, err := DevicePieceTransferPush(nil, 3, 1)
		if err != nil {
			t.Fatal(err)
		}
		h := words[push[1]:][:12]
		if !slices.Equal(h[:4], []uint32{9, 2, 3, 2}) || h[7] != h[6]+9*15 || h[10] != uint32(stride) ||
			h[8] != h[7]+2*h[10] || !slices.Equal(words[h[8]:h[9]], taps) || len(words) != int(h[9])+40 ||
			words[h[7]] != a || words[h[8]-h[10]-1] != b || words[h[8]-h[10]] != c {
			t.Fatal("packet layout", h)
		}
		for _, part := range [][]uint32{words[:push[1]], words[h[9]:]} {
			for _, x := range part {
				if x != 0 {
					t.Fatal("nonzero scratch or image")
				}
			}
		}
		for i, q := range basis {
			src := words[int(h[6])+15*i:]
			p := f[q.Face].P
			want := p[0].Scale(1 - q.U - q.V).Add(p[1].Scale(q.U)).Add(p[2].Scale(q.V))
			rho, emission := m[q.Face].Sample(q.U, q.V)
			if replayXYZ(src) != replayVec(want) || replayXYZ(src[9:]) != replayVec(rho) || replayXYZ(src[12:]) != replayVec(emission) ||
				(replayXYZ(src[6:])[2] > float32(want[2])) != (q.Face == 0) {
				t.Fatal("basis order, lift or material", i)
			}
		}
	}
}

func TestPacketTransferRejects(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("device transfer requires FP32")
	}
	f, m, q := transferRoom()
	taps := []uint32{1, 0}
	alloc := func(n int) []uint32 { return make([]uint32, n) }
	errFill := errors.New("failed fill")
	fail := func([]uint32) error { return errFill }
	if err := PackPacketTransfer(f, m, q, taps, 2, 1, 128, fail, alloc); !errors.Is(err, errFill) {
		t.Fatal(err)
	}
	check := func(basis []Query, taps []uint32, stride int, words ...uint32) {
		t.Helper()
		fill := func(s []uint32) error { copy(s, words); return nil }
		if err := PackPacketTransfer(f, m, basis, taps, 2, 1, stride, fill, alloc); err == nil {
			t.Fatal("invalid packet accepted", basis, taps, stride, words)
		}
	}
	const unit = uint32(31<<27 | 1<<13)
	check(q, taps, 128, 1<<13)             // no mass
	check(q, taps, 128, 31<<27)            // no mask
	check(q, taps, 128, unit|1)            // nonexistent packet
	check(q, taps, 128, unit|2<<13)        // valid packet, nonexistent member
	check(q, taps, 128, unit|1<<21)        // above unit
	check(q, taps, 128, unit, 1<<21|1<<13) // excess of one subnormal step
	check(nil, taps, 128)
	check(q, []uint32{0, 0}, 128)
	check(q, []uint32{2}, 128)
	check(q, taps, 32)
	check([]Query{{U: 1, V: .5}}, taps, 128)
	check([]Query{{Face: 2}}, taps, 128)
	m[0] = ConstantFace(matrix.Vec3{}, matrix.Vec3{deviceRadianceLimit + 1, 0, 0})
	check(q, taps, 128)
}
