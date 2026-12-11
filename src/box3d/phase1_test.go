// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT
//
// Phase 1 unit tests ported 1:1 from:
//   test/test_allocator.c
//   test/test_bitset.c
//   test/test_container.c
//   test/test_id.c
//   test/test_math.c
//   test/test_name_cache.c (CacheUnit; NameRoundTrip/RollbackNames require Phase 3-4 World/Recording)
//   test/test_table.c

package box3d

import (
	"math"
	"testing"
	"unsafe"
)

// ---- Shared test PRNG helpers from shared/utils.h / shared/utils.c ----

const (
	testRandLimit = 32767
	testRandSeed  = 12345
)

var testRandomSeed uint32 = testRandSeed

func testRandomInt() int {
	x := testRandomSeed
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	testRandomSeed = x
	return int(x % (testRandLimit + 1))
}

func testRandomFloat() float32 {
	r := float32(testRandomInt() & testRandLimit)
	r /= testRandLimit
	r = 2.0*r - 1.0
	return r
}

func p1Ensure(t *testing.T, cond bool, msg string) {
	t.Helper()
	if !cond {
		t.Fatalf("ENSURE failed: %s", msg)
	}
}

func p1EnsureSmall(t *testing.T, val, tol float32, msg string) {
	t.Helper()
	if AbsFloat(val) > tol {
		t.Fatalf("ENSURE_SMALL failed: %s (val=%g, tol=%g)", msg, val, tol)
	}
}

// ---- test_allocator.c ----

type testAllocatorFoo struct {
	value1 int
	value2 float32
}

func TestAllocator(t *testing.T) {
	t.Run("TestBlockAllocate", func(t *testing.T) {
		allocator := b3CreateBlockAllocator[testAllocatorFoo](2)

		item1 := b3AllocateElement(&allocator)
		p1Ensure(t, item1 != nil, "item1 != nil")

		item2 := b3AllocateElement(&allocator)
		p1Ensure(t, item2 != nil, "item2 != nil")

		b3DestroyBlockAllocator(&allocator)
	})

	t.Run("TestBlockClear", func(t *testing.T) {
		allocator := b3CreateBlockAllocator[testAllocatorFoo](0)

		item1 := b3AllocateElement(&allocator)
		item2 := b3AllocateElement(&allocator)

		b3FreeElement(&allocator, item1)
		b3FreeElement(&allocator, item2)

		b3DestroyBlockAllocator(&allocator)
	})

	t.Run("TestBlockAlignment", func(t *testing.T) {
		testBlockAllocCycle := func(alloc func() any, free func(any)) {
			const count = b3BlockSize + 8
			var elements [count]any
			for j := 0; j < count; j++ {
				elements[j] = alloc()
				p1Ensure(t, elements[j] != nil, "allocated element != nil")
			}
			for j := 0; j < count; j++ {
				free(elements[j])
			}
			// Drain free list
			for j := 0; j < count; j++ {
				elements[j] = alloc()
				p1Ensure(t, elements[j] != nil, "re-allocated element != nil")
			}
			for j := 0; j < count; j++ {
				free(elements[j])
			}
		}

		// 12-byte struct, Manifold, and [3]Manifold matching test_allocator.c
		a1 := b3CreateBlockAllocator[[3]int32](0)
		testBlockAllocCycle(
			func() any { return b3AllocateElement(&a1) },
			func(p any) { b3FreeElement(&a1, p.(*[3]int32)) },
		)
		b3DestroyBlockAllocator(&a1)

		a2 := b3CreateBlockAllocator[Manifold](0)
		testBlockAllocCycle(
			func() any { return b3AllocateElement(&a2) },
			func(p any) { b3FreeElement(&a2, p.(*Manifold)) },
		)
		b3DestroyBlockAllocator(&a2)

		a3 := b3CreateBlockAllocator[[3]Manifold](0)
		testBlockAllocCycle(
			func() any { return b3AllocateElement(&a3) },
			func(p any) { b3FreeElement(&a3, p.(*[3]Manifold)) },
		)
		b3DestroyBlockAllocator(&a3)
	})
}

// ---- test_bitset.c ----

func TestBit(t *testing.T) {
	t.Run("TestBitMath", func(t *testing.T) {
		r1 := b3CLZ32(9)
		p1Ensure(t, r1 == 31-3, "b3CLZ32(9) == 28")

		for i := 1; i < 1000; i++ {
			e1 := b3LowerPowerOf2Exponent(i)
			e2 := int(math.Floor(math.Log2(float64(i))))
			p1Ensure(t, e1 == e2, "b3LowerPowerOf2Exponent matches floor(log2)")
		}
	})

	t.Run("TestBitSet", func(t *testing.T) {
		const count = 169
		bitSet := b3CreateBitSet(count)

		b3SetBitCountAndClear(&bitSet, count)
		var values [count]bool

		var i1, i2 uint32 = 0, 1
		b3SetBit(&bitSet, i1)
		values[i1] = true

		for i2 < count {
			b3SetBit(&bitSet, i2)
			values[i2] = true
			next := i1 + i2
			i1 = i2
			i2 = next
		}

		for i := uint32(0); i < count; i++ {
			value := b3GetBit(&bitSet, i)
			p1Ensure(t, value == values[i], "bitSet value matches expected")
		}

		b3DestroyBitSet(&bitSet)
	})
}

// ---- test_container.c ----

type testContainerFoo struct {
	a int
	b float32
}

type testContainerBar struct {
	a b3Array[int]
}

func TestContainer(t *testing.T) {
	t.Run("TestCreateDestroy", func(t *testing.T) {
		var a b3Array[int]
		a.destroy()
	})

	t.Run("TestAccess", func(t *testing.T) {
		var a b3Array[int]
		a.push(42)
		element := &a.data[0]
		p1Ensure(t, *element == 42, "*element == 42")
		a.destroy()
	})

	t.Run("TestIteration", func(t *testing.T) {
		var a b3Array[int]
		a.push(1)
		a.push(2)
		a.push(3)

		sum := 0
		for i := 0; i < a.count(); i++ {
			sum += a.data[i]
		}
		p1Ensure(t, sum == 6, "sum == 6")
		a.destroy()
	})

	t.Run("TestArrayOfStruct", func(t *testing.T) {
		var a b3Array[testContainerFoo]
		a.push(testContainerFoo{a: 1, b: 5.0})
		a.push(testContainerFoo{a: 2, b: 6.0})
		a.push(testContainerFoo{a: 3, b: 7.0})

		sum1 := 0
		sum2 := float32(0.0)
		for i := 0; i < a.count(); i++ {
			sum1 += a.data[i].a
			sum2 += a.data[i].b
		}
		p1Ensure(t, sum1 == 6, "sum1 == 6")
		p1Ensure(t, sum2 == 18.0, "sum2 == 18.0")
		a.destroy()
	})

	t.Run("TestStructWithArray", func(t *testing.T) {
		var a testContainerBar
		a.a.push(1)
		a.a.push(2)
		a.a.push(3)

		sum1 := 0
		for i := 0; i < a.a.count(); i++ {
			sum1 += a.a.data[i]
		}
		p1Ensure(t, sum1 == 6, "sum1 == 6")
		a.a.destroy()
	})

	t.Run("TestArrayEmplace", func(t *testing.T) {
		var a b3Array[int]
		const n = 100
		for i := 0; i < n; i++ {
			j := a.emplace()
			*j = i
		}

		sum := 0
		for i := 0; i < a.count(); i++ {
			sum += a.data[i]
		}
		p1Ensure(t, sum == n*(n-1)/2, "sum == n*(n-1)/2")
		a.destroy()
	})

	t.Run("TestArrayRemove", func(t *testing.T) {
		var a b3Array[int16]
		const n = 100
		a.reserve(n)
		p1Ensure(t, a.capacity() == n && a.count() == 0, "reserved capacity")

		for i := 0; i < n; i++ {
			a.push(int16(i))
		}

		sum := 0
		for i := 0; i < n; i++ {
			value := a.data[0]
			sum += int(value)
			a.removeSwap(0)
		}
		p1Ensure(t, sum == n*(n-1)/2, "sum after removeSwap")
		a.destroy()
	})

	t.Run("TestArrayPop", func(t *testing.T) {
		var a b3Array[int]
		const n = 10
		a.resize(n)
		p1Ensure(t, a.capacity() == n && a.count() == n, "resized capacity & count")

		for i := 0; i < n; i++ {
			a.data[i] = i
		}

		sum := 0
		for a.count() > 0 {
			sum += a.pop()
		}
		p1Ensure(t, sum == n*(n-1)/2, "sum after pop")
		a.destroy()
	})
}

// ---- test_id.c ----

func TestId(t *testing.T) {
	const x uint64 = 0x0123456789ABCDEF

	{
		id := LoadBodyId(x)
		y := StoreBodyId(id)
		p1Ensure(t, x == y, "BodyId roundtrip")
	}

	{
		id := LoadShapeId(x)
		y := StoreShapeId(id)
		p1Ensure(t, x == y, "ShapeId roundtrip")
	}

	{
		id := LoadJointId(x)
		y := StoreJointId(id)
		p1Ensure(t, x == y, "JointId roundtrip")
	}
}

// ---- test_math.c ----

func TestMath(t *testing.T) {
	const atanTol float32 = 0.00004

	for v := float32(-10.0); v < 10.0; v += 0.01 {
		angle := PI * v
		cs := ComputeCosSin(angle)
		c := float32(math.Cos(float64(angle)))
		s := float32(math.Sin(float64(angle)))

		// The cosine and sine approximations are accurate to about 0.1 degrees (0.002 radians)
		p1EnsureSmall(t, cs.Cosine-c, 0.002, "Cosine")
		p1EnsureSmall(t, cs.Sine-s, 0.002, "Sine")

		xn := UnwindAngle(angle)
		a := Atan2(s, c)
		p1Ensure(t, IsValidFloat(a), "IsValidFloat(a)")

		diff := AbsFloat(a - xn)

		// The two results can be off by 360 degrees (-pi and pi)
		if diff > PI {
			diff -= 2.0 * PI
		}

		// The approximate atan2 is quite accurate
		p1EnsureSmall(t, diff, atanTol, "Atan2 vs UnwindAngle")
	}

	for y := float32(-1.0); y <= 1.0; y += 0.01 {
		for x := float32(-1.0); x <= 1.0; x += 0.01 {
			a1 := Atan2(y, x)
			a2 := float32(math.Atan2(float64(y), float64(x)))
			diff := AbsFloat(a1 - a2)
			p1Ensure(t, IsValidFloat(a1), "IsValidFloat(a1)")
			p1EnsureSmall(t, diff, atanTol, "Atan2 grid")
		}
	}

	axisCases := [][2]float32{
		{1.0, 0.0},
		{-1.0, 0.0},
		{0.0, 1.0},
		{0.0, -1.0},
		{0.0, 0.0},
	}
	for _, tc := range axisCases {
		a1 := Atan2(tc[0], tc[1])
		a2 := float32(math.Atan2(float64(tc[0]), float64(tc[1])))
		diff := AbsFloat(a1 - a2)
		p1Ensure(t, IsValidFloat(a1), "IsValidFloat(a1)")
		p1EnsureSmall(t, diff, atanTol, "Atan2 axis case")
	}

	zero := Vec3{}
	one := Vec3{1.0, 1.0, 1.0}
	two := Vec3{2.0, 2.0, 2.0}

	v := Add(one, two)
	p1Ensure(t, v.X == 3.0 && v.Y == 3.0, "one + two")

	v = Sub(zero, two)
	p1Ensure(t, v.X == -2.0 && v.Y == -2.0, "zero - two")

	v = Add(two, two)
	p1Ensure(t, v.X != 5.0 && v.Y != 5.0, "two + two != 5")

	axis := Normalize(Vec3{-0.75, 0.5, 1.0})
	transform1 := Transform{P: Vec3{-2.0, 3.0, 0.0}, Q: QuatIdentity}
	transform2 := Transform{P: Vec3{1.0, 0.0, 0.0}, Q: MakeQuatFromAxisAngle(axis, PI)}

	transform := MulTransforms(transform2, transform1)

	v = TransformPoint(transform2, TransformPoint(transform1, two))
	u := TransformPoint(transform, two)

	p1EnsureSmall(t, u.X-v.X, 10.0*fltEps, "MulTransforms X")
	p1EnsureSmall(t, u.Y-v.Y, 10.0*fltEps, "MulTransforms Y")

	v = TransformPoint(transform1, two)
	v = InvTransformPoint(transform1, v)

	p1EnsureSmall(t, v.X-two.X, 8.0*fltEps, "InvTransformPoint X")
	p1EnsureSmall(t, v.Y-two.Y, 8.0*fltEps, "InvTransformPoint Y")

	relTransform := InvMulTransforms(transform1, transform2)
	v = InvTransformPoint(transform1, TransformPoint(transform2, two))
	u = TransformPoint(relTransform, two)
	p1EnsureSmall(t, u.X-v.X, 10.0*fltEps, "InvMulTransforms X")
	p1EnsureSmall(t, u.Y-v.Y, 10.0*fltEps, "InvMulTransforms Y")

	{
		axis = Vec3{0.0, 0.0, 1.0}
		q1 := MakeQuatFromAxisAngle(axis, -0.5*PI)
		q2 := ComputeQuatBetweenUnitVectors(Vec3{1.0, 0.0, 0.0}, Vec3{0.0, -1.0, 0.0})

		p1EnsureSmall(t, q1.V.X-q2.V.X, fltEps, "q1-q2 X")
		p1EnsureSmall(t, q1.V.Y-q2.V.Y, fltEps, "q1-q2 Y")
		p1EnsureSmall(t, q1.V.Z-q2.V.Z, fltEps, "q1-q2 Z")
		p1EnsureSmall(t, q1.S-q2.S, fltEps, "q1-q2 S")

		q3 := NormalizeQuat(Quat{V: Vec3{1.0, -2.0, 3.0}, S: 4.0})
		q4 := InvMulQuat(q3, q1)
		q5 := MulQuat(q3, q4)
		p1EnsureSmall(t, q1.V.X-q5.V.X, fltEps, "q1-q5 X")
		p1EnsureSmall(t, q1.V.Y-q5.V.Y, fltEps, "q1-q5 Y")
		p1EnsureSmall(t, q1.V.Z-q5.V.Z, fltEps, "q1-q5 Z")
		p1EnsureSmall(t, q1.S-q5.S, fltEps, "q1-q5 S")

		q6 := ComputeQuatBetweenUnitVectors(Vec3{0.0, 1.0, 0.0}, Vec3{0.0, -1.0, 0.0})
		p1EnsureSmall(t, q6.S, fltEps, "opposite quat S")
	}

	v = Normalize(Vec3{0.2, -0.5, 3.0})
	for z := float32(-1.0); z <= 1.0; z += 0.02 {
		for y := float32(-1.0); y <= 1.0; y += 0.02 {
			for x := float32(-1.0); x <= 1.0; x += 0.02 {
				if x == 0.0 && y == 0.0 && z == 0.0 {
					continue
				}

				u = Normalize(Vec3{x, y, z})

				r := ComputeQuatBetweenUnitVectors(v, u)
				p1Ensure(t, IsValidQuat(r), "IsValidQuat(r)")

				w := RotateVector(r, v)

				p1EnsureSmall(t, Dot(r.V, Cross(u, w))-b3ScalarTripleProduct(r.V, u, w), fltEps, "scalar triple product")

				// The quaternion between vectors can have lots of round off error at large angles.
				p1EnsureSmall(t, w.X-u.X, 0.001, "rotate X")
				p1EnsureSmall(t, w.Y-u.Y, 0.001, "rotate Y")
				p1EnsureSmall(t, w.Z-u.Z, 0.001, "rotate Z")

				// Twist angle testing
				var twist float32
				if r.S < 0.0 {
					twist = Atan2(-r.V.Z, -r.S)
				} else {
					twist = Atan2(r.V.Z, r.S)
				}
				twist *= 2.0
				p1Ensure(t, -PI <= twist && twist <= PI, "twist in [-PI, PI]")
			}
		}
	}

	{
		// More twist angle testing
		q := Quat{V: Vec3{-0.0558656752, -0.188799798, 0.00689807534}, S: -0.980401039}
		var twist float32
		if q.S < 0.0 {
			twist = Atan2(-q.V.Z, -q.S)
		} else {
			twist = Atan2(q.V.Z, q.S)
		}
		twist *= 2.0
		p1Ensure(t, -PI <= twist && twist <= PI, "specific twist in [-PI, PI]")
	}

	{
		m := Matrix3{
			CX: Vec3{3.0, 1.0, -1.0},
			CY: Vec3{-1.0, 3.0, 1.0},
			CZ: Vec3{1.0, -1.0, 3.0},
		}
		invM := InvertMatrix(m)
		a := MulMM(m, invM)
		p1EnsureSmall(t, a.CX.X-1.0, fltEps, "m*invM XX")
		p1EnsureSmall(t, a.CX.Y, fltEps, "m*invM XY")
		p1EnsureSmall(t, a.CX.Z, fltEps, "m*invM XZ")
		p1EnsureSmall(t, a.CY.X, fltEps, "m*invM YX")
		p1EnsureSmall(t, a.CY.Y-1.0, fltEps, "m*invM YY")
		p1EnsureSmall(t, a.CY.Z, fltEps, "m*invM YZ")
		p1EnsureSmall(t, a.CZ.X, fltEps, "m*invM ZX")
		p1EnsureSmall(t, a.CZ.Y, fltEps, "m*invM ZY")
		p1EnsureSmall(t, a.CZ.Z-1.0, fltEps, "m*invM ZZ")

		v = Vec3{1.0, -2.0, 3.0}
		u = MulMV(invM, MulMV(m, v))
		p1EnsureSmall(t, v.X-u.X, fltEps, "invM*m*v X")
		p1EnsureSmall(t, v.Y-u.Y, fltEps, "invM*m*v Y")
		p1EnsureSmall(t, v.Z-u.Z, fltEps, "invM*m*v Z")

		w := MulMV(invM, v)
		u = Solve3(m, v)
		p1EnsureSmall(t, w.X-u.X, fltEps, "Solve3 X")
		p1EnsureSmall(t, w.Y-u.Y, fltEps, "Solve3 Y")
		p1EnsureSmall(t, w.Z-u.Z, fltEps, "Solve3 Z")
	}

	{
		m := b3Matrix2{CX: Vec2{3.0, 1.0}, CY: Vec2{-1.0, 3.0}}
		invM := b3Invert2(m)
		a := b3MulMM2(m, invM)
		p1EnsureSmall(t, a.CX.X-1.0, fltEps, "m2*invM2 XX")
		p1EnsureSmall(t, a.CX.Y, fltEps, "m2*invM2 XY")
		p1EnsureSmall(t, a.CY.X, fltEps, "m2*invM2 YX")
		p1EnsureSmall(t, a.CY.Y-1.0, fltEps, "m2*invM2 YY")

		v2 := Vec2{1.0, -2.0}
		u2 := b3MulMV2(invM, b3MulMV2(m, v2))
		p1EnsureSmall(t, v2.X-u2.X, fltEps, "invM2*m2*v2 X")
		p1EnsureSmall(t, v2.Y-u2.Y, fltEps, "invM2*m2*v2 Y")

		w := b3MulMV2(invM, v2)
		u2 = b3Solve2(m, v2)
		p1EnsureSmall(t, w.X-u2.X, fltEps, "Solve2 X")
		p1EnsureSmall(t, w.Y-u2.Y, fltEps, "Solve2 Y")

		w = b3MulMV2(m, u2)
		p1EnsureSmall(t, w.X-v2.X, 10.0*fltEps, "m2*Solve2 X")
		p1EnsureSmall(t, w.Y-v2.Y, 10.0*fltEps, "m2*Solve2 Y")
	}

	testRandomSeed = testRandSeed
	for i := 0; i < 100; i++ {
		a := testRandomFloat()
		b := float64(a)
		c := float32(b)
		p1Ensure(t, c == a, "float32->float64->float32 exact")
	}

	q1 := QuatIdentity
	q2 := MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)
	const n = 100
	for i := 0; i <= n; i++ {
		alpha := float32(i) / float32(n)
		q := NLerp(q1, q2, alpha)
		angle := GetTwistAngle(q)
		p1EnsureSmall(t, alpha*0.5*PI-angle, 1.0*DegToRad, "NLerp twist angle")
	}

	{
		normal := Vec3{0.504055440, 0.621548057, 0.599671543}
		perp := b3ArbitraryPerp(normal)
		p1EnsureSmall(t, Dot(normal, perp), 2.0*fltEps, "ArbitraryPerp orthogonal")
	}

	{
		// World position boundary helpers. The query agrees with the built type sizes.
		p1Ensure(t, IsDoublePrecision() == (unsafe.Sizeof(Pos{}) > unsafe.Sizeof(Vec3{})), "IsDoublePrecision size check")

		// Deltas and offsets round trip exactly for representable inputs in both modes.
		a := Vec3{3.0, -5.0, 2.0}
		b := Vec3{1.0, 4.0, -6.0}
		pa := ToPos(a)
		pb := ToPos(b)

		d := SubPos(pa, pb)
		sub := Sub(a, b)
		p1Ensure(t, d.X == sub.X && d.Y == sub.Y && d.Z == sub.Z, "SubPos == Sub")

		back := SubPos(OffsetPos(pb, sub), pa)
		p1Ensure(t, back.X == 0.0 && back.Y == 0.0 && back.Z == 0.0, "OffsetPos roundtrip")

		r := ToVec3(pa)
		p1Ensure(t, r.X == a.X && r.Y == a.Y && r.Z == a.Z, "ToVec3 roundtrip")

		p1Ensure(t, IsValidPosition(pa), "IsValidPosition")

		axis2 := Normalize(Vec3{0.3, -0.7, 0.5})
		tA := Transform{P: a, Q: MakeQuatFromAxisAngle(axis2, 0.4)}
		tB := Transform{P: b, Q: MakeQuatFromAxisAngle(axis2, -1.1)}
		wA := MakeWorldTransform(tA)
		wB := MakeWorldTransform(tB)
		p1Ensure(t, IsValidWorldTransform(wA), "IsValidWorldTransform")

		relRef := InvMulTransforms(tA, tB)
		rel := InvMulWorldTransforms(wA, wB)
		p1EnsureSmall(t, rel.P.X-relRef.P.X, 1.0e-5, "InvMulWorldTransforms X")
		p1EnsureSmall(t, rel.P.Y-relRef.P.Y, 1.0e-5, "InvMulWorldTransforms Y")
		p1EnsureSmall(t, rel.P.Z-relRef.P.Z, 1.0e-5, "InvMulWorldTransforms Z")
		p1EnsureSmall(t, rel.Q.S-relRef.Q.S, 1.0e-5, "InvMulWorldTransforms Q.S")

		local := Vec3{0.5, -0.25, 1.5}
		back2 := InvTransformWorldPoint(wA, TransformWorldPoint(wA, local))
		p1EnsureSmall(t, back2.X-local.X, 1.0e-5, "TransformWorldPoint roundtrip X")
		p1EnsureSmall(t, back2.Y-local.Y, 1.0e-5, "TransformWorldPoint roundtrip Y")
		p1EnsureSmall(t, back2.Z-local.Z, 1.0e-5, "TransformWorldPoint roundtrip Z")

		relAB := InvMulWorldTransforms(wA, MulWorldTransforms(wA, tB))
		p1EnsureSmall(t, relAB.P.X-tB.P.X, 1.0e-5, "MulWorldTransforms roundtrip X")
		p1EnsureSmall(t, relAB.P.Y-tB.P.Y, 1.0e-5, "MulWorldTransforms roundtrip Y")
		p1EnsureSmall(t, relAB.P.Z-tB.P.Z, 1.0e-5, "MulWorldTransforms roundtrip Z")
	}

	{
		// Offset float slice loads (Issue #203).
		buffer := [8]float32{0.0, 1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0}
		for offset := 0; offset < 4; offset++ {
			src := buffer[offset:]
			vw := b3LoadW4(src)
			p1Ensure(t, vw.X == src[0] && vw.Y == src[1] && vw.Z == src[2] && vw.W == src[3], "b3LoadW4 offset")
		}
	}
}

// ---- test_name_cache.c (CacheUnit) ----

func TestNameCache(t *testing.T) {
	t.Run("CacheUnit", func(t *testing.T) {
		base := GetByteCount()

		cache := b3CreateNameCache()

		// Empty maps to the null id, which resolves to no string.
		p1Ensure(t, b3AddName(&cache, "") == b3NullName, "empty name -> null id")
		_, ok := b3FindName(&cache, b3NullName)
		p1Ensure(t, !ok, "null id not found")

		// Distinct strings get distinct ids and round-trip.
		crate := b3AddName(&cache, "crate")
		barrel := b3AddName(&cache, "barrel")
		p1Ensure(t, crate != b3NullName && barrel != b3NullName && crate != barrel, "distinct ids")

		name, ok := b3FindName(&cache, crate)
		p1Ensure(t, ok && name == "crate", "find crate")
		name, ok = b3FindName(&cache, barrel)
		p1Ensure(t, ok && name == "barrel", "find barrel")

		// Re-interning the same bytes returns the same id and stores no second entry.
		p1Ensure(t, b3AddName(&cache, "crate") == crate, "dedup crate")
		p1Ensure(t, len(cache.entries) == 2, "2 entries")

		// A name far longer than any inline buffer round-trips exactly.
		longBuf := make([]byte, 4095)
		for i := range longBuf {
			longBuf[i] = byte('a' + i%26)
		}
		longName := string(longBuf)
		longId := b3AddName(&cache, longName)
		name, ok = b3FindName(&cache, longId)
		p1Ensure(t, ok && name == longName, "long name roundtrip")
		p1Ensure(t, len(cache.entries) == 3, "3 entries")

		b3DestroyNameCache(&cache)

		p1Ensure(t, GetByteCount() == base, "byte count unchanged")
	})
}

// ---- test_table.c ----

func TestTable(t *testing.T) {
	const setSpan = 317
	const itemCount = (setSpan*setSpan - setSpan) / 2

	power := b3BoundingPowerOf2(3008)
	p1Ensure(t, power == 12, "b3BoundingPowerOf2(3008) == 12")

	nextPowerOf2 := b3RoundUpPowerOf2(3008)
	p1Ensure(t, nextPowerOf2 == (1<<power), "b3RoundUpPowerOf2(3008) == 1<<12")

	const N = setSpan
	var removed [itemCount]bool

	for iter := 0; iter < 1; iter++ {
		set := b3CreateSet(16)

		// Fill set
		for i := 0; i < N; i++ {
			for j := i + 1; j < N; j++ {
				key := b3ShapePairKey(i, j, 0)
				b3AddKey(&set, key)
			}
		}

		p1Ensure(t, set.count == itemCount, "set.count == itemCount")

		// Remove a portion of the set
		k := 0
		var removeCount uint32
		for i := 0; i < N; i++ {
			for j := i + 1; j < N; j++ {
				if j == i+1 {
					key := b3ShapePairKey(i, j, 0)
					b3RemoveKey(&set, key)
					removed[k] = true
					k++
					removeCount += 1
				} else {
					removed[k] = false
					k++
				}
			}
		}

		p1Ensure(t, set.count == (itemCount-removeCount), "set.count after remove")

		// Test key search
		ticks := GetTicks()

		k = 0
		for i := 0; i < N; i++ {
			for j := i + 1; j < N; j++ {
				key := b3ShapePairKey(j, i, 0)
				p1Ensure(t, b3ContainsKey(&set, key) || removed[k], "contains key or removed")
				k += 1
			}
		}

		ms := GetMilliseconds(ticks)
		t.Logf("set: count = %d, b3ContainsKey = %.5f ms, ave = %.5f us", itemCount, ms, 1000.0*ms/float32(itemCount))

		// Remove all keys from set
		for i := 0; i < N; i++ {
			for j := i + 1; j < N; j++ {
				key := b3ShapePairKey(i, j, 0)
				b3RemoveKey(&set, key)
			}
		}

		p1Ensure(t, set.count == 0, "set.count == 0")

		b3DestroySet(&set)
	}
}
