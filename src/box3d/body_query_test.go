// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "testing"

func createQueryWorld() (WorldId, BodyId) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	bodyDef := DefaultBodyDef()
	bodyId := CreateBody(worldId, &bodyDef)
	return worldId, bodyId
}

func identityAt(x, y, z float32) WorldTransform {
	return WorldTransform{P: Pos{x, y, z}, Q: QuatIdentity}
}

func castRayHitsSphere(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 1.0}
	shapeDef := DefaultShapeDef()
	CreateSphereShape(bodyId, &shapeDef, &sphere)

	bodyTransform := identityAt(5.0, 0.0, 0.0)
	result := BodyCastRay(bodyId, Pos{0.0, 0.0, 0.0}, Vec3{10.0, 0.0, 0.0}, DefaultQueryFilter(), 1.0, bodyTransform)

	testEnsure(t, result.Hit, "result.Hit")
	testEnsure(t, ShapeIsValid(result.ShapeId), "ShapeIsValid(result.ShapeId)")
	testEnsureSmall(t, result.Fraction-0.4, 1e-5, "result.Fraction - 0.4")
	testEnsureSmall(t, result.Normal.X+1.0, 1e-5, "result.Normal.X + 1.0")
	testEnsureSmall(t, result.Normal.Y, 1e-5, "result.Normal.Y")
	testEnsureSmall(t, result.Normal.Z, 1e-5, "result.Normal.Z")

	point := ToVec3(result.Point)
	testEnsureSmall(t, point.X-4.0, 1e-4, "point.X - 4.0")
	testEnsureSmall(t, point.Y, 1e-4, "point.Y")
	testEnsureSmall(t, point.Z, 1e-4, "point.Z")

	DestroyWorld(worldId)
}

func castRayMiss(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 1.0}
	shapeDef := DefaultShapeDef()
	CreateSphereShape(bodyId, &shapeDef, &sphere)

	bodyTransform := identityAt(5.0, 0.0, 0.0)
	result := BodyCastRay(bodyId, Pos{0.0, 0.0, 0.0}, Vec3{0.0, 10.0, 0.0}, DefaultQueryFilter(), 1.0, bodyTransform)

	testEnsure(t, result.Hit == false, "result.Hit == false")

	DestroyWorld(worldId)
}

func castRayClosestShape(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	shapeDef := DefaultShapeDef()
	nearSphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 1.0}
	farSphere := Sphere{Center: Vec3{4.0, 0.0, 0.0}, Radius: 1.0}
	nearId := CreateSphereShape(bodyId, &shapeDef, &nearSphere)
	CreateSphereShape(bodyId, &shapeDef, &farSphere)

	bodyTransform := identityAt(0.0, 0.0, 0.0)
	result := BodyCastRay(bodyId, Pos{-5.0, 0.0, 0.0}, Vec3{10.0, 0.0, 0.0}, DefaultQueryFilter(), 1.0, bodyTransform)

	testEnsure(t, result.Hit, "result.Hit")
	testEnsure(t, result.ShapeId.Index1 == nearId.Index1, "result.ShapeId.Index1 == nearId.Index1")
	testEnsure(t, result.ShapeId.Generation == nearId.Generation, "result.ShapeId.Generation == nearId.Generation")
	testEnsureSmall(t, result.Fraction-0.4, 1e-5, "result.Fraction - 0.4")

	DestroyWorld(worldId)
}

func castRayRotatedBody(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	sphere := Sphere{Center: Vec3{0.0, 2.0, 0.0}, Radius: 0.5}
	shapeDef := DefaultShapeDef()
	CreateSphereShape(bodyId, &shapeDef, &sphere)

	bodyTransform := WorldTransform{
		P: Pos{0.0, 0.0, 0.0},
		Q: MakeQuatFromAxisAngle(Vec3{0.0, 0.0, 1.0}, 0.5*PI),
	}
	result := BodyCastRay(bodyId, Pos{0.0, 0.0, 0.0}, Vec3{-4.0, 0.0, 0.0}, DefaultQueryFilter(), 1.0, bodyTransform)

	testEnsure(t, result.Hit, "result.Hit")
	testEnsureSmall(t, result.Fraction-0.375, 1e-5, "result.Fraction - 0.375")
	testEnsureSmall(t, result.Normal.X-1.0, 1e-5, "result.Normal.X - 1.0")

	point := ToVec3(result.Point)
	testEnsureSmall(t, point.X+1.5, 1e-4, "point.X + 1.5")

	DestroyWorld(worldId)
}

func castRayFarFromOrigin(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 1.0}
	shapeDef := DefaultShapeDef()
	CreateSphereShape(bodyId, &shapeDef, &sphere)

	origin := Pos{1.0e6, -2.0e6, 5.0e5}
	bodyTransform := WorldTransform{P: OffsetPos(origin, Vec3{5.0, 0.0, 0.0}), Q: QuatIdentity}
	result := BodyCastRay(bodyId, origin, Vec3{10.0, 0.0, 0.0}, DefaultQueryFilter(), 1.0, bodyTransform)

	testEnsure(t, result.Hit, "result.Hit")
	testEnsureSmall(t, result.Fraction-0.4, 1e-5, "result.Fraction - 0.4")
	testEnsureSmall(t, result.Normal.X+1.0, 1e-5, "result.Normal.X + 1.0")
	testEnsureSmall(t, result.Normal.Y, 1e-5, "result.Normal.Y")
	testEnsureSmall(t, result.Normal.Z, 1e-5, "result.Normal.Z")

	DestroyWorld(worldId)
}

func castShapeHitsBox(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(1.0, 1.0, 1.0)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	points := []Vec3{{0.0, 0.0, 0.0}}
	proxy := ShapeProxy{Points: points, Radius: 0.5}
	bodyTransform := identityAt(5.0, 0.0, 0.0)
	result := BodyCastShape(bodyId, Pos{0.0, 0.0, 0.0}, &proxy, Vec3{10.0, 0.0, 0.0}, DefaultQueryFilter(), 1.0, false, bodyTransform)

	testEnsure(t, result.Hit, "result.Hit")
	testEnsure(t, ShapeIsValid(result.ShapeId), "ShapeIsValid(result.ShapeId)")
	testEnsureSmall(t, result.Fraction-0.35, 1e-2, "result.Fraction - 0.35")
	testEnsureSmall(t, result.Normal.X+1.0, 1e-4, "result.Normal.X + 1.0")

	hit := ToVec3(result.Point)
	testEnsureSmall(t, hit.X-4.0, 1e-3, "hit.X - 4.0")

	DestroyWorld(worldId)
}

func castShapeMiss(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(1.0, 1.0, 1.0)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	points := []Vec3{{0.0, 0.0, 0.0}}
	proxy := ShapeProxy{Points: points, Radius: 0.5}
	bodyTransform := identityAt(5.0, 0.0, 0.0)
	result := BodyCastShape(bodyId, Pos{0.0, 0.0, 0.0}, &proxy, Vec3{0.0, 10.0, 0.0}, DefaultQueryFilter(), 1.0, false, bodyTransform)

	testEnsure(t, result.Hit == false, "result.Hit == false")

	DestroyWorld(worldId)
}

func castShapeRotatedBody(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	sphere := Sphere{Center: Vec3{0.0, 2.0, 0.0}, Radius: 1.0}
	shapeDef := DefaultShapeDef()
	CreateSphereShape(bodyId, &shapeDef, &sphere)

	points := []Vec3{{0.0, 0.0, 0.0}}
	proxy := ShapeProxy{Points: points, Radius: 0.5}
	bodyTransform := WorldTransform{
		P: Pos{0.0, 0.0, 0.0},
		Q: MakeQuatFromAxisAngle(Vec3{0.0, 0.0, 1.0}, 0.5*PI),
	}
	result := BodyCastShape(bodyId, Pos{0.0, 0.0, 0.0}, &proxy, Vec3{-4.0, 0.0, 0.0}, DefaultQueryFilter(), 1.0, false, bodyTransform)

	testEnsure(t, result.Hit, "result.Hit")
	testEnsureSmall(t, result.Fraction-0.125, 1e-2, "result.Fraction - 0.125")
	testEnsureSmall(t, result.Normal.X-1.0, 1e-4, "result.Normal.X - 1.0")

	hit := ToVec3(result.Point)
	testEnsureSmall(t, hit.X+1.0, 1e-3, "hit.X + 1.0")

	DestroyWorld(worldId)
}

func castShapeFarFromOrigin(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(1.0, 1.0, 1.0)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	points := []Vec3{{0.0, 0.0, 0.0}}
	proxy := ShapeProxy{Points: points, Radius: 0.5}
	origin := Pos{1.0e6, -2.0e6, 5.0e5}
	bodyTransform := WorldTransform{P: OffsetPos(origin, Vec3{5.0, 0.0, 0.0}), Q: QuatIdentity}
	result := BodyCastShape(bodyId, origin, &proxy, Vec3{10.0, 0.0, 0.0}, DefaultQueryFilter(), 1.0, false, bodyTransform)

	testEnsure(t, result.Hit, "result.Hit")
	testEnsureSmall(t, result.Fraction-0.35, 1e-2, "result.Fraction - 0.35")
	testEnsureSmall(t, result.Normal.X+1.0, 1e-4, "result.Normal.X + 1.0")

	DestroyWorld(worldId)
}

func overlapTrue(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(1.0, 1.0, 1.0)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	points := []Vec3{{0.0, 0.0, 0.0}}
	proxy := ShapeProxy{Points: points, Radius: 0.5}
	bodyTransform := identityAt(5.0, 0.0, 0.0)
	overlaps := BodyOverlapShape(bodyId, Pos{5.0, 0.0, 0.0}, &proxy, DefaultQueryFilter(), bodyTransform)

	testEnsure(t, overlaps, "overlaps")

	DestroyWorld(worldId)
}

func overlapFalse(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(1.0, 1.0, 1.0)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	points := []Vec3{{0.0, 0.0, 0.0}}
	proxy := ShapeProxy{Points: points, Radius: 0.5}
	bodyTransform := identityAt(5.0, 0.0, 0.0)
	overlaps := BodyOverlapShape(bodyId, Pos{20.0, 0.0, 0.0}, &proxy, DefaultQueryFilter(), bodyTransform)

	testEnsure(t, overlaps == false, "overlaps == false")

	DestroyWorld(worldId)
}

func overlapRespectsBodyTransform(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(1.0, 1.0, 1.0)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	points := []Vec3{{0.0, 0.0, 0.0}}
	proxy := ShapeProxy{Points: points, Radius: 0.5}
	origin := Pos{0.0, 0.0, 0.0}

	testEnsure(t, BodyOverlapShape(bodyId, origin, &proxy, DefaultQueryFilter(), identityAt(0.0, 0.0, 0.0)), "overlaps at origin")
	testEnsure(t, BodyOverlapShape(bodyId, origin, &proxy, DefaultQueryFilter(), identityAt(20.0, 0.0, 0.0)) == false, "misses at 20")

	DestroyWorld(worldId)
}

func overlapFilter(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(1.0, 1.0, 1.0)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	points := []Vec3{{0.0, 0.0, 0.0}}
	proxy := ShapeProxy{Points: points, Radius: 0.5}
	bodyTransform := identityAt(0.0, 0.0, 0.0)

	filter := DefaultQueryFilter()
	filter.MaskBits = 0
	overlaps := BodyOverlapShape(bodyId, Pos{0.0, 0.0, 0.0}, &proxy, filter, bodyTransform)

	testEnsure(t, overlaps == false, "overlaps == false")

	DestroyWorld(worldId)
}

func countOverlapCallback(shapeId ShapeId, context any) bool {
	_ = shapeId
	c := context.(*int)
	*c += 1
	return true
}

func overlapCompoundRotatedBody(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	mat := DefaultSurfaceMaterial()
	spheres := []CompoundSphereDef{
		{Sphere: Sphere{Center: Vec3{-3.0, 0.0, 0.0}, Radius: 0.5}, Material: mat},
		{Sphere: Sphere{Center: Vec3{3.0, 0.0, 0.0}, Radius: 0.5}, Material: mat},
	}
	compoundDef := CompoundDef{Spheres: spheres}
	compound := CreateCompound(&compoundDef)
	testEnsure(t, compound != nil, "compound != nil")

	pose := Transform{P: Vec3{10.0, 20.0, 30.0}, Q: MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)}

	bodyDef := DefaultBodyDef()
	bodyDef.Type = StaticBody
	bodyDef.Position = Pos{pose.P.X, pose.P.Y, pose.P.Z}
	bodyDef.Rotation = pose.Q
	bodyId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	CreateBakedCompoundShape(bodyId, &shapeDef, compound)

	filter := DefaultQueryFilter()

	onChild := TransformPoint(pose, Vec3{3.0, 0.0, 0.0})
	hitProxy := ShapeProxy{Points: []Vec3{onChild}, Radius: 0.1}

	hits := 0
	WorldOverlapShape(worldId, PosZero, &hitProxy, filter, countOverlapCallback, &hits)
	testEnsure(t, hits == 1, "hits == 1")

	bodyTransform := WorldTransform{P: bodyDef.Position, Q: bodyDef.Rotation}
	testEnsure(t, BodyOverlapShape(bodyId, PosZero, &hitProxy, filter, bodyTransform), "BodyOverlapShape on child")

	inGap := TransformPoint(pose, Vec3{0.0, 0.0, 0.0})
	gapProxy := ShapeProxy{Points: []Vec3{inGap}, Radius: 0.25}

	hits = 0
	WorldOverlapShape(worldId, PosZero, &gapProxy, filter, countOverlapCallback, &hits)
	testEnsure(t, hits == 0, "hits == 0")
	testEnsure(t, BodyOverlapShape(bodyId, PosZero, &gapProxy, filter, bodyTransform) == false, "BodyOverlapShape in gap == false")

	DestroyWorld(worldId)
	DestroyCompound(compound)
}

func overlapHullProxyEquivalence(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = StaticBody
	bodyDef.Position = Pos{10.0, 0.0, 0.0}
	bodyId := CreateBody(worldId, &bodyDef)
	box := MakeBoxHull(1.0, 1.0, 1.0)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	WorldStep(worldId, 1.0/60.0, 1)

	filter := DefaultQueryFilter()

	{
		offset := Vec3{10.0, 0.0, 0.0}

		baked := MakeTransformedBoxHull(5.0, 5.0, 5.0, Transform{P: offset, Q: QuatIdentity})
		bakedProxy := ShapeProxy{Points: baked.BoxPoints[:baked.Base.VertexCount], Radius: 0.0}
		bakedHits := 0
		WorldOverlapShape(worldId, PosZero, &bakedProxy, filter, countOverlapCallback, &bakedHits)

		origin := OffsetPos(PosZero, offset)
		local := MakeBoxHull(5.0, 5.0, 5.0)
		localProxy := ShapeProxy{Points: local.BoxPoints[:local.Base.VertexCount], Radius: 0.0}
		localHits := 0
		WorldOverlapShape(worldId, origin, &localProxy, filter, countOverlapCallback, &localHits)

		testEnsure(t, bakedHits == 1, "bakedHits == 1")
		testEnsure(t, localHits == bakedHits, "localHits == bakedHits")
	}

	{
		offset := Vec3{100.0, 0.0, 0.0}

		baked := MakeTransformedBoxHull(5.0, 5.0, 5.0, Transform{P: offset, Q: QuatIdentity})
		bakedProxy := ShapeProxy{Points: baked.BoxPoints[:baked.Base.VertexCount], Radius: 0.0}
		bakedHits := 0
		WorldOverlapShape(worldId, PosZero, &bakedProxy, filter, countOverlapCallback, &bakedHits)

		origin := OffsetPos(PosZero, offset)
		local := MakeBoxHull(5.0, 5.0, 5.0)
		localProxy := ShapeProxy{Points: local.BoxPoints[:local.Base.VertexCount], Radius: 0.0}
		localHits := 0
		WorldOverlapShape(worldId, origin, &localProxy, filter, countOverlapCallback, &localHits)

		testEnsure(t, bakedHits == 0, "bakedHits == 0")
		testEnsure(t, localHits == bakedHits, "localHits == bakedHits")
	}

	DestroyWorld(worldId)
}

func overlapHullProxyRotation(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = StaticBody
	bodyDef.Position = Pos{3.0, 0.0, 0.0}
	bodyId := CreateBody(worldId, &bodyDef)
	box := MakeBoxHull(0.5, 0.5, 0.5)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	WorldStep(worldId, 1.0/60.0, 1)

	filter := DefaultQueryFilter()

	aligned := MakeTransformedBoxHull(4.0, 0.3, 0.3, TransformIdentity)
	alignedProxy := ShapeProxy{Points: aligned.BoxPoints[:aligned.Base.VertexCount], Radius: 0.0}
	alignedHits := 0
	WorldOverlapShape(worldId, PosZero, &alignedProxy, filter, countOverlapCallback, &alignedHits)
	testEnsure(t, alignedHits == 1, "alignedHits == 1")

	q := MakeQuatFromAxisAngle(Vec3{0.0, 1.0, 0.0}, 0.5*PI)
	turned := MakeTransformedBoxHull(4.0, 0.3, 0.3, Transform{P: Vec3Zero, Q: q})
	turnedProxy := ShapeProxy{Points: turned.BoxPoints[:turned.Base.VertexCount], Radius: 0.0}
	turnedHits := 0
	WorldOverlapShape(worldId, PosZero, &turnedProxy, filter, countOverlapCallback, &turnedHits)
	testEnsure(t, turnedHits == 0, "turnedHits == 0")

	DestroyWorld(worldId)
}

func moverTouchesBox(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(0.5, 0.5, 0.5)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	mover := Capsule{Center1: Vec3{-0.3, 0.6, 0.0}, Center2: Vec3{0.3, 0.6, 0.0}, Radius: 0.2}
	var planes [4]BodyPlaneResult
	bodyTransform := identityAt(0.0, 0.0, 0.0)
	count := BodyCollideMover(bodyId, planes[:], Pos{0.0, 0.0, 0.0}, &mover, DefaultQueryFilter(), bodyTransform)

	testEnsure(t, count == 1, "count == 1")
	testEnsure(t, ShapeIsValid(planes[0].ShapeId), "ShapeIsValid(planes[0].ShapeId)")
	testEnsure(t, IsNormalized(planes[0].Result.Plane.Normal), "IsNormalized(normal)")
	testEnsure(t, planes[0].Result.Plane.Normal.Y > 0.99, "normal.Y > 0.99")
	testEnsureSmall(t, planes[0].Result.Plane.Offset-0.1, 1e-4, "offset - 0.1")

	DestroyWorld(worldId)
}

func moverSeparated(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(0.5, 0.5, 0.5)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	mover := Capsule{Center1: Vec3{-0.3, 5.0, 0.0}, Center2: Vec3{0.3, 5.0, 0.0}, Radius: 0.2}
	var planes [4]BodyPlaneResult
	bodyTransform := identityAt(0.0, 0.0, 0.0)
	count := BodyCollideMover(bodyId, planes[:], Pos{0.0, 0.0, 0.0}, &mover, DefaultQueryFilter(), bodyTransform)

	testEnsure(t, count == 0, "count == 0")

	DestroyWorld(worldId)
}

func moverRotatedBody(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(0.5, 0.5, 0.5)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	mover := Capsule{Center1: Vec3{-0.3, 0.0, 0.6}, Center2: Vec3{0.3, 0.0, 0.6}, Radius: 0.2}
	var planes [4]BodyPlaneResult
	bodyTransform := WorldTransform{
		P: Pos{0.0, 0.0, 0.0},
		Q: MakeQuatFromAxisAngle(Vec3{1.0, 0.0, 0.0}, 0.5*PI),
	}
	count := BodyCollideMover(bodyId, planes[:], Pos{0.0, 0.0, 0.0}, &mover, DefaultQueryFilter(), bodyTransform)

	testEnsure(t, count == 1, "count == 1")
	testEnsure(t, IsNormalized(planes[0].Result.Plane.Normal), "IsNormalized(normal)")
	testEnsure(t, planes[0].Result.Plane.Normal.Z > 0.99, "normal.Z > 0.99")
	testEnsureSmall(t, planes[0].Result.Plane.Offset-0.1, 1e-4, "offset - 0.1")

	DestroyWorld(worldId)
}

func moverCapacity(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	shapeDef := DefaultShapeDef()
	left := Sphere{Center: Vec3{-0.4, 0.6, 0.0}, Radius: 0.5}
	right := Sphere{Center: Vec3{0.4, 0.6, 0.0}, Radius: 0.5}
	CreateSphereShape(bodyId, &shapeDef, &left)
	CreateSphereShape(bodyId, &shapeDef, &right)

	mover := Capsule{Center1: Vec3{-1.0, 0.0, 0.0}, Center2: Vec3{1.0, 0.0, 0.0}, Radius: 0.2}
	var planes [4]BodyPlaneResult
	bodyTransform := identityAt(0.0, 0.0, 0.0)

	capped := BodyCollideMover(bodyId, planes[:1], Pos{0.0, 0.0, 0.0}, &mover, DefaultQueryFilter(), bodyTransform)
	testEnsure(t, capped == 1, "capped == 1")

	full := BodyCollideMover(bodyId, planes[:], Pos{0.0, 0.0, 0.0}, &mover, DefaultQueryFilter(), bodyTransform)
	testEnsure(t, full == 2, "full == 2")

	DestroyWorld(worldId)
}

func makeStandingMover() Capsule {
	return Capsule{Center1: Vec3{0.0, 0.0, 0.0}, Center2: Vec3{0.0, 1.0, 0.0}, Radius: 0.25}
}

func moverTOIHitsBox(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(0.5, 0.5, 0.5)
	shapeDef := DefaultShapeDef()
	shapeId := CreateHullShape(bodyId, &shapeDef, &box.Base)

	mover := makeStandingMover()
	bodyTransform := identityAt(5.0, 0.0, 0.0)
	result := BodyTimeOfImpactMover(bodyId, PosZero, &mover, Vec3{10.0, 0.0, 0.0}, DefaultQueryFilter(), bodyTransform, bodyTransform)

	testEnsureSmall(t, result.Fraction-0.425, 1e-2, "result.Fraction - 0.425")
	testEnsure(t, IsNormalized(result.Normal), "IsNormalized(result.Normal)")
	testEnsureSmall(t, result.Normal.X+1.0, 1e-3, "result.Normal.X + 1.0")

	testEnsure(t, ShapeIsValid(result.ShapeId), "ShapeIsValid(result.ShapeId)")
	testEnsure(t, result.ShapeId.Index1 == shapeId.Index1, "result.ShapeId.Index1 == shapeId.Index1")
	testEnsure(t, result.ShapeId.Generation == shapeId.Generation, "result.ShapeId.Generation == shapeId.Generation")

	DestroyWorld(worldId)
}

func moverTOISeparated(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(0.5, 0.5, 0.5)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	mover := makeStandingMover()
	bodyTransform := identityAt(5.0, 0.0, 0.0)
	result := BodyTimeOfImpactMover(bodyId, PosZero, &mover, Vec3{0.0, 10.0, 0.0}, DefaultQueryFilter(), bodyTransform, bodyTransform)

	testEnsureSmall(t, result.Fraction-1.0, 1e-6, "result.Fraction - 1.0")
	testEnsure(t, ShapeIsValid(result.ShapeId) == false, "ShapeIsValid(result.ShapeId) == false")

	DestroyWorld(worldId)
}

func moverTOIOverlapped(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(0.5, 0.5, 0.5)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	mover := makeStandingMover()
	bodyTransform := identityAt(0.0, 0.0, 0.0)
	result := BodyTimeOfImpactMover(bodyId, PosZero, &mover, Vec3{10.0, 0.0, 0.0}, DefaultQueryFilter(), bodyTransform, bodyTransform)

	testEnsureSmall(t, result.Fraction-1.0, 1e-6, "result.Fraction - 1.0")
	testEnsure(t, result.ShapeId.IsNull(), "result.ShapeId.IsNull()")

	DestroyWorld(worldId)
}

func moverTOIClosestShape(t *testing.T) {
	worldId, nearFirstId := createQueryWorld()

	bodyDef := DefaultBodyDef()
	nearLastId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	nearSphere := Sphere{Center: Vec3{5.0, 0.0, 0.0}, Radius: 0.5}
	farSphere := Sphere{Center: Vec3{9.0, 0.0, 0.0}, Radius: 0.5}

	nearFirstHit := CreateSphereShape(nearFirstId, &shapeDef, &nearSphere)
	CreateSphereShape(nearFirstId, &shapeDef, &farSphere)

	CreateSphereShape(nearLastId, &shapeDef, &farSphere)
	nearLastHit := CreateSphereShape(nearLastId, &shapeDef, &nearSphere)

	mover := makeStandingMover()
	bodyTransform := identityAt(0.0, 0.0, 0.0)
	translation := Vec3{10.0, 0.0, 0.0}

	nearFirst := BodyTimeOfImpactMover(nearFirstId, PosZero, &mover, translation, DefaultQueryFilter(), bodyTransform, bodyTransform)
	nearLast := BodyTimeOfImpactMover(nearLastId, PosZero, &mover, translation, DefaultQueryFilter(), bodyTransform, bodyTransform)

	testEnsureSmall(t, nearFirst.Fraction-0.425, 1e-2, "nearFirst.Fraction - 0.425")
	testEnsure(t, nearFirst.ShapeId.Index1 == nearFirstHit.Index1, "nearFirst.ShapeId.Index1")

	testEnsureSmall(t, nearLast.Fraction-nearFirst.Fraction, 1e-4, "nearLast.Fraction - nearFirst.Fraction")
	testEnsure(t, nearLast.ShapeId.Index1 == nearLastHit.Index1, "nearLast.ShapeId.Index1")

	DestroyWorld(worldId)
}

func moverTOIKeepsHitAfterMiss(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	shapeDef := DefaultShapeDef()
	offPath := Sphere{Center: Vec3{5.0, 0.0, 20.0}, Radius: 0.5}
	onPath := Sphere{Center: Vec3{5.0, 0.0, 0.0}, Radius: 0.5}
	CreateSphereShape(bodyId, &shapeDef, &offPath)
	onPathId := CreateSphereShape(bodyId, &shapeDef, &onPath)

	mover := makeStandingMover()
	bodyTransform := identityAt(0.0, 0.0, 0.0)
	result := BodyTimeOfImpactMover(bodyId, PosZero, &mover, Vec3{10.0, 0.0, 0.0}, DefaultQueryFilter(), bodyTransform, bodyTransform)

	testEnsureSmall(t, result.Fraction-0.425, 1e-2, "result.Fraction - 0.425")
	testEnsure(t, result.ShapeId.Index1 == onPathId.Index1, "result.ShapeId.Index1 == onPathId.Index1")

	DestroyWorld(worldId)
}

func moverTOIMoverOffset(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(0.5, 0.5, 0.5)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	translation := Vec3{10.0, 0.0, 0.0}
	filter := DefaultQueryFilter()

	atOrigin := makeStandingMover()
	transformA := identityAt(5.0, 0.0, 0.0)
	resultA := BodyTimeOfImpactMover(bodyId, PosZero, &atOrigin, translation, filter, transformA, transformA)

	offset := Capsule{Center1: Vec3{2.0, 0.0, 0.0}, Center2: Vec3{2.0, 1.0, 0.0}, Radius: 0.25}
	transformB := identityAt(7.0, 0.0, 0.0)
	resultB := BodyTimeOfImpactMover(bodyId, PosZero, &offset, translation, filter, transformB, transformB)

	testEnsureSmall(t, resultB.Fraction-resultA.Fraction, 1e-4, "resultB.Fraction - resultA.Fraction")
	testEnsureSmall(t, resultB.Point.X-resultA.Point.X-2.0, 1e-3, "resultB.Point.X - resultA.Point.X - 2.0")

	DestroyWorld(worldId)
}

func moverTOIRotatingBody(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	bar := MakeBoxHull(2.0, 0.25, 0.25)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &bar.Base)

	origin := Pos{0.0, 0.0, 2.1}
	mover := makeStandingMover()
	transform1 := identityAt(0.0, 0.0, 0.0)
	transform2 := WorldTransform{
		P: Pos{0.0, 0.0, 0.0},
		Q: MakeQuatFromAxisAngle(Vec3{0.0, 1.0, 0.0}, 0.5*PI),
	}

	spinning := BodyTimeOfImpactMover(bodyId, origin, &mover, Vec3Zero, DefaultQueryFilter(), transform1, transform2)
	testEnsure(t, 0.0 < spinning.Fraction && spinning.Fraction < 1.0, "0 < spinning.Fraction < 1")

	still := BodyTimeOfImpactMover(bodyId, origin, &mover, Vec3Zero, DefaultQueryFilter(), transform1, transform1)
	testEnsureSmall(t, still.Fraction-1.0, 1e-6, "still.Fraction - 1.0")
	testEnsure(t, still.ShapeId.IsNull(), "still.ShapeId.IsNull()")

	DestroyWorld(worldId)
}

func moverTOIFarFromOrigin(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(0.5, 0.5, 0.5)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	origin := Pos{1.0e6, -2.0e6, 5.0e5}
	mover := makeStandingMover()
	bodyTransform := WorldTransform{P: OffsetPos(origin, Vec3{5.0, 0.0, 0.0}), Q: QuatIdentity}
	result := BodyTimeOfImpactMover(bodyId, origin, &mover, Vec3{10.0, 0.0, 0.0}, DefaultQueryFilter(), bodyTransform, bodyTransform)

	testEnsureSmall(t, result.Fraction-0.425, 1e-2, "result.Fraction - 0.425")
	testEnsureSmall(t, result.Normal.X+1.0, 1e-3, "result.Normal.X + 1.0")
	testEnsureSmall(t, (result.Point.X-origin.X)-4.4, 0.5, "result.Point.X - origin.X - 4.4")

	DestroyWorld(worldId)
}

func moverTOIFilter(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	box := MakeBoxHull(0.5, 0.5, 0.5)
	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	mover := makeStandingMover()
	filter := DefaultQueryFilter()
	filter.MaskBits = 0
	bodyTransform := identityAt(5.0, 0.0, 0.0)
	result := BodyTimeOfImpactMover(bodyId, PosZero, &mover, Vec3{10.0, 0.0, 0.0}, filter, bodyTransform, bodyTransform)

	testEnsureSmall(t, result.Fraction-1.0, 1e-6, "result.Fraction - 1.0")

	DestroyWorld(worldId)
}

func moverTOIOverlapSkipsShape(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	shapeDef := DefaultShapeDef()

	buried := MakeBoxHull(0.5, 0.5, 0.5)
	CreateHullShape(bodyId, &shapeDef, &buried.Base)

	onPath := MakeOffsetBoxHull(0.5, 0.5, 0.5, Vec3{5.0, 0.0, 0.0})
	onPathId := CreateHullShape(bodyId, &shapeDef, &onPath.Base)

	mover := makeStandingMover()
	bodyTransform := identityAt(0.0, 0.0, 0.0)
	result := BodyTimeOfImpactMover(bodyId, PosZero, &mover, Vec3{10.0, 0.0, 0.0}, DefaultQueryFilter(), bodyTransform, bodyTransform)

	testEnsureSmall(t, result.Fraction-0.425, 1e-2, "result.Fraction - 0.425")
	testEnsure(t, result.ShapeId.Index1 == onPathId.Index1, "result.ShapeId.Index1 == onPathId.Index1")
	testEnsureSmall(t, result.Normal.X+1.0, 1e-3, "result.Normal.X + 1.0")

	DestroyWorld(worldId)
}

func bqRandomFloat(seed *uint32, lower, upper float32) float32 {
	x := *seed
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	*seed = x
	unit := float32(x>>8) / 16777216.0
	return lower + (upper-lower)*unit
}

func bqRandomVector(seed *uint32, lower, upper float32) Vec3 {
	return Vec3{
		X: bqRandomFloat(seed, lower, upper),
		Y: bqRandomFloat(seed, lower, upper),
		Z: bqRandomFloat(seed, lower, upper),
	}
}

func bqRandomDirection(seed *uint32) Vec3 {
	for {
		v := bqRandomVector(seed, -1.0, 1.0)
		length := Length(v)
		if 0.1 < length && length < 1.0 {
			return MulSV(1.0/length, v)
		}
	}
}

func moverTOIMatchesSweep(t *testing.T) {
	worldId, bodyId := createQueryWorld()

	bar := MakeBoxHull(2.0, 0.25, 0.25)
	shapeDef := DefaultShapeDef()
	shapeId := CreateHullShape(bodyId, &shapeDef, &bar.Base)

	seed := uint32(0x9E3779B9)
	hitCount := 0
	for i := 0; i < 2000; i++ {
		var mover Capsule
		mover.Center1 = bqRandomVector(&seed, -0.2, 0.2)
		mover.Center2 = MulAdd(mover.Center1, bqRandomFloat(&seed, 0.05, 1.5), bqRandomDirection(&seed))
		mover.Radius = bqRandomFloat(&seed, 0.05, 0.5)
		capsulePoints := []Vec3{mover.Center1, mover.Center2}

		o := bqRandomVector(&seed, -3.5, 3.5)
		origin := Pos{o.X, o.Y, o.Z}
		translation := MulSV(bqRandomFloat(&seed, 0.0, 3.0), bqRandomDirection(&seed))

		transform1 := WorldTransform{
			P: PosZero,
			Q: MakeQuatFromAxisAngle(bqRandomDirection(&seed), bqRandomFloat(&seed, 0.0, PI)),
		}
		spin := MakeQuatFromAxisAngle(bqRandomDirection(&seed), bqRandomFloat(&seed, 0.001, PI))
		shift := bqRandomVector(&seed, -1.0, 1.0)
		transform2 := WorldTransform{
			P: Pos{shift.X, shift.Y, shift.Z},
			Q: MulQuat(spin, transform1.Q),
		}

		result := BodyTimeOfImpactMover(bodyId, origin, &mover, translation, DefaultQueryFilter(), transform1, transform2)

		xf1 := ToRelativeTransform(transform1, origin)
		xf2 := ToRelativeTransform(transform2, origin)

		var input TOIInput
		input.ProxyA = ShapeProxy{Points: GetHullPoints(&bar.Base)[:bar.Base.VertexCount], Radius: 0.0}
		input.ProxyB = ShapeProxy{Points: capsulePoints, Radius: mover.Radius}
		input.SweepA.C1 = xf1.P
		input.SweepA.C2 = xf2.P
		input.SweepA.Q1 = transform1.Q
		input.SweepA.Q2 = transform2.Q
		input.SweepA.LocalCenter = Vec3Zero
		input.SweepB.C1 = Vec3Zero
		input.SweepB.C2 = translation
		input.SweepB.Q1 = QuatIdentity
		input.SweepB.Q2 = QuatIdentity
		input.SweepB.LocalCenter = Vec3Zero
		input.MaxFraction = 1.0

		raw := TimeOfImpact(&input)

		if 0.0 < raw.Fraction && raw.Fraction < 1.0 {
			testEnsureSmall(t, result.Fraction-raw.Fraction, 1e-6, "result.Fraction - raw.Fraction")
			testEnsure(t, result.ShapeId.Index1 == shapeId.Index1, "result.ShapeId.Index1 == shapeId.Index1")
			testEnsure(t, IsNormalized(result.Normal), "IsNormalized(result.Normal)")
			testEnsureSmall(t, Distance(SubPos(result.Point, origin), raw.Point), 1e-4, "point distance")
			hitCount++
		} else {
			testEnsureSmall(t, result.Fraction-1.0, 1e-6, "result.Fraction - 1.0")
			testEnsure(t, result.ShapeId.IsNull(), "result.ShapeId.IsNull()")
		}
	}

	testEnsure(t, hitCount > 0, "hitCount > 0")

	DestroyWorld(worldId)
}

func TestBodyQuery(t *testing.T) {
	t.Run("CastRayHitsSphere", castRayHitsSphere)
	t.Run("CastRayMiss", castRayMiss)
	t.Run("CastRayClosestShape", castRayClosestShape)
	t.Run("CastRayRotatedBody", castRayRotatedBody)
	t.Run("CastRayFarFromOrigin", castRayFarFromOrigin)

	t.Run("CastShapeHitsBox", castShapeHitsBox)
	t.Run("CastShapeMiss", castShapeMiss)
	t.Run("CastShapeRotatedBody", castShapeRotatedBody)
	t.Run("CastShapeFarFromOrigin", castShapeFarFromOrigin)

	t.Run("OverlapTrue", overlapTrue)
	t.Run("OverlapFalse", overlapFalse)
	t.Run("OverlapRespectsBodyTransform", overlapRespectsBodyTransform)
	t.Run("OverlapFilter", overlapFilter)
	t.Run("OverlapHullProxyEquivalence", overlapHullProxyEquivalence)
	t.Run("OverlapHullProxyRotation", overlapHullProxyRotation)
	t.Run("OverlapCompoundRotatedBody", overlapCompoundRotatedBody)

	t.Run("MoverTouchesBox", moverTouchesBox)
	t.Run("MoverSeparated", moverSeparated)
	t.Run("MoverRotatedBody", moverRotatedBody)
	t.Run("MoverCapacity", moverCapacity)
	t.Run("MoverTOIHitsBox", moverTOIHitsBox)
	t.Run("MoverTOISeparated", moverTOISeparated)
	t.Run("MoverTOIOverlapped", moverTOIOverlapped)
	t.Run("MoverTOIClosestShape", moverTOIClosestShape)
	t.Run("MoverTOIKeepsHitAfterMiss", moverTOIKeepsHitAfterMiss)
	t.Run("MoverTOIMoverOffset", moverTOIMoverOffset)
	t.Run("MoverTOIRotatingBody", moverTOIRotatingBody)
	t.Run("MoverTOIFarFromOrigin", moverTOIFarFromOrigin)
	t.Run("MoverTOIFilter", moverTOIFilter)
	t.Run("MoverTOIOverlapSkipsShape", moverTOIOverlapSkipsShape)
	t.Run("MoverTOIMatchesSweep", moverTOIMatchesSweep)
}
