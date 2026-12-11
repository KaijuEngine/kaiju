// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// Pure-Go scalar SIMD port matching BOX3D_DISABLE_SIMD (simd_scalar.h, simd.h, simd.c).

package box3d

import (
	"math"
	"sync/atomic"
)

var b3SIMDWidth atomic.Int32

func b3GetSIMDWidth() int {
	w := int(b3SIMDWidth.Load())
	if w == 0 {
		w = b3DetectSIMDWidth()
		b3SIMDWidth.Store(int32(w))
	}
	return w
}

func b3SetSIMDWidth(width int) {
	b3Assert(width == 0 || width == 4 || width == 8, "valid simd width")
	if width == 8 && b3DetectSIMDWidth() != 8 {
		width = 4
	}
	b3SIMDWidth.Store(int32(width))
}

// b3FloatW4 is a 4-wide scalar float vector matching simd_scalar.h.
type b3FloatW4 struct {
	X, Y, Z, W float32
}

func b3ZeroW4() b3FloatW4                   { return b3FloatW4{} }
func b3SplatW4(s float32) b3FloatW4         { return b3FloatW4{s, s, s, s} }
func b3SetW4(a, b, c, d float32) b3FloatW4  { return b3FloatW4{a, b, c, d} }
func b3LoadW4(data []float32) b3FloatW4     { return b3FloatW4{data[0], data[1], data[2], data[3]} }
func b3StoreW4(data []float32, a b3FloatW4) { data[0], data[1], data[2], data[3] = a.X, a.Y, a.Z, a.W }
func b3NegW4(a b3FloatW4) b3FloatW4 {
	return b3FloatW4{float32(-a.X), float32(-a.Y), float32(-a.Z), float32(-a.W)}
}
func b3AbsW4(a b3FloatW4) b3FloatW4 {
	return b3FloatW4{AbsFloat(a.X), AbsFloat(a.Y), AbsFloat(a.Z), AbsFloat(a.W)}
}
func b3AddW4(a, b b3FloatW4) b3FloatW4 { return b3FloatW4{a.X + b.X, a.Y + b.Y, a.Z + b.Z, a.W + b.W} }
func b3SubW4(a, b b3FloatW4) b3FloatW4 { return b3FloatW4{a.X - b.X, a.Y - b.Y, a.Z - b.Z, a.W - b.W} }
func b3MulW4(a, b b3FloatW4) b3FloatW4 {
	return b3FloatW4{float32(a.X * b.X), float32(a.Y * b.Y), float32(a.Z * b.Z), float32(a.W * b.W)}
}
func b3DivW4(a, b b3FloatW4) b3FloatW4 { return b3FloatW4{a.X / b.X, a.Y / b.Y, a.Z / b.Z, a.W / b.W} }
func b3SqrtW4(a b3FloatW4) b3FloatW4 {
	return b3FloatW4{b3Sqrtf(a.X), b3Sqrtf(a.Y), b3Sqrtf(a.Z), b3Sqrtf(a.W)}
}
func b3MulAddW4(a, b, c b3FloatW4) b3FloatW4 {
	return b3FloatW4{a.X + float32(b.X*c.X), a.Y + float32(b.Y*c.Y), a.Z + float32(b.Z*c.Z), a.W + float32(b.W*c.W)}
}

func b3MinW4(a, b b3FloatW4) b3FloatW4 {
	var r b3FloatW4
	if a.X <= b.X {
		r.X = a.X
	} else {
		r.X = b.X
	}
	if a.Y <= b.Y {
		r.Y = a.Y
	} else {
		r.Y = b.Y
	}
	if a.Z <= b.Z {
		r.Z = a.Z
	} else {
		r.Z = b.Z
	}
	if a.W <= b.W {
		r.W = a.W
	} else {
		r.W = b.W
	}
	return r
}

func b3MaxW4(a, b b3FloatW4) b3FloatW4 {
	var r b3FloatW4
	if a.X >= b.X {
		r.X = a.X
	} else {
		r.X = b.X
	}
	if a.Y >= b.Y {
		r.Y = a.Y
	} else {
		r.Y = b.Y
	}
	if a.Z >= b.Z {
		r.Z = a.Z
	} else {
		r.Z = b.Z
	}
	if a.W >= b.W {
		r.W = a.W
	} else {
		r.W = b.W
	}
	return r
}

func b3BoolF(b bool) float32 {
	if b {
		return 1.0
	}
	return 0.0
}

func b3AndW4(a, b b3FloatW4) b3FloatW4 {
	return b3FloatW4{
		b3BoolF(a.X != 0.0 && b.X != 0.0),
		b3BoolF(a.Y != 0.0 && b.Y != 0.0),
		b3BoolF(a.Z != 0.0 && b.Z != 0.0),
		b3BoolF(a.W != 0.0 && b.W != 0.0),
	}
}

func b3OrW4(a, b b3FloatW4) b3FloatW4 {
	return b3FloatW4{
		b3BoolF(a.X != 0.0 || b.X != 0.0),
		b3BoolF(a.Y != 0.0 || b.Y != 0.0),
		b3BoolF(a.Z != 0.0 || b.Z != 0.0),
		b3BoolF(a.W != 0.0 || b.W != 0.0),
	}
}

func b3AndNotW4(a, b b3FloatW4) b3FloatW4 {
	return b3FloatW4{
		b3BoolF(a.X != 0.0 && b.X == 0.0),
		b3BoolF(a.Y != 0.0 && b.Y == 0.0),
		b3BoolF(a.Z != 0.0 && b.Z == 0.0),
		b3BoolF(a.W != 0.0 && b.W == 0.0),
	}
}

func b3SoftMaskW4(indexA, indexB []int32) b3FloatW4 {
	return b3FloatW4{
		b3BoolF(indexA[0] == 0 || indexB[0] == 0),
		b3BoolF(indexA[1] == 0 || indexB[1] == 0),
		b3BoolF(indexA[2] == 0 || indexB[2] == 0),
		b3BoolF(indexA[3] == 0 || indexB[3] == 0),
	}
}

func b3GreaterThanW4(a, b b3FloatW4) b3FloatW4 {
	return b3FloatW4{
		b3BoolF(a.X > b.X),
		b3BoolF(a.Y > b.Y),
		b3BoolF(a.Z > b.Z),
		b3BoolF(a.W > b.W),
	}
}

func b3LessThanW4(a, b b3FloatW4) b3FloatW4 {
	return b3FloatW4{
		b3BoolF(a.X < b.X),
		b3BoolF(a.Y < b.Y),
		b3BoolF(a.Z < b.Z),
		b3BoolF(a.W < b.W),
	}
}

func b3EqualsW4(a, b b3FloatW4) b3FloatW4 {
	return b3FloatW4{
		b3BoolF(a.X == b.X),
		b3BoolF(a.Y == b.Y),
		b3BoolF(a.Z == b.Z),
		b3BoolF(a.W == b.W),
	}
}

func b3AllZeroW4(a b3FloatW4) bool {
	return a.X == 0.0 && a.Y == 0.0 && a.Z == 0.0 && a.W == 0.0
}

func b3AnyTrueW4(mask b3FloatW4) bool {
	return mask.X != 0.0 || mask.Y != 0.0 || mask.Z != 0.0 || mask.W != 0.0
}

func b3MoveMaskW4(mask b3FloatW4) int {
	m := 0
	if mask.X != 0.0 {
		m |= 1
	}
	if mask.Y != 0.0 {
		m |= 2
	}
	if mask.Z != 0.0 {
		m |= 4
	}
	if mask.W != 0.0 {
		m |= 8
	}
	return m
}

func b3BlendW4(a, b, mask b3FloatW4) b3FloatW4 {
	r := a
	if mask.X != 0.0 {
		r.X = b.X
	}
	if mask.Y != 0.0 {
		r.Y = b.Y
	}
	if mask.Z != 0.0 {
		r.Z = b.Z
	}
	if mask.W != 0.0 {
		r.W = b.W
	}
	return r
}

func b3EmbedIndexW4(value b3FloatW4, baseIndex, bitCount int) b3FloatW4 {
	mask := (uint32(1) << bitCount) - 1
	lanes := [4]float32{value.X, value.Y, value.Z, value.W}
	for i := 0; i < 4; i++ {
		bits := math.Float32bits(lanes[i])
		bits = (bits &^ mask) | uint32(baseIndex+i)
		lanes[i] = math.Float32frombits(bits)
	}
	return b3FloatW4{lanes[0], lanes[1], lanes[2], lanes[3]}
}

func b3MinIndexW4(a b3FloatW4, bitCount int) int {
	m := a.X
	if a.Y < m {
		m = a.Y
	}
	if a.Z < m {
		m = a.Z
	}
	if a.W < m {
		m = a.W
	}
	bits := math.Float32bits(m)
	return int(bits & ((uint32(1) << bitCount) - 1))
}

func b3TransposeW4(r0, r1, r2, r3 b3FloatW4) (c0, c1, c2, c3 b3FloatW4) {
	t0 := b3FloatW4{r0.X, r2.X, r0.Y, r2.Y}
	t1 := b3FloatW4{r1.X, r3.X, r1.Y, r3.Y}
	t2 := b3FloatW4{r0.Z, r2.Z, r0.W, r2.W}
	t3 := b3FloatW4{r1.Z, r3.Z, r1.W, r3.W}
	c0 = b3FloatW4{t0.X, t1.X, t0.Y, t1.Y}
	c1 = b3FloatW4{t0.Z, t1.Z, t0.W, t1.W}
	c2 = b3FloatW4{t2.X, t3.X, t2.Y, t3.Y}
	c3 = b3FloatW4{t2.Z, t3.Z, t2.W, t3.W}
	return
}

func b3Atan2W4(y, x b3FloatW4) b3FloatW4 {
	zero := b3ZeroW4()
	ax := b3AbsW4(x)
	ay := b3AbsW4(y)
	mx := b3MaxW4(ay, ax)
	mn := b3MinW4(ay, ax)
	a := b3DivW4(mn, mx)

	s := b3MulW4(a, a)
	c := b3MulW4(s, a)
	q := b3MulW4(s, s)
	r := b3MulAddW4(b3SplatW4(0.18681418), b3SplatW4(0.024840285), q)
	t := b3SubW4(b3MulW4(b3SplatW4(-0.094097948), q), b3SplatW4(0.33213072))
	r = b3MulAddW4(t, r, s)
	r = b3MulAddW4(a, r, c)

	r = b3BlendW4(r, b3SubW4(b3SplatW4(1.57079637), r), b3GreaterThanW4(ay, ax))
	r = b3BlendW4(r, b3SubW4(b3SplatW4(3.14159274), r), b3LessThanW4(x, zero))
	r = b3BlendW4(r, b3NegW4(r), b3LessThanW4(y, zero))

	return b3BlendW4(r, zero, b3EqualsW4(b3AddW4(ax, ay), zero))
}

// Wide vec3 (4 lanes).
type b3Vec3W4 struct {
	X, Y, Z b3FloatW4
}

func b3LoadVW4(x, y, z []float32) b3Vec3W4 {
	return b3Vec3W4{b3LoadW4(x), b3LoadW4(y), b3LoadW4(z)}
}

func b3StoreVW4(x, y, z []float32, v b3Vec3W4) {
	b3StoreW4(x, v.X)
	b3StoreW4(y, v.Y)
	b3StoreW4(z, v.Z)
}

func b3SplatVW4(v Vec3) b3Vec3W4 {
	return b3Vec3W4{b3SplatW4(v.X), b3SplatW4(v.Y), b3SplatW4(v.Z)}
}

func b3NegVW4(a b3Vec3W4) b3Vec3W4 {
	return b3Vec3W4{b3NegW4(a.X), b3NegW4(a.Y), b3NegW4(a.Z)}
}

func b3MulSVW4(s b3FloatW4, a b3Vec3W4) b3Vec3W4 {
	return b3Vec3W4{b3MulW4(s, a.X), b3MulW4(s, a.Y), b3MulW4(s, a.Z)}
}

func b3MulSubSVW4(a b3Vec3W4, s b3FloatW4, b b3Vec3W4) b3Vec3W4 {
	return b3Vec3W4{
		b3SubW4(a.X, b3MulW4(s, b.X)),
		b3SubW4(a.Y, b3MulW4(s, b.Y)),
		b3SubW4(a.Z, b3MulW4(s, b.Z)),
	}
}

func b3MulAddSVW4(a b3Vec3W4, s b3FloatW4, b b3Vec3W4) b3Vec3W4 {
	return b3Vec3W4{
		b3AddW4(a.X, b3MulW4(s, b.X)),
		b3AddW4(a.Y, b3MulW4(s, b.Y)),
		b3AddW4(a.Z, b3MulW4(s, b.Z)),
	}
}

func b3SubVW4(a, b b3Vec3W4) b3Vec3W4 {
	return b3Vec3W4{b3SubW4(a.X, b.X), b3SubW4(a.Y, b.Y), b3SubW4(a.Z, b.Z)}
}

func b3AddVW4(a, b b3Vec3W4) b3Vec3W4 {
	return b3Vec3W4{b3AddW4(a.X, b.X), b3AddW4(a.Y, b.Y), b3AddW4(a.Z, b.Z)}
}

func b3DotW4(a, b b3Vec3W4) b3FloatW4 {
	return b3AddW4(b3AddW4(b3MulW4(a.X, b.X), b3MulW4(a.Y, b.Y)), b3MulW4(a.Z, b.Z))
}

func b3CrossW4(a, b b3Vec3W4) b3Vec3W4 {
	return b3Vec3W4{
		X: b3SubW4(b3MulW4(a.Y, b.Z), b3MulW4(a.Z, b.Y)),
		Y: b3SubW4(b3MulW4(a.Z, b.X), b3MulW4(a.X, b.Z)),
		Z: b3SubW4(b3MulW4(a.X, b.Y), b3MulW4(a.Y, b.X)),
	}
}

// b3V32 scalar 3-component vector matching simd.h (!B3_SIMD_SSE2).
type b3V32 = Vec3

var (
	b3ZeroVConst = b3V32{0.0, 0.0, 0.0}
	b3HalfVConst = b3V32{0.5, 0.5, 0.5}
	b3OneVConst  = b3V32{1.0, 1.0, 1.0}
)

func b3AddV(a, b b3V32) b3V32 { return b3V32{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func b3SubV(a, b b3V32) b3V32 { return b3V32{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func b3MulV(a, b b3V32) b3V32 {
	return b3V32{float32(a.X * b.X), float32(a.Y * b.Y), float32(a.Z * b.Z)}
}
func b3DivV(a, b b3V32) b3V32           { return b3V32{a.X / b.X, a.Y / b.Y, a.Z / b.Z} }
func b3NegV(a b3V32) b3V32              { return b3V32{-a.X, -a.Y, -a.Z} }
func b3ZeroV() b3V32                    { return b3V32{} }
func b3SplatV(x float32) b3V32          { return b3V32{x, x, x} }
func b3SplatXV(a b3V32) b3V32           { return b3V32{a.X, a.X, a.X} }
func b3SplatYV(a b3V32) b3V32           { return b3V32{a.Y, a.Y, a.Y} }
func b3SplatZV(a b3V32) b3V32           { return b3V32{a.Z, a.Z, a.Z} }
func b3AbsV(a b3V32) b3V32              { return Abs(a) }
func b3MinV(a, b b3V32) b3V32           { return Min(a, b) }
func b3MaxV(a, b b3V32) b3V32           { return Max(a, b) }
func b3CrossV(a, b b3V32) b3V32         { return Cross(a, b) }
func b3ModifiedCrossV(a, b b3V32) b3V32 { return b3ModifiedCross(a, b) }
func b3AnyLess3V(a, b b3V32) bool       { return a.X < b.X || a.Y < b.Y || a.Z < b.Z }
func b3AnyLessEq3V(a, b b3V32) bool     { return a.X <= b.X || a.Y <= b.Y || a.Z <= b.Z }
func b3AnyGreater3V(a, b b3V32) bool    { return a.X > b.X || a.Y > b.Y || a.Z > b.Z }
func b3AnyGreaterEq3V(a, b b3V32) bool  { return a.X >= b.X || a.Y >= b.Y || a.Z >= b.Z }
func b3AllLessEq3V(a, b b3V32) bool     { return a.X <= b.X && a.Y <= b.Y && a.Z <= b.Z }
func b3Dot3V(a, b b3V32) b3V32 {
	d := float32(a.X*b.X) + float32(a.Y*b.Y) + float32(a.Z*b.Z)
	return b3V32{d, d, d}
}

func b3OverlapAABBVScalar(a, b AABB) bool {
	return a.LowerBound.X <= b.UpperBound.X && a.LowerBound.Y <= b.UpperBound.Y && a.LowerBound.Z <= b.UpperBound.Z &&
		b.LowerBound.X <= a.UpperBound.X && b.LowerBound.Y <= a.UpperBound.Y && b.LowerBound.Z <= a.UpperBound.Z
}

func b3TestBoundsOverlapScalar(nodeMin1, nodeMax1, nodeMin2, nodeMax2 b3V32) bool {
	separation := b3MaxV(b3SubV(nodeMin2, nodeMax1), b3SubV(nodeMin1, nodeMax2))
	return b3AllLessEq3V(separation, b3ZeroVConst)
}

func b3TestBoundsRayOverlapScalar(nodeMin, nodeMax, rayStart, rayDelta b3V32) bool {
	nodeCenter := b3MulV(b3HalfVConst, b3AddV(nodeMin, nodeMax))
	nodeExtent := b3SubV(nodeMax, nodeCenter)
	rayStart = b3SubV(rayStart, nodeCenter)
	edgeSeparation := b3SubV(b3AbsV(b3CrossV(rayDelta, rayStart)), b3ModifiedCrossV(b3AbsV(rayDelta), nodeExtent))
	return b3AllLessEq3V(edgeSeparation, b3ZeroVConst)
}

func b3TestBoundsTriangleOverlapScalar(nodeCenter, nodeExtent, vertex1, vertex2, vertex3 b3V32) bool {
	two := b3SplatV(2.0)

	vertex1 = b3SubV(vertex1, nodeCenter)
	vertex2 = b3SubV(vertex2, nodeCenter)
	vertex3 = b3SubV(vertex3, nodeCenter)

	triangleMin := b3MinV(vertex1, b3MinV(vertex2, vertex3))
	triangleMax := b3MaxV(vertex1, b3MaxV(vertex2, vertex3))

	separation1 := b3SubV(triangleMin, nodeExtent)
	separation2 := b3AddV(triangleMax, nodeExtent)

	faceSeparation := b3MaxV(separation1, b3NegV(separation2))
	if b3AnyGreater3V(faceSeparation, b3ZeroVConst) {
		return false
	}

	edge1 := b3SubV(vertex2, vertex1)
	edge2 := b3SubV(vertex3, vertex2)
	edge3 := b3SubV(vertex1, vertex3)

	normal := b3CrossV(edge1, edge2)

	triangleSeparation := b3SubV(b3AbsV(b3Dot3V(normal, vertex1)), b3Dot3V(b3AbsV(normal), nodeExtent))
	if b3AnyGreater3V(triangleSeparation, b3ZeroVConst) {
		return false
	}

	edgeSeparation1 := b3SubV(b3SubV(b3AbsV(b3CrossV(edge1, b3AddV(vertex1, vertex3))), b3AbsV(b3CrossV(edge1, edge3))),
		b3MulV(two, b3ModifiedCrossV(b3AbsV(edge1), nodeExtent)))
	if b3AnyGreater3V(edgeSeparation1, b3ZeroVConst) {
		return false
	}

	edgeSeparation2 := b3SubV(b3SubV(b3AbsV(b3CrossV(edge2, b3AddV(vertex1, vertex2))), b3AbsV(b3CrossV(edge2, edge1))),
		b3MulV(two, b3ModifiedCrossV(b3AbsV(edge2), nodeExtent)))
	if b3AnyGreater3V(edgeSeparation2, b3ZeroVConst) {
		return false
	}

	edgeSeparation3 := b3SubV(b3SubV(b3AbsV(b3CrossV(edge3, b3AddV(vertex2, vertex3))), b3AbsV(b3CrossV(edge3, edge2))),
		b3MulV(two, b3ModifiedCrossV(b3AbsV(edge3), nodeExtent)))
	if b3AnyGreater3V(edgeSeparation3, b3ZeroVConst) {
		return false
	}

	return true
}

func b3IntersectRayTriangleScalar(rayStart, rayDelta, vertex1, vertex2, vertex3 b3V32) float32 {
	{
		edge1 := b3SubV(vertex3, vertex2)
		edge2 := b3SubV(vertex1, vertex3)
		edge3 := b3SubV(vertex2, vertex1)

		midPoint1 := b3MulV(b3HalfVConst, b3AddV(vertex2, vertex3))
		midPoint2 := b3MulV(b3HalfVConst, b3AddV(vertex3, vertex1))
		midPoint3 := b3MulV(b3HalfVConst, b3AddV(vertex1, vertex2))

		normal1 := b3CrossV(edge1, b3SubV(midPoint1, rayStart))
		normal2 := b3CrossV(edge2, b3SubV(midPoint2, rayStart))
		normal3 := b3CrossV(edge3, b3SubV(midPoint3, rayStart))

		// B3_TRANSPOSE3(normal1, normal2, normal3)
		temp1 := normal1.Y
		temp2 := normal1.Z
		temp3 := normal2.Z
		normal1.Y = normal2.X
		normal1.Z = normal3.X
		normal2.Z = normal3.Y
		normal2.X = temp1
		normal3.X = temp2
		normal3.Y = temp3

		rayDeltaX := b3SplatXV(rayDelta)
		rayDeltaY := b3SplatYV(rayDelta)
		rayDeltaZ := b3SplatZV(rayDelta)

		volumes := b3AddV(b3AddV(b3MulV(normal1, rayDeltaX), b3MulV(normal2, rayDeltaY)), b3MulV(normal3, rayDeltaZ))
		if b3AnyLess3V(volumes, b3ZeroVConst) {
			return 1.0
		}
	}

	edge1 := b3SubV(vertex2, vertex1)
	edge2 := b3SubV(vertex3, vertex1)
	normal := b3CrossV(edge1, edge2)

	denominator := b3Dot3V(normal, rayDelta)
	if b3AnyGreaterEq3V(denominator, b3ZeroVConst) {
		return 1.0
	}

	lambda := b3DivV(b3Dot3V(normal, b3SubV(vertex1, rayStart)), denominator)
	if b3AnyLessEq3V(lambda, b3ZeroVConst) {
		return 1.0
	}

	lambda = b3MinV(lambda, b3OneVConst)
	return lambda.X
}
