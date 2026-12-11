// SPDX-FileCopyrightText: 2025 Nicolas De Carli
// SPDX-License-Identifier: MIT
//
// 1:1 Go port of rapidhash V3 (src/rapidhash.h in Box3D).

package box3d

import (
	"encoding/binary"
	"math/bits"
)

var rapidSecret = [8]uint64{
	0x2d358dccaa6c78a5,
	0x8bb84b93962eacc9,
	0x4b33a62ed433d4a3,
	0x4d5a2da51de1aa47,
	0xa0761d6478bd642f,
	0xe7037ed1a0b428db,
	0x90ed1765281c388c,
	0xaaaaaaaaaaaaaaaa,
}

func rapidMum(a, b *uint64) {
	hi, lo := bits.Mul64(*a, *b)
	*a = lo
	*b = hi
}

func rapidMix(a, b uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	return lo ^ hi
}

func rapidRead64(p []byte) uint64 {
	return binary.LittleEndian.Uint64(p)
}

func rapidRead32(p []byte) uint64 {
	return uint64(binary.LittleEndian.Uint32(p))
}

func rapidhashInternal(p []byte, seed uint64, secret *[8]uint64) uint64 {
	length := uint64(len(p))
	seed ^= rapidMix(seed^secret[2], secret[1])
	var a, b uint64
	i := length
	if length <= 16 {
		if length >= 4 {
			seed ^= length
			if length >= 8 {
				a = rapidRead64(p)
				b = rapidRead64(p[length-8:])
			} else {
				a = rapidRead32(p)
				b = rapidRead32(p[length-4:])
			}
		} else if length > 0 {
			a = (uint64(p[0]) << 45) | uint64(p[length-1])
			b = uint64(p[length>>1])
		} else {
			a = 0
			b = 0
		}
	} else {
		off := uint64(0)
		if length > 112 {
			see1, see2 := seed, seed
			see3, see4 := seed, seed
			see5, see6 := seed, seed
			for {
				seed = rapidMix(rapidRead64(p[off:])^secret[0], rapidRead64(p[off+8:])^seed)
				see1 = rapidMix(rapidRead64(p[off+16:])^secret[1], rapidRead64(p[off+24:])^see1)
				see2 = rapidMix(rapidRead64(p[off+32:])^secret[2], rapidRead64(p[off+40:])^see2)
				see3 = rapidMix(rapidRead64(p[off+48:])^secret[3], rapidRead64(p[off+56:])^see3)
				see4 = rapidMix(rapidRead64(p[off+64:])^secret[4], rapidRead64(p[off+72:])^see4)
				see5 = rapidMix(rapidRead64(p[off+80:])^secret[5], rapidRead64(p[off+88:])^see5)
				see6 = rapidMix(rapidRead64(p[off+96:])^secret[6], rapidRead64(p[off+104:])^see6)
				off += 112
				i -= 112
				if i <= 112 {
					break
				}
			}
			seed ^= see1
			see2 ^= see3
			see4 ^= see5
			seed ^= see6
			see2 ^= see4
			seed ^= see2
		}
		if i > 16 {
			seed = rapidMix(rapidRead64(p[off:])^secret[2], rapidRead64(p[off+8:])^seed)
			if i > 32 {
				seed = rapidMix(rapidRead64(p[off+16:])^secret[2], rapidRead64(p[off+24:])^seed)
				if i > 48 {
					seed = rapidMix(rapidRead64(p[off+32:])^secret[1], rapidRead64(p[off+40:])^seed)
					if i > 64 {
						seed = rapidMix(rapidRead64(p[off+48:])^secret[1], rapidRead64(p[off+56:])^seed)
						if i > 80 {
							seed = rapidMix(rapidRead64(p[off+64:])^secret[2], rapidRead64(p[off+72:])^seed)
							if i > 96 {
								seed = rapidMix(rapidRead64(p[off+80:])^secret[1], rapidRead64(p[off+88:])^seed)
							}
						}
					}
				}
			}
		}
		a = rapidRead64(p[off+i-16:]) ^ i
		b = rapidRead64(p[off+i-8:])
	}
	a ^= secret[1]
	b ^= seed
	rapidMum(&a, &b)
	return rapidMix(a^secret[7], b^secret[1]^i)
}

func rapidhashWithSeed(key []byte, seed uint64) uint64 {
	return rapidhashInternal(key, seed, &rapidSecret)
}

func rapidhash(key []byte) uint64 {
	return rapidhashWithSeed(key, 0)
}
