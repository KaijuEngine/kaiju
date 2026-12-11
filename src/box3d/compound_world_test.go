// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func cwMakeMaterial(friction float32, userId uint64) SurfaceMaterial {
	m := DefaultSurfaceMaterial()
	m.Friction = friction
	m.UserMaterialId = userId
	return m
}

func cwCompoundCreateMixed(t *testing.T) {
	mat := DefaultSurfaceMaterial()

	capsules := []CompoundCapsuleDef{
		{Capsule: Capsule{Center1: Vec3{X: -1.0, Y: 0.0, Z: 0.0}, Center2: Vec3{X: 1.0, Y: 0.0, Z: 0.0}, Radius: 0.25}, Material: mat},
	}

	box := MakeBoxHull(0.5, 0.5, 0.5)
	hulls := []CompoundHullDef{
		{Hull: &box.Base, Transform: TransformIdentity, Material: mat},
	}

	meshData := CreateBoxMesh(Vec3Zero, Vec3{X: 0.5, Y: 0.5, Z: 0.5}, false)
	meshes := []CompoundMeshDef{
		{
			MeshData:  meshData,
			Transform: TransformIdentity,
			Scale:     Vec3{X: 1.0, Y: 1.0, Z: 1.0},
			Materials: []SurfaceMaterial{mat},
		},
	}

	spheres := []CompoundSphereDef{
		{Sphere: Sphere{Center: Vec3{X: 5.0, Y: 0.0, Z: 0.0}, Radius: 0.5}, Material: mat},
		{Sphere: Sphere{Center: Vec3{X: -5.0, Y: 0.0, Z: 0.0}, Radius: 0.5}, Material: mat},
	}

	def := CompoundDef{
		Capsules: capsules,
		Hulls:    hulls,
		Meshes:   meshes,
		Spheres:  spheres,
	}

	compound := CreateCompound(&def)
	testEnsure(t, compound != nil, "compound != nil")
	testEnsure(t, compound.Version == CompoundVersion, "compound.Version == CompoundVersion")
	testEnsure(t, compound.ByteCount > b3CompoundHeaderSize, "compound.ByteCount > header")

	testEnsure(t, compound.CapsuleCount == 1, "CapsuleCount == 1")
	testEnsure(t, compound.HullCount == 1, "HullCount == 1")
	testEnsure(t, compound.MeshCount == 1, "MeshCount == 1")
	testEnsure(t, compound.SphereCount == 2, "SphereCount == 2")

	testEnsure(t, compound.MaterialCount == 1, "MaterialCount == 1")
	testEnsure(t, compound.SharedHullCount == 1, "SharedHullCount == 1")
	testEnsure(t, compound.SharedMeshCount == 1, "SharedMeshCount == 1")

	testEnsure(t, compound.NodeCount >= 2, "NodeCount >= 2")
	testEnsure(t, compound.Bounds.LowerBound.X < compound.Bounds.UpperBound.X, "bounds valid")

	DestroyCompound(compound)
	DestroyMesh(meshData)
}

func cwCompoundCreateSingleType(t *testing.T) {
	mat := DefaultSurfaceMaterial()

	// Capsule only
	{
		def := CompoundDef{
			Capsules: []CompoundCapsuleDef{
				{Capsule: Capsule{Center1: Vec3Zero, Center2: Vec3{X: 1}, Radius: 0.5}, Material: mat},
			},
		}
		c := CreateCompound(&def)
		testEnsure(t, c != nil && c.CapsuleCount == 1 && c.HullCount == 0 && c.MeshCount == 0 && c.SphereCount == 0, "capsule only")
		DestroyCompound(c)
	}

	// Hull only
	{
		box := MakeBoxHull(1, 1, 1)
		def := CompoundDef{
			Hulls: []CompoundHullDef{
				{Hull: &box.Base, Transform: TransformIdentity, Material: mat},
			},
		}
		c := CreateCompound(&def)
		testEnsure(t, c != nil && c.HullCount == 1 && c.SharedHullCount == 1 && c.CapsuleCount == 0, "hull only")
		DestroyCompound(c)
	}

	// Mesh only
	{
		md := CreateBoxMesh(Vec3Zero, Vec3{X: 1, Y: 1, Z: 1}, false)
		def := CompoundDef{
			Meshes: []CompoundMeshDef{
				{MeshData: md, Transform: TransformIdentity, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
			},
		}
		c := CreateCompound(&def)
		testEnsure(t, c != nil && c.MeshCount == 1 && c.SharedMeshCount == 1, "mesh only")
		DestroyCompound(c)
		DestroyMesh(md)
	}

	// Sphere only
	{
		def := CompoundDef{
			Spheres: []CompoundSphereDef{
				{Sphere: Sphere{Center: Vec3Zero, Radius: 1.0}, Material: mat},
			},
		}
		c := CreateCompound(&def)
		testEnsure(t, c != nil && c.SphereCount == 1, "sphere only")
		DestroyCompound(c)
	}
}

func cwCompoundMaterialDedup(t *testing.T) {
	mat := cwMakeMaterial(0.4, 7)

	caps := make([]CompoundCapsuleDef, 3)
	for i := 0; i < 3; i++ {
		caps[i].Capsule = Capsule{Center1: Vec3{X: float32(i)}, Center2: Vec3{X: float32(i + 1)}, Radius: 0.25}
		caps[i].Material = mat
	}

	def := CompoundDef{Capsules: caps}
	c := CreateCompound(&def)
	testEnsure(t, c.MaterialCount == 1, "MaterialCount == 1")
	for i := 0; i < 3; i++ {
		cc := GetCompoundCapsule(c, i)
		testEnsure(t, cc.MaterialIndex == 0, "cc.MaterialIndex == 0")
	}
	DestroyCompound(c)
}

func cwCompoundMaterialDistinct(t *testing.T) {
	caps := make([]CompoundCapsuleDef, 3)
	for i := 0; i < 3; i++ {
		caps[i].Capsule = Capsule{Center1: Vec3{X: float32(i)}, Center2: Vec3{X: float32(i + 1)}, Radius: 0.25}
		caps[i].Material = cwMakeMaterial(0.1*float32(i+1), uint64(i+1))
	}

	def := CompoundDef{Capsules: caps}
	c := CreateCompound(&def)
	testEnsure(t, c.MaterialCount == 3, "MaterialCount == 3")

	mats := GetCompoundMaterials(c)
	testEnsure(t, mats != nil, "mats != nil")

	for i := 0; i < 3; i++ {
		cc := GetCompoundCapsule(c, i)
		testEnsure(t, cc.MaterialIndex < 3, "MaterialIndex < 3")
		testEnsure(t, mats[cc.MaterialIndex].UserMaterialId == uint64(i+1), "UserMaterialId matches")
	}

	DestroyCompound(c)
}

func cwCompoundMaterialCrossShape(t *testing.T) {
	mat := cwMakeMaterial(0.5, 99)

	capDef := CompoundCapsuleDef{Capsule: Capsule{Center1: Vec3Zero, Center2: Vec3{X: 1}, Radius: 0.25}, Material: mat}
	box := MakeBoxHull(0.5, 0.5, 0.5)
	hullDef := CompoundHullDef{Hull: &box.Base, Transform: TransformIdentity, Material: mat}
	sphDef := CompoundSphereDef{Sphere: Sphere{Center: Vec3{X: 5}, Radius: 0.5}, Material: mat}

	def := CompoundDef{
		Capsules: []CompoundCapsuleDef{capDef},
		Hulls:    []CompoundHullDef{hullDef},
		Spheres:  []CompoundSphereDef{sphDef},
	}
	c := CreateCompound(&def)
	testEnsure(t, c.MaterialCount == 1, "MaterialCount == 1")

	testEnsure(t, GetCompoundCapsule(c, 0).MaterialIndex == 0, "capsule materialIndex == 0")
	testEnsure(t, GetCompoundHull(c, 0).MaterialIndex == 0, "hull materialIndex == 0")
	testEnsure(t, GetCompoundSphere(c, 0).MaterialIndex == 0, "sphere materialIndex == 0")

	DestroyCompound(c)
}

func cwCompoundMaterialMeshShared(t *testing.T) {
	mat := cwMakeMaterial(0.3, 11)

	md := CreateBoxMesh(Vec3Zero, Vec3{X: 1, Y: 1, Z: 1}, false)
	testEnsure(t, md.MaterialCount == 1, "md.MaterialCount == 1")

	def := CompoundDef{
		Meshes: []CompoundMeshDef{
			{MeshData: md, Transform: TransformIdentity, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
		},
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3{X: 5}, Radius: 0.5}, Material: mat},
		},
	}
	c := CreateCompound(&def)
	testEnsure(t, c.MaterialCount == 1, "MaterialCount == 1")

	DestroyCompound(c)
	DestroyMesh(md)
}

func cwCompoundHullSharingPointer(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	box := MakeBoxHull(1, 1, 1)

	hulls := make([]CompoundHullDef, 3)
	for i := 0; i < 3; i++ {
		hulls[i].Hull = &box.Base
		hulls[i].Transform = TransformIdentity
		hulls[i].Transform.P.X = float32(4 * i)
		hulls[i].Material = mat
	}

	def := CompoundDef{Hulls: hulls}
	c := CreateCompound(&def)
	testEnsure(t, c.HullCount == 3, "HullCount == 3")
	testEnsure(t, c.SharedHullCount == 1, "SharedHullCount == 1")
	DestroyCompound(c)
}

func cwCompoundHullSharingContent(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	boxA := MakeBoxHull(1, 1, 1)
	boxB := MakeBoxHull(1, 1, 1)

	hulls := []CompoundHullDef{
		{Hull: &boxA.Base, Transform: TransformIdentity, Material: mat},
		{Hull: &boxB.Base, Transform: Transform{P: Vec3{X: 5}, Q: QuatIdentity}, Material: mat},
	}

	def := CompoundDef{Hulls: hulls}
	c := CreateCompound(&def)
	testEnsure(t, c.SharedHullCount == 1, "SharedHullCount == 1")
	DestroyCompound(c)
}

func cwCompoundHullDistinct(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	boxA := MakeBoxHull(1, 1, 1)
	boxB := MakeBoxHull(2, 1, 1)

	hulls := []CompoundHullDef{
		{Hull: &boxA.Base, Transform: TransformIdentity, Material: mat},
		{Hull: &boxB.Base, Transform: Transform{P: Vec3{X: 5}, Q: QuatIdentity}, Material: mat},
	}

	def := CompoundDef{Hulls: hulls}
	c := CreateCompound(&def)
	testEnsure(t, c.SharedHullCount == 2, "SharedHullCount == 2")
	DestroyCompound(c)
}

func cwCompoundMeshSharingPointer(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	md := CreateBoxMesh(Vec3Zero, Vec3{X: 1, Y: 1, Z: 1}, false)

	meshes := make([]CompoundMeshDef, 3)
	for i := 0; i < 3; i++ {
		meshes[i].MeshData = md
		meshes[i].Transform = TransformIdentity
		meshes[i].Transform.P.X = float32(4 * i)
		meshes[i].Scale = Vec3One
		meshes[i].Materials = []SurfaceMaterial{mat}
	}

	def := CompoundDef{Meshes: meshes}
	c := CreateCompound(&def)
	testEnsure(t, c.MeshCount == 3, "MeshCount == 3")
	testEnsure(t, c.SharedMeshCount == 1, "SharedMeshCount == 1")

	DestroyCompound(c)
	DestroyMesh(md)
}

func cwCompoundMeshSharingContent(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	mdA := CreateBoxMesh(Vec3Zero, Vec3{X: 1, Y: 1, Z: 1}, false)
	mdB := CreateBoxMesh(Vec3Zero, Vec3{X: 1, Y: 1, Z: 1}, false)
	testEnsure(t, mdA != mdB, "mdA != mdB")

	meshes := []CompoundMeshDef{
		{MeshData: mdA, Transform: TransformIdentity, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
		{MeshData: mdB, Transform: Transform{P: Vec3{X: 5}, Q: QuatIdentity}, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
	}

	def := CompoundDef{Meshes: meshes}
	c := CreateCompound(&def)
	testEnsure(t, c.SharedMeshCount == 1, "SharedMeshCount == 1")

	DestroyCompound(c)
	DestroyMesh(mdA)
	DestroyMesh(mdB)
}

func cwCompoundMeshDistinct(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	mdA := CreateBoxMesh(Vec3Zero, Vec3{X: 1, Y: 1, Z: 1}, false)
	mdB := CreateBoxMesh(Vec3Zero, Vec3{X: 2, Y: 1, Z: 1}, false)

	meshes := []CompoundMeshDef{
		{MeshData: mdA, Transform: TransformIdentity, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
		{MeshData: mdB, Transform: Transform{P: Vec3{X: 5}, Q: QuatIdentity}, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
	}

	def := CompoundDef{Meshes: meshes}
	c := CreateCompound(&def)
	testEnsure(t, c.SharedMeshCount == 2, "SharedMeshCount == 2")

	DestroyCompound(c)
	DestroyMesh(mdA)
	DestroyMesh(mdB)
}

func cwCompoundChildDispatch(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	box := MakeBoxHull(0.5, 0.5, 0.5)
	md := CreateBoxMesh(Vec3Zero, Vec3{X: 0.5, Y: 0.5, Z: 0.5}, false)

	def := CompoundDef{
		Capsules: []CompoundCapsuleDef{
			{Capsule: Capsule{Center1: Vec3{X: 0, Y: 0, Z: 0}, Center2: Vec3{X: 1, Y: 0, Z: 0}, Radius: 0.2}, Material: mat},
			{Capsule: Capsule{Center1: Vec3{X: 0, Y: 2, Z: 0}, Center2: Vec3{X: 1, Y: 2, Z: 0}, Radius: 0.2}, Material: mat},
		},
		Hulls: []CompoundHullDef{
			{Hull: &box.Base, Transform: Transform{P: Vec3{X: 5, Y: 0, Z: 0}, Q: QuatIdentity}, Material: mat},
		},
		Meshes: []CompoundMeshDef{
			{MeshData: md, Transform: Transform{P: Vec3{X: 0, Y: 0, Z: 5}, Q: QuatIdentity}, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
		},
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3{X: -5, Y: 0, Z: 0}, Radius: 0.5}, Material: mat},
		},
	}
	c := CreateCompound(&def)

	// Index ordering is capsules -> hulls -> meshes -> spheres.
	testEnsure(t, GetCompoundChild(c, 0).Type == CapsuleShape, "child 0 Capsule")
	testEnsure(t, GetCompoundChild(c, 1).Type == CapsuleShape, "child 1 Capsule")
	testEnsure(t, GetCompoundChild(c, 2).Type == HullShape, "child 2 Hull")
	testEnsure(t, GetCompoundChild(c, 3).Type == MeshShape, "child 3 Mesh")
	testEnsure(t, GetCompoundChild(c, 4).Type == SphereShape, "child 4 Sphere")

	cap0 := GetCompoundChild(c, 0)
	testEnsureSmall(t, cap0.Transform.P.X, fltEps, "cap0.Transform.P.X")
	testEnsureSmall(t, cap0.Transform.P.Y, fltEps, "cap0.Transform.P.Y")
	testEnsureSmall(t, cap0.Transform.P.Z, fltEps, "cap0.Transform.P.Z")
	testEnsureSmall(t, cap0.Capsule.Center2.X-1.0, fltEps, "cap0.Capsule.Center2.X")

	sph := GetCompoundChild(c, 4)
	testEnsureSmall(t, sph.Transform.P.X, fltEps, "sph.Transform.P.X")
	testEnsureSmall(t, sph.Sphere.Center.X+5.0, fltEps, "sph.Sphere.Center.X")

	hull := GetCompoundChild(c, 2)
	testEnsureSmall(t, hull.Transform.P.X-5.0, fltEps, "hull.Transform.P.X")

	mesh := GetCompoundChild(c, 3)
	testEnsureSmall(t, mesh.Transform.P.Z-5.0, fltEps, "mesh.Transform.P.Z")
	testEnsure(t, mesh.Mesh.Data != nil, "mesh.Mesh.Data != nil")

	DestroyCompound(c)
	DestroyMesh(md)
}

func cwCompoundAABBContainsChildren(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	def := CompoundDef{
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3{X: -3, Y: 0, Z: 0}, Radius: 1.0}, Material: mat},
			{Sphere: Sphere{Center: Vec3{X: 4, Y: 0, Z: 0}, Radius: 0.5}, Material: mat},
		},
	}
	c := CreateCompound(&def)

	local := ComputeCompoundAABB(c, TransformIdentity)
	testEnsure(t, local.LowerBound.X <= -4.0+1e-5, "local.LowerBound.X")
	testEnsure(t, local.UpperBound.X >= 4.5-1e-5, "local.UpperBound.X")
	testEnsure(t, local.LowerBound.Y <= -1.0+1e-5, "local.LowerBound.Y")
	testEnsure(t, local.UpperBound.Y >= 1.0-1e-5, "local.UpperBound.Y")

	xf := Transform{P: Vec3{X: 10, Y: 20, Z: 30}, Q: QuatIdentity}
	world := ComputeCompoundAABB(c, xf)
	testEnsureSmall(t, world.LowerBound.X-(local.LowerBound.X+10.0), 1e-4, "world.LowerBound.X")
	testEnsureSmall(t, world.UpperBound.Y-(local.UpperBound.Y+20.0), 1e-4, "world.UpperBound.Y")
	testEnsureSmall(t, world.LowerBound.Z-(local.LowerBound.Z+30.0), 1e-4, "world.LowerBound.Z")

	DestroyCompound(c)
}

func cwCompoundRayCastMiss(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	def := CompoundDef{
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3Zero, Radius: 0.5}, Material: mat},
		},
	}
	c := CreateCompound(&def)

	input := RayCastInput{Origin: Vec3{X: -5, Y: 5, Z: 0}, Translation: Vec3{X: 10, Y: 0, Z: 0}, MaxFraction: 1.0}
	out := RayCastCompound(c, &input)
	testEnsure(t, !out.Hit, "!out.Hit")

	DestroyCompound(c)
}

func cwCompoundRayCastClosest(t *testing.T) {
	matA := cwMakeMaterial(0.4, 100)
	matB := cwMakeMaterial(0.4, 200)

	def := CompoundDef{
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3{X: 5, Y: 0, Z: 0}, Radius: 1.0}, Material: matA},
			{Sphere: Sphere{Center: Vec3{X: 10, Y: 0, Z: 0}, Radius: 1.0}, Material: matB},
		},
	}
	c := CreateCompound(&def)

	input := RayCastInput{Origin: Vec3Zero, Translation: Vec3{X: 20, Y: 0, Z: 0}, MaxFraction: 1.0}
	out := RayCastCompound(c, &input)
	testEnsure(t, out.Hit, "out.Hit")

	testEnsureSmall(t, out.Fraction-0.2, 1e-4, "out.Fraction")
	testEnsureSmall(t, out.Normal.X+1.0, 1e-4, "out.Normal.X")
	testEnsure(t, out.ChildIndex == 0, "out.ChildIndex == 0")

	mats := GetCompoundMaterials(c)
	testEnsure(t, mats[out.MaterialIndex].UserMaterialId == 100, "UserMaterialId == 100")

	DestroyCompound(c)
}

func cwCompoundRayCastHullNormalRotation(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	box := MakeBoxHull(1, 1, 1)

	def := CompoundDef{
		Hulls: []CompoundHullDef{
			{
				Hull:      &box.Base,
				Transform: Transform{P: Vec3{X: 5, Y: 0, Z: 0}, Q: MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)},
				Material:  mat,
			},
		},
	}
	c := CreateCompound(&def)

	input := RayCastInput{Origin: Vec3Zero, Translation: Vec3{X: 20, Y: 0, Z: 0}, MaxFraction: 1.0}
	out := RayCastCompound(c, &input)
	testEnsure(t, out.Hit, "out.Hit")
	testEnsureSmall(t, out.Fraction-0.2, 1e-4, "out.Fraction")
	testEnsureSmall(t, out.Normal.X+1.0, 1e-3, "out.Normal.X")
	testEnsureSmall(t, out.Normal.Y, 1e-3, "out.Normal.Y")
	testEnsureSmall(t, out.Normal.Z, 1e-3, "out.Normal.Z")

	DestroyCompound(c)
}

func cwCompoundShapeCastClosest(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	def := CompoundDef{
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3{X: 5, Y: 0, Z: 0}, Radius: 1.0}, Material: mat},
			{Sphere: Sphere{Center: Vec3{X: 10, Y: 0, Z: 0}, Radius: 1.0}, Material: mat},
		},
	}
	c := CreateCompound(&def)

	point := []Vec3{Vec3Zero}
	input := ShapeCastInput{
		Proxy:       ShapeProxy{Points: point, Radius: 0.25},
		Translation: Vec3{X: 20, Y: 0, Z: 0},
		MaxFraction: 1.0,
		CanEncroach: false,
	}
	out := ShapeCastCompound(c, &input)
	testEnsure(t, out.Hit, "out.Hit")
	testEnsureSmall(t, out.Fraction-3.75/20.0, 1e-3, "out.Fraction")
	testEnsure(t, out.ChildIndex == 0, "out.ChildIndex == 0")

	DestroyCompound(c)
}

func cwCompoundShapeCastMiss(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	def := CompoundDef{
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3{X: 5, Y: 0, Z: 0}, Radius: 1.0}, Material: mat},
		},
	}
	c := CreateCompound(&def)

	point := []Vec3{{X: 0, Y: 5, Z: 0}}
	input := ShapeCastInput{
		Proxy:       ShapeProxy{Points: point, Radius: 0.25},
		Translation: Vec3{X: 20, Y: 0, Z: 0},
		MaxFraction: 1.0,
		CanEncroach: false,
	}
	testEnsure(t, !ShapeCastCompound(c, &input).Hit, "miss above sphere")

	input.Proxy.Points = nil
	testEnsure(t, !ShapeCastCompound(c, &input).Hit, "miss empty proxy")

	DestroyCompound(c)
}

func cwCompoundShapeCastHullNormalRotation(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	box := MakeBoxHull(1, 1, 1)

	def := CompoundDef{
		Hulls: []CompoundHullDef{
			{
				Hull:      &box.Base,
				Transform: Transform{P: Vec3{X: 5, Y: 0, Z: 0}, Q: MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)},
				Material:  mat,
			},
		},
	}
	c := CreateCompound(&def)

	point := []Vec3{Vec3Zero}
	input := ShapeCastInput{
		Proxy:       ShapeProxy{Points: point, Radius: 0.25},
		Translation: Vec3{X: 20, Y: 0, Z: 0},
		MaxFraction: 1.0,
		CanEncroach: false,
	}
	out := ShapeCastCompound(c, &input)
	testEnsure(t, out.Hit, "out.Hit")

	testEnsureSmall(t, out.Fraction-3.75/20.0, 1e-3, "out.Fraction")
	testEnsureSmall(t, out.Normal.X+1.0, 1e-3, "out.Normal.X")
	testEnsureSmall(t, out.Normal.Y, 1e-3, "out.Normal.Y")
	testEnsureSmall(t, out.Normal.Z, 1e-3, "out.Normal.Z")
	testEnsureSmall(t, out.Point.X-4.0, 1e-3, "out.Point.X")
	testEnsureSmall(t, out.Point.Y, 1e-3, "out.Point.Y")
	testEnsureSmall(t, out.Point.Z, 1e-3, "out.Point.Z")
	testEnsure(t, out.ChildIndex == 0, "out.ChildIndex == 0")

	DestroyCompound(c)
}

func cwMakeTwoMaterialMesh() *MeshData {
	vertices := []Vec3{
		{X: -3.0, Y: 0.0, Z: -1.0}, {X: -2.0, Y: 0.0, Z: 1.0}, {X: -1.0, Y: 0.0, Z: -1.0},
		{X: 1.0, Y: 0.0, Z: -1.0}, {X: 2.0, Y: 0.0, Z: 1.0}, {X: 3.0, Y: 0.0, Z: -1.0},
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

func cwCompoundMeshMaterialRemap(t *testing.T) {
	matA := cwMakeMaterial(0.3, 100)
	matB := cwMakeMaterial(0.7, 200)

	md := cwMakeTwoMaterialMesh()
	def := CompoundDef{
		Meshes: []CompoundMeshDef{
			{MeshData: md, Transform: TransformIdentity, Scale: Vec3One, Materials: []SurfaceMaterial{matA, matB}},
		},
	}
	c := CreateCompound(&def)

	table := GetCompoundMaterials(c)

	rayA := RayCastInput{Origin: Vec3{X: -2, Y: 5, Z: 0}, Translation: Vec3{X: 0, Y: -10, Z: 0}, MaxFraction: 1.0}
	outA := RayCastCompound(c, &rayA)
	testEnsure(t, outA.Hit, "outA.Hit")
	testEnsure(t, table[outA.MaterialIndex].UserMaterialId == 100, "matA remapped")

	rayB := RayCastInput{Origin: Vec3{X: 2, Y: 5, Z: 0}, Translation: Vec3{X: 0, Y: -10, Z: 0}, MaxFraction: 1.0}
	outB := RayCastCompound(c, &rayB)
	testEnsure(t, outB.Hit, "outB.Hit")
	testEnsure(t, table[outB.MaterialIndex].UserMaterialId == 200, "matB remapped")

	point := []Vec3{{X: 2, Y: 5, Z: 0}}
	castInput := ShapeCastInput{
		Proxy:       ShapeProxy{Points: point, Radius: 0.1},
		Translation: Vec3{X: 0, Y: -10, Z: 0},
		MaxFraction: 1.0,
		CanEncroach: false,
	}
	outCast := ShapeCastCompound(c, &castInput)
	testEnsure(t, outCast.Hit, "outCast.Hit")
	testEnsure(t, table[outCast.MaterialIndex].UserMaterialId == 200, "shapeCast matB remapped")

	DestroyCompound(c)
	DestroyMesh(md)
}

func cwMakeSixMaterialMesh() *MeshData {
	vertices := make([]Vec3, 18)
	indices := make([]int32, 18)
	materialIndices := make([]uint8, 6)
	for i := 0; i < 6; i++ {
		x := 3.0 * float32(i)
		vertices[3*i+0] = Vec3{X: x - 1.0, Y: 0.0, Z: -1.0}
		vertices[3*i+1] = Vec3{X: x, Y: 0.0, Z: 1.0}
		vertices[3*i+2] = Vec3{X: x + 1.0, Y: 0.0, Z: -1.0}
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

func cwCompoundMeshManyMaterials(t *testing.T) {
	capsuleMat := cwMakeMaterial(0.4, 1000)

	md := cwMakeSixMaterialMesh()
	testEnsure(t, md.MaterialCount == 6, "md.MaterialCount == 6")

	meshMats := make([]SurfaceMaterial, 6)
	for i := 0; i < 6; i++ {
		meshMats[i] = cwMakeMaterial(0.2+0.1*float32(i), uint64(i+1))
	}

	def := CompoundDef{
		Capsules: []CompoundCapsuleDef{
			{Capsule: Capsule{Center1: Vec3{X: -10.0}, Center2: Vec3{X: -9.0}, Radius: 0.25}, Material: capsuleMat},
		},
		Meshes: []CompoundMeshDef{
			{MeshData: md, Transform: TransformIdentity, Scale: Vec3One, Materials: meshMats},
		},
	}
	c := CreateCompound(&def)
	testEnsure(t, c != nil, "c != nil")
	testEnsure(t, c.MaterialCount == 7, "c.MaterialCount == 7")

	table := GetCompoundMaterials(c)

	capChild := GetCompoundChild(c, 0)
	testEnsure(t, capChild.Type == CapsuleShape, "capChild.Type == CapsuleShape")
	testEnsure(t, len(capChild.MaterialIndices) == 1, "capChild material count == 1")
	testEnsure(t, table[capChild.MaterialIndices[0]].UserMaterialId == 1000, "capChild userMaterialId == 1000")

	meshChild := GetCompoundChild(c, 1)
	testEnsure(t, meshChild.Type == MeshShape, "meshChild.Type == MeshShape")
	testEnsure(t, len(meshChild.MaterialIndices) == 6, "meshChild material count == 6")
	for k := 0; k < 6; k++ {
		testEnsure(t, table[meshChild.MaterialIndices[k]].UserMaterialId == uint64(k+1), "meshChild material remapped")
	}

	triangleMaterials := GetMeshMaterialIndices(md)
	ray := RayCastInput{Origin: Vec3{X: 15.0, Y: 5.0, Z: 0.0}, Translation: Vec3{X: 0.0, Y: -10.0, Z: 0.0}, MaxFraction: 1.0}
	out := RayCastCompound(c, &ray)
	testEnsure(t, out.Hit, "out.Hit")
	testEnsure(t, out.ChildIndex == 1, "out.ChildIndex == 1")
	rawIndex := int(triangleMaterials[out.TriangleIndex])
	testEnsure(t, rawIndex >= 4, "rawIndex >= 4")
	testEnsure(t, table[out.MaterialIndex].UserMaterialId == uint64(rawIndex+1), "6-mat userMaterialId matches")

	DestroyCompound(c)
	DestroyMesh(md)
}

func cwMakeFlatMaterial5Mesh() *MeshData {
	vertices := []Vec3{
		{X: -5.0, Y: 0.0, Z: -5.0},
		{X: -5.0, Y: 0.0, Z: 5.0},
		{X: 5.0, Y: 0.0, Z: -5.0},
		{X: 5.0, Y: 0.0, Z: 5.0},
	}
	indices := []int32{0, 1, 3, 3, 2, 0}
	materialIndices := []uint8{5, 5}

	def := MeshDef{
		Vertices:        vertices,
		Indices:         indices,
		MaterialIndices: materialIndices,
	}
	return CreateMesh(&def, nil)
}

func cwCompoundMeshContactMaterial(t *testing.T) {
	var seenMaterialId uint64

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldSetFrictionCallback(worldId, func(frictionA float32, userMaterialIdA uint64, frictionB float32, userMaterialIdB uint64) float32 {
		if userMaterialIdA == 6 || userMaterialIdB == 6 {
			seenMaterialId = 6
		}
		return 0.5 * (frictionA + frictionB)
	})

	groundBodyDef := DefaultBodyDef()
	groundBodyDef.Type = StaticBody
	groundBodyId := CreateBody(worldId, &groundBodyDef)

	md := cwMakeFlatMaterial5Mesh()
	testEnsure(t, md.MaterialCount == 6, "md.MaterialCount == 6")

	meshMats := make([]SurfaceMaterial, 6)
	for i := 0; i < 6; i++ {
		meshMats[i] = cwMakeMaterial(0.5, uint64(i+1))
	}

	compoundDef := CompoundDef{
		Meshes: []CompoundMeshDef{
			{MeshData: md, Transform: TransformIdentity, Scale: Vec3One, Materials: meshMats},
		},
	}
	compound := CreateCompound(&compoundDef)
	testEnsure(t, compound != nil, "compound != nil")

	groundShapeDef := DefaultShapeDef()
	compoundShapeId := CreateBakedCompoundShape(groundBodyId, &groundShapeDef, compound)
	testEnsure(t, ShapeGetCompound(compoundShapeId) == compound, "ShapeGetCompound == compound")

	sphereBodyDef := DefaultBodyDef()
	sphereBodyDef.Type = DynamicBody
	sphereBodyDef.Position = Pos{X: 0.0, Y: 3.0, Z: 0.0}
	sphereBodyId := CreateBody(worldId, &sphereBodyDef)
	sphereShapeDef := DefaultShapeDef()
	sphereShapeDef.Density = 1.0
	sphere := Sphere{Center: Vec3Zero, Radius: 0.5}
	CreateSphereShape(sphereBodyId, &sphereShapeDef, &sphere)

	for i := 0; i < 120; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	testEnsure(t, seenMaterialId == 6, "seenMaterialId == 6")

	DestroyWorld(worldId)
	DestroyCompound(compound)
	DestroyMesh(md)
}

func cwCompoundOverlap(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	def := CompoundDef{
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3{X: -3, Y: 0, Z: 0}, Radius: 0.5}, Material: mat},
			{Sphere: Sphere{Center: Vec3{X: 3, Y: 0, Z: 0}, Radius: 0.5}, Material: mat},
		},
	}
	c := CreateCompound(&def)

	gap := ShapeProxy{Points: []Vec3{Vec3Zero}, Radius: 0.25}
	testEnsure(t, !OverlapCompound(c, TransformIdentity, &gap), "gap does not overlap")

	hit := ShapeProxy{Points: []Vec3{{X: 3, Y: 0, Z: 0}}, Radius: 0.1}
	testEnsure(t, OverlapCompound(c, TransformIdentity, &hit), "second sphere overlaps")

	DestroyCompound(c)
}

func cwCompoundOverlapTransformed(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	def := CompoundDef{
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3{X: -3, Y: 0, Z: 0}, Radius: 0.5}, Material: mat},
			{Sphere: Sphere{Center: Vec3{X: 3, Y: 0, Z: 0}, Radius: 0.5}, Material: mat},
		},
	}
	c := CreateCompound(&def)

	transform := Transform{P: Vec3{X: 10, Y: 20, Z: 30}, Q: MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)}

	gap := ShapeProxy{Points: []Vec3{TransformPoint(transform, Vec3Zero)}, Radius: 0.25}
	testEnsure(t, !OverlapCompound(c, transform, &gap), "transformed gap does not overlap")

	hit := ShapeProxy{Points: []Vec3{TransformPoint(transform, Vec3{X: 3, Y: 0, Z: 0})}, Radius: 0.1}
	testEnsure(t, OverlapCompound(c, transform, &hit), "transformed hit overlaps")

	stale := ShapeProxy{Points: []Vec3{{X: 3, Y: 0, Z: 0}}, Radius: 0.1}
	testEnsure(t, !OverlapCompound(c, transform, &stale), "stale local proxy misses")

	DestroyCompound(c)
}

func cwCompoundOverlapChildTypes(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	box := MakeBoxHull(0.5, 0.5, 0.5)
	md := CreateBoxMesh(Vec3Zero, Vec3{X: 0.5, Y: 0.5, Z: 0.5}, false)

	def := CompoundDef{
		Capsules: []CompoundCapsuleDef{
			{Capsule: Capsule{Center1: Vec3{X: -10}, Center2: Vec3{X: -9}, Radius: 0.25}, Material: mat},
		},
		Hulls: []CompoundHullDef{
			{Hull: &box.Base, Transform: Transform{P: Vec3Zero, Q: MakeQuatFromAxisAngle(Vec3AxisZ, 0.25*PI)}, Material: mat},
		},
		Meshes: []CompoundMeshDef{
			{
				MeshData:  md,
				Transform: Transform{P: Vec3{X: 10}, Q: MakeQuatFromAxisAngle(Vec3AxisY, 0.5*PI)},
				Scale:     Vec3One,
				Materials: []SurfaceMaterial{mat},
			},
		},
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3{X: 20}, Radius: 0.5}, Material: mat},
		},
	}
	c := CreateCompound(&def)

	transform := Transform{P: Vec3{X: 100, Y: 200, Z: 300}, Q: MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)}

	localPoints := []Vec3{
		{X: -9.5, Y: 0, Z: 0},
		{X: 0, Y: 0, Z: 0},
		{X: 10, Y: 0.45, Z: 0},
		{X: 20, Y: 0, Z: 0},
	}

	for _, lp := range localPoints {
		wp := TransformPoint(transform, lp)
		proxy := ShapeProxy{Points: []Vec3{wp}, Radius: 0.1}
		testEnsure(t, OverlapCompound(c, transform, &proxy), "overlap child type")
	}

	gap := ShapeProxy{Points: []Vec3{TransformPoint(transform, Vec3{X: 5, Y: 0, Z: 0})}, Radius: 0.1}
	testEnsure(t, !OverlapCompound(c, transform, &gap), "gap between hull and mesh")

	DestroyCompound(c)
	DestroyMesh(md)
}

func cwCompoundOverlapSegmentProxy(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	def := CompoundDef{
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3{X: -3}, Radius: 0.5}, Material: mat},
			{Sphere: Sphere{Center: Vec3{X: 3}, Radius: 0.5}, Material: mat},
		},
	}
	c := CreateCompound(&def)

	transform := Transform{P: Vec3{X: -40, Y: 15, Z: 7}, Q: MakeQuatFromAxisAngle(Vec3AxisY, 0.5*PI)}

	inGap := []Vec3{
		TransformPoint(transform, Vec3{X: -1}),
		TransformPoint(transform, Vec3{X: 1}),
	}
	gap := ShapeProxy{Points: inGap, Radius: 0.25}
	testEnsure(t, !OverlapCompound(c, transform, &gap), "segment in gap")

	reaching := []Vec3{
		TransformPoint(transform, Vec3{X: -1}),
		TransformPoint(transform, Vec3{X: 2.9}),
	}
	hit := ShapeProxy{Points: reaching, Radius: 0.25}
	testEnsure(t, OverlapCompound(c, transform, &hit), "segment reaches sphere")

	DestroyCompound(c)
}

type cwQueryAccumulator struct {
	childIndices [8]int
	count        int
	stopAfter    int
}

func cwQueryCallback(_ *CompoundData, childIndex int, context any) bool {
	acc := context.(*cwQueryAccumulator)
	if acc.count < len(acc.childIndices) {
		acc.childIndices[acc.count] = childIndex
		acc.count++
	}
	if acc.stopAfter >= 0 && acc.count >= acc.stopAfter {
		return false
	}
	return true
}

func cwCompoundQuery(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	def := CompoundDef{
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3{X: -10}, Radius: 0.5}, Material: mat},
			{Sphere: Sphere{Center: Vec3{X: 0}, Radius: 0.5}, Material: mat},
			{Sphere: Sphere{Center: Vec3{X: 10}, Radius: 0.5}, Material: mat},
		},
	}
	c := CreateCompound(&def)

	middle := AABB{LowerBound: Vec3{X: -1, Y: -1, Z: -1}, UpperBound: Vec3{X: 1, Y: 1, Z: 1}}
	acc := cwQueryAccumulator{stopAfter: -1}
	QueryCompound(c, middle, cwQueryCallback, &acc)
	testEnsure(t, acc.count == 1, "acc.count == 1")
	testEnsure(t, acc.childIndices[0] == 1, "acc.childIndices[0] == 1")

	wide := AABB{LowerBound: Vec3{X: -20, Y: -1, Z: -1}, UpperBound: Vec3{X: 20, Y: 1, Z: 1}}
	stop := cwQueryAccumulator{stopAfter: 1}
	QueryCompound(c, wide, cwQueryCallback, &stop)
	testEnsure(t, stop.count == 1, "stop.count == 1")

	all := cwQueryAccumulator{stopAfter: -1}
	QueryCompound(c, wide, cwQueryCallback, &all)
	testEnsure(t, all.count == 3, "all.count == 3")

	DestroyCompound(c)
}

func cwCompoundMover(t *testing.T) {
	mat := DefaultSurfaceMaterial()
	box := MakeBoxHull(0.5, 0.5, 0.5)

	def := CompoundDef{
		Hulls: []CompoundHullDef{
			{Hull: &box.Base, Transform: Transform{P: Vec3{X: -1.0}, Q: QuatIdentity}, Material: mat},
			{Hull: &box.Base, Transform: Transform{P: Vec3{X: 1.0}, Q: QuatIdentity}, Material: mat},
		},
	}
	c := CreateCompound(&def)

	mover := Capsule{Center1: Vec3{X: -1.0, Y: 0.6}, Center2: Vec3{X: 1.0, Y: 0.6}, Radius: 0.2}

	var planes [8]PlaneResult
	planeCount := b3CollideMoverAndCompound(planes[:], 8, c, &mover)
	testEnsure(t, planeCount >= 2, "planeCount >= 2")

	upPlanes := 0
	for i := 0; i < planeCount; i++ {
		if planes[i].Plane.Normal.Y > 0.9 {
			upPlanes++
		}
	}
	testEnsure(t, upPlanes >= 2, "upPlanes >= 2")

	var one [1]PlaneResult
	capped := b3CollideMoverAndCompound(one[:], 1, c, &mover)
	testEnsure(t, capped <= 1, "capped <= 1")

	DestroyCompound(c)
}

func cwCompoundMoverRotatedChild(t *testing.T) {
	mat := cwMakeMaterial(0.25, 77)
	box := MakeBoxHull(0.5, 0.5, 0.5)

	def := CompoundDef{
		Hulls: []CompoundHullDef{
			{Hull: &box.Base, Transform: Transform{P: Vec3Zero, Q: MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)}, Material: mat},
		},
	}
	c := CreateCompound(&def)

	mover := Capsule{Center1: Vec3{X: -0.1, Y: 0.6}, Center2: Vec3{X: 0.1, Y: 0.6}, Radius: 0.2}

	var planes [8]PlaneResult
	planeCount := b3CollideMoverAndCompound(planes[:], 8, c, &mover)
	testEnsure(t, planeCount >= 1, "planeCount >= 1")

	testEnsureSmall(t, planes[0].Plane.Normal.X, 1e-3, "normal.X")
	testEnsureSmall(t, planes[0].Plane.Normal.Y-1.0, 1e-3, "normal.Y")
	testEnsureSmall(t, planes[0].Plane.Normal.Z, 1e-3, "normal.Z")
	testEnsureSmall(t, planes[0].Point.Y-0.5, 1e-3, "point.Y")

	testEnsure(t, planes[0].ChildIndex == 0, "ChildIndex == 0")
	table := GetCompoundMaterials(c)
	testEnsure(t, table[planes[0].MaterialIndex].UserMaterialId == 77, "UserMaterialId == 77")

	DestroyCompound(c)
}

func cwBuildSerializableCompound(md *MeshData) *CompoundData {
	mat := DefaultSurfaceMaterial()
	box := MakeBoxHull(0.5, 0.5, 0.5)

	def := CompoundDef{
		Capsules: []CompoundCapsuleDef{
			{Capsule: Capsule{Center1: Vec3{X: -2}, Center2: Vec3{X: -1}, Radius: 0.2}, Material: mat},
		},
		Hulls: []CompoundHullDef{
			{Hull: &box.Base, Transform: Transform{P: Vec3{X: 5}, Q: QuatIdentity}, Material: mat},
		},
		Meshes: []CompoundMeshDef{
			{MeshData: md, Transform: Transform{P: Vec3{Z: 5}, Q: QuatIdentity}, Scale: Vec3One, Materials: []SurfaceMaterial{mat}},
		},
		Spheres: []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3{X: -5}, Radius: 0.5}, Material: mat},
		},
	}
	return CreateCompound(&def)
}

func cwCompoundSerializeRoundtrip(t *testing.T) {
	md := CreateBoxMesh(Vec3Zero, Vec3{X: 0.5, Y: 0.5, Z: 0.5}, false)
	a := cwBuildSerializableCompound(md)

	aabbA := ComputeCompoundAABB(a, TransformIdentity)
	rayInput := RayCastInput{Origin: Vec3Zero, Translation: Vec3{X: 20}, MaxFraction: 1.0}
	rayA := RayCastCompound(a, &rayInput)
	testEnsure(t, rayA.Hit, "rayA.Hit")

	byteCount := a.ByteCount
	buffer := append([]byte(nil), a.Serialized...)
	reference := append([]byte(nil), a.Serialized...)
	DestroyCompound(a)

	b := ValidateCompound(buffer)
	testEnsure(t, b != nil, "b != nil")
	testEnsure(t, b.ByteCount == byteCount, "b.ByteCount == byteCount")
	testEnsure(t, b.CapsuleCount == 1, "b.CapsuleCount == 1")
	testEnsure(t, b.HullCount == 1, "b.HullCount == 1")
	testEnsure(t, b.MeshCount == 1, "b.MeshCount == 1")
	testEnsure(t, b.SphereCount == 1, "b.SphereCount == 1")

	testEnsure(t, bytes.Equal(buffer, reference), "ValidateCompound did not mutate buffer")

	aabbB := ComputeCompoundAABB(b, TransformIdentity)
	testEnsureSmall(t, aabbA.LowerBound.X-aabbB.LowerBound.X, 1e-5, "aabb LowerBound.X")
	testEnsureSmall(t, aabbA.UpperBound.Z-aabbB.UpperBound.Z, 1e-5, "aabb UpperBound.Z")

	rayB := RayCastCompound(b, &rayInput)
	testEnsure(t, rayB.Hit == rayA.Hit, "rayB.Hit == rayA.Hit")
	testEnsureSmall(t, rayB.Fraction-rayA.Fraction, 1e-5, "rayB.Fraction")
	testEnsure(t, rayB.ChildIndex == rayA.ChildIndex, "rayB.ChildIndex == rayA.ChildIndex")

	DestroyMesh(md)
}

func cwCompoundSerializeBadVersion(t *testing.T) {
	md := CreateBoxMesh(Vec3Zero, Vec3{X: 0.5, Y: 0.5, Z: 0.5}, false)
	a := cwBuildSerializableCompound(md)

	buffer := append([]byte(nil), a.Serialized...)
	DestroyCompound(a)

	v := binary.LittleEndian.Uint64(buffer[0:])
	binary.LittleEndian.PutUint64(buffer[0:], v^1)

	b := ValidateCompound(buffer)
	testEnsure(t, b == nil, "b == nil for bad version")

	DestroyMesh(md)
}

func cwCompoundSerializeWrongByteCount(t *testing.T) {
	md := CreateBoxMesh(Vec3Zero, Vec3{X: 0.5, Y: 0.5, Z: 0.5}, false)
	a := cwBuildSerializableCompound(md)

	buffer := append(append([]byte(nil), a.Serialized...), 0)
	DestroyCompound(a)

	b := ValidateCompound(buffer)
	testEnsure(t, b == nil, "b == nil for wrong byte count")

	DestroyMesh(md)
}

func cwCompoundSerializeBadNodeCount(t *testing.T) {
	md := CreateBoxMesh(Vec3Zero, Vec3{X: 0.5, Y: 0.5, Z: 0.5}, false)
	a := cwBuildSerializableCompound(md)

	byteCount := a.ByteCount
	buffer := append([]byte(nil), a.Serialized...)
	DestroyCompound(a)

	origNodeCount := binary.LittleEndian.Uint32(buffer[44:])

	binary.LittleEndian.PutUint32(buffer[44:], uint32(byteCount))
	testEnsure(t, ValidateCompound(buffer) == nil, "nil for nodeCount == byteCount")

	binary.LittleEndian.PutUint32(buffer[44:], math.MaxInt32)
	testEnsure(t, ValidateCompound(buffer) == nil, "nil for nodeCount == MaxInt32")

	binary.LittleEndian.PutUint32(buffer[44:], origNodeCount)
	testEnsure(t, ValidateCompound(buffer) != nil, "valid after restoring nodeCount")

	DestroyMesh(md)
}

func TestCompoundWorld(t *testing.T) {
	t.Run("CompoundCreateMixed", cwCompoundCreateMixed)
	t.Run("CompoundCreateSingleType", cwCompoundCreateSingleType)
	t.Run("CompoundMaterialDedup", cwCompoundMaterialDedup)
	t.Run("CompoundMaterialDistinct", cwCompoundMaterialDistinct)
	t.Run("CompoundMaterialCrossShape", cwCompoundMaterialCrossShape)
	t.Run("CompoundMaterialMeshShared", cwCompoundMaterialMeshShared)
	t.Run("CompoundHullSharingPointer", cwCompoundHullSharingPointer)
	t.Run("CompoundHullSharingContent", cwCompoundHullSharingContent)
	t.Run("CompoundHullDistinct", cwCompoundHullDistinct)
	t.Run("CompoundMeshSharingPointer", cwCompoundMeshSharingPointer)
	t.Run("CompoundMeshSharingContent", cwCompoundMeshSharingContent)
	t.Run("CompoundMeshDistinct", cwCompoundMeshDistinct)
	t.Run("CompoundChildDispatch", cwCompoundChildDispatch)
	t.Run("CompoundAABBContainsChildren", cwCompoundAABBContainsChildren)
	t.Run("CompoundRayCastMiss", cwCompoundRayCastMiss)
	t.Run("CompoundRayCastClosest", cwCompoundRayCastClosest)
	t.Run("CompoundRayCastHullNormalRotation", cwCompoundRayCastHullNormalRotation)
	t.Run("CompoundShapeCastClosest", cwCompoundShapeCastClosest)
	t.Run("CompoundShapeCastMiss", cwCompoundShapeCastMiss)
	t.Run("CompoundShapeCastHullNormalRotation", cwCompoundShapeCastHullNormalRotation)
	t.Run("CompoundMeshMaterialRemap", cwCompoundMeshMaterialRemap)
	t.Run("CompoundMeshManyMaterials", cwCompoundMeshManyMaterials)
	t.Run("CompoundMeshContactMaterial", cwCompoundMeshContactMaterial)
	t.Run("CompoundOverlap", cwCompoundOverlap)
	t.Run("CompoundOverlapTransformed", cwCompoundOverlapTransformed)
	t.Run("CompoundOverlapChildTypes", cwCompoundOverlapChildTypes)
	t.Run("CompoundOverlapSegmentProxy", cwCompoundOverlapSegmentProxy)
	t.Run("CompoundQuery", cwCompoundQuery)
	t.Run("CompoundMover", cwCompoundMover)
	t.Run("CompoundMoverRotatedChild", cwCompoundMoverRotatedChild)
	t.Run("CompoundSerializeRoundtrip", cwCompoundSerializeRoundtrip)
	t.Run("CompoundSerializeBadVersion", cwCompoundSerializeBadVersion)
	t.Run("CompoundSerializeWrongByteCount", cwCompoundSerializeWrongByteCount)
	t.Run("CompoundSerializeBadNodeCount", cwCompoundSerializeBadNodeCount)
}
