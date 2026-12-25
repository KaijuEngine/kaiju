// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	_ "embed"
	"errors"
	"math/bits"

	"kaijuengine.com/rendering/gi/incident"
)

//go:generate glslc --target-env=vulkan1.1 -O -DPACKET_TRANSFER -DCOMPRESSED_TRANSFER -o compressed_transfer.spv transfer_device.comp
//go:generate spirv-val --target-env vulkan1.1 compressed_transfer.spv

// CompressedTransferShader uses DevicePieceTransferPush and the same two
// dispatches as PacketTransferShader. Each row decodes up to 128 packets.
//
//go:embed compressed_transfer.spv
var CompressedTransferShader []byte

// PackCompressedTransfer loads lossless links from charts.EncodePacketRow.
// fill must write all requested words in sequence, first one descriptor
// per tap, then payload chunks up to 65536 words. It may not retain the
// slices. Descriptor offsets are relative to the first payload word.
// Discard the allocation on error. Device memory is never read here.
func PackCompressedTransfer(faces []incident.Triangle, materials []MaterialFace, basis []Query, taps []uint32, width, height, payloadWords int, fill func([]uint32) error, allocate func(words int) []uint32) error {
	if fill == nil || payloadWords < 0 || payloadWords > 15_000_000-len(taps) || payloadWords > 132*len(taps) {
		return errors.New("firsthit: invalid compressed packet dimensions")
	}
	links, err := allocatePacketTransfer(faces, materials, basis, taps, width, height, 128, len(taps)+payloadWords, payloadWords, allocate)
	if err != nil {
		return err
	}
	meta := make([]uint32, len(taps))
	if err := fill(meta); err != nil {
		return err
	}
	offset := func(i int) int {
		if i == len(meta) {
			return payloadWords
		}
		return int(meta[i] & 0xffffff)
	}
	if offset(0) != 0 {
		return errors.New("firsthit: invalid compressed packet start")
	}
	for i, d := range meta {
		size := offset(i+1) - offset(i)
		if size < 0 || size > 132 || (size == 0) != (d>>24 == 0) {
			return errors.New("firsthit: invalid compressed packet offset")
		}
	}
	copy(links, meta)
	payload := links[len(meta):]
	buf := make([]uint32, min(65536, payloadWords))
	var row [128]uint32
	for i := 0; i < len(meta); {
		start := offset(i)
		end := i + 1
		for end < len(meta) && offset(end+1)-start <= len(buf) {
			end++
		}
		n := offset(end) - start
		batch := buf[:n:n]
		if n != 0 {
			clear(batch)
			if err := fill(batch); err != nil {
				return err
			}
		}
		for ; i < end; i++ {
			src := batch[offset(i)-start : offset(i+1)-start]
			if !decodeCompressedRow(meta[i]>>24, src, &row) {
				return errors.New("firsthit: invalid compressed packet encoding")
			}
			if err := validatePackets(row[:], 128, len(basis)); err != nil {
				return err
			}
		}
		copy(payload[start:], batch)
	}
	return nil
}

// Expand in order to check the exact physical mass including every repeat.
// Every read the shader can issue must stay within this row's own data.
func decodeCompressedRow(code uint32, src []uint32, row *[128]uint32) bool {
	if code == 0 {
		clear(row[:])
		return len(src) == 0
	}
	n := int(code)
	var starts []uint32
	if n > 128 {
		n -= 128
		if n > 127 || len(src) < 4 || src[0]&1 == 0 {
			return false
		}
		starts, src = src[:4], src[4:]
		count := 0
		for _, v := range starts {
			count += bits.OnesCount32(v)
		}
		if count != n {
			return false
		}
	}
	m := (n + 31) / 32
	if len(src) < m || src[0]&1 == 0 || src[m-1]>>((n-1)%32+1) != 0 {
		return false
	}
	changes, data := src[:m], src[m:]
	tags := 0
	for _, v := range changes {
		tags += bits.OnesCount32(v)
	}
	if len(data) != (n+tags+1)/2 || (n+tags)%2 != 0 && data[len(data)-1]>>16 != 0 {
		return false
	}
	half := func(i int) uint32 { return data[i/2] >> (16 * (i % 2)) & 65535 }
	var tag uint32
	next, j := n, 0
	for i := range row {
		if starts != nil && starts[i/32]&(1<<(i%32)) == 0 {
			row[i] = row[i-1]
			continue
		}
		if j == n {
			clear(row[i:])
			break
		}
		if changes[j/32]&(1<<(j%32)) != 0 {
			tag = half(next)
			next++
		}
		v := half(j)
		row[i] = v&255 | (tag&31)<<8 | (v>>8)<<13 | (tag>>5)<<21
		j++
	}
	return true
}
