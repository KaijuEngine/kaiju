// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
)

func TestCompressedPacketRows(t *testing.T) {
	// Include every boundary in the tag and repetition bitmaps and all
	// partial final words. Reuse dirty scratch including for empty rows.
	var src, decoded [128]uint32
	var dst [132]uint32
	var raw, repeated bool
	for n := 0; n <= 128; n++ {
		for _, run := range []int{1, 2, 3, 17, 32, 127, 128} {
			clear(src[:])
			for i := range n {
				j := uint32(i / run)
				src[i] = (j * 3457 & 8191) | (1+j%255)<<13 | (1+j/3)<<21
			}
			meta, size, err := charts.EncodePacketRow(src[:], dst[:])
			if err != nil || meta&0xffffff != 0 || size < 0 || size > 132 ||
				!decodeCompressedRow(meta>>24, dst[:size], &decoded) || decoded != src {
				t.Fatal("roundtrip", n, run, size, meta, err)
			}
			repeated = repeated || meta>>24 > 128
			raw = raw || meta>>24 == 128
			if size > 0 {
				if _, _, err := charts.EncodePacketRow(src[:], dst[:size-1]); err == nil {
					t.Fatal("short destination accepted")
				}
			}
		}
	}
	if !raw || !repeated {
		t.Fatal("missing mode")
	}
	if _, _, err := charts.EncodePacketRow(src[:127], dst[:]); err == nil {
		t.Fatal("short source accepted")
	}
}

func TestCompressedTransfer(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("device transfer requires FP32")
	}
	if len(CompressedTransferShader) < 20 || len(CompressedTransferShader)%4 != 0 ||
		binary.LittleEndian.Uint32(CompressedTransferShader) != 0x07230203 || bytes.Equal(CompressedTransferShader, PacketTransferShader) {
		t.Fatal("invalid compressed module")
	}
	f, m, q := transferRoom()
	const rows = 600
	var taps [rows]uint32
	stream := make([]uint32, rows)
	for i := range rows {
		taps[i] = rows - 1 - uint32(i)
		var row [128]uint32
		for j := range row {
			switch i {
			case 0, rows - 1:
			case 1:
				row[j] = 24<<27 | 1<<13 // 128 equal terms with total mass one
			default:
				row[j] = uint32(j+1)<<21 | 1<<13
			}
		}
		var dst [132]uint32
		meta, n, err := charts.EncodePacketRow(row[:], dst[:])
		if err != nil {
			t.Fatal(err)
		}
		stream[i] = meta | uint32(len(stream)-rows)
		stream = append(stream, dst[:n]...)
	}
	var device []uint32
	alloc := func(n int) []uint32 { device = make([]uint32, n); return device }
	calls, at := 0, 0
	fill := func(dst []uint32) error {
		if calls == 0 && len(dst) != rows || len(dst) > 65536 || len(dst) != cap(dst) {
			t.Fatal("stream batch", calls, len(dst))
		}
		at += copy(dst, stream[at:])
		calls++
		return nil
	}
	if err := PackCompressedTransfer(f, m, q, taps[:], rows, 1, len(stream)-rows, fill, alloc); err != nil {
		t.Fatal(err)
	}
	h := device[2*rows:][:12]
	if calls < 3 || at != len(stream) || h[10] != 128 || int(h[11]) != len(stream)-rows ||
		!slices.Equal(stream, device[h[7]:h[8]]) || !slices.Equal(taps[:], device[h[8]:h[9]]) {
		t.Fatal("stream or layout", calls, at, h)
	}
	failed := errors.New("stream stopped")
	at, calls = 0, 0
	stop := func(dst []uint32) error {
		if calls == 2 {
			return failed
		}
		return fill(dst)
	}
	if err := PackCompressedTransfer(f, m, q, taps[:], rows, 1, len(stream)-rows, stop, alloc); !errors.Is(err, failed) {
		t.Fatal("lost stream error", err)
	}
}

func TestCompressedTransferRejects(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("device transfer requires FP32")
	}
	f, m, q := transferRoom()
	check := func(valid bool, header, body []uint32) {
		t.Helper()
		taps := make([]uint32, len(header))
		for i := range taps {
			taps[i] = uint32(i)
		}
		src := append(slices.Clone(header), body...)
		fill := func(dst []uint32) error { src = src[copy(dst, src):]; return nil }
		alloc := func(n int) []uint32 { return make([]uint32, n) }
		err := PackCompressedTransfer(f, m, q, taps, len(taps), 1, len(body), fill, alloc)
		if (err == nil) != valid {
			t.Fatal("unexpected validation result", header, body, err)
		}
	}
	// Independent hand encodings: a single unit-mass packet, or a
	// single packet repeated 128 times at weight 1/128.
	const one = uint32(1 << 24)
	const packet = uint32(31<<27 | 1<<8)
	const run = uint32(129 << 24)
	check(true, []uint32{0}, nil)
	check(true, []uint32{one, 2}, []uint32{1, packet})
	check(true, []uint32{run}, []uint32{1, 0, 0, 0, 1, 24<<27 | 1<<8})
	check(false, []uint32{one | 1}, []uint32{1, packet})
	check(false, []uint32{one, 1}, []uint32{1, packet})
	check(false, []uint32{one, 3}, []uint32{1, packet})
	check(false, []uint32{one}, []uint32{0, packet})
	check(false, []uint32{one}, []uint32{3, packet})
	check(false, []uint32{one}, []uint32{1, packet, 0})
	check(false, []uint32{one}, []uint32{1, packet | 1})
	check(false, []uint32{one}, []uint32{1, packet | 2<<8})
	check(false, []uint32{one}, []uint32{1, 31 << 27})
	check(false, []uint32{run}, []uint32{0, 0, 0, 1, 1, 24<<27 | 1<<8})
	check(false, []uint32{run}, []uint32{1, 0, 0, 1, 1, 24<<27 | 1<<8})
	check(false, []uint32{run}, []uint32{1, 0, 0, 0, 1, 24<<27 | 1<<8 | 1<<21})
	check(false, []uint32{2 << 24}, []uint32{1, 1<<8 | 1<<24, 1<<16 | 1<<5})
}
