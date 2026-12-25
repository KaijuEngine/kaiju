//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math/bits"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// One 32-bit tap and one 32-bit row descriptor: 24-bit word offset,
// 8-bit count. All payloads are uint32 aligned. A 24-bit offset allows
// 67.1 MB of payload; reject a deployment exceeding that address space.
func storagePairs(dst []uint32, values []uint16) []uint32 {
	for i := 0; i < len(values); i += 2 {
		v := uint32(values[i])
		if i+1 < len(values) {
			v |= uint32(values[i+1]) << 16
		}
		dst = append(dst, v)
	}
	return dst
}

func storageHalf(src []uint32, i int) uint32 {
	return src[i/2] >> (16 * (i % 2)) & 65535
}

// Independently addressable lanes. Keep the low byte of the packet ID
// and the 8-bit mask verbatim. Share a 16-bit tag (11-bit mass + 5 high
// ID bits) over consecutive terms. A bit at each tag change lets each
// lane find the right tag by at most four prefix popcounts. Optional
// repeated words use the same rank operation over the 128 original slots.
func storageParallel(row []uint32, repeats bool) (uint32, []uint32) {
	var payload []uint32
	if repeats {
		payload = make([]uint32, 4)
		var unique []uint32
		for i, v := range row {
			if i == 0 || row[i-1] != v {
				payload[i/32] |= 1 << (i % 32)
				unique = append(unique, v)
			}
		}
		if len(unique) >= 128 {
			return 0, nil
		}
		row = unique
	} else {
		for len(row) > 0 && row[len(row)-1] == 0 {
			row = row[:len(row)-1]
		}
	}
	changes := make([]uint32, (len(row)+31)/32)
	words := make([]uint16, len(row))
	var tags []uint16
	for i, v := range row {
		words[i] = uint16((v & 255) | ((v >> 13 & 255) << 8))
		tag := uint16((v>>21)<<5 | (v >> 8 & 31))
		if i == 0 || tag != tags[len(tags)-1] {
			changes[i/32] |= 1 << (i % 32)
			tags = append(tags, tag)
		}
	}
	payload = append(payload, changes...)
	payload = storagePairs(payload, append(words, tags...))
	code := uint32(len(row))
	if repeats {
		code += 128
	}
	return code, payload
}

func storageRank(mask []uint32, i int) int {
	n := -1
	for _, word := range mask[:i/32] {
		n += bits.OnesCount32(word)
	}
	return n + bits.OnesCount32(mask[i/32]<<(31-i%32))
}

func storageLane(src []uint32, descriptor uint32, i int) uint32 {
	src = src[descriptor&0xffffff:]
	n := int(descriptor >> 24)
	if n > 128 {
		i = storageRank(src, i)
		src = src[4:]
		n -= 128
	} else if i >= n {
		return 0
	}
	j := storageRank(src, i)
	data := src[(n+31)/32:]
	word, tag := storageHalf(data, i), storageHalf(data, n+j)
	return word&255 | (tag&31)<<8 | (word>>8)<<13 | (tag>>5)<<21
}

// Sequential alternative. One lane consumes a row in order. A normal
// halfword contains an ID increment below 240 and an 8-bit mask. Larger
// jumps carry a following absolute ID. Reserve F8..FF for mass changes,
// F0 for repeat counts and F1 for jumps. F000 is end padding.
func storageSerial(row []uint32) []uint32 {
	var stream []uint16
	var id, mass uint32
	for i := 0; i < len(row); {
		v := row[i]
		if v == 0 {
			break
		}
		next, m := v&8191, v>>21
		if m != mass {
			stream = append(stream, 0xf800|uint16(m))
			mass = m
		}
		mask := uint16(v >> 13 & 255)
		if next-id < 240 {
			stream = append(stream, uint16(next-id)<<8|mask)
		} else {
			stream = append(stream, 0xf100|mask, uint16(next))
		}
		id = next
		j := i + 1
		for j < len(row) && row[j] == v {
			j++
		}
		if j > i+1 {
			stream = append(stream, 0xf000|uint16(j-i-1))
		}
		i = j
	}
	if len(stream)%2 != 0 {
		stream = append(stream, 0xf000)
	}
	return storagePairs(nil, stream)
}

func storageExpand(src []uint32) (row [128]uint32) {
	var id, mass uint32
	at := 0
	for i := 0; i < 2*len(src); i++ {
		v := storageHalf(src, i)
		switch {
		case v >= 0xf800:
			mass = v & 2047
			continue
		case v>>8 == 0xf0:
			for range v & 255 {
				row[at] = row[at-1]
				at++
			}
			continue
		case v>>8 == 0xf1:
			i++
			id = storageHalf(src, i)
		default:
			id += v >> 8
		}
		row[at] = id | (v&255)<<13 | mass<<21
		at++
	}
	return
}

func TestPacketStorage(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart exports")
	}
	parts := visibleParts(t, dir, "nocturne")
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildExposedPieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	basis, err := BuildPieceDonors(parts, l, 65535)
	if err != nil {
		t.Fatal(err)
	}
	const n = 2048
	total := len(a.Queries)
	if total < n {
		t.Fatal("insufficient taps")
	}
	// Midpoints in actual atlas row order, without filtering empty rows.
	for i := range n {
		j := (2*i + 1) * total / (2 * n)
		a.Queries[i], a.Taps[i] = a.Queries[j], a.Taps[j]
	}
	a.Queries, a.Taps = a.Queries[:n], a.Taps[:n]
	raw := make([]uint32, n*128)
	if err := FillPacketRows(parts, l, &a, basis, 128, raw, nil); err != nil {
		t.Fatal(err)
	}
	var parallel []uint32
	var counts [3][]int
	var empty, full, positive, runs, dups, selected int
	for i := range n {
		row := raw[i*128:][:128]
		if row[0] == 0 {
			empty++
		}
		if row[127] != 0 {
			full++
		}
		for j, v := range row {
			if v == 0 {
				continue
			}
			positive++
			if j == 0 || v>>21 != row[j-1]>>21 {
				runs++
			}
			if j > 0 && v == row[j-1] {
				dups++
			}
		}
		code, p := storageParallel(row, false)
		counts[0] = append(counts[0], len(p))
		if c, r := storageParallel(row, true); c != 0 && len(r) < len(p) {
			code, p = c, r
			selected++
		}
		counts[1] = append(counts[1], len(p))
		desc := code<<24 | uint32(len(parallel))
		parallel = append(parallel, p...)
		for j, want := range row {
			if v := storageLane(parallel, desc, j); v != want {
				t.Fatal("parallel roundtrip", i, j, v, want)
			}
		}
		s := storageSerial(row)
		counts[2] = append(counts[2], len(s))
		if len(s) > 255 || storageExpand(s) != [128]uint32(row) {
			t.Fatal("serial roundtrip", i)
		}
	}
	t.Logf("atlas=%d basis=%d sample=%d empty=%d full=%d positive=%d mass runs=%d adjacent repeats=%d repeat rows selected=%d", total, len(basis), n, empty, full, positive, runs, dups, selected)
	t.Logf("full raw links %.3f MB, tap+descriptor %.3f MB, target 65 MB = %.2f bytes/row", float64(total*512)/1e6, float64(total*8)/1e6, 65e6/float64(total))
	for i, c := range counts {
		sum := 0
		var strata [4]int
		for j, v := range c {
			sum += v
			strata[j%4] += v
		}
		slices.Sort(c)
		b := 8 + 4*float64(sum)/n
		var spread [4]float64
		for k, s := range strata {
			spread[k] = (8 + 16*float64(s)/n) * float64(total) / 1e6
		}
		t.Logf("%s incl 8B index: bytes/row mean=%.2f median=%d p95=%d max=%d projected=%.3f MB, interleaved quarter estimates %.3f MB", []string{"parallel", "parallel+repeats", "serial"}[i], b, 8+4*c[n/2], 8+4*c[95*n/100], 8+4*c[n-1], b*float64(total)/1e6, spread)
	}
}
