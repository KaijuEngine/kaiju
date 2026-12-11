// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// 8-wide SIMD types and pure-Go reference operations matching simd_avx2.h.

package box3d

import "math"

const b3SIMDWidth8 = 8

// b3FloatW8 holds 8 contiguous float32 lanes (32 bytes, matching __m256).
type b3FloatW8 [8]float32

func b3ZeroW8() b3FloatW8 { return b3FloatW8{} }

func b3SplatW8(s float32) b3FloatW8 {
	return b3FloatW8{s, s, s, s, s, s, s, s}
}

func b3SetW8(a, b, c, d, e, f, g, h float32) b3FloatW8 {
	return b3FloatW8{a, b, c, d, e, f, g, h}
}

func b3LoadW8(data []float32) b3FloatW8 {
	return b3FloatW8{data[0], data[1], data[2], data[3], data[4], data[5], data[6], data[7]}
}

func b3StoreW8(data []float32, a b3FloatW8) {
	data[0], data[1], data[2], data[3], data[4], data[5], data[6], data[7] = a[0], a[1], a[2], a[3], a[4], a[5], a[6], a[7]
}

func b3NegW8(a b3FloatW8) b3FloatW8 {
	return b3FloatW8{-a[0], -a[1], -a[2], -a[3], -a[4], -a[5], -a[6], -a[7]}
}

func b3AbsW8(a b3FloatW8) b3FloatW8 {
	return b3FloatW8{
		AbsFloat(a[0]), AbsFloat(a[1]), AbsFloat(a[2]), AbsFloat(a[3]),
		AbsFloat(a[4]), AbsFloat(a[5]), AbsFloat(a[6]), AbsFloat(a[7]),
	}
}

func b3AddW8(a, b b3FloatW8) b3FloatW8 {
	return b3FloatW8{
		a[0] + b[0], a[1] + b[1], a[2] + b[2], a[3] + b[3],
		a[4] + b[4], a[5] + b[5], a[6] + b[6], a[7] + b[7],
	}
}

func b3SubW8(a, b b3FloatW8) b3FloatW8 {
	return b3FloatW8{
		a[0] - b[0], a[1] - b[1], a[2] - b[2], a[3] - b[3],
		a[4] - b[4], a[5] - b[5], a[6] - b[6], a[7] - b[7],
	}
}

func b3MulW8(a, b b3FloatW8) b3FloatW8 {
	return b3FloatW8{
		a[0] * b[0], a[1] * b[1], a[2] * b[2], a[3] * b[3],
		a[4] * b[4], a[5] * b[5], a[6] * b[6], a[7] * b[7],
	}
}

func b3DivW8(a, b b3FloatW8) b3FloatW8 {
	return b3FloatW8{
		a[0] / b[0], a[1] / b[1], a[2] / b[2], a[3] / b[3],
		a[4] / b[4], a[5] / b[5], a[6] / b[6], a[7] / b[7],
	}
}

func b3SqrtW8(a b3FloatW8) b3FloatW8 {
	return b3FloatW8{
		b3Sqrtf(a[0]), b3Sqrtf(a[1]), b3Sqrtf(a[2]), b3Sqrtf(a[3]),
		b3Sqrtf(a[4]), b3Sqrtf(a[5]), b3Sqrtf(a[6]), b3Sqrtf(a[7]),
	}
}

func b3MulAddW8(a, b, c b3FloatW8) b3FloatW8 {
	return b3FloatW8{
		a[0] + float32(b[0]*c[0]), a[1] + float32(b[1]*c[1]), a[2] + float32(b[2]*c[2]), a[3] + float32(b[3]*c[3]),
		a[4] + float32(b[4]*c[4]), a[5] + float32(b[5]*c[5]), a[6] + float32(b[6]*c[6]), a[7] + float32(b[7]*c[7]),
	}
}

func b3MinW8(a, b b3FloatW8) b3FloatW8 {
	var r b3FloatW8
	for i := 0; i < 8; i++ {
		if a[i] <= b[i] {
			r[i] = a[i]
		} else {
			r[i] = b[i]
		}
	}
	return r
}

func b3MaxW8(a, b b3FloatW8) b3FloatW8 {
	var r b3FloatW8
	for i := 0; i < 8; i++ {
		if a[i] >= b[i] {
			r[i] = a[i]
		} else {
			r[i] = b[i]
		}
	}
	return r
}

func b3AndW8(a, b b3FloatW8) b3FloatW8 {
	var r b3FloatW8
	for i := 0; i < 8; i++ {
		r[i] = b3BoolF(a[i] != 0.0 && b[i] != 0.0)
	}
	return r
}

func b3OrW8(a, b b3FloatW8) b3FloatW8 {
	var r b3FloatW8
	for i := 0; i < 8; i++ {
		r[i] = b3BoolF(a[i] != 0.0 || b[i] != 0.0)
	}
	return r
}

func b3SoftMaskW8(indexA, indexB []int32) b3FloatW8 {
	var r b3FloatW8
	for i := 0; i < 8; i++ {
		r[i] = b3BoolF(indexA[i] == 0 || indexB[i] == 0)
	}
	return r
}

func b3GreaterThanW8(a, b b3FloatW8) b3FloatW8 {
	var r b3FloatW8
	for i := 0; i < 8; i++ {
		r[i] = b3BoolF(a[i] > b[i])
	}
	return r
}

func b3LessThanW8(a, b b3FloatW8) b3FloatW8 {
	var r b3FloatW8
	for i := 0; i < 8; i++ {
		r[i] = b3BoolF(a[i] < b[i])
	}
	return r
}

func b3AllZeroW8(a b3FloatW8) bool {
	return a[0] == 0.0 && a[1] == 0.0 && a[2] == 0.0 && a[3] == 0.0 &&
		a[4] == 0.0 && a[5] == 0.0 && a[6] == 0.0 && a[7] == 0.0
}

func b3AnyTrueW8(mask b3FloatW8) bool {
	return mask[0] != 0.0 || mask[1] != 0.0 || mask[2] != 0.0 || mask[3] != 0.0 ||
		mask[4] != 0.0 || mask[5] != 0.0 || mask[6] != 0.0 || mask[7] != 0.0
}

func b3BlendW8(a, b, mask b3FloatW8) b3FloatW8 {
	r := a
	for i := 0; i < 8; i++ {
		if mask[i] != 0.0 {
			r[i] = b[i]
		}
	}
	return r
}

func b3EmbedIndexW8(value b3FloatW8, baseIndex, bitCount int) b3FloatW8 {
	mask := (uint32(1) << bitCount) - 1
	var r b3FloatW8
	for i := 0; i < 8; i++ {
		bits := math.Float32bits(value[i])
		bits = (bits &^ mask) | uint32(baseIndex+i)
		r[i] = math.Float32frombits(bits)
	}
	return r
}

func b3MinIndexW8(a b3FloatW8, bitCount int) int {
	m := a[0]
	for i := 1; i < 8; i++ {
		if a[i] < m {
			m = a[i]
		}
	}
	bits := math.Float32bits(m)
	return int(bits & ((uint32(1) << bitCount) - 1))
}

// Wide vec3 (8 lanes).
type b3Vec3W8 struct {
	X, Y, Z b3FloatW8
}

func b3LoadVW8(x, y, z []float32) b3Vec3W8 {
	return b3Vec3W8{b3LoadW8(x), b3LoadW8(y), b3LoadW8(z)}
}

func b3StoreVW8(x, y, z []float32, v b3Vec3W8) {
	b3StoreW8(x, v.X)
	b3StoreW8(y, v.Y)
	b3StoreW8(z, v.Z)
}

func b3SplatVW8(v Vec3) b3Vec3W8 {
	return b3Vec3W8{b3SplatW8(v.X), b3SplatW8(v.Y), b3SplatW8(v.Z)}
}

func b3NegVW8(a b3Vec3W8) b3Vec3W8 {
	return b3Vec3W8{b3NegW8(a.X), b3NegW8(a.Y), b3NegW8(a.Z)}
}

func b3MulSVW8(s b3FloatW8, a b3Vec3W8) b3Vec3W8 {
	return b3Vec3W8{b3MulW8(s, a.X), b3MulW8(s, a.Y), b3MulW8(s, a.Z)}
}

func b3MulSubSVW8(a b3Vec3W8, s b3FloatW8, b b3Vec3W8) b3Vec3W8 {
	return b3Vec3W8{
		b3SubW8(a.X, b3MulW8(s, b.X)),
		b3SubW8(a.Y, b3MulW8(s, b.Y)),
		b3SubW8(a.Z, b3MulW8(s, b.Z)),
	}
}

func b3MulAddSVW8(a b3Vec3W8, s b3FloatW8, b b3Vec3W8) b3Vec3W8 {
	return b3Vec3W8{
		b3AddW8(a.X, b3MulW8(s, b.X)),
		b3AddW8(a.Y, b3MulW8(s, b.Y)),
		b3AddW8(a.Z, b3MulW8(s, b.Z)),
	}
}

func b3SubVW8(a, b b3Vec3W8) b3Vec3W8 {
	return b3Vec3W8{b3SubW8(a.X, b.X), b3SubW8(a.Y, b.Y), b3SubW8(a.Z, b.Z)}
}

func b3AddVW8(a, b b3Vec3W8) b3Vec3W8 {
	return b3Vec3W8{b3AddW8(a.X, b.X), b3AddW8(a.Y, b.Y), b3AddW8(a.Z, b.Z)}
}

func b3DotW8(a, b b3Vec3W8) b3FloatW8 {
	return b3AddW8(b3AddW8(b3MulW8(a.X, b.X), b3MulW8(a.Y, b.Y)), b3MulW8(a.Z, b.Z))
}

func b3CrossW8(a, b b3Vec3W8) b3Vec3W8 {
	return b3Vec3W8{
		X: b3SubW8(b3MulW8(a.Y, b.Z), b3MulW8(a.Z, b.Y)),
		Y: b3SubW8(b3MulW8(a.Z, b.X), b3MulW8(a.X, b.Z)),
		Z: b3SubW8(b3MulW8(a.X, b.Y), b3MulW8(a.Y, b.X)),
	}
}
