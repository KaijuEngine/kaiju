// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// 1:1 Go port of test/test_hull.c.

package box3d

import (
	"bytes"
	"math"
	"testing"
)

var testCubeCorners = [8]Vec3{
	{1.0, 1.0, 1.0}, {-1.0, 1.0, 1.0}, {-1.0, -1.0, 1.0}, {1.0, -1.0, 1.0},
	{1.0, 1.0, -1.0}, {-1.0, 1.0, -1.0}, {-1.0, -1.0, -1.0}, {1.0, -1.0, -1.0},
}

func hullEnsureSmall(t *testing.T, v, tol float32, label string) {
	t.Helper()
	if AbsFloat(v) > tol {
		t.Fatalf("%s: |%g| > %g", label, v, tol)
	}
}

func TestCreateHullCube(t *testing.T) {
	hull := CreateHull(testCubeCorners[:], 8)
	if hull == nil {
		t.Fatal("CreateHull returned nil")
	}
	defer DestroyHull(hull)

	if hull.VertexCount != 8 {
		t.Fatalf("VertexCount = %d, want 8", hull.VertexCount)
	}
	if hull.EdgeCount != 24 {
		t.Fatalf("EdgeCount = %d, want 24", hull.EdgeCount)
	}
	if hull.FaceCount != 6 {
		t.Fatalf("FaceCount = %d, want 6", hull.FaceCount)
	}

	// Euler's identity for convex polyhedron
	if hull.VertexCount-hull.EdgeCount/2+hull.FaceCount != 2 {
		t.Fatal("Euler's identity violated")
	}

	ref := MakeBoxHull(1.0, 1.0, 1.0)

	hullEnsureSmall(t, hull.Volume-ref.Base.Volume, 1e-4, "volume")
	hullEnsureSmall(t, hull.SurfaceArea-ref.Base.SurfaceArea, 1e-4, "surfaceArea")
	hullEnsureSmall(t, hull.InnerRadius-ref.Base.InnerRadius, fltEps, "innerRadius")

	hullEnsureSmall(t, hull.Center.X-ref.Base.Center.X, 1e-5, "center.x")
	hullEnsureSmall(t, hull.Center.Y-ref.Base.Center.Y, 1e-5, "center.y")
	hullEnsureSmall(t, hull.Center.Z-ref.Base.Center.Z, 1e-5, "center.z")

	hullEnsureSmall(t, hull.AABB.LowerBound.X+1.0, fltEps, "lower.x")
	hullEnsureSmall(t, hull.AABB.LowerBound.Y+1.0, fltEps, "lower.y")
	hullEnsureSmall(t, hull.AABB.LowerBound.Z+1.0, fltEps, "lower.z")
	hullEnsureSmall(t, hull.AABB.UpperBound.X-1.0, fltEps, "upper.x")
	hullEnsureSmall(t, hull.AABB.UpperBound.Y-1.0, fltEps, "upper.y")
	hullEnsureSmall(t, hull.AABB.UpperBound.Z-1.0, fltEps, "upper.z")

	d := SubMM(hull.CentralInertia, ref.Base.CentralInertia)
	hullEnsureSmall(t, d.CX.X, 1e-4, "inertia.cx.x")
	hullEnsureSmall(t, d.CY.Y, 1e-4, "inertia.cy.y")
	hullEnsureSmall(t, d.CZ.Z, 1e-4, "inertia.cz.z")
	hullEnsureSmall(t, d.CX.Y, 1e-4, "inertia.cx.y")
	hullEnsureSmall(t, d.CX.Z, 1e-4, "inertia.cx.z")
	hullEnsureSmall(t, d.CY.Z, 1e-4, "inertia.cy.z")
	hullEnsureSmall(t, d.CY.X, 1e-4, "inertia.cy.x")
	hullEnsureSmall(t, d.CZ.X, 1e-4, "inertia.cz.x")
	hullEnsureSmall(t, d.CZ.Y, 1e-4, "inertia.cz.y")
}

func TestCreateHullTetrahedron(t *testing.T) {
	points := [4]Vec3{
		{0.0, 0.0, 0.0},
		{1.0, 0.0, 0.0},
		{0.0, 1.0, 0.0},
		{0.0, 0.0, 1.0},
	}

	hull := CreateHull(points[:], 4)
	if hull == nil {
		t.Fatal("CreateHull returned nil")
	}
	defer DestroyHull(hull)

	if hull.VertexCount != 4 || hull.EdgeCount != 12 || hull.FaceCount != 4 {
		t.Fatalf("counts = (%d, %d, %d), want (4, 12, 4)", hull.VertexCount, hull.EdgeCount, hull.FaceCount)
	}
	if hull.VertexCount-hull.EdgeCount/2+hull.FaceCount != 2 {
		t.Fatal("Euler's identity violated")
	}

	// Analytic values for the unit-corner tetrahedron at the origin.
	expectedVolume := float32(1.0 / 6.0)
	expectedSurfaceArea := float32(1.5) + 0.5*b3Sqrtf(3.0)
	expectedInnerRadius := float32(0.25) / b3Sqrtf(3.0)

	hullEnsureSmall(t, hull.Volume-expectedVolume, 1e-5, "volume")
	hullEnsureSmall(t, hull.SurfaceArea-expectedSurfaceArea, 1e-5, "surfaceArea")
	hullEnsureSmall(t, hull.InnerRadius-expectedInnerRadius, 1e-5, "innerRadius")

	hullEnsureSmall(t, hull.Center.X-0.25, 1e-5, "center.x")
	hullEnsureSmall(t, hull.Center.Y-0.25, 1e-5, "center.y")
	hullEnsureSmall(t, hull.Center.Z-0.25, 1e-5, "center.z")

	hullEnsureSmall(t, hull.AABB.LowerBound.X, fltEps, "lower.x")
	hullEnsureSmall(t, hull.AABB.LowerBound.Y, fltEps, "lower.y")
	hullEnsureSmall(t, hull.AABB.LowerBound.Z, fltEps, "lower.z")
	hullEnsureSmall(t, hull.AABB.UpperBound.X-1.0, fltEps, "upper.x")
	hullEnsureSmall(t, hull.AABB.UpperBound.Y-1.0, fltEps, "upper.y")
	hullEnsureSmall(t, hull.AABB.UpperBound.Z-1.0, fltEps, "upper.z")
}

func TestCreateHullDeterminism(t *testing.T) {
	h1 := CreateHull(testCubeCorners[:], 8)
	h2 := CreateHull(testCubeCorners[:], 8)
	if h1 == nil || h2 == nil {
		t.Fatal("CreateHull returned nil")
	}
	defer DestroyHull(h1)
	defer DestroyHull(h2)

	if h1.ByteCount != h2.ByteCount {
		t.Fatalf("ByteCount mismatch: %d vs %d", h1.ByteCount, h2.ByteCount)
	}
	if h1.Hash == 0 {
		t.Fatal("Hash is zero")
	}
	if h1.Hash != h2.Hash {
		t.Fatalf("Hash mismatch: %x vs %x", h1.Hash, h2.Hash)
	}
	if !b3CompareHullData(h1, h2) {
		t.Fatal("b3CompareHullData returned false for identical hulls")
	}
	if !bytes.Equal(b3SerializeHullBytes(h1, true), b3SerializeHullBytes(h2, true)) {
		t.Fatal("serialized hull bytes differ")
	}
}

func TestCreateHullMaxVertex(t *testing.T) {
	const sphereN = 6
	var points [sphereN * sphereN]Vec3
	index := 0
	for i := 0; i < sphereN; i++ {
		theta := PI * float32(i) / float32(sphereN-1)
		for j := 0; j < sphereN; j++ {
			phi := 2.0 * PI * float32(j) / float32(sphereN)
			points[index].X = float32(math.Sin(float64(theta)) * math.Cos(float64(phi)))
			points[index].Y = float32(math.Sin(float64(theta)) * math.Sin(float64(phi)))
			points[index].Z = float32(math.Cos(float64(theta)))
			index++
		}
	}

	// maxVertexCount honored as a strict cap.
	h1 := CreateHull(points[:], 8)
	if h1 == nil {
		t.Fatal("h1 == nil")
	}
	if h1.VertexCount > 8 {
		t.Fatalf("h1.VertexCount = %d > 8", h1.VertexCount)
	}
	DestroyHull(h1)

	// Below the floor: clamps up to 4.
	h2 := CreateHull(points[:], 1)
	if h2 == nil {
		t.Fatal("h2 == nil")
	}
	if h2.VertexCount < 4 || h2.VertexCount > MaxHullVertices {
		t.Fatalf("h2.VertexCount = %d out of [4, %d]", h2.VertexCount, MaxHullVertices)
	}
	DestroyHull(h2)

	// Above the ceiling: clamps down to MaxHullVertices.
	h3 := CreateHull(points[:], 1000)
	if h3 == nil {
		t.Fatal("h3 == nil")
	}
	if h3.VertexCount < 4 || h3.VertexCount > MaxHullVertices {
		t.Fatalf("h3.VertexCount = %d out of [4, %d]", h3.VertexCount, MaxHullVertices)
	}
	DestroyHull(h3)
}

func TestCreateHullRedundantInput(t *testing.T) {
	points := [20]Vec3{
		{1.0, 1.0, 1.0}, // corners
		{-1.0, 1.0, 1.0},
		{-1.0, -1.0, 1.0},
		{1.0, -1.0, 1.0},
		{1.0, 1.0, -1.0},
		{-1.0, 1.0, -1.0},
		{-1.0, -1.0, -1.0},
		{1.0, -1.0, -1.0},
		{1.0, 1.0, 1.0}, // duplicates
		{1.0, 1.0, 1.0},
		{0.0, 0.0, 0.0}, // interior points
		{0.5, 0.0, 0.0},
		{0.0, 0.5, 0.0},
		{0.0, 0.0, 0.5},
		{-0.5, 0.0, 0.0},
		{0.0, -0.5, 0.0},
		{0.0, 0.0, -0.5},
		{0.25, 0.25, 0.25},
		{-0.25, -0.25, -0.25},
		{0.5, 0.5, 0.5},
	}

	hull := CreateHull(points[:], 8)
	if hull == nil {
		t.Fatal("hull == nil")
	}
	defer DestroyHull(hull)

	if hull.VertexCount != 8 || hull.EdgeCount != 24 || hull.FaceCount != 6 {
		t.Fatalf("counts = (%d, %d, %d), want (8, 24, 6)", hull.VertexCount, hull.EdgeCount, hull.FaceCount)
	}

	ref := MakeBoxHull(1.0, 1.0, 1.0)

	hullEnsureSmall(t, hull.Volume-ref.Base.Volume, 1e-4, "volume")
	hullEnsureSmall(t, hull.SurfaceArea-ref.Base.SurfaceArea, 1e-4, "surfaceArea")
	hullEnsureSmall(t, hull.InnerRadius-ref.Base.InnerRadius, fltEps, "innerRadius")

	hullEnsureSmall(t, hull.Center.X-ref.Base.Center.X, 1e-5, "center.x")
	hullEnsureSmall(t, hull.Center.Y-ref.Base.Center.Y, 1e-5, "center.y")
	hullEnsureSmall(t, hull.Center.Z-ref.Base.Center.Z, 1e-5, "center.z")

	hullEnsureSmall(t, hull.AABB.LowerBound.X+1.0, fltEps, "lower.x")
	hullEnsureSmall(t, hull.AABB.LowerBound.Y+1.0, fltEps, "lower.y")
	hullEnsureSmall(t, hull.AABB.LowerBound.Z+1.0, fltEps, "lower.z")
	hullEnsureSmall(t, hull.AABB.UpperBound.X-1.0, fltEps, "upper.x")
	hullEnsureSmall(t, hull.AABB.UpperBound.Y-1.0, fltEps, "upper.y")
	hullEnsureSmall(t, hull.AABB.UpperBound.Z-1.0, fltEps, "upper.z")
}

func TestCreateHullClone(t *testing.T) {
	original := CreateHull(testCubeCorners[:], 8)
	if original == nil {
		t.Fatal("original == nil")
	}
	defer DestroyHull(original)

	clone := CloneHull(original)
	if clone == nil {
		t.Fatal("clone == nil")
	}
	defer DestroyHull(clone)

	if clone.ByteCount != original.ByteCount {
		t.Fatalf("ByteCount mismatch: %d vs %d", clone.ByteCount, original.ByteCount)
	}
	if !b3CompareHullData(clone, original) {
		t.Fatal("clone differs from original")
	}
	if !bytes.Equal(b3SerializeHullBytes(clone, true), b3SerializeHullBytes(original, true)) {
		t.Fatal("clone bytes differ from original")
	}
}

func TestCreateHullCylinder(t *testing.T) {
	const height = float32(2.0)
	const radius = float32(1.0)
	const sides = 8
	const yOffset = float32(0.0)

	hull := CreateCylinder(height, radius, yOffset, sides)
	if hull == nil {
		t.Fatal("CreateCylinder returned nil")
	}
	defer DestroyHull(hull)

	if int(hull.VertexCount) != 2*sides || int(hull.EdgeCount) != 6*sides || int(hull.FaceCount) != sides+2 {
		t.Fatalf("counts = (%d, %d, %d)", hull.VertexCount, hull.EdgeCount, hull.FaceCount)
	}

	// Analytic n-gon prism values.
	halfAngle := PI / float32(sides)
	capArea := float32(sides) * 0.5 * radius * radius * float32(math.Sin(float64(2.0*halfAngle)))
	chordLen := 2.0 * radius * float32(math.Sin(float64(halfAngle)))
	lateralArea := float32(sides) * chordLen * height

	expectedVolume := capArea * height
	expectedSurfaceArea := 2.0*capArea + lateralArea
	expectedInnerRadius := radius * float32(math.Cos(float64(halfAngle)))

	hullEnsureSmall(t, (hull.Volume-expectedVolume)/expectedVolume, 1e-4, "volume")
	hullEnsureSmall(t, (hull.SurfaceArea-expectedSurfaceArea)/expectedSurfaceArea, 1e-4, "surfaceArea")
	hullEnsureSmall(t, hull.InnerRadius-expectedInnerRadius, 1e-5, "innerRadius")

	hullEnsureSmall(t, hull.Center.X, 1e-5, "center.x")
	hullEnsureSmall(t, hull.Center.Y-(yOffset+0.5*height), 1e-5, "center.y")
	hullEnsureSmall(t, hull.Center.Z, 1e-5, "center.z")

	hullEnsureSmall(t, hull.AABB.LowerBound.X+radius, fltEps, "lower.x")
	hullEnsureSmall(t, hull.AABB.LowerBound.Y-yOffset, fltEps, "lower.y")
	hullEnsureSmall(t, hull.AABB.LowerBound.Z+radius, fltEps, "lower.z")
	hullEnsureSmall(t, hull.AABB.UpperBound.X-radius, fltEps, "upper.x")
	hullEnsureSmall(t, hull.AABB.UpperBound.Y-(yOffset+height), fltEps, "upper.y")
	hullEnsureSmall(t, hull.AABB.UpperBound.Z-radius, fltEps, "upper.z")
}

// Inlined XorShift32 + Shoemake unit-vector recipe matching test_hull.c.
func fillSphereSample(points []Vec3, seed uint32) {
	const randLimitLocal uint32 = 32767
	for i := range points {
		var u [3]float32
		for k := 0; k < 3; k++ {
			seed ^= seed << 13
			seed ^= seed >> 17
			seed ^= seed << 5
			r := float32(seed & randLimitLocal)
			r /= float32(randLimitLocal)
			u[k] = r
		}
		u1 := u[0]
		u2 := 2.0 * PI * u[1]
		u3 := 2.0 * PI * u[2]
		sqrt1MinusU1 := b3Sqrtf(1.0 - u1)
		sqrtU1 := b3Sqrtf(u1)
		points[i].X = sqrt1MinusU1 * float32(math.Sin(float64(u2)))
		points[i].Y = sqrt1MinusU1 * float32(math.Cos(float64(u2)))
		points[i].Z = sqrtU1 * float32(math.Sin(float64(u3)))
	}
}

func TestCreateHullSphereReduction(t *testing.T) {
	var points [64]Vec3
	fillSphereSample(points[:], 12345)

	hull := CreateHull(points[:], 20)
	if hull == nil {
		t.Fatal("CreateHull returned nil")
	}
	defer DestroyHull(hull)

	if hull.VertexCount < 4 || hull.VertexCount > 20 {
		t.Fatalf("VertexCount = %d out of [4, 20]", hull.VertexCount)
	}
	if hull.VertexCount-hull.EdgeCount/2+hull.FaceCount != 2 {
		t.Fatal("Euler's identity violated")
	}
}

func fillCubeSample(points []Vec3, seed uint32) {
	const randLimitLocal uint32 = 32767
	for i := range points {
		var v [3]float32
		for k := 0; k < 3; k++ {
			seed ^= seed << 13
			seed ^= seed >> 17
			seed ^= seed << 5
			r := float32(seed & randLimitLocal)
			r /= float32(randLimitLocal)
			v[k] = 2.0*r - 1.0
		}
		points[i] = Vec3{v[0], v[1], v[2]}
	}
}

func TestCreateHullSphereStress(t *testing.T) {
	const n = 512
	var points [n]Vec3

	seeds := []uint32{12345, 1, 0xdeadbeef, 0xcafef00d}
	mValues := []int{16, 24, 32}

	for _, seed := range seeds {
		fillSphereSample(points[:], seed)

		for _, m := range mValues {
			hull := CreateHull(points[:], m)
			if hull == nil {
				t.Fatalf("seed=%x m=%d: CreateHull returned nil", seed, m)
			}
			if hull.VertexCount < 4 || int(hull.VertexCount) > m {
				t.Fatalf("seed=%x m=%d: VertexCount=%d", seed, m, hull.VertexCount)
			}
			if hull.VertexCount-hull.EdgeCount/2+hull.FaceCount != 2 {
				t.Fatalf("seed=%x m=%d: Euler violated", seed, m)
			}
			if hull.FaceCount < 4 {
				t.Fatalf("seed=%x m=%d: FaceCount=%d", seed, m, hull.FaceCount)
			}
			DestroyHull(hull)
		}
	}
}

func TestCreateHullMergeChurnStress(t *testing.T) {
	const n = 4096
	points := make([]Vec3, n)
	seeds := []uint32{12345, 0xdeadbeef}

	for _, seed := range seeds {
		fillCubeSample(points, seed)

		// Stamp the 8 corners last so they're guaranteed extremes.
		for c := 0; c < 8; c++ {
			var p Vec3
			if c&1 != 0 {
				p.X = 1.0
			} else {
				p.X = -1.0
			}
			if c&2 != 0 {
				p.Y = 1.0
			} else {
				p.Y = -1.0
			}
			if c&4 != 0 {
				p.Z = 1.0
			} else {
				p.Z = -1.0
			}
			points[n-8+c] = p
		}

		hull := CreateHull(points, 64)
		if hull == nil {
			t.Fatalf("seed=%x: CreateHull returned nil", seed)
		}
		if hull.VertexCount != 8 || hull.EdgeCount != 24 || hull.FaceCount != 6 {
			t.Fatalf("seed=%x: counts=(%d,%d,%d), want (8,24,6)", seed, hull.VertexCount, hull.EdgeCount, hull.FaceCount)
		}
		DestroyHull(hull)
	}
}

func exactQuat(axis Vec3, radians float32) Quat {
	half := 0.5 * float64(radians)
	s := float32(math.Sin(half))
	return Quat{V: Vec3{s * axis.X, s * axis.Y, s * axis.Z}, S: float32(math.Cos(half))}
}

var testBoxCornerSigns = [8]Vec3{
	{1.0, 1.0, 1.0}, {-1.0, 1.0, 1.0}, {-1.0, -1.0, 1.0}, {1.0, -1.0, 1.0},
	{1.0, 1.0, -1.0}, {-1.0, 1.0, -1.0}, {-1.0, -1.0, -1.0}, {1.0, -1.0, -1.0},
}

func checkTransformedBox(t *testing.T, h Vec3, xf Transform) {
	t.Helper()
	box := MakeTransformedBoxHull(h.X, h.Y, h.Z, xf)
	const tol = float32(1e-5)

	// Each corner is the transform of the signed half extent.
	for i := 0; i < 8; i++ {
		local := Vec3{testBoxCornerSigns[i].X * h.X, testBoxCornerSigns[i].Y * h.Y, testBoxCornerSigns[i].Z * h.Z}
		expected := TransformPoint(xf, local)
		hullEnsureSmall(t, box.BoxPoints[i].X-expected.X, tol, "point.x")
		hullEnsureSmall(t, box.BoxPoints[i].Y-expected.Y, tol, "point.y")
		hullEnsureSmall(t, box.BoxPoints[i].Z-expected.Z, tol, "point.z")
	}

	// Face normals rotate with the box, offsets carry the rotated normal through the translation.
	localNormals := [6]Vec3{
		Neg(Vec3AxisX), Vec3AxisX, Neg(Vec3AxisY), Vec3AxisY, Neg(Vec3AxisZ), Vec3AxisZ,
	}
	localOffsets := [6]float32{h.X, h.X, h.Y, h.Y, h.Z, h.Z}
	for i := 0; i < 6; i++ {
		n := RotateVector(xf.Q, localNormals[i])
		offset := localOffsets[i] + Dot(n, xf.P)
		hullEnsureSmall(t, box.BoxPlanes[i].Normal.X-n.X, tol, "plane.normal.x")
		hullEnsureSmall(t, box.BoxPlanes[i].Normal.Y-n.Y, tol, "plane.normal.y")
		hullEnsureSmall(t, box.BoxPlanes[i].Normal.Z-n.Z, tol, "plane.normal.z")
		hullEnsureSmall(t, box.BoxPlanes[i].Offset-offset, tol, "plane.offset")
	}

	// SoA vertex mirrors match the AoS points on all eight lanes.
	for i := 0; i < 8; i++ {
		hullEnsureSmall(t, box.VX[i]-box.BoxPoints[i].X, tol, "vx")
		hullEnsureSmall(t, box.VY[i]-box.BoxPoints[i].Y, tol, "vy")
		hullEnsureSmall(t, box.VZ[i]-box.BoxPoints[i].Z, tol, "vz")
	}

	// SoA normal mirrors carry the six real faces and zero the two pad lanes.
	for i := 0; i < 6; i++ {
		hullEnsureSmall(t, box.NX[i]-box.BoxPlanes[i].Normal.X, tol, "nx")
		hullEnsureSmall(t, box.NY[i]-box.BoxPlanes[i].Normal.Y, tol, "ny")
		hullEnsureSmall(t, box.NZ[i]-box.BoxPlanes[i].Normal.Z, tol, "nz")
	}
	if box.NX[6] != 0.0 || box.NX[7] != 0.0 ||
		box.NY[6] != 0.0 || box.NY[7] != 0.0 ||
		box.NZ[6] != 0.0 || box.NZ[7] != 0.0 {
		t.Fatal("SoA normal pad lanes are non-zero")
	}

	// The stored AABB bounds every baked corner.
	pointBox := MakeAABB(box.BoxPoints[:], 0.0)
	if !AABBContains(box.Base.AABB, pointBox) {
		t.Fatal("box.Base.AABB does not contain all baked corners")
	}
}

func TestTransformedBoxHull(t *testing.T) {
	h := Vec3{0.25, 0.5, 0.3}

	// Identity.
	checkTransformedBox(t, h, TransformIdentity)

	// Translation only.
	translated := Transform{P: Vec3{0.4, -0.7, 0.1}, Q: QuatIdentity}
	checkTransformedBox(t, h, translated)

	// Rotation only.
	rotated := Transform{P: Vec3Zero, Q: exactQuat(Vec3AxisY, 0.25*PI)}
	checkTransformedBox(t, h, rotated)

	// Translation and rotation together.
	transformed := Transform{P: Vec3{3.0, -2.0, 1.5}, Q: exactQuat(Vec3AxisZ, 0.25*PI)}
	checkTransformedBox(t, h, transformed)
}

func TestCreateHullDegenerate(t *testing.T) {
	collinear := [8]Vec3{
		{0.0, 0.0, 0.0}, {1.0, 0.0, 0.0}, {2.0, 0.0, 0.0}, {3.0, 0.0, 0.0},
		{4.0, 0.0, 0.0}, {5.0, 0.0, 0.0}, {6.0, 0.0, 0.0}, {7.0, 0.0, 0.0},
	}

	// Empty input.
	if CreateHull(collinear[:0], 8) != nil {
		t.Fatal("expected nil for empty input")
	}

	// Fewer than 4 points.
	if CreateHull(collinear[:3], 8) != nil {
		t.Fatal("expected nil for < 4 points")
	}

	// 8 coincident points.
	coincident := [8]Vec3{
		{1.0, 2.0, 3.0}, {1.0, 2.0, 3.0}, {1.0, 2.0, 3.0}, {1.0, 2.0, 3.0},
		{1.0, 2.0, 3.0}, {1.0, 2.0, 3.0}, {1.0, 2.0, 3.0}, {1.0, 2.0, 3.0},
	}
	if CreateHull(coincident[:], 8) != nil {
		t.Fatal("expected nil for coincident points")
	}

	// Collinear (along x-axis).
	if CreateHull(collinear[:], 8) != nil {
		t.Fatal("expected nil for collinear points")
	}

	// Coplanar (in the xy-plane).
	coplanar := [6]Vec3{
		{0.0, 0.0, 0.0}, {1.0, 0.0, 0.0}, {0.0, 1.0, 0.0},
		{1.0, 1.0, 0.0}, {2.0, 0.5, 0.0}, {0.5, 2.0, 0.0},
	}
	if CreateHull(coplanar[:], 8) != nil {
		t.Fatal("expected nil for coplanar points")
	}
}

func slabRandom(state *uint32) float32 {
	*state = *state*1664525 + 1013904223
	return float32(*state>>8) / 16777216.0
}

func TestCreateHullThinSlab(t *testing.T) {
	const pointCount = 400

	var points [pointCount]Vec3
	thicknesses := []float32{2e-5, 4e-5, 8e-5, 1e-4, 1.5e-4, 2e-4, 3e-4, 1e-3, 5e-3, 0.05, 0.2, 1.0}

	for _, thickness := range thicknesses {
		thin := thickness < 0.01
		count := 40
		if thin {
			count = pointCount
		}

		for seed := uint32(1); seed <= 40; seed++ {
			state := seed
			for j := 0; j < count; j++ {
				points[j].X = slabRandom(&state)*10.0 - 5.0
				points[j].Y = (slabRandom(&state) - 0.5) * thickness
				points[j].Z = slabRandom(&state)*10.0 - 5.0
			}

			hull := CreateHull(points[:count], MaxHullVertices)
			if thin {
				if hull != nil {
					DestroyHull(hull)
					t.Fatalf("thickness=%g seed=%d: expected nil for thin slab", thickness, seed)
				}
				continue
			}

			if hull == nil {
				t.Fatalf("thickness=%g seed=%d: CreateHull returned nil", thickness, seed)
			}
			if hull.FaceCount < 4 {
				t.Fatalf("thickness=%g seed=%d: FaceCount=%d", thickness, seed, hull.FaceCount)
			}
			if hull.VertexCount-hull.EdgeCount/2+hull.FaceCount != 2 {
				t.Fatalf("thickness=%g seed=%d: Euler violated", thickness, seed)
			}
			DestroyHull(hull)
		}
	}

	// Wide enough relative to its size, but thinner than linear slop
	halfThicknesses := [2]float32{0.4 * LinearSlop(), 0.6 * LinearSlop()}
	for i, h := range halfThicknesses {
		box := [8]Vec3{
			{-0.5, -h, -0.5}, {0.5, -h, -0.5}, {0.5, -h, 0.5}, {-0.5, -h, 0.5},
			{-0.5, h, -0.5}, {0.5, h, -0.5}, {0.5, h, 0.5}, {-0.5, h, 0.5},
		}

		hull := CreateHull(box[:], 8)
		if i == 0 {
			if hull != nil {
				DestroyHull(hull)
				t.Fatal("expected nil for box thinner than LinearSlop")
			}
		} else {
			if hull == nil {
				t.Fatal("expected non-nil for box thicker than LinearSlop")
			}
			if hull.FaceCount != 6 {
				t.Fatalf("FaceCount = %d, want 6", hull.FaceCount)
			}
			DestroyHull(hull)
		}
	}
}

func fillPoints2D(pts []Point2D, input []Vec2) {
	for i := range input {
		pts[i] = Point2D{
			P:             input[i],
			Separation:    0.0,
			OriginalIndex: i,
		}
	}
}

func hull2DArea(hull []Point2D) float32 {
	sum := float32(0.0)
	count := len(hull)
	for i := 0; i < count; i++ {
		next := (i + 1) % count
		sum += hull[i].P.X*hull[next].P.Y - hull[i].P.Y*hull[next].P.X
	}
	return 0.5 * sum
}

func TestHull2DSquare(t *testing.T) {
	input := [8]Vec2{
		{-1.0, -1.0}, {1.0, -1.0}, {1.0, 1.0}, {-1.0, 1.0},
		{0.0, 0.0}, {0.5, 0.25}, {-0.3, 0.6}, {0.1, -0.4},
	}

	var pts [8]Point2D
	var hull [16]Point2D
	fillPoints2D(pts[:], input[:])

	count := Hull2D(pts[:], 8, hull[:], 0)
	if count != 4 {
		t.Fatalf("count = %d, want 4", count)
	}
	if hull2DArea(hull[:count]) <= 0.0 {
		t.Fatal("expected positive CCW area")
	}

	var onHull [8]bool
	for i := 0; i < count; i++ {
		if hull[i].OriginalIndex < 0 || hull[i].OriginalIndex >= 8 {
			t.Fatalf("OriginalIndex out of range: %d", hull[i].OriginalIndex)
		}
		onHull[hull[i].OriginalIndex] = true
	}

	for i := 0; i < 4; i++ {
		if !onHull[i] {
			t.Fatalf("corner %d missing from hull", i)
		}
	}
	for i := 4; i < 8; i++ {
		if onHull[i] {
			t.Fatalf("interior point %d survived on hull", i)
		}
	}
}

func TestHull2DCollinear(t *testing.T) {
	input := [5]Vec2{
		{0.0, 0.0}, {1.0, 0.0}, {2.0, 0.0}, {3.0, 0.0}, {4.0, 0.0},
	}

	var pts [5]Point2D
	var hull [10]Point2D
	fillPoints2D(pts[:], input[:])

	if got := Hull2D(pts[:], 5, hull[:], 0); got != 2 {
		t.Fatalf("count = %d, want 2", got)
	}
}

func TestHull2DWeld(t *testing.T) {
	offset := 0.1 * LinearSlop()
	input := [5]Vec2{
		{-1.0, -1.0}, {1.0, -1.0}, {1.0, 1.0}, {-1.0, 1.0}, {-1.0 + offset, -1.0 + offset},
	}

	var pts [5]Point2D
	var hull [10]Point2D
	fillPoints2D(pts[:], input[:])

	count := Hull2D(pts[:], 5, hull[:], 0)
	if count != 4 {
		t.Fatalf("count = %d, want 4", count)
	}
	for i := 0; i < count; i++ {
		if hull[i].OriginalIndex == 4 {
			t.Fatal("higher-index welded point survived")
		}
	}
}

func TestSimplifyHull2DTarget(t *testing.T) {
	var pts [20]Point2D
	var hull [40]Point2D

	for i := 0; i < 20; i++ {
		angle := 2.0 * PI * float32(i) / 20.0
		pts[i] = Point2D{
			P:             Vec2{float32(math.Cos(float64(angle))), float32(math.Sin(float64(angle)))},
			Separation:    0.0,
			OriginalIndex: i,
		}
	}

	hullCount := Hull2D(pts[:], 20, hull[:], 0)
	if hullCount != 20 {
		t.Fatalf("hullCount = %d, want 20", hullCount)
	}

	count := SimplifyHull2D(hull[:], hullCount, 6)
	if count != 6 {
		t.Fatalf("count = %d, want 6", count)
	}
	if hull2DArea(hull[:count]) <= 0.0 {
		t.Fatal("expected positive CCW area")
	}
}

func TestSimplifyHull2DNoop(t *testing.T) {
	input := [4]Vec2{
		{-1.0, -1.0}, {1.0, -1.0}, {1.0, 1.0}, {-1.0, 1.0},
	}

	var pts [4]Point2D
	var hull [8]Point2D
	fillPoints2D(pts[:], input[:])

	hullCount := Hull2D(pts[:], 4, hull[:], 0)
	if hullCount != 4 {
		t.Fatalf("hullCount = %d, want 4", hullCount)
	}

	if got := SimplifyHull2D(hull[:], hullCount, 8); got != 4 {
		t.Fatalf("got %d, want 4", got)
	}
	if got := SimplifyHull2D(hull[:], hullCount, 4); got != 4 {
		t.Fatalf("got %d, want 4", got)
	}
}

func TestHull2DOrder(t *testing.T) {
	input := [8]Vec2{
		{-2.0, -1.0}, {0.0, -1.5}, {2.0, -1.0}, {2.5, 0.5},
		{1.0, 2.0}, {-1.0, 1.8}, {-2.5, 0.4}, {0.2, 0.1},
	}

	permutation := [8]int{5, 2, 7, 0, 4, 6, 1, 3}

	var pts [8]Point2D
	var hull [16]Point2D
	fillPoints2D(pts[:], input[:])

	count1 := Hull2D(pts[:], 8, hull[:], 0)
	if count1 != 7 {
		t.Fatalf("count1 = %d, want 7", count1)
	}

	var onHull1 [8]bool
	for i := 0; i < count1; i++ {
		onHull1[hull[i].OriginalIndex] = true
	}

	var shuffled [8]Point2D
	var shuffledHull [16]Point2D
	for i := 0; i < 8; i++ {
		shuffled[i] = Point2D{
			P:             input[permutation[i]],
			Separation:    0.0,
			OriginalIndex: i,
		}
	}

	count2 := Hull2D(shuffled[:], 8, shuffledHull[:], 0)
	if count2 != count1 {
		t.Fatalf("count2 = %d, want %d", count2, count1)
	}

	var onHull2 [8]bool
	for i := 0; i < count2; i++ {
		onHull2[permutation[shuffledHull[i].OriginalIndex]] = true
	}

	for i := 0; i < 8; i++ {
		if onHull1[i] != onHull2[i] {
			t.Fatalf("onHull mismatch at %d: %v vs %v", i, onHull1[i], onHull2[i])
		}
	}
}

func TestHull2DNearCollinear(t *testing.T) {
	input := [3]Vec2{
		{0.42742428183555603, -0.9914372563362122},
		{0.8582707643508911, -0.7915351390838623},
		{1.5856003761291504, -0.45407217741012573},
	}

	var pts [3]Point2D
	var hull [6]Point2D
	fillPoints2D(pts[:], input[:])

	count := Hull2D(pts[:], 3, hull[:], 0)
	if count < 2 || count > 3 {
		t.Fatalf("count = %d, want in [2, 3]", count)
	}

	for i := 0; i < count; i++ {
		for j := i + 1; j < count; j++ {
			if hull[i].OriginalIndex == hull[j].OriginalIndex {
				t.Fatalf("duplicate point %d", hull[i].OriginalIndex)
			}
		}
	}
}

func TestHull2DKeepCollinear(t *testing.T) {
	var input [9]Vec2
	for i := 0; i < 9; i++ {
		input[i] = Vec2{float32(i % 3), float32(i / 3)}
	}

	var pts [9]Point2D
	var hull [18]Point2D
	fillPoints2D(pts[:], input[:])
	if got := Hull2D(pts[:], 9, hull[:], 0); got != 4 {
		t.Fatalf("got %d, want 4", got)
	}

	fillPoints2D(pts[:], input[:])
	count := Hull2D(pts[:], 9, hull[:], Hull2DKeepCollinear)
	if count != 8 {
		t.Fatalf("count = %d, want 8", count)
	}
	if hull2DArea(hull[:count]) <= 0.0 {
		t.Fatal("expected positive area")
	}

	for i := 0; i < count; i++ {
		if hull[i].OriginalIndex == 4 {
			t.Fatal("center point survived")
		}
	}

	// All collinear keeps every point
	line := [4]Vec2{{0.0, 0.0}, {1.0, 0.0}, {2.0, 0.0}, {3.0, 0.0}}
	fillPoints2D(pts[:4], line[:])
	if got := Hull2D(pts[:], 4, hull[:], Hull2DKeepCollinear); got != 4 {
		t.Fatalf("all collinear got %d, want 4", got)
	}
}

func TestHull2DExactMerge(t *testing.T) {
	input := [5]Vec2{
		{-1.0, -1.0}, {1.0, -1.0}, {1.0, 1.0}, {-1.0, 1.0}, {-1.0, -1.0},
	}

	depths := [2]float32{2.0 * LinearSlop(), 0.5 * LinearSlop()}
	expected := [2]int{4, 0}

	for k := 0; k < 2; k++ {
		var pts [5]Point2D
		var hull [10]Point2D
		fillPoints2D(pts[:], input[:])
		pts[4].Separation = -depths[k]

		count := Hull2D(pts[:], 5, hull[:], Hull2DExactMerge)
		if count != 4 {
			t.Fatalf("k=%d: count = %d, want 4", k, count)
		}

		survivor := -1
		for i := 0; i < count; i++ {
			if hull[i].OriginalIndex == 0 || hull[i].OriginalIndex == 4 {
				survivor = hull[i].OriginalIndex
			}
		}
		if survivor != expected[k] {
			t.Fatalf("k=%d: survivor = %d, want %d", k, survivor, expected[k])
		}

		fillPoints2D(pts[:], input[:])
		pts[4].Separation = -depths[k]
		count = Hull2D(pts[:], 5, hull[:], 0)
		if count != 4 {
			t.Fatalf("k=%d default: count = %d, want 4", k, count)
		}

		for i := 0; i < count; i++ {
			if hull[i].OriginalIndex == 4 {
				t.Fatalf("k=%d default: index 4 should not survive", k)
			}
		}
	}
}

func TestHull2DIndexOrder(t *testing.T) {
	input := [8]Vec2{
		{1.0, 2.0}, {-2.5, 0.4}, {2.0, -1.0}, {0.2, 0.1},
		{-2.0, -1.0}, {2.5, 0.5}, {0.0, -1.5}, {-1.0, 1.8},
	}

	var pts [8]Point2D
	var hull [16]Point2D
	fillPoints2D(pts[:], input[:])
	count1 := Hull2D(pts[:], 8, hull[:], 0)

	var onHull [8]bool
	for i := 0; i < count1; i++ {
		onHull[hull[i].OriginalIndex] = true
	}

	fillPoints2D(pts[:], input[:])
	count2 := Hull2D(pts[:], 8, hull[:], Hull2DIndexOrder)
	if count2 != count1 {
		t.Fatalf("count2 = %d, want %d", count2, count1)
	}

	for i := 0; i < count2; i++ {
		if !onHull[hull[i].OriginalIndex] {
			t.Fatalf("point %d not on hull", hull[i].OriginalIndex)
		}
		if i > 0 && hull[i-1].OriginalIndex >= hull[i].OriginalIndex {
			t.Fatalf("not sorted by OriginalIndex at %d", i)
		}
	}
}

func TestHullPrimitivesQueriesAndMap(t *testing.T) {
	cone := CreateCone(2.0, 1.0, 0.5, 8)
	if cone == nil || !b3IsValidHull(cone) {
		t.Fatal("CreateCone failed")
	}
	defer DestroyHull(cone)

	rock := CreateRock(1.5)
	if rock == nil || !b3IsValidHull(rock) {
		t.Fatal("CreateRock failed")
	}
	defer DestroyHull(rock)

	complexHull := CreateComplexHull(1.0)
	if complexHull == nil || !b3IsValidHull(complexHull) {
		t.Fatal("CreateComplexHull failed")
	}
	defer DestroyHull(complexHull)

	// CloneAndTransformHull with reflection (negative scale) and rotation
	xf := Transform{P: Vec3{1.0, 2.0, -3.0}, Q: exactQuat(Vec3AxisY, 0.5)}
	mirrored := CloneAndTransformHull(cone, xf, Vec3{-2.0, 1.0, 1.5})
	if mirrored == nil || !b3IsValidHull(mirrored) {
		t.Fatal("CloneAndTransformHull mirrored failed")
	}
	defer DestroyHull(mirrored)
	hullEnsureSmall(t, mirrored.Volume-cone.Volume*3.0, 1e-3, "mirrored volume")

	// Box helpers
	cube := MakeCubeHull(1.0)
	if !b3IsValidHull(&cube.Base) {
		t.Fatal("MakeCubeHull invalid")
	}
	offBox := MakeOffsetBoxHull(1.0, 2.0, 3.0, Vec3{4.0, 5.0, 6.0})
	if !b3IsValidHull(&offBox.Base) {
		t.Fatal("MakeOffsetBoxHull invalid")
	}
	scaledBox := MakeScaledBoxHull(Vec3{1.0, 2.0, 3.0}, xf, Vec3{-1.0, 2.0, 0.5})
	if !b3IsValidHull(&scaledBox.Base) {
		t.Fatal("MakeScaledBoxHull invalid")
	}

	// Mass, AABB, swept AABB, extent, projected area, support vertex/face
	mass := ComputeHullMass(&cube.Base, 2.0)
	hullEnsureSmall(t, mass.Mass-16.0, 1e-4, "cube mass")
	aabb := ComputeHullAABB(&cube.Base, Transform{P: Vec3{1.0, 0.0, 0.0}, Q: QuatIdentity})
	hullEnsureSmall(t, aabb.LowerBound.X, 1e-5, "aabb.lower.x")
	hullEnsureSmall(t, aabb.UpperBound.X-2.0, 1e-5, "aabb.upper.x")
	swept := b3ComputeSweptHullAABB(&cube.Base, TransformIdentity, Transform{P: Vec3{2.0, 0.0, 0.0}, Q: QuatIdentity})
	hullEnsureSmall(t, swept.UpperBound.X-3.0, 1e-5, "swept.upper.x")

	ext := b3ComputeHullExtent(&cube.Base, Vec3Zero)
	hullEnsureSmall(t, ext.MinExtent-1.0, 1e-5, "minExtent")
	hullEnsureSmall(t, ext.MaxExtent.X-1.0, 1e-5, "maxExtent.x")
	projArea := b3ComputeHullProjectedArea(&cube.Base, Vec3AxisX)
	hullEnsureSmall(t, projArea-4.0, 1e-4, "projectedArea")

	sv := b3FindHullSupportVertex(&cube.Base, Vec3{1.0, 1.0, 1.0})
	hullEnsureSmall(t, cube.Base.Points[sv].X-1.0, 1e-5, "supportVertex.x")
	sf := b3FindHullSupportFace(&cube.Base, Vec3AxisY)
	hullEnsureSmall(t, cube.Base.Planes[sf].Normal.Y-1.0, 1e-5, "supportFace.y")

	// RayCastHull
	rayOut := RayCastHull(&cube.Base, &RayCastInput{
		Origin:      Vec3{-3.0, 0.0, 0.0},
		Translation: Vec3{6.0, 0.0, 0.0},
		MaxFraction: 1.0,
	})
	if !rayOut.Hit {
		t.Fatal("expected RayCastHull hit")
	}
	hullEnsureSmall(t, rayOut.Fraction-1.0/3.0, 1e-5, "ray fraction")
	hullEnsureSmall(t, rayOut.Normal.X+1.0, 1e-5, "ray normal.x")

	// OverlapHull & ShapeCastHull & b3CollideMoverAndHull
	pt := [1]Vec3{{0.5, 0.0, 0.0}}
	if !OverlapHull(&cube.Base, TransformIdentity, &ShapeProxy{Points: pt[:], Radius: 0.1}) {
		t.Fatal("expected OverlapHull true")
	}
	castPt := [1]Vec3{{-3.0, 0.0, 0.0}}
	castOut := ShapeCastHull(&cube.Base, &ShapeCastInput{
		Proxy:       ShapeProxy{Points: castPt[:], Radius: 0.5},
		Translation: Vec3{6.0, 0.0, 0.0},
		MaxFraction: 1.0,
	})
	if !castOut.Hit {
		t.Fatal("expected ShapeCastHull hit")
	}
	hullEnsureSmall(t, castOut.Fraction-0.25, 1e-3, "shape cast fraction")

	var planeRes PlaneResult
	mover := Capsule{Center1: Vec3{1.2, 0.0, 0.0}, Center2: Vec3{1.2, 0.5, 0.0}, Radius: 0.5}
	if got := b3CollideMoverAndHull(&planeRes, &cube.Base, &mover); got != 1 {
		t.Fatalf("b3CollideMoverAndHull = %d, want 1", got)
	}

	// b3HullMap: insert, dedup, update, erase, voxel dispersion
	var hullMap b3HullMap
	b3HullMapInit(&hullMap)
	defer b3HullMapCleanup(&hullMap)

	const voxelCount = 3000
	boxes := make([]BoxHull, voxelCount)
	for i := 0; i < voxelCount; i++ {
		const cell = float32(0.25)
		offset := Vec3{
			X: float32(i%15) * cell,
			Y: float32((i/15)%20) * cell,
			Z: float32(i/300) * cell,
		}
		boxes[i] = MakeOffsetBoxHull(0.5*cell, 0.5*cell, 0.5*cell, offset)
		e := b3HullMapGetOrInsert(&hullMap, &boxes[i].Base, i)
		if e.Val != i {
			t.Fatalf("unexpected collision at %d: got %d", i, e.Val)
		}
	}
	if b3HullMapSize(&hullMap) != voxelCount {
		t.Fatalf("hullMap size = %d, want %d", b3HullMapSize(&hullMap), voxelCount)
	}
	if b3HullMapBucketCount(&hullMap) > 4*voxelCount {
		t.Fatalf("hullMap buckets = %d > %d", b3HullMapBucketCount(&hullMap), 4*voxelCount)
	}
	if b3HullMapByteCount(&hullMap) <= 0 {
		t.Fatal("hullMapByteCount <= 0")
	}
	// Duplicate lookup by content (new BoxHull with same parameters)
	dup := MakeOffsetBoxHull(0.125, 0.125, 0.125, Vec3{0.25, 0.5, 0.0})
	found := b3HullMapGet(&hullMap, &dup.Base)
	if found == nil {
		t.Fatal("content-addressed lookup failed")
	}
	if !b3HullMapErase(&hullMap, &dup.Base) {
		t.Fatal("b3HullMapErase failed")
	}
	if b3HullMapGet(&hullMap, &dup.Base) != nil {
		t.Fatal("erased key still found")
	}
	if b3HullMapSize(&hullMap) != voxelCount-1 {
		t.Fatalf("size after erase = %d, want %d", b3HullMapSize(&hullMap), voxelCount-1)
	}
}
