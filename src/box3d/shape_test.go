// SPDX-FileCopyrightText: 2023 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"math"
	"testing"
)

var (
	testShapeCapsule = Capsule{Center1: Vec3{-1.0, 0.0, 0.0}, Center2: Vec3{1.0, 0.0, 0.0}, Radius: 1.0}
	testShapeSphere  = Sphere{Center: Vec3{1.0, 0.0, 0.0}, Radius: 1.0}
	testShapeBox     BoxHull
)

const testShapeN = 4

func shapeMassTest(t *testing.T) {
	{
		md := ComputeSphereMass(&testShapeSphere, 1.0)
		mass := float32(4.0/3.0) * PI
		testEnsureSmall(t, md.Mass-mass, fltEps, "sphere mass")
		testEnsure(t, md.Center.X == 1.0 && md.Center.Y == 0.0, "sphere center")

		inertia := float32(2.0/5.0) * mass
		testEnsureSmall(t, md.Inertia.CX.X-inertia, fltEps, "sphere inertia X")
		testEnsureSmall(t, md.Inertia.CY.Y-inertia, fltEps, "sphere inertia Y")
		testEnsureSmall(t, md.Inertia.CZ.Z-inertia, fltEps, "sphere inertia Z")
	}

	{
		md := ComputeHullMass(&testShapeBox.Base, 1.0)
		mass := float32(2.0 * 2.0 * 2.0)
		testEnsureSmall(t, md.Mass-mass, fltEps, "box mass")
		testEnsureSmall(t, md.Center.X, fltEps, "box center X")
		testEnsureSmall(t, md.Center.Y, fltEps, "box center Y")
		testEnsureSmall(t, md.Center.Z, fltEps, "box center Z")
		inertia := (1.0 / 12.0) * mass * (2.0*2.0 + 2.0*2.0)
		testEnsureSmall(t, md.Inertia.CX.X-inertia, 2.0*fltEps, "box inertia X")
		testEnsureSmall(t, md.Inertia.CY.Y-inertia, 2.0*fltEps, "box inertia Y")
		testEnsureSmall(t, md.Inertia.CZ.Z-inertia, 2.0*fltEps, "box inertia Z")
	}

	{
		offset := Vec3{0.4, -0.7, 0.1}
		transform := Transform{P: offset, Q: QuatIdentity}
		h := Vec3{0.25, 0.5, 0.3}
		b1 := MakeBoxHull(h.X, h.Y, h.Z)
		b2 := MakeTransformedBoxHull(h.X, h.Y, h.Z, transform)

		m1 := ComputeHullMass(&b1.Base, 1.0)
		m2 := ComputeHullMass(&b2.Base, 1.0)

		testEnsureSmall(t, m1.Mass-m2.Mass, fltEps, "translated box mass")

		d := SubMM(b1.Base.CentralInertia, b2.Base.CentralInertia)
		testEnsureSmall(t, d.CX.X, fltEps, "d.CX.X")
		testEnsureSmall(t, d.CX.Y, fltEps, "d.CX.Y")
		testEnsureSmall(t, d.CX.Z, fltEps, "d.CX.Z")
		testEnsureSmall(t, d.CY.X, fltEps, "d.CY.X")
		testEnsureSmall(t, d.CY.Y, fltEps, "d.CY.Y")
		testEnsureSmall(t, d.CY.Z, fltEps, "d.CY.Z")
		testEnsureSmall(t, d.CZ.X, fltEps, "d.CZ.X")
		testEnsureSmall(t, d.CZ.Y, fltEps, "d.CZ.Y")
		testEnsureSmall(t, d.CZ.Z, fltEps, "d.CZ.Z")

		testEnsureSmall(t, m2.Center.X-offset.X, fltEps, "m2.Center.X")
		testEnsureSmall(t, m2.Center.Y-offset.Y, fltEps, "m2.Center.Y")
		testEnsureSmall(t, m2.Center.Z-offset.Z, fltEps, "m2.Center.Z")
	}

	{
		h1 := Vec3{0.25, 0.5, 0.3}
		h2 := Vec3{0.25, 0.3, 0.5}
		q := ComputeQuatBetweenUnitVectors(Vec3AxisY, Vec3AxisZ)
		transform := Transform{P: Vec3Zero, Q: q}
		b1 := MakeTransformedBoxHull(h1.X, h1.Y, h1.Z, transform)
		b2 := MakeBoxHull(h2.X, h2.Y, h2.Z)

		m1 := ComputeHullMass(&b1.Base, 1.0)
		m2 := ComputeHullMass(&b2.Base, 1.0)

		testEnsureSmall(t, m1.Mass-m2.Mass, fltEps, "rotated box mass")

		d := SubMM(b1.Base.CentralInertia, b2.Base.CentralInertia)
		testEnsureSmall(t, d.CX.X, fltEps, "d.CX.X")
		testEnsureSmall(t, d.CX.Y, fltEps, "d.CX.Y")
		testEnsureSmall(t, d.CX.Z, fltEps, "d.CX.Z")
		testEnsureSmall(t, d.CY.X, fltEps, "d.CY.X")
		testEnsureSmall(t, d.CY.Y, fltEps, "d.CY.Y")
		testEnsureSmall(t, d.CY.Z, fltEps, "d.CY.Z")
		testEnsureSmall(t, d.CZ.X, fltEps, "d.CZ.X")
		testEnsureSmall(t, d.CZ.Y, fltEps, "d.CZ.Y")
		testEnsureSmall(t, d.CZ.Z, fltEps, "d.CZ.Z")

		testEnsureSmall(t, m1.Center.X-m2.Center.X, fltEps, "rotated center X")
		testEnsureSmall(t, m1.Center.Y-m2.Center.Y, fltEps, "rotated center Y")
		testEnsureSmall(t, m1.Center.Z-m2.Center.Z, fltEps, "rotated center Z")
	}

	{
		offset := Vec3{0.4, -0.7, 0.1}
		h1 := Vec3{0.25, 0.5, 0.3}
		h2 := Vec3{0.25, 0.3, 0.5}
		q := ComputeQuatBetweenUnitVectors(Vec3AxisY, Vec3AxisZ)
		transform := Transform{P: offset, Q: q}
		b1 := MakeTransformedBoxHull(h1.X, h1.Y, h1.Z, transform)
		b2 := MakeBoxHull(h2.X, h2.Y, h2.Z)

		m1 := ComputeHullMass(&b1.Base, 1.0)
		m2 := ComputeHullMass(&b2.Base, 1.0)

		testEnsureSmall(t, m1.Mass-m2.Mass, fltEps, "transformed box mass")

		d := SubMM(b1.Base.CentralInertia, b2.Base.CentralInertia)
		testEnsureSmall(t, d.CX.X, fltEps, "d.CX.X")
		testEnsureSmall(t, d.CX.Y, fltEps, "d.CX.Y")
		testEnsureSmall(t, d.CX.Z, fltEps, "d.CX.Z")
		testEnsureSmall(t, d.CY.X, fltEps, "d.CY.X")
		testEnsureSmall(t, d.CY.Y, fltEps, "d.CY.Y")
		testEnsureSmall(t, d.CY.Z, fltEps, "d.CY.Z")
		testEnsureSmall(t, d.CZ.X, fltEps, "d.CZ.X")
		testEnsureSmall(t, d.CZ.Y, fltEps, "d.CZ.Y")
		testEnsureSmall(t, d.CZ.Z, fltEps, "d.CZ.Z")

		testEnsureSmall(t, m1.Center.X-offset.X, fltEps, "transformed center X")
		testEnsureSmall(t, m1.Center.Y-offset.Y, fltEps, "transformed center Y")
		testEnsureSmall(t, m1.Center.Z-offset.Z, fltEps, "transformed center Z")
	}

	{
		radius := testShapeCapsule.Radius
		length := Distance(testShapeCapsule.Center1, testShapeCapsule.Center2)

		md := ComputeCapsuleMass(&testShapeCapsule, 1.0)

		r := MakeBoxHull(radius+0.5*length, radius, radius)
		mdUpper := ComputeHullMass(&r.Base, 1.0)

		var points [2 * testShapeN * testShapeN]Vec3
		d := PI / float32(testShapeN-1.0)
		angle1 := -0.5 * PI
		index := 0
		for i := 0; i < testShapeN; i++ {
			s1 := float32(math.Sin(float64(angle1)))
			c1 := float32(math.Cos(float64(angle1)))
			angle2 := -0.5 * PI
			for j := 0; j < testShapeN; j++ {
				points[index].X = 1.0 + radius*c1
				points[index].Y = radius * s1 * float32(math.Cos(float64(angle2)))
				points[index].Z = radius * s1 * float32(math.Sin(float64(angle2)))
				angle2 += d
				index += 1
			}
			angle1 += d
		}

		angle1 = 0.5 * PI
		for i := 0; i < testShapeN; i++ {
			s1 := float32(math.Sin(float64(angle1)))
			c1 := float32(math.Cos(float64(angle1)))
			angle2 := -0.5 * PI
			for j := 0; j < testShapeN; j++ {
				points[index].X = -1.0 + radius*c1
				points[index].Y = radius * s1 * float32(math.Cos(float64(angle2)))
				points[index].Z = radius * s1 * float32(math.Sin(float64(angle2)))
				angle2 += d
				index += 1
			}
			angle1 += d
		}

		testEnsure(t, index == 2*testShapeN*testShapeN, "index == 2*N*N")

		hull := CreateHull(points[:], 2*testShapeN*testShapeN)
		mdLower := ComputeHullMass(hull, 1.0)

		testEnsure(t, mdLower.Mass < md.Mass && md.Mass < mdUpper.Mass, "capsule mass bounds")
		testEnsure(t, mdLower.Inertia.CX.X < md.Inertia.CX.X && md.Inertia.CX.X < mdUpper.Inertia.CX.X, "capsule inertia X bounds")
		testEnsure(t, mdLower.Inertia.CY.Y < md.Inertia.CY.Y && md.Inertia.CY.Y < mdUpper.Inertia.CY.Y, "capsule inertia Y bounds")
		testEnsure(t, mdLower.Inertia.CZ.Z < md.Inertia.CZ.Z && md.Inertia.CZ.Z < mdUpper.Inertia.CZ.Z, "capsule inertia Z bounds")

		DestroyHull(hull)
	}
}

func shapeAABBTest(t *testing.T) {
	{
		b := ComputeSphereAABB(&testShapeSphere, TransformIdentity)
		testEnsureSmall(t, b.LowerBound.X, fltEps, "sphere lower X")
		testEnsureSmall(t, b.LowerBound.Y+1.0, fltEps, "sphere lower Y")
		testEnsureSmall(t, b.LowerBound.Z+1.0, fltEps, "sphere lower Z")
		testEnsureSmall(t, b.UpperBound.X-2.0, fltEps, "sphere upper X")
		testEnsureSmall(t, b.UpperBound.Y-1.0, fltEps, "sphere upper Y")
		testEnsureSmall(t, b.UpperBound.Z-1.0, fltEps, "sphere upper Z")
	}

	{
		b := ComputeCapsuleAABB(&testShapeCapsule, TransformIdentity)
		testEnsureSmall(t, b.LowerBound.X+2.0, fltEps, "capsule lower X")
		testEnsureSmall(t, b.LowerBound.Y+1.0, fltEps, "capsule lower Y")
		testEnsureSmall(t, b.LowerBound.Z+1.0, fltEps, "capsule lower Z")
		testEnsureSmall(t, b.UpperBound.X-2.0, fltEps, "capsule upper X")
		testEnsureSmall(t, b.UpperBound.Y-1.0, fltEps, "capsule upper Y")
		testEnsureSmall(t, b.UpperBound.Z-1.0, fltEps, "capsule upper Z")
	}

	{
		b := ComputeHullAABB(&testShapeBox.Base, TransformIdentity)
		testEnsureSmall(t, b.LowerBound.X+1.0, fltEps, "box lower X")
		testEnsureSmall(t, b.LowerBound.Y+1.0, fltEps, "box lower Y")
		testEnsureSmall(t, b.LowerBound.Z+1.0, fltEps, "box lower Z")
		testEnsureSmall(t, b.UpperBound.X-1.0, fltEps, "box upper X")
		testEnsureSmall(t, b.UpperBound.Y-1.0, fltEps, "box upper Y")
		testEnsureSmall(t, b.UpperBound.Z-1.0, fltEps, "box upper Z")
	}
}

func checkCastHit(t *testing.T, out CastOutput, origin, translation, point, normal Vec3, fraction, tol float32) {
	t.Helper()
	testEnsure(t, out.Hit, "out.Hit")
	testEnsureSmall(t, out.Fraction-fraction, tol, "out.Fraction - fraction")
	testEnsureSmall(t, out.Point.X-point.X, tol, "out.Point.X - point.X")
	testEnsureSmall(t, out.Point.Y-point.Y, tol, "out.Point.Y - point.Y")
	testEnsureSmall(t, out.Point.Z-point.Z, tol, "out.Point.Z - point.Z")
	testEnsureSmall(t, out.Normal.X-normal.X, tol, "out.Normal.X - normal.X")
	testEnsureSmall(t, out.Normal.Y-normal.Y, tol, "out.Normal.Y - normal.Y")
	testEnsureSmall(t, out.Normal.Z-normal.Z, tol, "out.Normal.Z - normal.Z")

	onRay := MulAdd(origin, out.Fraction, translation)
	testEnsureSmall(t, Distance(out.Point, onRay), tol, "Distance(out.Point, onRay)")
}

func checkInitialOverlap(t *testing.T, out CastOutput, origin Vec3) {
	t.Helper()
	testEnsure(t, out.Hit, "out.Hit")
	testEnsure(t, out.Fraction == 0.0, "out.Fraction == 0.0")
	testEnsureSmall(t, Distance(out.Point, origin), fltEps, "Distance(out.Point, origin)")
	testEnsure(t, out.Normal.X == 0.0 && out.Normal.Y == 0.0 && out.Normal.Z == 0.0, "out.Normal == 0")
}

func rayCastSphereHitTest(t *testing.T) {
	s := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 1.0}

	{
		input := RayCastInput{Vec3{-4.0, 0.0, 0.0}, Vec3{8.0, 0.0, 0.0}, 1.0}
		out := RayCastSphere(&s, &input)
		checkCastHit(t, out, input.Origin, input.Translation, Vec3{-1.0, 0.0, 0.0}, Vec3{-1.0, 0.0, 0.0}, 3.0/8.0, 1e-5)
	}
	{
		input := RayCastInput{Vec3{0.0, 4.0, 0.0}, Vec3{0.0, -8.0, 0.0}, 1.0}
		out := RayCastSphere(&s, &input)
		checkCastHit(t, out, input.Origin, input.Translation, Vec3{0.0, 1.0, 0.0}, Vec3{0.0, 1.0, 0.0}, 3.0/8.0, 1e-5)
	}
	{
		input := RayCastInput{Vec3{0.0, 0.0, -4.0}, Vec3{0.0, 0.0, 8.0}, 1.0}
		out := RayCastSphere(&s, &input)
		checkCastHit(t, out, input.Origin, input.Translation, Vec3{0.0, 0.0, -1.0}, Vec3{0.0, 0.0, -1.0}, 3.0/8.0, 1e-5)
	}
	{
		s2 := Sphere{Center: Vec3{5.0, 0.0, 0.0}, Radius: 2.0}
		input := RayCastInput{Vec3{0.0, 0.0, 0.0}, Vec3{10.0, 0.0, 0.0}, 1.0}
		out := RayCastSphere(&s2, &input)
		checkCastHit(t, out, input.Origin, input.Translation, Vec3{3.0, 0.0, 0.0}, Vec3{-1.0, 0.0, 0.0}, 0.3, 1e-5)
	}
	{
		k := float32(0.70710678)
		input := RayCastInput{Vec3{-3.0, -3.0, 0.0}, Vec3{6.0, 6.0, 0.0}, 1.0}
		out := RayCastSphere(&s, &input)
		checkCastHit(t, out, input.Origin, input.Translation, Vec3{-k, -k, 0.0}, Vec3{-k, -k, 0.0}, 0.382149, 1e-4)
	}
}

func rayCastSphereMissTest(t *testing.T) {
	s := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 1.0}

	{
		input := RayCastInput{Vec3{-4.0, 0.0, 0.0}, Vec3{-8.0, 0.0, 0.0}, 1.0}
		testEnsure(t, RayCastSphere(&s, &input).Hit == false, "pointing away")
	}
	{
		input := RayCastInput{Vec3{-4.0, 3.0, 0.0}, Vec3{8.0, 0.0, 0.0}, 1.0}
		testEnsure(t, RayCastSphere(&s, &input).Hit == false, "passes wide")
	}
	{
		input := RayCastInput{Vec3{-4.0, 0.0, 0.0}, Vec3{8.0, 0.0, 0.0}, 0.3}
		testEnsure(t, RayCastSphere(&s, &input).Hit == false, "stops short")
	}
}

func rayCastSphereClipTest(t *testing.T) {
	s := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 1.0}

	{
		input := RayCastInput{Vec3{-4.0, 0.0, 0.0}, Vec3{8.0, 0.0, 0.0}, 0.374}
		testEnsure(t, RayCastSphere(&s, &input).Hit == false, "maxFraction 0.374 misses")
	}
	{
		input := RayCastInput{Vec3{-4.0, 0.0, 0.0}, Vec3{8.0, 0.0, 0.0}, 0.376}
		out := RayCastSphere(&s, &input)
		testEnsure(t, out.Hit, "maxFraction 0.376 hits")
		testEnsureSmall(t, out.Fraction-3.0/8.0, 1e-5, "out.Fraction - 3/8")
	}
}

func rayCastSphereInteriorTest(t *testing.T) {
	s := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 1.0}

	{
		input := RayCastInput{Vec3{0.3, 0.0, 0.0}, Vec3{8.0, 0.0, 0.0}, 1.0}
		out := RayCastSphere(&s, &input)
		testEnsure(t, out.Hit, "interior hit")
		testEnsure(t, out.Fraction == 0.0, "fraction == 0")
		testEnsureSmall(t, Distance(out.Point, input.Origin), fltEps, "point == origin")
	}
	{
		input := RayCastInput{Vec3{0.5, 0.0, 0.0}, Vec3{0.0, 0.0, 0.0}, 1.0}
		out := RayCastSphere(&s, &input)
		testEnsure(t, out.Hit, "zero length inside hit")
		testEnsureSmall(t, Distance(out.Point, input.Origin), fltEps, "point == origin")
	}
	{
		input := RayCastInput{Vec3{3.0, 0.0, 0.0}, Vec3{0.0, 0.0, 0.0}, 1.0}
		testEnsure(t, RayCastSphere(&s, &input).Hit == false, "zero length outside misses")
	}
}

func rayCastSphereGrazeTest(t *testing.T) {
	s := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 1.0}

	{
		input := RayCastInput{Vec3{-4.0, 0.999, 0.0}, Vec3{8.0, 0.0, 0.0}, 1.0}
		testEnsure(t, RayCastSphere(&s, &input).Hit, "graze inside hits")
	}
	{
		input := RayCastInput{Vec3{-4.0, 1.001, 0.0}, Vec3{8.0, 0.0, 0.0}, 1.0}
		testEnsure(t, RayCastSphere(&s, &input).Hit == false, "graze outside misses")
	}
}

var rayCapsule = Capsule{Center1: Vec3{-2.0, 0.0, 0.0}, Center2: Vec3{2.0, 0.0, 0.0}, Radius: 1.0}

func rayCastCapsuleSideTest(t *testing.T) {
	{
		input := RayCastInput{Vec3{0.0, 3.0, 0.0}, Vec3{0.0, -6.0, 0.0}, 1.0}
		out := RayCastCapsule(&rayCapsule, &input)
		checkCastHit(t, out, input.Origin, input.Translation, Vec3{0.0, 1.0, 0.0}, Vec3{0.0, 1.0, 0.0}, 1.0/3.0, 1e-5)
	}
	{
		input := RayCastInput{Vec3{0.0, 0.0, 3.0}, Vec3{0.0, 0.0, -6.0}, 1.0}
		out := RayCastCapsule(&rayCapsule, &input)
		checkCastHit(t, out, input.Origin, input.Translation, Vec3{0.0, 0.0, 1.0}, Vec3{0.0, 0.0, 1.0}, 1.0/3.0, 1e-5)
	}
	{
		input := RayCastInput{Vec3{-1.0, 3.0, 0.0}, Vec3{0.0, -6.0, 0.0}, 1.0}
		out := RayCastCapsule(&rayCapsule, &input)
		checkCastHit(t, out, input.Origin, input.Translation, Vec3{-1.0, 1.0, 0.0}, Vec3{0.0, 1.0, 0.0}, 1.0/3.0, 1e-5)
	}
}

func rayCastCapsuleObliqueTest(t *testing.T) {
	input := RayCastInput{Vec3{-3.0, 3.0, 0.0}, Vec3{4.0, -4.0, 0.0}, 1.0}
	out := RayCastCapsule(&rayCapsule, &input)
	checkCastHit(t, out, input.Origin, input.Translation, Vec3{-1.0, 1.0, 0.0}, Vec3{0.0, 1.0, 0.0}, 0.5, 1e-4)
}

func rayCastCapsuleCapTest(t *testing.T) {
	k := float32(0.70710678)

	{
		input := RayCastInput{Vec3{5.0, 0.0, 0.0}, Vec3{-8.0, 0.0, 0.0}, 1.0}
		out := RayCastCapsule(&rayCapsule, &input)
		checkCastHit(t, out, input.Origin, input.Translation, Vec3{3.0, 0.0, 0.0}, Vec3{1.0, 0.0, 0.0}, 1.0/4.0, 1e-5)
	}
	{
		input := RayCastInput{Vec3{4.0, 2.0, 0.0}, Vec3{-4.0, -4.0, 0.0}, 1.0}
		out := RayCastCapsule(&rayCapsule, &input)
		checkCastHit(t, out, input.Origin, input.Translation, Vec3{2.0 + k, k, 0.0}, Vec3{k, k, 0.0}, 0.323223, 1e-4)
	}
	{
		input := RayCastInput{Vec3{-4.0, 2.0, 0.0}, Vec3{4.0, -4.0, 0.0}, 1.0}
		out := RayCastCapsule(&rayCapsule, &input)
		checkCastHit(t, out, input.Origin, input.Translation, Vec3{-2.0 - k, k, 0.0}, Vec3{-k, k, 0.0}, 0.323223, 1e-4)
	}
}

func rayCastCapsuleMissTest(t *testing.T) {
	{
		input := RayCastInput{Vec3{0.0, 3.0, 0.0}, Vec3{0.0, 4.0, 0.0}, 1.0}
		testEnsure(t, RayCastCapsule(&rayCapsule, &input).Hit == false, "pointing away")
	}
	{
		input := RayCastInput{Vec3{0.0, 4.0, 2.0}, Vec3{0.0, -8.0, 0.0}, 1.0}
		testEnsure(t, RayCastCapsule(&rayCapsule, &input).Hit == false, "wide")
	}
	{
		input := RayCastInput{Vec3{0.0, 5.0, 0.0}, Vec3{0.0, -1.0, 0.0}, 1.0}
		testEnsure(t, RayCastCapsule(&rayCapsule, &input).Hit == false, "stops short")
	}
	{
		input := RayCastInput{Vec3{0.0, 3.0, 0.0}, Vec3{8.0, 0.0, 0.0}, 1.0}
		testEnsure(t, RayCastCapsule(&rayCapsule, &input).Hit == false, "parallel outside")
	}
	{
		input := RayCastInput{Vec3{4.0, 3.0, 0.0}, Vec3{0.0, -6.0, 0.0}, 1.0}
		testEnsure(t, RayCastCapsule(&rayCapsule, &input).Hit == false, "past c2 end")
	}
}

func rayCastCapsuleInteriorTest(t *testing.T) {
	{
		input := RayCastInput{Vec3{0.0, 0.0, 0.0}, Vec3{0.0, -5.0, 0.0}, 1.0}
		out := RayCastCapsule(&rayCapsule, &input)
		testEnsure(t, out.Hit, "on axis hit")
		testEnsure(t, out.Fraction == 0.0, "fraction == 0")
		testEnsureSmall(t, Distance(out.Point, input.Origin), fltEps, "point == origin")
	}
	{
		input := RayCastInput{Vec3{2.5, 0.0, 0.0}, Vec3{0.0, 0.0, 5.0}, 1.0}
		out := RayCastCapsule(&rayCapsule, &input)
		testEnsure(t, out.Hit, "inside c2 cap hit")
		testEnsure(t, out.Fraction == 0.0, "fraction == 0")
		testEnsureSmall(t, Distance(out.Point, input.Origin), fltEps, "point == origin")
	}
	{
		input := RayCastInput{Vec3{0.0, 0.0, 0.0}, Vec3{0.0, 0.0, 0.0}, 1.0}
		out := RayCastCapsule(&rayCapsule, &input)
		testEnsure(t, out.Hit, "zero length inside hit")
		testEnsureSmall(t, Distance(out.Point, input.Origin), fltEps, "point == origin")
	}
	{
		input := RayCastInput{Vec3{0.0, 3.0, 0.0}, Vec3{0.0, 0.0, 0.0}, 1.0}
		testEnsure(t, RayCastCapsule(&rayCapsule, &input).Hit == false, "zero length outside misses")
	}
}

func rayCastCapsuleDegenerateTest(t *testing.T) {
	c := Capsule{Center1: Vec3{0.0, 0.0, 0.0}, Center2: Vec3{0.0, 0.0, 0.0}, Radius: 1.0}
	input := RayCastInput{Vec3{-4.0, 0.0, 0.0}, Vec3{8.0, 0.0, 0.0}, 1.0}
	out := RayCastCapsule(&c, &input)
	checkCastHit(t, out, input.Origin, input.Translation, Vec3{-1.0, 0.0, 0.0}, Vec3{-1.0, 0.0, 0.0}, 3.0/8.0, 1e-5)
}

func rayCastCapsuleClipTest(t *testing.T) {
	{
		input := RayCastInput{Vec3{0.0, 3.0, 0.0}, Vec3{0.0, -6.0, 0.0}, 0.3}
		testEnsure(t, RayCastCapsule(&rayCapsule, &input).Hit == false, "maxFraction 0.3 misses")
	}
	{
		input := RayCastInput{Vec3{0.0, 3.0, 0.0}, Vec3{0.0, -6.0, 0.0}, 0.5}
		out := RayCastCapsule(&rayCapsule, &input)
		testEnsure(t, out.Hit, "maxFraction 0.5 hits")
		testEnsureSmall(t, out.Fraction-1.0/3.0, 1e-5, "out.Fraction - 1/3")
	}
}

func rayCastCapsuleParallelTest(t *testing.T) {
	axisY := Capsule{Center1: Vec3{0.0, 0.0, 0.0}, Center2: Vec3{0.0, 10.0, 0.0}, Radius: 1.0}
	{
		input := RayCastInput{Vec3{1.0001, 100.0, 0.0}, Vec3{-0.001, -200.0, 0.0}, 1.0}
		out := RayCastCapsule(&axisY, &input)
		testEnsure(t, out.Hit, "near parallel axisY hits")

		onSeg := PointToSegmentDistance(axisY.Center1, axisY.Center2, out.Point)
		testEnsureSmall(t, Distance(out.Point, onSeg)-axisY.Radius, 1e-3, "on capsule surface")
		onRay := MulAdd(input.Origin, out.Fraction, input.Translation)
		testEnsureSmall(t, Distance(out.Point, onRay), 1e-3, "on ray")
	}

	{
		input := RayCastInput{Vec3{-1000.0, 1.0001, 0.0}, Vec3{2000.0, -0.001, 0.0}, 1.0}
		out := RayCastCapsule(&rayCapsule, &input)
		testEnsure(t, out.Hit, "near parallel axisX hits")
		onSeg := PointToSegmentDistance(rayCapsule.Center1, rayCapsule.Center2, out.Point)
		testEnsureSmall(t, Distance(out.Point, onSeg)-rayCapsule.Radius, 1e-3, "on capsule surface")
	}

	{
		input := RayCastInput{Vec3{0.0, 3.0, 0.0}, Vec3{8.0, 0.0, 0.0}, 1.0}
		testEnsure(t, RayCastCapsule(&rayCapsule, &input).Hit == false, "parallel outside misses")
	}
}

func rayCastOverlapConventionTest(t *testing.T) {
	zero := Vec3{0.0, 0.0, 0.0}
	ray := Vec3{8.0, 0.0, 0.0}

	{
		s := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 1.0}
		inside := Vec3{0.2, 0.0, 0.0}
		outside := Vec3{3.0, 0.0, 0.0}
		moving := RayCastInput{inside, ray, 1.0}
		pointInside := RayCastInput{inside, zero, 1.0}
		pointOutside := RayCastInput{outside, zero, 1.0}
		checkInitialOverlap(t, RayCastSphere(&s, &moving), inside)
		checkInitialOverlap(t, RayCastSphere(&s, &pointInside), inside)
		testEnsure(t, RayCastSphere(&s, &pointOutside).Hit == false, "sphere point outside misses")
	}

	{
		inside := Vec3{0.0, 0.0, 0.0}
		outside := Vec3{0.0, 3.0, 0.0}
		moving := RayCastInput{inside, ray, 1.0}
		pointInside := RayCastInput{inside, zero, 1.0}
		pointOutside := RayCastInput{outside, zero, 1.0}
		checkInitialOverlap(t, RayCastCapsule(&rayCapsule, &moving), inside)
		checkInitialOverlap(t, RayCastCapsule(&rayCapsule, &pointInside), inside)
		testEnsure(t, RayCastCapsule(&rayCapsule, &pointOutside).Hit == false, "capsule point outside misses")
	}

	{
		inside := Vec3{0.3, 0.2, 0.1}
		outside := Vec3{3.0, 0.0, 0.0}
		moving := RayCastInput{inside, ray, 1.0}
		pointInside := RayCastInput{inside, zero, 1.0}
		pointOutside := RayCastInput{outside, zero, 1.0}
		checkInitialOverlap(t, RayCastHull(&testShapeBox.Base, &moving), inside)
		checkInitialOverlap(t, RayCastHull(&testShapeBox.Base, &pointInside), inside)
		testEnsure(t, RayCastHull(&testShapeBox.Base, &pointOutside).Hit == false, "hull point outside misses")
	}
}

func sphereHitError(shape Sphere, input RayCastInput, point Vec3) float64 {
	r := float64(shape.Radius)
	sx := float64(input.Origin.X) - float64(shape.Center.X)
	sy := float64(input.Origin.Y) - float64(shape.Center.Y)
	sz := float64(input.Origin.Z) - float64(shape.Center.Z)
	tx, ty, tz := float64(input.Translation.X), float64(input.Translation.Y), float64(input.Translation.Z)
	length := math.Sqrt(tx*tx + ty*ty + tz*tz)
	dx, dy, dz := tx/length, ty/length, tz/length
	b := sx*dx + sy*dy + sz*dz
	c := sx*sx + sy*sy + sz*sz - r*r
	tau := -b - math.Sqrt(b*b-c)
	ex := float64(point.X) - (float64(input.Origin.X) + tau*dx)
	ey := float64(point.Y) - (float64(input.Origin.Y) + tau*dy)
	ez := float64(point.Z) - (float64(input.Origin.Z) + tau*dz)
	return math.Sqrt(ex*ex + ey*ey + ez*ez)
}

func capsuleHitError(shape Capsule, input RayCastInput, point Vec3) float64 {
	ax := float64(shape.Center2.X) - float64(shape.Center1.X)
	ay := float64(shape.Center2.Y) - float64(shape.Center1.Y)
	az := float64(shape.Center2.Z) - float64(shape.Center1.Z)
	alen := math.Sqrt(ax*ax + ay*ay + az*az)
	ax /= alen
	ay /= alen
	az /= alen

	sx := float64(input.Origin.X) - float64(shape.Center1.X)
	sy := float64(input.Origin.Y) - float64(shape.Center1.Y)
	sz := float64(input.Origin.Z) - float64(shape.Center1.Z)
	tx, ty, tz := float64(input.Translation.X), float64(input.Translation.Y), float64(input.Translation.Z)
	tlen := math.Sqrt(tx*tx + ty*ty + tz*tz)
	dx, dy, dz := tx/tlen, ty/tlen, tz/tlen

	sa := sx*ax + sy*ay + sz*az
	da := dx*ax + dy*ay + dz*az
	spx, spy, spz := sx-sa*ax, sy-sa*ay, sz-sa*az
	dpx, dpy, dpz := dx-da*ax, dy-da*ay, dz-da*az
	A := dpx*dpx + dpy*dpy + dpz*dpz
	B := 2.0 * (spx*dpx + spy*dpy + spz*dpz)
	r := float64(shape.Radius)
	C := spx*spx + spy*spy + spz*spz - r*r
	tau := (-B - math.Sqrt(B*B-4.0*A*C)) / (2.0 * A)
	ex := float64(point.X) - (float64(input.Origin.X) + tau*dx)
	ey := float64(point.Y) - (float64(input.Origin.Y) + tau*dy)
	ez := float64(point.Z) - (float64(input.Origin.Z) + tau*dz)
	return math.Sqrt(ex*ex + ey*ey + ez*ez)
}

const rayMissSentinel = 1.0e30

func rayCastFarOriginTest(t *testing.T) {
	s := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 1.0}
	c := Capsule{Center1: Vec3{-2.0, 0.0, 0.0}, Center2: Vec3{2.0, 0.0, 0.0}, Radius: 1.0}

	h := Vec3{0.0, 0.0, 1.0}
	offsets := []float32{-0.7, 0.0, 0.7}
	distances := []float32{1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7}

	worstSphere := make([]float64, len(distances))
	worstCapsule := make([]float64, len(distances))

	t.Logf("    worst hit point error over a fan of skew rays, by origin distance:")
	t.Logf("    %-9s %-13s %-13s", "distance", "sphere", "capsule")
	for i := 0; i < len(distances); i++ {
		d := distances[i]
		var maxS, maxC float64

		for ia := 0; ia < len(offsets); ia++ {
			for ib := 0; ib < len(offsets); ib++ {
				u := Normalize(Vec3{offsets[ia], offsets[ib], 1.0})
				origin := MulAdd(h, d, u)
				translation := MulSV(-2.0*d, u)
				input := RayCastInput{origin, translation, 1.0}

				os := RayCastSphere(&s, &input)
				oc := RayCastCapsule(&c, &input)

				errS := rayMissSentinel
				if os.Hit {
					errS = sphereHitError(s, input, os.Point)
				}
				errC := rayMissSentinel
				if oc.Hit {
					errC = capsuleHitError(c, input, oc.Point)
				}

				if errS > maxS {
					maxS = errS
				}
				if errC > maxC {
					maxC = errC
				}
			}
		}

		worstSphere[i] = maxS
		worstCapsule[i] = maxC
		t.Logf("    %-9.0e %-13.3e %-13.3e", d, maxS, maxC)
	}

	for i := 0; i < len(distances); i++ {
		if distances[i] < 1.0e7 {
			floor := 16.0*float64(distances[i])*float64(fltEps) + 2.0e-6
			testEnsure(t, worstSphere[i] < floor, "worstSphere[i] < floor")
			testEnsure(t, worstCapsule[i] < floor, "worstCapsule[i] < floor")
		}
	}

	testEnsure(t, worstSphere[5] < 0.5 && worstCapsule[5] < 0.5, "worst at 1e6 < 0.5")
}

func rayCastShapeTest(t *testing.T) {
	input := RayCastInput{
		Origin:      Vec3{-4.0, 0.0, 0.0},
		Translation: Vec3{8.0, 0.0, 0.0},
		MaxFraction: 1.0,
	}

	{
		output := RayCastSphere(&testShapeSphere, &input)
		testEnsure(t, output.Hit, "sphere hit")
		testEnsureSmall(t, output.Normal.X+1.0, fltEps, "sphere normal X")
		testEnsureSmall(t, output.Normal.Y, fltEps, "sphere normal Y")
		testEnsureSmall(t, output.Normal.Z, fltEps, "sphere normal Z")
		testEnsureSmall(t, output.Fraction-0.5, fltEps, "sphere fraction")
	}

	{
		output := RayCastCapsule(&testShapeCapsule, &input)
		testEnsure(t, output.Hit, "capsule hit")
		testEnsureSmall(t, output.Normal.X+1.0, fltEps, "capsule normal X")
		testEnsureSmall(t, output.Normal.Y, fltEps, "capsule normal Y")
		testEnsureSmall(t, output.Normal.Z, fltEps, "capsule normal Z")
		testEnsureSmall(t, output.Fraction-1.0/4.0, fltEps, "capsule fraction")
	}

	{
		output := RayCastHull(&testShapeBox.Base, &input)
		testEnsure(t, output.Hit, "hull hit")
		testEnsureSmall(t, output.Normal.X+1.0, fltEps, "hull normal X")
		testEnsureSmall(t, output.Normal.Y, fltEps, "hull normal Y")
		testEnsureSmall(t, output.Normal.Z, fltEps, "hull normal Z")
		testEnsureSmall(t, output.Fraction-3.0/8.0, fltEps, "hull fraction")
	}
}

func checkShapeName(t *testing.T, shapeId ShapeId, expected string) {
	t.Helper()
	got := ShapeGetName(shapeId)
	testEnsure(t, got == expected, "ShapeGetName matches expected")
}

func shapeNameTest(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyId := CreateBody(worldId, &bodyDef)

	s := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}

	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0
	shapeId := CreateSphereShape(bodyId, &shapeDef, &s)
	checkShapeName(t, shapeId, "")

	shapeDef.Name = "box"
	namedId := CreateSphereShape(bodyId, &shapeDef, &s)
	checkShapeName(t, namedId, "box")

	ShapeSetName(shapeId, "wheel")
	checkShapeName(t, shapeId, "wheel")

	ShapeSetName(shapeId, "abcdefghijklmnopqrstuvwxyz")
	checkShapeName(t, shapeId, "abcdefghijklmnopqrstuvwxyz")

	ShapeSetName(shapeId, "")
	checkShapeName(t, shapeId, "")

	DestroyWorld(worldId)
}

func shapeFlagsTest(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyId := CreateBody(worldId, &bodyDef)

	s := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}

	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0
	shapeDef.EnableSensorEvents = true
	shapeDef.EnableContactEvents = true
	shapeDef.EnableHitEvents = true
	shapeDef.EnablePreSolveEvents = true
	shapeId := CreateSphereShape(bodyId, &shapeDef, &s)

	testEnsure(t, ShapeAreSensorEventsEnabled(shapeId), "sensor events enabled")
	testEnsure(t, ShapeAreContactEventsEnabled(shapeId), "contact events enabled")
	testEnsure(t, ShapeAreHitEventsEnabled(shapeId), "hit events enabled")
	testEnsure(t, ShapeArePreSolveEventsEnabled(shapeId), "presolve events enabled")

	ShapeEnableSensorEvents(shapeId, false)
	testEnsure(t, ShapeAreSensorEventsEnabled(shapeId) == false, "sensor events disabled")
	testEnsure(t, ShapeAreContactEventsEnabled(shapeId), "contact events still enabled")
	testEnsure(t, ShapeAreHitEventsEnabled(shapeId), "hit events still enabled")
	testEnsure(t, ShapeArePreSolveEventsEnabled(shapeId), "presolve events still enabled")

	ShapeEnableSensorEvents(shapeId, true)
	ShapeEnableHitEvents(shapeId, false)
	testEnsure(t, ShapeAreSensorEventsEnabled(shapeId), "sensor events re-enabled")
	testEnsure(t, ShapeAreContactEventsEnabled(shapeId), "contact events still enabled")
	testEnsure(t, ShapeAreHitEventsEnabled(shapeId) == false, "hit events disabled")
	testEnsure(t, ShapeArePreSolveEventsEnabled(shapeId), "presolve events still enabled")

	ShapeEnableContactEvents(shapeId, false)
	ShapeEnablePreSolveEvents(shapeId, false)
	testEnsure(t, ShapeAreSensorEventsEnabled(shapeId), "sensor events still enabled")
	testEnsure(t, ShapeAreContactEventsEnabled(shapeId) == false, "contact events disabled")
	testEnsure(t, ShapeAreHitEventsEnabled(shapeId) == false, "hit events still disabled")
	testEnsure(t, ShapeArePreSolveEventsEnabled(shapeId) == false, "presolve events disabled")

	DestroyWorld(worldId)
}

func shapeApplyWindWakeTest(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3Zero
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.IsAwake = false
	bodyId := CreateBody(worldId, &bodyDef)

	boxHull := MakeBoxHull(0.25, 0.25, 0.25)
	shapeDef := DefaultShapeDef()
	shapeId := CreateHullShape(bodyId, &shapeDef, &boxHull.Base)

	testEnsure(t, BodyIsAwake(bodyId) == false, "body asleep")

	ShapeApplyWind(shapeId, Vec3{20.0, 0.0, 0.0}, 1.0, 0.0, 100.0, false)
	testEnsure(t, BodyIsAwake(bodyId) == false, "body still asleep")

	ShapeApplyWind(shapeId, Vec3{20.0, 0.0, 0.0}, 1.0, 0.0, 100.0, true)
	testEnsure(t, BodyIsAwake(bodyId), "body awake")

	WorldStep(worldId, 1.0/60.0, 4)

	v := BodyGetLinearVelocity(bodyId)
	testEnsure(t, v.X > 0.0, "v.X > 0.0")

	DestroyWorld(worldId)
}

func checkShapeCentroid(t *testing.T, shapeId ShapeId, expected Vec3) {
	t.Helper()
	world := b3GetWorld(int(shapeId.World0))
	shape := &world.shapes.data[shapeId.Index1-1]
	testEnsure(t, Distance(shape.localCentroid, b3GetShapeCentroid(shape)) < fltEps, "localCentroid == b3GetShapeCentroid")
	testEnsure(t, Distance(shape.localCentroid, expected) < 1.0e-5, "localCentroid == expected")
}

func shapeSetGeometryCentroidTest(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyId := CreateBody(worldId, &bodyDef)

	boxHull := MakeBoxHull(0.5, 0.5, 0.5)
	shapeDef := DefaultShapeDef()
	shapeId := CreateHullShape(bodyId, &shapeDef, &boxHull.Base)
	checkShapeCentroid(t, shapeId, Vec3Zero)

	offset := Vec3{2.0, -1.0, 3.0}
	offsetHull := MakeOffsetBoxHull(0.5, 0.5, 0.5, offset)
	ShapeSetHull(shapeId, &offsetHull.Base)
	checkShapeCentroid(t, shapeId, offset)

	movedSphere := Sphere{Center: Vec3{-3.0, 1.0, 0.5}, Radius: 0.5}
	ShapeSetSphere(shapeId, &movedSphere)
	checkShapeCentroid(t, shapeId, movedSphere.Center)

	movedCapsule := Capsule{Center1: Vec3{1.0, 2.0, 0.0}, Center2: Vec3{3.0, 2.0, 0.0}, Radius: 0.25}
	ShapeSetCapsule(shapeId, &movedCapsule)
	checkShapeCentroid(t, shapeId, Vec3{2.0, 2.0, 0.0})

	WorldStep(worldId, 1.0/60.0, 4)

	DestroyWorld(worldId)
}

func shapeMaterialRecycleTest(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	groundId := CreateBody(worldId, &bodyDef)
	groundHull := MakeBoxHull(10.0, 0.5, 10.0)
	shapeDef := DefaultShapeDef()
	groundShapeId := CreateHullShape(groundId, &shapeDef, &groundHull.Base)

	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{0.0, 1.0, 0.0}
	bodyDef.EnableSleep = false
	crateId := CreateBody(worldId, &bodyDef)
	crateHull := MakeBoxHull(0.5, 0.5, 0.5)
	CreateHullShape(crateId, &shapeDef, &crateHull.Base)

	const timeStep float32 = 1.0 / 60.0
	for i := 0; i < 60; i++ {
		WorldStep(worldId, timeStep, 4)
	}

	testEnsure(t, WorldGetCounters(worldId).RecycledContactCount > 0, "RecycledContactCount > 0")

	material := ShapeGetSurfaceMaterial(groundShapeId)
	material.TangentVelocity = Vec3{1.0, 0.0, 0.0}
	ShapeSetSurfaceMaterial(groundShapeId, material)

	for i := 0; i < 60; i++ {
		WorldStep(worldId, timeStep, 4)
	}

	v := BodyGetLinearVelocity(crateId)
	testEnsure(t, v.X > 0.9, "v.X > 0.9")

	DestroyWorld(worldId)
}

func TestShape(t *testing.T) {
	testShapeBox = MakeBoxHull(1.0, 1.0, 1.0)

	t.Run("ShapeMassTest", shapeMassTest)
	t.Run("ShapeAABBTest", shapeAABBTest)
	t.Run("ShapeNameTest", shapeNameTest)
	t.Run("ShapeFlagsTest", shapeFlagsTest)
	t.Run("ShapeApplyWindWakeTest", shapeApplyWindWakeTest)
	t.Run("ShapeSetGeometryCentroidTest", shapeSetGeometryCentroidTest)
	t.Run("ShapeMaterialRecycleTest", shapeMaterialRecycleTest)
	t.Run("RayCastShapeTest", rayCastShapeTest)

	t.Run("RayCastSphereHitTest", rayCastSphereHitTest)
	t.Run("RayCastSphereMissTest", rayCastSphereMissTest)
	t.Run("RayCastSphereClipTest", rayCastSphereClipTest)
	t.Run("RayCastSphereInteriorTest", rayCastSphereInteriorTest)
	t.Run("RayCastSphereGrazeTest", rayCastSphereGrazeTest)

	t.Run("RayCastCapsuleSideTest", rayCastCapsuleSideTest)
	t.Run("RayCastCapsuleObliqueTest", rayCastCapsuleObliqueTest)
	t.Run("RayCastCapsuleCapTest", rayCastCapsuleCapTest)
	t.Run("RayCastCapsuleMissTest", rayCastCapsuleMissTest)
	t.Run("RayCastCapsuleInteriorTest", rayCastCapsuleInteriorTest)
	t.Run("RayCastCapsuleDegenerateTest", rayCastCapsuleDegenerateTest)
	t.Run("RayCastCapsuleClipTest", rayCastCapsuleClipTest)
	t.Run("RayCastCapsuleParallelTest", rayCastCapsuleParallelTest)

	t.Run("RayCastOverlapConventionTest", rayCastOverlapConventionTest)
	t.Run("RayCastFarOriginTest", rayCastFarOriginTest)
}
