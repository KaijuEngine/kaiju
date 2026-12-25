// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// Emulate the shader's 5:7 expansion independently of CPU prefix sums.
func intervalDeviceMass(word uint32) float32 {
	e, m := word>>27, word>>20&127
	if e == 0 {
		return float32(m) * 0x1p-37
	}
	return math.Float32frombits((e+96)<<23 | m<<16)
}

func TestDeviceIntervalMass(t *testing.T) {
	for code := range uint32(4096) {
		w := code<<20 | 0xfffff
		if float64(intervalDeviceMass(w)) != intervalMass(w) {
			t.Fatal("incorrect shader mass", code)
		}
	}
}

func TestDeviceIntervalTransfer(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("device transfer requires FP32")
	}
	if len(IntervalTransferShader) < 20 || len(IntervalTransferShader)%4 != 0 || binary.LittleEndian.Uint32(IntervalTransferShader) != 0x07230203 ||
		bytes.Equal(IntervalTransferShader, PacketTransferShader) || bytes.Equal(IntervalTransferShader, DeviceTransferShader) {
		t.Fatal("missing interval compute variant")
	}
	f, m, q := transferRoom()
	basis := make([]Query, 16384)
	for i := range basis {
		basis[i] = Query{Face: 1, U: .5, V: .25 + matrix.Float(i%64-32)/4096}
	}
	// Include empty rows, interspersed padding, the final donor and
	// full-length runs. Rows need not be in atlas texel order.
	taps := []uint32{7, 4, 0, 2}
	offsets := []uint32{0, 0, 3, 4, 1028}
	words := make([]uint32, 1028)
	words[0] = 30<<27 | 63<<14
	words[2] = 29<<27 | 16383
	words[3] = 31<<27 | 63<<14 | 16320
	for i := range 1024 {
		words[4+i] = 21<<27 | 15<<14 | uint32(i*16)
	}
	var data []uint32
	err := PackIntervalTransfer(f, m, basis, taps, 4, 2, offsets, words, func(n int) []uint32 {
		data = make([]uint32, n)
		for i := range data {
			data[i] = ^uint32(0)
		}
		return data
	})
	if err != nil {
		t.Fatal(err)
	}
	push, err := DevicePieceTransferPush(nil, 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	h := data[push[1]:][:12]
	payload := h[7] + h[1] + 1
	if !slices.Equal(h[:4], []uint32{16384, 4, 3, 2}) || h[7] != h[6]+15*h[0] || h[10] != 0 || h[11] != uint32(len(words)) ||
		h[8] != payload+h[11] || h[9] != h[8]+h[1] || int(h[9]+4*(h[0]+1)) != len(data) ||
		!slices.Equal(data[h[7]:payload], offsets) || !slices.Equal(data[payload:h[8]], words) || !slices.Equal(data[h[8]:h[9]], taps) {
		t.Fatal("layout", h)
	}
	for _, region := range [][]uint32{data[:push[1]], data[h[9]:]} {
		for _, v := range region {
			if v != 0 {
				t.Fatal("dirty output or scratch")
			}
		}
	}
	cpu, err := NewIntervalRanges(f, m, slices.Repeat(q, len(taps)), basis, offsets, words)
	if err != nil {
		t.Fatal(err)
	}
	for i, d := range cpu.donors {
		src := data[int(h[6])+15*i:]
		for j, want := range []matrix.Vec3{d.point, d.normal, d.origin, d.diffuse, d.emission} {
			if replayXYZ(src[3*j:]) != replayVec(want) {
				t.Fatal("changed donor or material", i, j)
			}
		}
	}
	// Reuse exact current donor signals, including the zero sentinel,
	// to compare only the device range/address arithmetic to selector 21.
	lamp := incident.Source{Position: matrix.Vec3{.25, 0, .5}, Radiance: matrix.Vec3One(), Constant: 1}
	for _, lights := range [][]incident.Source{{lamp}, nil} {
		want, _, err := cpu.Update(lights)
		if err != nil {
			t.Fatal(err)
		}
		for i, v := range cpu.radiance {
			put3(data[int(h[9])+4*i:], v)
		}
		for i, expected := range want {
			link := h[7] + uint32(i)
			var actual matrix.Vec3
			for _, w := range data[payload+data[link] : payload+data[link+1]] {
				if w == 0 {
					continue
				}
				start, n := h[9]+4*(1+w&16383), 1+(w>>14&63)
				var sum matrix.Vec3
				for j := range n {
					sum.AddAssign(matrix.Vec3(replayXYZ(data[start+4*j:])))
				}
				actual.AddAssign(sum.Scale(matrix.Float(intervalDeviceMass(w) / float32(n))))
			}
			if actual.Subtract(expected).Length() > 1e-5*expected.Length() || (actual == (matrix.Vec3{})) != (i == 0 || lights == nil) {
				t.Fatalf("row %d got %v want %v", i, actual, expected)
			}
		}
	}
}

func TestDeviceIntervalRejects(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("device transfer requires FP32")
	}
	f, m, q := transferRoom()
	basis := []Query{q[0], {Face: 1}, q[0]}
	taps := []uint32{0, 1}
	const one = 31 << 27
	reject := func(offsets, words []uint32) {
		t.Helper()
		err := PackIntervalTransfer(f, m, basis, taps, 2, 1, offsets, words, func(int) []uint32 {
			t.Fatal("allocated invalid interval data")
			return nil
		})
		if err == nil {
			t.Fatal("accepted malformed intervals")
		}
	}
	reject(nil, nil)
	reject([]uint32{0, 2, 1}, []uint32{one})
	reject([]uint32{0, 1, 2}, []uint32{one})
	reject([]uint32{0, 0, 1}, []uint32{one | 3})
	reject([]uint32{0, 0, 1}, []uint32{one | 2<<14})
	reject([]uint32{0, 0, 1}, []uint32{1})
	reject([]uint32{0, 0, 2}, []uint32{one, 1 << 20})
	reject([]uint32{0, 0, 1025}, make([]uint32, 1025))
	taps[1] = 0
	reject([]uint32{0, 0, 0}, nil)
	taps[1] = 1
	if err := PackIntervalTransfer(f, m, basis, taps, 2, 1, []uint32{0, 0, 0}, nil, func(n int) []uint32 { return make([]uint32, n-1) }); err == nil {
		t.Fatal("accepted short allocation")
	}
}
