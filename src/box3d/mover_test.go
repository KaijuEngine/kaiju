// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "testing"

func moverMakeFlatField(materials []uint8, clockwise bool) *HeightFieldData {
	heights := make([]float32, 9)
	def := HeightFieldDef{
		Heights:             heights,
		MaterialIndices:     materials,
		Scale:               Vec3{1.0, 1.0, 1.0},
		CountX:              3,
		CountZ:              3,
		GlobalMinimumHeight: -1.0,
		GlobalMaximumHeight: 1.0,
		ClockwiseWinding:    clockwise,
	}
	return CreateHeightField(&def)
}

type moverPlaneCapture struct {
	planes [16]PlaneResult
	count  int
}

func moverCapturePlaneFcn(_ ShapeId, planes []PlaneResult, context any) bool {
	capture := context.(*moverPlaneCapture)
	for i := 0; i < len(planes) && capture.count < 16; i++ {
		capture.planes[capture.count] = planes[i]
		capture.count++
	}
	return true
}

func TestMover(t *testing.T) {
	t.Run("GamePlanes", func(t *testing.T) {
		var planes [3]CollisionPlane
		planes[0].Plane.Normal = Vec3{0.0, -0.23941046, 0.970918416}
		planes[0].Plane.Offset = 0.390724182
		planes[0].PushLimit = fltMax
		planes[1].Plane.Normal = Vec3{0.0, 0.0, 1.0}
		planes[1].Plane.Offset = 1.49998093
		planes[1].PushLimit = fltMax

		target := Vec3{-2.5390625, 0.0, -73.6880798}
		planes[0].Plane.Offset -= Dot(planes[0].Plane.Normal, target)
		planes[1].Plane.Offset -= Dot(planes[1].Plane.Normal, target)
		target = Vec3Zero

		result := SolvePlanes(target, planes[:2])
		testEnsure(t, result.IterationCount == 20, "iterationCount == 20")
	})

	t.Run("ParallelPlanes", func(t *testing.T) {
		var planes [3]CollisionPlane
		planes[0].Plane.Normal = Vec3{0.0, 0.0, 1.0}
		planes[0].Plane.Offset = 0.5
		planes[0].PushLimit = fltMax
		planes[1].Plane.Normal = Vec3{0.0, 0.0, 1.0}
		planes[1].Plane.Offset = 1.0
		planes[1].PushLimit = fltMax

		result := SolvePlanes(Vec3Zero, planes[:2])
		testEnsure(t, result.IterationCount == 2, "iterationCount == 2")
		testEnsureSmall(t, result.Delta.Z-1.0, 0.0055, "result.Delta.Z - 1.0")
	})

	t.Run("MoverSphereSeparated", func(t *testing.T) {
		shape := Sphere{Vec3{0.0, 0.0, 0.0}, 0.5}
		mover := Capsule{Vec3{4.0, 3.0, 0.0}, Vec3{6.0, 3.0, 0.0}, 0.2}
		var result PlaneResult
		count := b3CollideMoverAndSphere(&result, &shape, &mover)
		testEnsure(t, count == 0, "count == 0")
	})

	t.Run("MoverSphereTouching", func(t *testing.T) {
		shape := Sphere{Vec3{0.0, 0.0, 0.0}, 0.5}
		mover := Capsule{Vec3{-1.0, 0.6, 0.0}, Vec3{1.0, 0.6, 0.0}, 0.2}
		var result PlaneResult
		count := b3CollideMoverAndSphere(&result, &shape, &mover)
		testEnsure(t, count == 1, "count == 1")
		testEnsure(t, IsNormalized(result.Plane.Normal), "IsNormalized")
		testEnsure(t, result.Plane.Normal.Y > 0.99, "normal.Y > 0.99")
		testEnsureSmall(t, result.Plane.Offset-0.1, 1e-5, "offset - 0.1")
	})

	t.Run("MoverSphereDeepOverlap", func(t *testing.T) {
		shape := Sphere{Vec3{0.0, 0.0, 0.0}, 0.5}
		mover := Capsule{Vec3{-1.0, 0.0, 0.0}, Vec3{1.0, 0.0, 0.0}, 0.2}
		var result PlaneResult
		count := b3CollideMoverAndSphere(&result, &shape, &mover)
		testEnsure(t, count == 1, "count == 1")
		testEnsure(t, IsNormalized(result.Plane.Normal), "IsNormalized")
		testEnsureSmall(t, result.Plane.Normal.X, 1e-5, "normal.X")
		testEnsureSmall(t, result.Plane.Offset-0.7, 1e-5, "offset - 0.7")
	})

	t.Run("MoverCapsuleSeparated", func(t *testing.T) {
		shape := Capsule{Vec3{-1.0, 0.0, 0.0}, Vec3{1.0, 0.0, 0.0}, 0.3}
		mover := Capsule{Vec3{-1.0, 5.0, 0.0}, Vec3{1.0, 5.0, 0.0}, 0.2}
		var result PlaneResult
		count := b3CollideMoverAndCapsule(&result, &shape, &mover)
		testEnsure(t, count == 0, "count == 0")
	})

	t.Run("MoverCapsuleTouching", func(t *testing.T) {
		shape := Capsule{Vec3{-1.0, 0.0, 0.0}, Vec3{1.0, 0.0, 0.0}, 0.3}
		mover := Capsule{Vec3{-1.0, 0.4, 0.0}, Vec3{1.0, 0.4, 0.0}, 0.2}
		var result PlaneResult
		count := b3CollideMoverAndCapsule(&result, &shape, &mover)
		testEnsure(t, count == 1, "count == 1")
		testEnsure(t, IsNormalized(result.Plane.Normal), "IsNormalized")
		testEnsure(t, result.Plane.Normal.Y > 0.99, "normal.Y > 0.99")
		testEnsureSmall(t, result.Plane.Offset-0.1, 1e-5, "offset - 0.1")
	})

	t.Run("MoverCapsuleDeepOverlap", func(t *testing.T) {
		shape := Capsule{Vec3{-1.0, 0.0, 0.0}, Vec3{1.0, 0.0, 0.0}, 0.3}
		mover := Capsule{Vec3{0.0, 0.0, -1.0}, Vec3{0.0, 0.0, 1.0}, 0.2}
		var result PlaneResult
		count := b3CollideMoverAndCapsule(&result, &shape, &mover)
		testEnsure(t, count == 1, "count == 1")
		testEnsure(t, IsNormalized(result.Plane.Normal), "IsNormalized")
		testEnsureSmall(t, result.Plane.Normal.X, 1e-5, "normal.X")
		testEnsureSmall(t, result.Plane.Normal.Z, 1e-5, "normal.Z")
		testEnsureSmall(t, result.Plane.Offset-0.5, 1e-5, "offset - 0.5")
	})

	t.Run("MoverCapsuleParallelOverlap", func(t *testing.T) {
		shape := Capsule{Vec3{-1.0, 0.0, 0.0}, Vec3{1.0, 0.0, 0.0}, 0.3}
		mover := Capsule{Vec3{-1.0, 0.0, 0.0}, Vec3{1.0, 0.0, 0.0}, 0.2}
		var result PlaneResult
		count := b3CollideMoverAndCapsule(&result, &shape, &mover)
		testEnsure(t, count == 1, "count == 1")
		testEnsure(t, IsNormalized(result.Plane.Normal), "IsNormalized")
		testEnsureSmall(t, result.Plane.Normal.X, 1e-5, "normal.X")
		testEnsureSmall(t, result.Plane.Offset-0.5, 1e-5, "offset - 0.5")
	})

	t.Run("MoverHullSeparated", func(t *testing.T) {
		box := MakeBoxHull(0.5, 0.5, 0.5)
		mover := Capsule{Vec3{-0.3, 5.0, 0.0}, Vec3{0.3, 5.0, 0.0}, 0.2}
		var result PlaneResult
		count := b3CollideMoverAndHull(&result, &box.Base, &mover)
		testEnsure(t, count == 0, "count == 0")
	})

	t.Run("MoverHullTouching", func(t *testing.T) {
		box := MakeBoxHull(0.5, 0.5, 0.5)
		mover := Capsule{Vec3{-0.3, 0.6, 0.0}, Vec3{0.3, 0.6, 0.0}, 0.2}
		var result PlaneResult
		count := b3CollideMoverAndHull(&result, &box.Base, &mover)
		testEnsure(t, count == 1, "count == 1")
		testEnsure(t, IsNormalized(result.Plane.Normal), "IsNormalized")
		testEnsure(t, result.Plane.Normal.Y > 0.99, "normal.Y > 0.99")
		testEnsureSmall(t, result.Plane.Offset-0.1, 1e-4, "offset - 0.1")
	})

	t.Run("MoverHullDeepOverlap", func(t *testing.T) {
		box := MakeBoxHull(0.5, 0.5, 0.5)
		mover := Capsule{Vec3{-0.2, 0.0, 0.0}, Vec3{0.2, 0.0, 0.0}, 0.1}
		var result PlaneResult
		count := b3CollideMoverAndHull(&result, &box.Base, &mover)
		testEnsure(t, count == 0, "count == 0")
	})

	t.Run("MoverWorldMeshMaterials", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = StaticBody
		bodyId := CreateBody(worldId, &bodyDef)

		mesh := makeTwoMaterialMesh()
		testEnsure(t, mesh != nil, "mesh != nil")
		testEnsure(t, mesh.MaterialCount == 2, "mesh.MaterialCount == 2")

		materials := []SurfaceMaterial{makeTestMaterial(0.2, 1), makeTestMaterial(0.8, 2)}
		shapeDef := DefaultShapeDef()
		shapeDef.Materials = materials
		CreateMeshShape(bodyId, &shapeDef, mesh, Vec3{1.0, 1.0, 1.0})

		WorldStep(worldId, 1.0/60.0, 1)

		bakedMaterialIndices := GetMeshMaterialIndices(mesh)

		mover := Capsule{Vec3{-2.0, 0.15, 0.0}, Vec3{-2.0, 0.35, 0.0}, 0.2}
		var capture moverPlaneCapture
		WorldCollideMover(worldId, PosZero, &mover, DefaultQueryFilter(), moverCapturePlaneFcn, &capture)

		testEnsure(t, capture.count == 1, "capture.count == 1")
		testEnsure(t, capture.planes[0].Plane.Normal.Y > 0.99, "normal.Y > 0.99")
		testEnsureSmall(t, capture.planes[0].Plane.Offset-0.05, 1e-4, "offset - 0.05")
		testEnsureSmall(t, capture.planes[0].Point.Y, 1e-4, "point.Y")
		testEnsure(t, capture.planes[0].MaterialIndex == 0, "materialIndex == 0")
		testEnsure(t, capture.planes[0].TriangleIndex >= 0 && capture.planes[0].TriangleIndex < int(mesh.TriangleCount), "valid triangleIndex")
		testEnsure(t, bakedMaterialIndices[capture.planes[0].TriangleIndex] == 0, "baked material 0")

		mover2 := Capsule{Vec3{2.0, 0.15, 0.0}, Vec3{2.0, 0.35, 0.0}, 0.2}
		var capture2 moverPlaneCapture
		WorldCollideMover(worldId, PosZero, &mover2, DefaultQueryFilter(), moverCapturePlaneFcn, &capture2)

		testEnsure(t, capture2.count == 1, "capture2.count == 1")
		testEnsure(t, capture2.planes[0].Plane.Normal.Y > 0.99, "normal.Y > 0.99")
		testEnsure(t, capture2.planes[0].MaterialIndex == 1, "materialIndex == 1")
		testEnsure(t, bakedMaterialIndices[capture2.planes[0].TriangleIndex] == 1, "baked material 1")

		DestroyWorld(worldId)
		DestroyMesh(mesh)
	})

	t.Run("MoverWorldCompoundMeshMaterials", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = StaticBody
		bodyId := CreateBody(worldId, &bodyDef)

		mesh := makeTwoMaterialMesh()
		meshMaterials := []SurfaceMaterial{makeTestMaterial(0.3, 101), makeTestMaterial(0.6, 202)}
		hullMaterial := makeTestMaterial(0.9, 303)

		meshChild := CompoundMeshDef{
			MeshData:  mesh,
			Transform: TransformIdentity,
			Scale:     Vec3{1.0, 1.0, 1.0},
			Materials: meshMaterials,
		}

		box := MakeBoxHull(0.5, 0.5, 0.5)
		hullChild := CompoundHullDef{
			Hull:      &box.Base,
			Transform: Transform{P: Vec3{-8.0, 0.0, 0.0}, Q: QuatIdentity},
			Material:  hullMaterial,
		}

		compoundDef := CompoundDef{
			Hulls:  []CompoundHullDef{hullChild},
			Meshes: []CompoundMeshDef{meshChild},
		}
		compound := CreateCompound(&compoundDef)
		testEnsure(t, compound != nil, "compound != nil")
		testEnsure(t, compound.MaterialCount == 3, "compound.MaterialCount == 3")

		bakedMaterials := GetCompoundMaterials(compound)
		testEnsure(t, bakedMaterials[0].UserMaterialId == 303, "mat 0")
		testEnsure(t, bakedMaterials[1].UserMaterialId == 101, "mat 1")
		testEnsure(t, bakedMaterials[2].UserMaterialId == 202, "mat 2")

		shapeDef := DefaultShapeDef()
		CreateBakedCompoundShape(bodyId, &shapeDef, compound)

		WorldStep(worldId, 1.0/60.0, 1)

		hullMover := Capsule{Vec3{-8.0, 0.65, 0.0}, Vec3{-8.0, 0.85, 0.0}, 0.2}
		var hullCapture moverPlaneCapture
		WorldCollideMover(worldId, PosZero, &hullMover, DefaultQueryFilter(), moverCapturePlaneFcn, &hullCapture)

		testEnsure(t, hullCapture.count == 1, "hullCapture.count == 1")
		testEnsure(t, hullCapture.planes[0].Plane.Normal.Y > 0.99, "hull normal.Y")
		testEnsure(t, hullCapture.planes[0].ChildIndex == 0, "hull childIndex == 0")
		testEnsure(t, hullCapture.planes[0].MaterialIndex == 0, "hull materialIndex == 0")
		testEnsure(t, bakedMaterials[hullCapture.planes[0].MaterialIndex].UserMaterialId == 303, "hull userMaterialId == 303")

		meshMover := Capsule{Vec3{2.0, 0.15, 0.0}, Vec3{2.0, 0.35, 0.0}, 0.2}
		var meshCapture moverPlaneCapture
		WorldCollideMover(worldId, PosZero, &meshMover, DefaultQueryFilter(), moverCapturePlaneFcn, &meshCapture)

		testEnsure(t, meshCapture.count == 1, "meshCapture.count == 1")
		testEnsure(t, meshCapture.planes[0].Plane.Normal.Y > 0.99, "mesh normal.Y")
		testEnsure(t, meshCapture.planes[0].ChildIndex == 1, "mesh childIndex == 1")
		testEnsure(t, meshCapture.planes[0].MaterialIndex == 2, "mesh materialIndex == 2")
		testEnsure(t, bakedMaterials[meshCapture.planes[0].MaterialIndex].UserMaterialId == 202, "mesh userMaterialId == 202")

		DestroyWorld(worldId)
		DestroyCompound(compound)
		DestroyMesh(mesh)
	})

	t.Run("MoverBodyMaterialIndices", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)

		bodyDef := DefaultBodyDef()
		bodyId := CreateBody(worldId, &bodyDef)

		shapeDef := DefaultShapeDef()

		sphere := Sphere{Vec3{0.0, 0.5, 0.0}, 0.5}
		CreateSphereShape(bodyId, &shapeDef, &sphere)

		box := MakeTransformedBoxHull(0.5, 0.5, 0.5, Transform{P: Vec3{5.0, 0.0, 0.0}, Q: QuatIdentity})
		CreateHullShape(bodyId, &shapeDef, &box.Base)

		capsule := Capsule{Vec3{9.0, 0.0, 0.0}, Vec3{11.0, 0.0, 0.0}, 0.3}
		CreateCapsuleShape(bodyId, &shapeDef, &capsule)

		bodyTransform := WorldTransformIdentity
		movers := [3]Capsule{
			{Vec3{0.0, 1.15, 0.0}, Vec3{0.0, 1.35, 0.0}, 0.2},
			{Vec3{5.0, 0.65, 0.0}, Vec3{5.0, 0.85, 0.0}, 0.2},
			{Vec3{10.0, 0.45, 0.0}, Vec3{10.0, 0.65, 0.0}, 0.2},
		}

		for i := 0; i < 3; i++ {
			var planes [4]BodyPlaneResult
			count := BodyCollideMover(bodyId, planes[:], PosZero, &movers[i], DefaultQueryFilter(), bodyTransform)
			testEnsure(t, count == 1, "count == 1")
			testEnsure(t, ShapeIsValid(planes[0].ShapeId), "ShapeIsValid")
			testEnsure(t, planes[0].Result.Plane.Normal.Y > 0.99, "normal.Y > 0.99")
			testEnsure(t, planes[0].Result.MaterialIndex == 0, "materialIndex == 0")
			testEnsure(t, planes[0].Result.ChildIndex == 0, "childIndex == 0")
		}

		DestroyWorld(worldId)
	})

	t.Run("MoverBodySkipsMeshAndCompound", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)

		bodyDef := DefaultBodyDef()
		bodyId := CreateBody(worldId, &bodyDef)

		shapeDef := DefaultShapeDef()

		mesh := makeTwoMaterialMesh()
		testEnsure(t, mesh != nil, "mesh != nil")
		CreateMeshShape(bodyId, &shapeDef, mesh, Vec3{1.0, 1.0, 1.0})

		box := MakeBoxHull(0.5, 0.5, 0.5)
		hullChild := CompoundHullDef{
			Hull:      &box.Base,
			Transform: Transform{P: Vec3{10.0, 0.0, 0.0}, Q: QuatIdentity},
		}
		compound := CreateCompound(&CompoundDef{Hulls: []CompoundHullDef{hullChild}})
		testEnsure(t, compound != nil, "compound != nil")
		CreateBakedCompoundShape(bodyId, &shapeDef, compound)

		bodyTransform := WorldTransformIdentity
		movers := [2]Capsule{
			{Vec3{-2.0, 0.15, 0.0}, Vec3{-2.0, 0.35, 0.0}, 0.2},
			{Vec3{10.0, 0.65, 0.0}, Vec3{10.0, 0.85, 0.0}, 0.2},
		}
		for i := 0; i < 2; i++ {
			var planes [4]BodyPlaneResult
			count := BodyCollideMover(bodyId, planes[:], PosZero, &movers[i], DefaultQueryFilter(), bodyTransform)
			testEnsure(t, count == 0, "count == 0")
		}

		DestroyWorld(worldId)
		DestroyCompound(compound)
		DestroyMesh(mesh)
	})

	t.Run("MoverMeshBackside", func(t *testing.T) {
		mesh := makeTwoMaterialMesh()
		shape := Mesh{Data: mesh, Scale: Vec3{1.0, 1.0, 1.0}}
		var planes [4]PlaneResult

		above := Capsule{Vec3{-2.0, 0.15, 0.0}, Vec3{-2.0, 0.35, 0.0}, 0.2}
		count := b3CollideMoverAndMesh(planes[:], &shape, &above)
		testEnsure(t, count == 1, "above count == 1")
		testEnsure(t, planes[0].Plane.Normal.Y > 0.99, "normal.Y > 0.99")
		testEnsure(t, planes[0].ChildIndex == 0, "childIndex == 0")
		testEnsure(t, planes[0].TriangleIndex >= 0 && planes[0].TriangleIndex < int(mesh.TriangleCount), "valid triangleIndex")

		below := Capsule{Vec3{-2.0, -0.35, 0.0}, Vec3{-2.0, -0.15, 0.0}, 0.2}
		count = b3CollideMoverAndMesh(planes[:], &shape, &below)
		testEnsure(t, count == 0, "below count == 0")

		DestroyMesh(mesh)
	})

	t.Run("MoverMeshMirroredScale", func(t *testing.T) {
		mesh := makeTwoMaterialMesh()
		shape := Mesh{Data: mesh, Scale: Vec3{-1.0, 1.0, 1.0}}
		var planes [4]PlaneResult

		above := Capsule{Vec3{-2.0, 0.15, 0.0}, Vec3{-2.0, 0.35, 0.0}, 0.2}
		count := b3CollideMoverAndMesh(planes[:], &shape, &above)
		testEnsure(t, count == 1, "above count == 1")
		testEnsure(t, planes[0].Plane.Normal.Y > 0.99, "normal.Y > 0.99")
		testEnsure(t, planes[0].MaterialIndex == 1, "materialIndex == 1")
		testEnsure(t, GetMeshMaterialIndices(mesh)[planes[0].TriangleIndex] == 1, "baked material 1")

		below := Capsule{Vec3{-2.0, -0.35, 0.0}, Vec3{-2.0, -0.15, 0.0}, 0.2}
		count = b3CollideMoverAndMesh(planes[:], &shape, &below)
		testEnsure(t, count == 0, "below count == 0")

		DestroyMesh(mesh)
	})

	t.Run("MoverHeightFieldBackside", func(t *testing.T) {
		materials := []uint8{0, 0, 0, 0}
		hf := moverMakeFlatField(materials, false)
		var planes [4]PlaneResult

		above := Capsule{Vec3{0.3, 0.15, 0.25}, Vec3{0.3, 0.35, 0.25}, 0.2}
		count := b3CollideMoverAndHeightField(planes[:], hf, &above)
		testEnsure(t, count == 1, "above count == 1")
		testEnsure(t, planes[0].Plane.Normal.Y > 0.99, "normal.Y > 0.99")
		testEnsureSmall(t, planes[0].Plane.Offset-0.05, 1e-4, "offset - 0.05")

		below := Capsule{Vec3{0.3, -0.35, 0.25}, Vec3{0.3, -0.15, 0.25}, 0.2}
		count = b3CollideMoverAndHeightField(planes[:], hf, &below)
		testEnsure(t, count == 0, "below count == 0")

		DestroyHeightField(hf)
	})

	t.Run("MoverHeightFieldReport", func(t *testing.T) {
		materials := []uint8{1, 2, 0, 0}
		hf := moverMakeFlatField(materials, false)
		var planes [4]PlaneResult

		first := Capsule{Vec3{0.3, 0.15, 0.25}, Vec3{0.3, 0.35, 0.25}, 0.2}
		count := b3CollideMoverAndHeightField(planes[:], hf, &first)
		testEnsure(t, count == 1, "first count == 1")
		testEnsure(t, planes[0].TriangleIndex == 0, "triangleIndex == 0")
		testEnsure(t, planes[0].ChildIndex == 0, "childIndex == 0")
		testEnsure(t, planes[0].MaterialIndex == 1, "materialIndex == 1")

		second := Capsule{Vec3{1.3, 0.15, 0.3}, Vec3{1.3, 0.35, 0.3}, 0.2}
		count = b3CollideMoverAndHeightField(planes[:], hf, &second)
		testEnsure(t, count == 1, "second count == 1")
		testEnsure(t, planes[0].TriangleIndex == 2, "triangleIndex == 2")
		testEnsure(t, planes[0].MaterialIndex == 2, "materialIndex == 2")

		DestroyHeightField(hf)
	})

	t.Run("MoverHeightFieldClockwise", func(t *testing.T) {
		materials := []uint8{0, 0, 0, 0}
		hf := moverMakeFlatField(materials, true)
		var planes [4]PlaneResult

		below := Capsule{Vec3{0.3, -0.35, 0.25}, Vec3{0.3, -0.15, 0.25}, 0.2}
		count := b3CollideMoverAndHeightField(planes[:], hf, &below)
		testEnsure(t, count == 1, "below count == 1")
		testEnsure(t, planes[0].Plane.Normal.Y < -0.99, "normal.Y < -0.99")
		testEnsureSmall(t, planes[0].Plane.Offset-0.05, 1e-4, "offset - 0.05")
		testEnsure(t, planes[0].TriangleIndex == 0 || planes[0].TriangleIndex == 1, "tri 0 or 1")

		above := Capsule{Vec3{0.3, 0.15, 0.25}, Vec3{0.3, 0.35, 0.25}, 0.2}
		count = b3CollideMoverAndHeightField(planes[:], hf, &above)
		testEnsure(t, count == 0, "above count == 0")

		DestroyHeightField(hf)
	})

	t.Run("MoverWorldMeshMaterialClamp", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = StaticBody
		bodyId := CreateBody(worldId, &bodyDef)

		mesh := makeTwoMaterialMesh()
		testEnsure(t, mesh.MaterialCount == 2, "mesh.MaterialCount == 2")

		shapeDef := DefaultShapeDef()
		shapeId := CreateMeshShape(bodyId, &shapeDef, mesh, Vec3{1.0, 1.0, 1.0})
		shapeMaterialCount := ShapeGetMeshMaterialCount(shapeId)
		testEnsure(t, shapeMaterialCount == 1, "shapeMaterialCount == 1")

		WorldStep(worldId, 1.0/60.0, 1)

		mover := Capsule{Vec3{2.0, 0.15, 0.0}, Vec3{2.0, 0.35, 0.0}, 0.2}
		var capture moverPlaneCapture
		WorldCollideMover(worldId, PosZero, &mover, DefaultQueryFilter(), moverCapturePlaneFcn, &capture)

		testEnsure(t, capture.count == 1, "capture.count == 1")
		testEnsure(t, capture.planes[0].MaterialIndex == shapeMaterialCount-1, "materialIndex clamped")

		DestroyWorld(worldId)
		DestroyMesh(mesh)
	})
}
