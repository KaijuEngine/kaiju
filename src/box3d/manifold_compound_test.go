// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func testEnsureSmall(t *testing.T, val, tol float32, label string) {
	t.Helper()
	if AbsFloat(val) > tol {
		t.Fatalf("%s: expected |%g| <= %g", label, val, tol)
	}
}

func makeTestMaterial(friction float32, userId uint64) SurfaceMaterial {
	m := DefaultSurfaceMaterial()
	m.Friction = friction
	m.UserMaterialId = userId
	return m
}

func makeTwoMaterialMesh() *MeshData {
	vertices := []Vec3{
		{-3.0, 0.0, -1.0}, {-2.0, 0.0, 1.0}, {-1.0, 0.0, -1.0},
		{1.0, 0.0, -1.0}, {2.0, 0.0, 1.0}, {3.0, 0.0, -1.0},
	}
	indices := []int32{0, 1, 2, 3, 4, 5}
	materialIndices := []uint8{0, 1}
	def := MeshDef{
		Vertices:        vertices,
		Indices:         indices,
		MaterialIndices: materialIndices,
	}
	return CreateMesh(&def, nil)
}

func makeSixMaterialMesh() *MeshData {
	vertices := make([]Vec3, 18)
	indices := make([]int32, 18)
	materialIndices := make([]uint8, 6)
	for i := 0; i < 6; i++ {
		x := 3.0 * float32(i)
		vertices[3*i+0] = Vec3{x - 1.0, 0.0, -1.0}
		vertices[3*i+1] = Vec3{x, 0.0, 1.0}
		vertices[3*i+2] = Vec3{x + 1.0, 0.0, -1.0}
		indices[3*i+0] = int32(3*i + 0)
		indices[3*i+1] = int32(3*i + 1)
		indices[3*i+2] = int32(3*i + 2)
		materialIndices[i] = uint8(i)
	}
	def := MeshDef{
		Vertices:        vertices,
		Indices:         indices,
		MaterialIndices: materialIndices,
	}
	return CreateMesh(&def, nil)
}

func buildSerializableCompound(md *MeshData) *CompoundData {
	mat := DefaultSurfaceMaterial()
	box := MakeBoxHull(0.5, 0.5, 0.5)

	def := CompoundDef{
		Capsules: []CompoundCapsuleDef{
			{Capsule: Capsule{Vec3{-2, 0, 0}, Vec3{-1, 0, 0}, 0.2}, Material: mat},
		},
		Hulls: []CompoundHullDef{
			{Hull: &box.Base, Transform: Transform{P: Vec3{5, 0, 0}, Q: QuatIdentity}, Material: mat},
		},
		Meshes: []CompoundMeshDef{
			{
				MeshData:  md,
				Transform: Transform{P: Vec3{0, 0, 5}, Q: QuatIdentity},
				Scale:     Vec3{1, 1, 1},
				Materials: []SurfaceMaterial{mat},
			},
		},
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Vec3{-5, 0, 0}, 0.5}, Material: mat},
		},
	}
	return CreateCompound(&def)
}

func TestManifoldConvex(t *testing.T) {
	// Sphere vs Sphere
	{
		pts := make([]LocalManifoldPoint, MaxManifoldPoints)
		m := LocalManifold{Points: pts}
		sA := Sphere{Center: Vec3Zero, Radius: 1.0}
		sB := Sphere{Center: Vec3Zero, Radius: 1.0}
		xf := Transform{P: Vec3{1.5, 0, 0}, Q: QuatIdentity}
		CollideSpheres(&m, MaxManifoldPoints, &sA, &sB, xf)
		if m.PointCount != 1 {
			t.Fatalf("CollideSpheres pointCount=%d, want 1", m.PointCount)
		}
		testEnsureSmall(t, m.Normal.X-1.0, 1e-5, "sphere normal X")
		testEnsureSmall(t, m.Points[0].Separation+0.5, 1e-5, "sphere separation")
	}

	// Capsule vs Sphere
	{
		pts := make([]LocalManifoldPoint, MaxManifoldPoints)
		m := LocalManifold{Points: pts}
		cA := Capsule{Center1: Vec3{0, -1, 0}, Center2: Vec3{0, 1, 0}, Radius: 0.5}
		sB := Sphere{Center: Vec3Zero, Radius: 0.5}
		xf := Transform{P: Vec3{0.8, 0.2, 0}, Q: QuatIdentity}
		CollideCapsuleAndSphere(&m, MaxManifoldPoints, &cA, &sB, xf)
		if m.PointCount != 1 {
			t.Fatalf("CollideCapsuleAndSphere pointCount=%d, want 1", m.PointCount)
		}
		testEnsureSmall(t, m.Normal.X-1.0, 1e-5, "capsule-sphere normal X")
		testEnsureSmall(t, m.Points[0].Separation+0.2, 1e-5, "capsule-sphere separation")
	}

	// Hull vs Sphere
	{
		pts := make([]LocalManifoldPoint, MaxManifoldPoints)
		m := LocalManifold{Points: pts}
		box := MakeBoxHull(1, 1, 1)
		sB := Sphere{Center: Vec3Zero, Radius: 0.5}
		var cache SimplexCache
		xf := Transform{P: Vec3{0, 1.3, 0}, Q: QuatIdentity}
		CollideHullAndSphere(&m, MaxManifoldPoints, &box.Base, &sB, xf, &cache)
		if m.PointCount != 1 {
			t.Fatalf("CollideHullAndSphere pointCount=%d, want 1", m.PointCount)
		}
		testEnsureSmall(t, m.Normal.Y-1.0, 1e-4, "hull-sphere normal Y")
		testEnsureSmall(t, m.Points[0].Separation+0.2, 1e-4, "hull-sphere separation")
	}

	// Capsule vs Capsule (parallel overlap -> 2 points)
	{
		pts := make([]LocalManifoldPoint, MaxManifoldPoints)
		m := LocalManifold{Points: pts}
		cA := Capsule{Center1: Vec3{-1, 0, 0}, Center2: Vec3{1, 0, 0}, Radius: 0.5}
		cB := Capsule{Center1: Vec3{-1, 0, 0}, Center2: Vec3{1, 0, 0}, Radius: 0.5}
		xf := Transform{P: Vec3{0, 0.8, 0}, Q: QuatIdentity}
		CollideCapsules(&m, MaxManifoldPoints, &cA, &cB, xf)
		if m.PointCount != 2 {
			t.Fatalf("CollideCapsules parallel pointCount=%d, want 2", m.PointCount)
		}
		testEnsureSmall(t, m.Normal.Y-1.0, 1e-4, "capsules normal Y")
		testEnsureSmall(t, m.Points[0].Separation+0.2, 1e-4, "capsules separation")
	}

	// Hull vs Capsule
	{
		pts := make([]LocalManifoldPoint, MaxManifoldPoints)
		m := LocalManifold{Points: pts}
		box := MakeBoxHull(1, 1, 1)
		cB := Capsule{Center1: Vec3{-0.5, 0, 0}, Center2: Vec3{0.5, 0, 0}, Radius: 0.25}
		var cache SimplexCache
		xf := Transform{P: Vec3{0, 1.15, 0}, Q: QuatIdentity}
		CollideHullAndCapsule(&m, MaxManifoldPoints, &box.Base, &cB, xf, &cache)
		if m.PointCount < 1 {
			t.Fatalf("CollideHullAndCapsule pointCount=%d, want >= 1", m.PointCount)
		}
		testEnsureSmall(t, m.Normal.Y-1.0, 1e-4, "hull-capsule normal Y")
		testEnsureSmall(t, m.Points[0].Separation+0.1, 1e-4, "hull-capsule separation")
	}

	// Hull vs Hull (stacked boxes -> 4 contact points, plus SAT cache hit on repeat)
	{
		pts := make([]LocalManifoldPoint, MaxManifoldPoints)
		m := LocalManifold{Points: pts}
		boxA := MakeBoxHull(1, 1, 1)
		boxB := MakeBoxHull(0.5, 0.5, 0.5)
		xf := Transform{P: Vec3{0, 1.4, 0}, Q: QuatIdentity}
		var cache SATCache
		CollideHulls(&m, MaxManifoldPoints, &boxA.Base, &boxB.Base, xf, &cache)
		if m.PointCount != 4 {
			t.Fatalf("CollideHulls face-face pointCount=%d, want 4", m.PointCount)
		}
		testEnsureSmall(t, m.Normal.Y-1.0, 1e-4, "hulls normal Y")
		for i := 0; i < m.PointCount; i++ {
			testEnsureSmall(t, m.Points[i].Separation+0.1, 1e-4, "hulls separation")
		}

		// Repeat call with populated cache should hit cache and produce identical manifold
		m2 := LocalManifold{Points: make([]LocalManifoldPoint, MaxManifoldPoints)}
		CollideHulls(&m2, MaxManifoldPoints, &boxA.Base, &boxB.Base, xf, &cache)
		if cache.Hit == 0 {
			t.Fatalf("expected SAT cache hit on repeated CollideHulls call")
		}
		if m2.PointCount != 4 {
			t.Fatalf("CollideHulls cached pointCount=%d, want 4", m2.PointCount)
		}
	}

	// Hull vs Hull edge-edge contact (two boxes whose edges cross cleanly)
	{
		pts := make([]LocalManifoldPoint, MaxManifoldPoints)
		m := LocalManifold{Points: pts}
		boxA := MakeBoxHull(1, 1, 1)
		boxB := MakeBoxHull(1, 1, 1)
		// Box A edge along Z at (1, 1, z); Box B rotated 45 deg around Z and 45 deg around X so edges cross at ~(1,1,0)
		q := MulQuat(MakeQuatFromAxisAngle(Vec3AxisX, 0.25*PI), MakeQuatFromAxisAngle(Vec3AxisZ, 0.25*PI))
		xf := Transform{P: Vec3{1.5, 1.5, 0}, Q: q}
		var cache SATCache
		CollideHulls(&m, MaxManifoldPoints, &boxA.Base, &boxB.Base, xf, &cache)
		if m.PointCount != 1 {
			t.Fatalf("CollideHulls edge-edge expected 1 point, got %d (cache type=%d)", m.PointCount, cache.Type)
		}
		if cache.Type != uint8(EdgePairAxis) {
			t.Fatalf("CollideHulls edge-edge expected EdgePairAxis, got %d", cache.Type)
		}
	}
}

func TestTriangleManifolds(t *testing.T) {
	tri := []Vec3{{-2, 0, -2}, {-2, 0, 2}, {2, 0, -2}}

	// Triangle vs Sphere
	{
		m := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
		s := Sphere{Center: Vec3{-0.5, 0.3, -0.5}, Radius: 0.5}
		CollideTriangleAndSphere(&m, 8, tri, &s)
		if m.PointCount != 1 {
			t.Fatalf("CollideTriangleAndSphere pointCount=%d, want 1", m.PointCount)
		}
		testEnsureSmall(t, m.Normal.Y-1.0, 1e-4, "tri-sphere normal Y")
		testEnsureSmall(t, m.Points[0].Separation+0.2, 1e-4, "tri-sphere separation")
		if m.Feature != FeatureTriangleFace {
			t.Fatalf("tri-sphere feature=%v, want FeatureTriangleFace", m.Feature)
		}
	}

	// Triangle vs Capsule
	{
		m := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
		c := Capsule{Center1: Vec3{-1, 0.2, -1}, Center2: Vec3{0, 0.2, -1}, Radius: 0.3}
		var cache SimplexCache
		CollideTriangleAndCapsule(&m, 8, tri, &c, &cache)
		if m.PointCount != 2 {
			t.Fatalf("CollideTriangleAndCapsule pointCount=%d, want 2", m.PointCount)
		}
		testEnsureSmall(t, m.Normal.Y-1.0, 1e-4, "tri-capsule normal Y")
		testEnsureSmall(t, m.Points[0].Separation+0.1, 1e-4, "tri-capsule separation")
	}

	// Triangle vs Hull
	{
		m := LocalManifold{Points: make([]LocalManifoldPoint, 16)}
		box := MakeOffsetBoxHull(0.4, 0.4, 0.4, Vec3{-0.5, 0.35, -0.5})
		var cache SATCache
		CollideTriangleAndHull(&m, 16, tri[0], tri[1], tri[2], &box.Base, &cache, true)
		if m.PointCount < 3 {
			t.Fatalf("CollideTriangleAndHull pointCount=%d, want >= 3", m.PointCount)
		}
		testEnsureSmall(t, m.Normal.Y-1.0, 1e-4, "tri-hull normal Y")
	}
}

func TestMeshContactGhostAndBasic(t *testing.T) {
	// Flat grid mesh with edge identification for ghost suppression
	md := CreateGridMesh(4, 4, 1.0, 1, true)
	defer DestroyMesh(md)

	mesh := Mesh{Data: md, Scale: Vec3One}

	// Sphere crossing an interior seam between two coplanar triangles: normal should be straight +Y
	{
		var manifolds [MaxManifolds]Manifold
		s := Sphere{Center: Vec3Zero, Radius: 0.5}
		xf := Transform{P: Vec3{0.0, 0.45, 0.0}, Q: QuatIdentity}
		count := CollideMeshAndSphere(manifolds[:], MaxManifolds, &mesh, &s, xf, true, true)
		if count != 1 {
			t.Fatalf("CollideMeshAndSphere seam count=%d, want 1", count)
		}
		testEnsureSmall(t, manifolds[0].Normal.X, 1e-4, "mesh-sphere normal X")
		testEnsureSmall(t, manifolds[0].Normal.Y-1.0, 1e-4, "mesh-sphere normal Y")
		testEnsureSmall(t, manifolds[0].Normal.Z, 1e-4, "mesh-sphere normal Z")
	}

	// Box hull resting flat on the grid across multiple triangles: clusters into 1 manifold with 4 points
	{
		var manifolds [MaxManifolds]Manifold
		box := MakeBoxHull(0.75, 0.5, 0.75)
		xf := Transform{P: Vec3{0.0, 0.48, 0.0}, Q: QuatIdentity}
		count := CollideMeshAndHull(manifolds[:], MaxManifolds, &mesh, &box.Base, xf, true, true)
		if count != 1 {
			t.Fatalf("CollideMeshAndHull flat grid count=%d, want 1", count)
		}
		if manifolds[0].PointCount != 4 {
			t.Fatalf("CollideMeshAndHull flat grid pointCount=%d, want 4", manifolds[0].PointCount)
		}
		testEnsureSmall(t, manifolds[0].Normal.Y-1.0, 1e-4, "mesh-hull normal Y")
	}
}

func TestCompoundFullSuite(t *testing.T) {
	bytesBefore := GetByteCount()

	t.Run("CreateMixed", func(t *testing.T) {
		mat := DefaultSurfaceMaterial()
		box := MakeBoxHull(0.5, 0.5, 0.5)
		md := CreateBoxMesh(Vec3Zero, Vec3{0.5, 0.5, 0.5}, false)
		defer DestroyMesh(md)

		def := CompoundDef{
			Capsules: []CompoundCapsuleDef{
				{Capsule: Capsule{Vec3{-1, 0, 0}, Vec3{1, 0, 0}, 0.25}, Material: mat},
			},
			Hulls: []CompoundHullDef{
				{Hull: &box.Base, Transform: TransformIdentity, Material: mat},
			},
			Meshes: []CompoundMeshDef{
				{MeshData: md, Transform: TransformIdentity, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
			},
			Spheres: []CompoundSphereDef{
				{Sphere: Sphere{Vec3{5, 0, 0}, 0.5}, Material: mat},
				{Sphere: Sphere{Vec3{-5, 0, 0}, 0.5}, Material: mat},
			},
		}
		c := CreateCompound(&def)
		defer DestroyCompound(c)

		if c == nil || c.Version != CompoundVersion || c.ByteCount <= b3CompoundHeaderSize {
			t.Fatalf("invalid compound header: %+v", c)
		}
		if c.CapsuleCount != 1 || c.HullCount != 1 || c.MeshCount != 1 || c.SphereCount != 2 {
			t.Fatalf("wrong shape counts")
		}
		if c.MaterialCount != 1 || c.SharedHullCount != 1 || c.SharedMeshCount != 1 {
			t.Fatalf("wrong dedup counts: mat=%d hull=%d mesh=%d", c.MaterialCount, c.SharedHullCount, c.SharedMeshCount)
		}
		if c.NodeCount < 2 || c.Bounds.LowerBound.X >= c.Bounds.UpperBound.X {
			t.Fatalf("invalid tree/bounds")
		}
	})

	t.Run("MaterialAndShapeSharing", func(t *testing.T) {
		mat := makeTestMaterial(0.4, 7)
		boxA := MakeBoxHull(1, 1, 1)
		boxB := MakeBoxHull(1, 1, 1)
		boxC := MakeBoxHull(2, 1, 1)
		mdA := CreateBoxMesh(Vec3Zero, Vec3{1, 1, 1}, false)
		mdB := CreateBoxMesh(Vec3Zero, Vec3{1, 1, 1}, false)
		mdC := CreateBoxMesh(Vec3Zero, Vec3{2, 1, 1}, false)
		defer DestroyMesh(mdA)
		defer DestroyMesh(mdB)
		defer DestroyMesh(mdC)

		def := CompoundDef{
			Capsules: []CompoundCapsuleDef{
				{Capsule: Capsule{Vec3{0, 0, 0}, Vec3{1, 0, 0}, 0.25}, Material: mat},
				{Capsule: Capsule{Vec3{2, 0, 0}, Vec3{3, 0, 0}, 0.25}, Material: mat},
			},
			Hulls: []CompoundHullDef{
				{Hull: &boxA.Base, Transform: TransformIdentity, Material: mat},
				{Hull: &boxB.Base, Transform: Transform{P: Vec3{5, 0, 0}, Q: QuatIdentity}, Material: mat},
				{Hull: &boxC.Base, Transform: Transform{P: Vec3{10, 0, 0}, Q: QuatIdentity}, Material: mat},
			},
			Meshes: []CompoundMeshDef{
				{MeshData: mdA, Transform: TransformIdentity, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
				{MeshData: mdB, Transform: Transform{P: Vec3{0, 5, 0}, Q: QuatIdentity}, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
				{MeshData: mdC, Transform: Transform{P: Vec3{0, 10, 0}, Q: QuatIdentity}, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
			},
			Spheres: []CompoundSphereDef{
				{Sphere: Sphere{Vec3{-5, 0, 0}, 0.5}, Material: mat},
			},
		}
		c := CreateCompound(&def)
		defer DestroyCompound(c)

		if c.MaterialCount != 1 {
			t.Fatalf("materialCount=%d, want 1", c.MaterialCount)
		}
		if c.SharedHullCount != 2 {
			t.Fatalf("sharedHullCount=%d, want 2", c.SharedHullCount)
		}
		if c.SharedMeshCount != 2 {
			t.Fatalf("sharedMeshCount=%d, want 2", c.SharedMeshCount)
		}
	})

	t.Run("ChildDispatchAndAABB", func(t *testing.T) {
		mat := DefaultSurfaceMaterial()
		box := MakeBoxHull(0.5, 0.5, 0.5)
		md := CreateBoxMesh(Vec3Zero, Vec3{0.5, 0.5, 0.5}, false)
		defer DestroyMesh(md)

		def := CompoundDef{
			Capsules: []CompoundCapsuleDef{
				{Capsule: Capsule{Vec3{0, 0, 0}, Vec3{1, 0, 0}, 0.2}, Material: mat},
				{Capsule: Capsule{Vec3{0, 2, 0}, Vec3{1, 2, 0}, 0.2}, Material: mat},
			},
			Hulls: []CompoundHullDef{
				{Hull: &box.Base, Transform: Transform{P: Vec3{5, 0, 0}, Q: QuatIdentity}, Material: mat},
			},
			Meshes: []CompoundMeshDef{
				{MeshData: md, Transform: Transform{P: Vec3{0, 0, 5}, Q: QuatIdentity}, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
			},
			Spheres: []CompoundSphereDef{
				{Sphere: Sphere{Vec3{-5, 0, 0}, 0.5}, Material: mat},
			},
		}
		c := CreateCompound(&def)
		defer DestroyCompound(c)

		if GetCompoundChild(c, 0).Type != CapsuleShape || GetCompoundChild(c, 1).Type != CapsuleShape ||
			GetCompoundChild(c, 2).Type != HullShape || GetCompoundChild(c, 3).Type != MeshShape ||
			GetCompoundChild(c, 4).Type != SphereShape {
			t.Fatalf("unexpected child dispatch ordering")
		}

		local := ComputeCompoundAABB(c, TransformIdentity)
		xf := Transform{P: Vec3{10, 20, 30}, Q: QuatIdentity}
		world := ComputeCompoundAABB(c, xf)
		testEnsureSmall(t, world.LowerBound.X-(local.LowerBound.X+10.0), 1e-4, "world aabb X")
		testEnsureSmall(t, world.UpperBound.Y-(local.UpperBound.Y+20.0), 1e-4, "world aabb Y")
		testEnsureSmall(t, world.LowerBound.Z-(local.LowerBound.Z+30.0), 1e-4, "world aabb Z")
	})

	t.Run("RayCastAndShapeCast", func(t *testing.T) {
		matA := makeTestMaterial(0.4, 100)
		matB := makeTestMaterial(0.4, 200)
		def := CompoundDef{
			Spheres: []CompoundSphereDef{
				{Sphere: Sphere{Vec3{5, 0, 0}, 1.0}, Material: matA},
				{Sphere: Sphere{Vec3{10, 0, 0}, 1.0}, Material: matB},
			},
		}
		c := CreateCompound(&def)
		defer DestroyCompound(c)

		ray := RayCastInput{Origin: Vec3Zero, Translation: Vec3{20, 0, 0}, MaxFraction: 1.0}
		out := RayCastCompound(c, &ray)
		if !out.Hit || out.ChildIndex != 0 {
			t.Fatalf("RayCastCompound failed: %+v", out)
		}
		testEnsureSmall(t, out.Fraction-0.2, 1e-4, "ray fraction")
		testEnsureSmall(t, out.Normal.X+1.0, 1e-4, "ray normal X")
		if GetCompoundMaterials(c)[out.MaterialIndex].UserMaterialId != 100 {
			t.Fatalf("ray material mismatch")
		}

		pt := []Vec3{Vec3Zero}
		castIn := ShapeCastInput{
			Proxy:       ShapeProxy{Points: pt, Radius: 0.25},
			Translation: Vec3{20, 0, 0},
			MaxFraction: 1.0,
		}
		castOut := ShapeCastCompound(c, &castIn)
		if !castOut.Hit || castOut.ChildIndex != 0 {
			t.Fatalf("ShapeCastCompound failed: %+v", castOut)
		}
		testEnsureSmall(t, castOut.Fraction-3.75/20.0, 1e-3, "shape cast fraction")

		// Empty proxy returns miss
		castIn.Proxy.Points = nil
		if ShapeCastCompound(c, &castIn).Hit {
			t.Fatalf("expected miss for empty proxy")
		}
	})

	t.Run("HullNormalRotationAndMeshMaterialRemap", func(t *testing.T) {
		mat := DefaultSurfaceMaterial()
		box := MakeBoxHull(1, 1, 1)
		def := CompoundDef{
			Hulls: []CompoundHullDef{
				{
					Hull:      &box.Base,
					Transform: Transform{P: Vec3{5, 0, 0}, Q: MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)},
					Material:  mat,
				},
			},
		}
		c := CreateCompound(&def)
		defer DestroyCompound(c)

		ray := RayCastInput{Origin: Vec3Zero, Translation: Vec3{20, 0, 0}, MaxFraction: 1.0}
		out := RayCastCompound(c, &ray)
		if !out.Hit {
			t.Fatalf("expected hit on rotated hull")
		}
		testEnsureSmall(t, out.Fraction-0.2, 1e-4, "rotated ray fraction")
		testEnsureSmall(t, out.Normal.X+1.0, 1e-3, "rotated ray normal X")

		// Mesh material remap
		matA := makeTestMaterial(0.3, 100)
		matB := makeTestMaterial(0.7, 200)
		md := makeTwoMaterialMesh()
		defer DestroyMesh(md)
		def2 := CompoundDef{
			Meshes: []CompoundMeshDef{
				{MeshData: md, Transform: TransformIdentity, Scale: Vec3One, Materials: []SurfaceMaterial{matA, matB}},
			},
		}
		c2 := CreateCompound(&def2)
		defer DestroyCompound(c2)
		table := GetCompoundMaterials(c2)

		outA := RayCastCompound(c2, &RayCastInput{Origin: Vec3{-2, 5, 0}, Translation: Vec3{0, -10, 0}, MaxFraction: 1.0})
		outB := RayCastCompound(c2, &RayCastInput{Origin: Vec3{2, 5, 0}, Translation: Vec3{0, -10, 0}, MaxFraction: 1.0})
		if !outA.Hit || table[outA.MaterialIndex].UserMaterialId != 100 {
			t.Fatalf("mesh mat A remap failed: %+v", outA)
		}
		if !outB.Hit || table[outB.MaterialIndex].UserMaterialId != 200 {
			t.Fatalf("mesh mat B remap failed: %+v", outB)
		}

		// Six materials with capsule prefix
		md6 := makeSixMaterialMesh()
		defer DestroyMesh(md6)
		meshMats := make([]SurfaceMaterial, 6)
		for i := 0; i < 6; i++ {
			meshMats[i] = makeTestMaterial(0.2+0.1*float32(i), uint64(i+1))
		}
		def6 := CompoundDef{
			Capsules: []CompoundCapsuleDef{
				{Capsule: Capsule{Vec3{-10, 0, 0}, Vec3{-9, 0, 0}, 0.25}, Material: makeTestMaterial(0.4, 1000)},
			},
			Meshes: []CompoundMeshDef{
				{MeshData: md6, Transform: TransformIdentity, Scale: Vec3One, Materials: meshMats},
			},
		}
		c6 := CreateCompound(&def6)
		defer DestroyCompound(c6)
		if c6.MaterialCount != 7 {
			t.Fatalf("c6.MaterialCount=%d, want 7", c6.MaterialCount)
		}
		t6 := GetCompoundMaterials(c6)
		out6 := RayCastCompound(c6, &RayCastInput{Origin: Vec3{15, 5, 0}, Translation: Vec3{0, -10, 0}, MaxFraction: 1.0})
		if !out6.Hit || out6.ChildIndex != 1 {
			t.Fatalf("6-mat ray cast failed: %+v", out6)
		}
		rawIdx := int(GetMeshMaterialIndices(md6)[out6.TriangleIndex])
		if t6[out6.MaterialIndex].UserMaterialId != uint64(rawIdx+1) {
			t.Fatalf("6-mat userMaterialId mismatch")
		}
	})

	t.Run("OverlapQueryAndMover", func(t *testing.T) {
		mat := makeTestMaterial(0.25, 77)
		box := MakeBoxHull(0.5, 0.5, 0.5)
		md := CreateBoxMesh(Vec3Zero, Vec3{0.5, 0.5, 0.5}, false)
		defer DestroyMesh(md)

		def := CompoundDef{
			Capsules: []CompoundCapsuleDef{
				{Capsule: Capsule{Vec3{-10, 0, 0}, Vec3{-9, 0, 0}, 0.25}, Material: mat},
			},
			Hulls: []CompoundHullDef{
				{Hull: &box.Base, Transform: Transform{P: Vec3{0, 0, 0}, Q: MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)}, Material: mat},
			},
			Meshes: []CompoundMeshDef{
				{MeshData: md, Transform: Transform{P: Vec3{10, 0, 0}, Q: MakeQuatFromAxisAngle(Vec3AxisY, 0.5*PI)}, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
			},
			Spheres: []CompoundSphereDef{
				{Sphere: Sphere{Vec3{20, 0, 0}, 0.5}, Material: mat},
			},
		}
		c := CreateCompound(&def)
		defer DestroyCompound(c)

		xf := Transform{P: Vec3{100, 200, 300}, Q: MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)}
		for _, lp := range []Vec3{{-9.5, 0, 0}, {0, 0, 0}, {10, 0.45, 0}, {20, 0, 0}} {
			wp := TransformPoint(xf, lp)
			proxy := ShapeProxy{Points: []Vec3{wp}, Radius: 0.1}
			if !OverlapCompound(c, xf, &proxy) {
				t.Fatalf("expected overlap at local %v", lp)
			}
		}
		gap := ShapeProxy{Points: []Vec3{TransformPoint(xf, Vec3{5, 0, 0})}, Radius: 0.1}
		if OverlapCompound(c, xf, &gap) {
			t.Fatalf("unexpected overlap in gap")
		}

		// QueryCompound
		var visited []int
		QueryCompound(c, AABB{Vec3{-1, -1, -1}, Vec3{1, 1, 1}}, func(comp *CompoundData, childIndex int, ctx any) bool {
			visited = append(visited, childIndex)
			return true
		}, nil)
		if len(visited) != 1 || visited[0] != 1 {
			t.Fatalf("QueryCompound visited=%v, want [1]", visited)
		}

		// Mover against rotated hull child
		mover := Capsule{Center1: Vec3{-0.1, 0.6, 0}, Center2: Vec3{0.1, 0.6, 0}, Radius: 0.2}
		var planes [8]PlaneResult
		planeCount := b3CollideMoverAndCompound(planes[:], 8, c, &mover)
		if planeCount < 1 {
			t.Fatalf("expected mover plane hit, got 0")
		}
		testEnsureSmall(t, planes[0].Plane.Normal.Y-1.0, 1e-3, "mover normal Y")
		testEnsureSmall(t, planes[0].Point.Y-0.5, 1e-3, "mover point Y")
		if planes[0].ChildIndex != 1 || GetCompoundMaterials(c)[planes[0].MaterialIndex].UserMaterialId != 77 {
			t.Fatalf("mover child/material mismatch: %+v", planes[0])
		}
	})

	t.Run("SerializeAndValidate", func(t *testing.T) {
		md := CreateBoxMesh(Vec3Zero, Vec3{0.5, 0.5, 0.5}, false)
		defer DestroyMesh(md)
		a := buildSerializableCompound(md)

		aabbA := ComputeCompoundAABB(a, TransformIdentity)
		rayIn := RayCastInput{Origin: Vec3Zero, Translation: Vec3{20, 0, 0}, MaxFraction: 1.0}
		rayA := RayCastCompound(a, &rayIn)
		if !rayA.Hit {
			t.Fatalf("original compound ray miss")
		}

		buf := append([]byte(nil), a.Serialized...)
		ref := append([]byte(nil), a.Serialized...)
		byteCount := a.ByteCount
		DestroyCompound(a)

		// Roundtrip validation
		b := ValidateCompound(buf)
		if b == nil {
			t.Fatalf("ValidateCompound returned nil on valid buffer")
		}
		if b.ByteCount != byteCount || b.CapsuleCount != 1 || b.HullCount != 1 || b.MeshCount != 1 || b.SphereCount != 1 {
			t.Fatalf("deserialized counts mismatch: %+v", b)
		}
		if !bytes.Equal(buf, ref) {
			t.Fatalf("ValidateCompound mutated input buffer")
		}

		aabbB := ComputeCompoundAABB(b, TransformIdentity)
		testEnsureSmall(t, aabbA.LowerBound.X-aabbB.LowerBound.X, 1e-5, "roundtrip aabb lower X")
		testEnsureSmall(t, aabbA.UpperBound.Z-aabbB.UpperBound.Z, 1e-5, "roundtrip aabb upper Z")

		rayB := RayCastCompound(b, &rayIn)
		if rayB.Hit != rayA.Hit || rayB.ChildIndex != rayA.ChildIndex {
			t.Fatalf("roundtrip ray mismatch: %+v vs %+v", rayB, rayA)
		}
		testEnsureSmall(t, rayB.Fraction-rayA.Fraction, 1e-5, "roundtrip ray fraction")

		// Bad version
		badVer := append([]byte(nil), ref...)
		v := binary.LittleEndian.Uint64(badVer[0:])
		binary.LittleEndian.PutUint64(badVer[0:], v^1)
		if ValidateCompound(badVer) != nil {
			t.Fatalf("expected nil for corrupted version")
		}

		// Wrong byte count
		longer := append(append([]byte(nil), ref...), 0)
		if ValidateCompound(longer) != nil {
			t.Fatalf("expected nil for wrong byte count")
		}

		// Bad node count (runs off end & INT32_MAX overflow)
		badNodes := append([]byte(nil), ref...)
		origNodes := binary.LittleEndian.Uint32(badNodes[44:])
		binary.LittleEndian.PutUint32(badNodes[44:], uint32(byteCount))
		if ValidateCompound(badNodes) != nil {
			t.Fatalf("expected nil for nodeCount == byteCount")
		}
		binary.LittleEndian.PutUint32(badNodes[44:], math.MaxInt32)
		if ValidateCompound(badNodes) != nil {
			t.Fatalf("expected nil for nodeCount == MaxInt32")
		}
		binary.LittleEndian.PutUint32(badNodes[44:], origNodes)
		if ValidateCompound(badNodes) == nil {
			t.Fatalf("expected valid compound after restoring nodeCount")
		}
	})

	if bytesAfter := GetByteCount(); bytesAfter != bytesBefore {
		t.Fatalf("byte count leak: before=%d after=%d", bytesBefore, bytesAfter)
	}
}
