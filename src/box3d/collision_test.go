// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "testing"

func TestCollision(t *testing.T) {
	t.Run("AABBTest", func(t *testing.T) {
		a := AABB{
			LowerBound: Vec3{-1.0, -1.0, -1.0},
			UpperBound: Vec3{-2.0, -2.0, -2.0},
		}
		testEnsure(t, !IsValidAABB(a), "!IsValidAABB(a)")

		a.UpperBound = Vec3{1.0, 1.0, 0.0}
		testEnsure(t, IsValidAABB(a), "IsValidAABB(a)")

		b := AABB{
			LowerBound: Vec3{2.0, 2.0, 0.0},
			UpperBound: Vec3{4.0, 4.0, 0.0},
		}
		testEnsure(t, !AABBOverlaps(a, b), "!AABBOverlaps(a, b)")
		testEnsure(t, !AABBContains(a, b), "!AABBContains(a, b)")
	})

	t.Run("TestRayAABBIntersection", func(t *testing.T) {
		// Test 1: Ray passing through center of AABB
		{
			a := AABB{Vec3{-1.0, -1.0, -1.0}, Vec3{1.0, 1.0, 1.0}}
			var minF, maxF float32
			hit := b3RayCastAABB(a, Vec3{-2.0, 0.0, 0.0}, Vec3{2.0, 0.0, 0.0}, &minF, &maxF)
			testEnsure(t, hit, "test 1 hit")
			testEnsure(t, AbsFloat(minF-0.25) < 0.001, "test 1 minF")
			testEnsure(t, AbsFloat(maxF-0.75) < 0.001, "test 1 maxF")
		}
		// Test 2: Ray starting inside AABB
		{
			a := AABB{Vec3{-1.0, -1.0, -1.0}, Vec3{1.0, 1.0, 1.0}}
			var minF, maxF float32
			hit := b3RayCastAABB(a, Vec3{0.0, 0.0, 0.0}, Vec3{2.0, 0.0, 0.0}, &minF, &maxF)
			testEnsure(t, hit, "test 2 hit")
			testEnsure(t, minF == 0.0, "test 2 minF")
			testEnsure(t, AbsFloat(maxF-0.5) < 0.001, "test 2 maxF")
		}
		// Test 3: Ray ending inside AABB
		{
			a := AABB{Vec3{-1.0, -1.0, -1.0}, Vec3{1.0, 1.0, 1.0}}
			var minF, maxF float32
			hit := b3RayCastAABB(a, Vec3{-2.0, 0.0, 0.0}, Vec3{0.0, 0.0, 0.0}, &minF, &maxF)
			testEnsure(t, hit, "test 3 hit")
			testEnsure(t, AbsFloat(minF-0.5) < 0.001, "test 3 minF")
			testEnsure(t, maxF == 1.0, "test 3 maxF")
		}
		// Test 4: Ray completely inside AABB
		{
			a := AABB{Vec3{-2.0, -2.0, -2.0}, Vec3{2.0, 2.0, 2.0}}
			var minF, maxF float32
			hit := b3RayCastAABB(a, Vec3{-1.0, 0.0, 0.0}, Vec3{1.0, 0.0, 0.0}, &minF, &maxF)
			testEnsure(t, hit, "test 4 hit")
			testEnsure(t, minF == 0.0, "test 4 minF")
			testEnsure(t, maxF == 1.0, "test 4 maxF")
		}
		// Test 5: Ray missing AABB
		{
			a := AABB{Vec3{0.0, 0.0, 0.0}, Vec3{1.0, 1.0, 1.0}}
			var minF, maxF float32
			hit := b3RayCastAABB(a, Vec3{-1.0, 2.0, 0.5}, Vec3{2.0, 2.0, 0.5}, &minF, &maxF)
			testEnsure(t, !hit, "test 5 miss")
		}
		// Test 6: Ray parallel to AABB face (no intersection)
		{
			a := AABB{Vec3{0.0, 0.0, 0.0}, Vec3{1.0, 1.0, 1.0}}
			var minF, maxF float32
			hit := b3RayCastAABB(a, Vec3{-1.0, 2.0, 0.5}, Vec3{2.0, 2.0, 0.5}, &minF, &maxF)
			testEnsure(t, !hit, "test 6 miss")
		}
		// Test 7: Ray parallel to AABB face (within bounds)
		{
			a := AABB{Vec3{0.0, 0.0, 0.0}, Vec3{1.0, 1.0, 1.0}}
			var minF, maxF float32
			hit := b3RayCastAABB(a, Vec3{-1.0, 0.5, 0.5}, Vec3{2.0, 0.5, 0.5}, &minF, &maxF)
			testEnsure(t, hit, "test 7 hit")
			testEnsure(t, AbsFloat(minF-1.0/3.0) < 0.001, "test 7 minF")
			testEnsure(t, AbsFloat(maxF-2.0/3.0) < 0.001, "test 7 maxF")
		}
		// Test 8: Degenerate ray (point) inside AABB
		{
			a := AABB{Vec3{0.0, 0.0, 0.0}, Vec3{1.0, 1.0, 1.0}}
			var minF, maxF float32
			hit := b3RayCastAABB(a, Vec3{0.5, 0.5, 0.5}, Vec3{0.5, 0.5, 0.5}, &minF, &maxF)
			testEnsure(t, hit, "test 8 hit")
			testEnsure(t, minF == 0.0, "test 8 minF")
			testEnsure(t, maxF == 0.0, "test 8 maxF")
		}
		// Test 9: Degenerate ray (point) outside AABB
		{
			a := AABB{Vec3{0.0, 0.0, 0.0}, Vec3{1.0, 1.0, 1.0}}
			var minF, maxF float32
			hit := b3RayCastAABB(a, Vec3{2.0, 2.0, 2.0}, Vec3{2.0, 2.0, 2.0}, &minF, &maxF)
			testEnsure(t, !hit, "test 9 miss")
		}
		// Test 10: Ray pointing away from AABB
		{
			a := AABB{Vec3{0.0, 0.0, 0.0}, Vec3{1.0, 1.0, 1.0}}
			var minF, maxF float32
			hit := b3RayCastAABB(a, Vec3{-1.0, 0.5, 0.5}, Vec3{-2.0, 0.5, 0.5}, &minF, &maxF)
			testEnsure(t, !hit, "test 10 miss")
		}
		// Test 11: Ray hitting corner of AABB
		{
			a := AABB{Vec3{0.0, 0.0, 0.0}, Vec3{1.0, 1.0, 1.0}}
			var minF, maxF float32
			hit := b3RayCastAABB(a, Vec3{-1.0, -1.0, -1.0}, Vec3{2.0, 2.0, 2.0}, &minF, &maxF)
			testEnsure(t, hit, "test 11 hit")
			testEnsure(t, AbsFloat(minF-1.0/3.0) < 0.001, "test 11 minF")
			testEnsure(t, AbsFloat(maxF-2.0/3.0) < 0.001, "test 11 maxF")
		}
		// Test 12: Ray grazing edge of AABB
		{
			a := AABB{Vec3{0.0, 0.0, 0.0}, Vec3{1.0, 1.0, 1.0}}
			var minF, maxF float32
			hit := b3RayCastAABB(a, Vec3{-1.0, 0.0, 0.5}, Vec3{2.0, 0.0, 0.5}, &minF, &maxF)
			testEnsure(t, hit, "test 12 hit")
			testEnsure(t, AbsFloat(minF-1.0/3.0) < 0.001, "test 12 minF")
			testEnsure(t, AbsFloat(maxF-2.0/3.0) < 0.001, "test 12 maxF")
		}
	})

	t.Run("LargeWorldManifoldTest", func(t *testing.T) {
		boxA := MakeBoxHull(0.5, 0.5, 0.5)
		boxB := MakeBoxHull(0.5, 0.5, 0.5)
		sep := Vec3{0.9, 0.0, 0.0}

		var pointsOrigin [8]LocalManifoldPoint
		mOrigin := LocalManifold{Points: pointsOrigin[:]}

		xfAo := WorldTransformIdentity
		xfBo := WorldTransform{P: OffsetPos(PosZero, sep), Q: QuatIdentity}
		var cacheOrigin SATCache
		CollideHulls(&mOrigin, 8, &boxA.Base, &boxB.Base, InvMulWorldTransforms(xfAo, xfBo), &cacheOrigin)

		testEnsure(t, mOrigin.PointCount == 4, "mOrigin.PointCount == 4")
		for i := 0; i < mOrigin.PointCount; i++ {
			testEnsureSmall(t, mOrigin.Points[i].Separation+0.1, 0.01, "separation + 0.1")
		}
	})

	t.Run("LargeWorldAABBTest", func(t *testing.T) {
		box := MakeBoxHull(0.5, 0.5, 0.5)
		shape := b3Shape{
			shapeType: HullShape,
			hull:      &box.Base,
		}

		aabbOrigin := b3ComputeFatShapeAABB(&shape, WorldTransformIdentity, 0.0)
		testEnsureSmall(t, aabbOrigin.LowerBound.X+0.5, fltEps, "LowerBound.X")
		testEnsureSmall(t, aabbOrigin.LowerBound.Y+0.5, fltEps, "LowerBound.Y")
		testEnsureSmall(t, aabbOrigin.LowerBound.Z+0.5, fltEps, "LowerBound.Z")
		testEnsureSmall(t, aabbOrigin.UpperBound.X-0.5, fltEps, "UpperBound.X")
		testEnsureSmall(t, aabbOrigin.UpperBound.Y-0.5, fltEps, "UpperBound.Y")
		testEnsureSmall(t, aabbOrigin.UpperBound.Z-0.5, fltEps, "UpperBound.Z")
	})
}
