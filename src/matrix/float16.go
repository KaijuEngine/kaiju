// Copyright (c) 2015-present Brent Farris. MIT License.

package matrix

import "math"

// PackHalf rounds a finite value in [-65504,65504] to IEEE binary16,
// ties to even. A subnormal has an implicit exponent of -14.
func PackHalf(x float32) uint16 {
	bits := math.Float32bits(x)
	sign := uint16(bits>>16) & 0x8000
	exp := int(bits>>23&255) - 127
	if exp < -25 {
		return sign
	}
	mantissa := bits & 0x7fffff
	shift := 13
	if exp < -14 {
		shift += -14 - exp
		mantissa |= 1 << 23
		exp = -15
	}
	half := uint32(exp+15)<<10 + (mantissa >> shift)
	round := uint32(1) << (shift - 1)
	if rem := mantissa & (round*2 - 1); rem > round || rem == round && half&1 != 0 {
		half++
	}
	return sign | uint16(half)
}

// UnpackHalf expands IEEE binary16 into a float32.
func UnpackHalf(x uint16) float32 {
	sign := uint32(x&0x8000) << 16
	exp, frac := uint32(x>>10&31), uint32(x&1023)
	if exp == 0 {
		return math.Float32frombits(sign | math.Float32bits(float32(frac)*0x1p-24))
	}
	if exp == 31 {
		return math.Float32frombits(sign | 0x7f800000 | frac<<13)
	}
	return math.Float32frombits(sign | (exp+112)<<23 | frac<<13)
}
