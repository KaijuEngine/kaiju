// Copyright (c) 2015-present Brent Farris. MIT License.

package textures

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"
	"math/bits"
)

// BlockChain is an immutable chain of opaque RGB blocks, largest mip first.
// Each portable block stores two RGB8 endpoints and sixteen 4-bit weights.
// Device-specific packs use the same header and native 16-byte blocks.
// Only the editor writes these payloads. Never infer them from file extensions.
type BlockChain struct {
	Width, Height int
	Encoding      byte
	Levels        [][]byte
}

const (
	Portable byte = iota
	BC7
	ASTC
)
const BlockMagic = "KJTX\x01"
const headerSize = 16

var bcWeight = [16]int{0, 4, 9, 13, 17, 21, 26, 30, 34, 38, 43, 47, 51, 55, 60, 64}
var astcWeight = [8]int{0, 9, 18, 27, 37, 46, 55, 64}

func BlockBytes(w, h int) int { return ((w + 3) / 4) * ((h + 3) / 4) * 16 }
func (c *BlockChain) Encode(target byte) []byte {
	out := make([]byte, headerSize)
	copy(out, BlockMagic)
	out[5], out[6] = target, byte(len(c.Levels))
	binary.LittleEndian.PutUint32(out[8:], uint32(c.Width))
	binary.LittleEndian.PutUint32(out[12:], uint32(c.Height))
	for _, level := range c.ForGPU(target) {
		out = append(out, level...)
	}
	return out
}

func ParseBlocks(raw []byte) (*BlockChain, error) {
	invalid := errors.New("invalid Kaiju texture block chain")
	if len(raw) < headerSize || string(raw[:5]) != BlockMagic || raw[5] > ASTC || raw[7] > 1 {
		return nil, invalid
	}
	w, h := int(binary.LittleEndian.Uint32(raw[8:])), int(binary.LittleEndian.Uint32(raw[12:]))
	if w < 1 || h < 1 || w > 16384 || h > 16384 || w%4 != 0 || h%4 != 0 || raw[6] == 0 || int(raw[6]) > bits.Len(uint(max(w, h))) {
		return nil, invalid
	}
	if err := checkDimensions(w, h); err != nil {
		return nil, err
	}
	c := &BlockChain{Width: w, Height: h, Encoding: raw[5]}
	n := int(raw[6])
	compressed := raw[7] == 1
	raw = raw[headerSize:]
	if compressed {
		if c.Encoding != Portable || w*h > 16<<20 {
			return nil, invalid
		}
		expected := 0
		for mip := range n {
			expected += BlockBytes(max(1, w>>mip), max(1, h>>mip)) / 16 * 14
		}
		src := bytes.NewReader(raw)
		zr, err := zlib.NewReader(src)
		if err != nil {
			return nil, invalid
		}
		raw, err = io.ReadAll(io.LimitReader(zr, int64(expected)+1))
		zr.Close()
		if err != nil || len(raw) != expected || src.Len() != 0 {
			return nil, invalid
		}
	}
	for range n {
		size := BlockBytes(w, h)
		if c.Encoding == Portable {
			size = size / 16 * 14
		}
		if len(raw) < size {
			return nil, invalid
		}
		if c.Encoding != Portable {
			for i := 0; i < size; i += 16 {
				if c.Encoding == BC7 && raw[i]&127 != 64 || c.Encoding == ASTC && (binary.LittleEndian.Uint32(raw[i:])&0x1ffff) != 0x10053 {
					return nil, invalid
				}
			}
		}
		c.Levels = append(c.Levels, raw[:size:size])
		raw = raw[size:]
		w = max(1, w/2)
		h = max(1, h/2)
	}
	if len(raw) != 0 {
		return nil, invalid
	}
	return c, nil
}

// Native streams deliberately cover one mode each so CPU consumers and
// devices lacking compression always have a deterministic fallback.
func (c *BlockChain) ForGPU(target byte) [][]byte {
	if c.Encoding == target {
		return c.Levels
	}
	if c.Encoding != Portable || target != BC7 && target != ASTC {
		return nil
	}
	levels := make([][]byte, len(c.Levels))
	for m, src := range c.Levels {
		dst := make([]byte, len(src)/14*16)
		levels[m] = dst
		for len(src) > 0 {
			a, b, idx := src[:3], src[3:6], binary.LittleEndian.Uint64(src[6:])
			var lo, hi uint64
			if target == BC7 {
				// Mode 6. Swap endpoints to fit the anchor's three-bit index.
				// Both per-endpoint p-bits are one, keeping alpha exactly opaque.
				if idx&8 != 0 {
					a, b = b, a
					idx = ^idx
				}
				lo = 64 | uint64(0x7fff)<<49
				for j := range 3 {
					lo |= uint64(a[j]>>1)<<(7+j*14) | uint64(b[j]>>1)<<(14+j*14)
				}
				hi = 1 | (idx&7)<<1 | (idx &^ 15)
			} else {
				// ASTC LDR, one partition, 4x4 grid, 8 weights, RGB direct.
				// Increasing endpoint sum disables blue contraction.
				if int(a[0])+int(a[1])+int(a[2]) > int(b[0])+int(b[1])+int(b[2]) {
					a, b = b, a
					idx = ^idx
				}
				lo = 0x10053
				for j := range 3 {
					lo |= uint64(a[j])<<(17+j*16) | uint64(b[j])<<(25+j*16)
				}
				var w uint64
				for i := range 16 {
					w |= ((idx >> (4*i + 1)) & 7) << (3 * i)
				}
				hi = bits.Reverse64(w) | uint64(b[2]>>7)
			}
			binary.LittleEndian.PutUint64(dst, lo)
			binary.LittleEndian.PutUint64(dst[8:], hi)
			src = src[14:]
			dst = dst[16:]
		}
	}
	return levels
}

func (c *BlockChain) Pixels(mip int) []byte {
	if mip < 0 || mip >= len(c.Levels) {
		return nil
	}
	w, h := max(1, c.Width>>mip), max(1, c.Height>>mip)
	out := make([]byte, w*h*4)
	data := c.Levels[mip]
	for y := 0; y < h; y += 4 {
		for x := 0; x < w; x += 4 {
			var a, b [3]int
			var idx uint64
			switch c.Encoding {
			case Portable:
				for j := range 3 {
					a[j] = int(data[j])
					b[j] = int(data[j+3])
				}
				idx = binary.LittleEndian.Uint64(data[6:])
				data = data[14:]
			case BC7:
				lo := binary.LittleEndian.Uint64(data)
				hi := binary.LittleEndian.Uint64(data[8:])
				for j := range 3 {
					a[j] = int((lo>>(7+j*14))&127)*2 + 1
					b[j] = int((lo>>(14+j*14))&127)*2 + 1
				}
				idx = hi&^15 | (hi>>1)&7
				data = data[16:]
			case ASTC:
				ep := binary.LittleEndian.Uint64(data[2:]) >> 1
				for j := range 3 {
					a[j] = int(ep >> (16 * j) & 255)
					b[j] = int(ep >> (16*j + 8) & 255)
				}
				idx = bits.Reverse64(binary.LittleEndian.Uint64(data[8:]))
				data = data[16:]
			}
			for i := range 16 {
				weight := 0
				if c.Encoding == ASTC {
					weight = astcWeight[idx&7]
					idx >>= 3
				} else {
					weight = bcWeight[idx&15]
					idx >>= 4
				}
				u, v := x+i%4, y+i/4
				if u >= w || v >= h {
					continue
				}
				p := out[(v*w+u)*4:]
				p[3] = 255
				for j := range 3 {
					p[j] = byte((a[j]*(64-weight) + b[j]*weight + 32) >> 6)
				}
			}
		}
	}
	return out
}

func readBlocks(raw []byte) (TextureData, error) {
	c, err := ParseBlocks(raw)
	if err != nil {
		return TextureData{}, err
	}
	return TextureData{BaseOnly: len(c.Levels) == 1, Width: c.Width, Height: c.Height, Mem: c.Pixels(0), Blocks: c, InternalFormat: TextureInputTypeRgba8, Format: TextureColorFormatRgbaUnorm, Type: TextureMemTypeUnsignedByte, Dimensions: TextureDimensions2}, nil
}
