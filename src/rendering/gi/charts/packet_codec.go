// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import "errors"

// EncodePacketRow losslessly packs 128 words from FillPacketRows. The
// caller stores meta OR the 24-bit word offset relative to the start of
// the payload. The maximum payload is 132 words. Empty rows take none.
// Donor membership and mass are validated against the basis at upload.
func EncodePacketRow(row []uint32, dst []uint32) (meta uint32, words int, err error) {
	if len(row) != 128 {
		return 0, 0, errors.New("charts: expected 128 packet words")
	}
	var unique [128]uint32
	var starts [4]uint32
	var n, runs, tags int
	for i, v := range row {
		if v != 0 {
			n = i + 1
		}
		if i == 0 || v != row[i-1] {
			starts[i/32] |= 1 << (i % 32)
			unique[runs] = v
			runs++
			if i == 0 || packetTag(v) != packetTag(row[i-1]) {
				tags++
			}
		}
	}
	if n == 0 {
		return 0, 0, nil
	}
	// Raw mode omits the trailing zeros. Run mode includes their start
	// and tag so all 128 original lanes can be addressed independently.
	rawTags := tags
	if n < 128 && packetTag(row[n-1]) != 0 {
		rawTags--
	}
	size := func(count, tags int) int { return (count+31)/32 + (count+tags+1)/2 }
	meta, words = uint32(n)<<24, size(n, rawTags)
	repeated := runs < 128 && 4+size(runs, tags) < words
	if repeated {
		meta, words = uint32(128+runs)<<24, 4+size(runs, tags)
	}
	if len(dst) < words {
		return 0, 0, errors.New("charts: short packet row buffer")
	}
	dst = dst[:words]
	clear(dst)
	if repeated {
		copy(dst, starts[:])
		dst = dst[4:]
		row = unique[:runs]
	} else {
		row = row[:n]
	}
	// Tag-change bitmap, one halfword per term (low ID byte, mask),
	// then one halfword per tag (high 5 ID bits, 11 mass bits).
	data := dst[(len(row)+31)/32:]
	put := func(i int, v uint32) { data[i/2] |= v << (16 * (i % 2)) }
	next := len(row)
	for i, v := range row {
		put(i, v&255|(v>>13&255)<<8)
		if i == 0 || packetTag(v) != packetTag(row[i-1]) {
			dst[i/32] |= 1 << (i % 32)
			put(next, packetTag(v))
			next++
		}
	}
	return meta, words, nil
}

func packetTag(word uint32) uint32 {
	return (word>>21)<<5 | (word >> 8 & 31)
}
