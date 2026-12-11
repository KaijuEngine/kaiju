// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "testing"

const (
	lwStackCount = 6
	lwMaxSteps   = 400
)

type lwStackResult struct {
	relativePositions [lwStackCount]Vec3
	sleepStep         int
}

func lwRunStack(baseX float32) lwStackResult {
	base := Pos{baseX, 0.0, 0.0}

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	groundDef := DefaultBodyDef()
	groundDef.Position = base
	groundId := CreateBody(worldId, &groundDef)
	groundBox := MakeBoxHull(10.0, 1.0, 10.0)
	groundShapeDef := DefaultShapeDef()
	CreateHullShape(groundId, &groundShapeDef, &groundBox.Base)

	var bodies [lwStackCount]BodyId
	for i := 0; i < lwStackCount; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = OffsetPos(base, Vec3{0.0, 2.0 + 1.05*float32(i), 0.0})
		bodies[i] = CreateBody(worldId, &bodyDef)

		box := MakeCubeHull(0.5)
		shapeDef := DefaultShapeDef()
		shapeDef.Density = 1.0
		CreateHullShape(bodies[i], &shapeDef, &box.Base)
	}

	result := lwStackResult{sleepStep: -1}
	for step := 0; step < lwMaxSteps; step++ {
		WorldStep(worldId, 1.0/60.0, 4)
		if result.sleepStep < 0 && !BodyIsAwake(bodies[lwStackCount-1]) {
			result.sleepStep = step
		}
	}

	for i := 0; i < lwStackCount; i++ {
		p := BodyGetPosition(bodies[i])
		result.relativePositions[i] = SubPos(p, base)
	}

	DestroyWorld(worldId)
	return result
}

func lwRunBullet(baseX float32) float32 {
	base := Pos{baseX, 0.0, 0.0}

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	wallDef := DefaultBodyDef()
	wallDef.Type = StaticBody
	wallDef.Position = OffsetPos(base, Vec3{5.0, 0.0, 0.0})
	wallId := CreateBody(worldId, &wallDef)
	wallBox := MakeBoxHull(0.05, 5.0, 5.0)
	wallShapeDef := DefaultShapeDef()
	CreateHullShape(wallId, &wallShapeDef, &wallBox.Base)

	bulletDef := DefaultBodyDef()
	bulletDef.Type = DynamicBody
	bulletDef.IsBullet = true
	bulletDef.GravityScale = 0.0
	bulletDef.Position = base
	bulletDef.LinearVelocity = Vec3{200.0, 0.0, 0.0}
	bulletId := CreateBody(worldId, &bulletDef)
	sphere := Sphere{Center: Vec3Zero, Radius: 0.1}
	bulletShapeDef := DefaultShapeDef()
	bulletShapeDef.Density = 1.0
	CreateSphereShape(bulletId, &bulletShapeDef, &sphere)

	for step := 0; step < 30; step++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	relative := SubPos(BodyGetPosition(bulletId), base)
	DestroyWorld(worldId)
	return relative.X
}

type lwQueryResult struct {
	castHit       bool
	castRelX      float32
	overlapHit    bool
	moverFraction float32
	planeCount    int
	rayHit        bool
	rayRelX       float32
	shapeRayHit   bool
	shapeRayRelX  float32
}

type lwCastContext struct {
	base Pos
	hit  bool
	relX float32
}

func lwRunQueries(baseX float32) lwQueryResult {
	base := Pos{baseX, 0.0, 0.0}

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = StaticBody
	bodyDef.Position = base
	bodyId := CreateBody(worldId, &bodyDef)
	box := MakeBoxHull(1.0, 1.0, 1.0)
	shapeDef := DefaultShapeDef()
	shapeId := CreateHullShape(bodyId, &shapeDef, &box.Base)

	WorldStep(worldId, 1.0/60.0, 1)

	var result lwQueryResult

	castPoint := []Vec3{{-5.0, 0.0, 0.0}}
	castProxy := ShapeProxy{Points: castPoint, Radius: 0.25}
	castCtx := lwCastContext{base: base}
	WorldCastShape(worldId, base, &castProxy, Vec3{10.0, 0.0, 0.0}, DefaultQueryFilter(),
		func(_ ShapeId, point Pos, _ Vec3, fraction float32, _ uint64, _ int, _ int, context any) float32 {
			ctx := context.(*lwCastContext)
			ctx.hit = true
			ctx.relX = SubPos(point, ctx.base).X
			return fraction
		}, &castCtx)
	result.castHit = castCtx.hit
	result.castRelX = castCtx.relX

	overlapPoint := []Vec3{{0.0, 0.0, 0.0}}
	overlapProxy := ShapeProxy{Points: overlapPoint, Radius: 0.5}
	overlapHit := false
	WorldOverlapShape(worldId, base, &overlapProxy, DefaultQueryFilter(),
		func(_ ShapeId, context any) bool {
			*(context.(*bool)) = true
			return true
		}, &overlapHit)
	result.overlapHit = overlapHit

	moverCast := Capsule{Center1: Vec3{-5.0, -0.3, 0.0}, Center2: Vec3{-5.0, 0.3, 0.0}, Radius: 0.25}
	result.moverFraction = WorldCastMover(worldId, base, &moverCast, Vec3{10.0, 0.0, 0.0}, DefaultQueryFilter(), nil, nil)

	moverCollide := Capsule{Center1: Vec3{-1.1, -0.3, 0.0}, Center2: Vec3{-1.1, 0.3, 0.0}, Radius: 0.3}
	planeCount := 0
	WorldCollideMover(worldId, base, &moverCollide, DefaultQueryFilter(),
		func(_ ShapeId, planes []PlaneResult, context any) bool {
			*(context.(*int)) += len(planes)
			return true
		}, &planeCount)
	result.planeCount = planeCount

	rayOrigin := OffsetPos(base, Vec3{-5.0, 0.0, 0.0})
	ray := WorldCastRayClosest(worldId, rayOrigin, Vec3{10.0, 0.0, 0.0}, DefaultQueryFilter())
	result.rayHit = ray.Hit
	if ray.Hit {
		result.rayRelX = SubPos(ray.Point, base).X
	}

	shapeRay := ShapeRayCast(shapeId, rayOrigin, Vec3{10.0, 0.0, 0.0})
	result.shapeRayHit = shapeRay.Hit
	if shapeRay.Hit {
		result.shapeRayRelX = SubPos(shapeRay.Point, base).X
	}

	DestroyWorld(worldId)
	return result
}

func TestLargeWorld(t *testing.T) {
	t.Run("LargeWorldStackTest", func(t *testing.T) {
		origin := lwRunStack(0.0)
		testEnsure(t, origin.sleepStep >= 0, "origin.sleepStep >= 0")
	})

	t.Run("LargeWorldBulletTest", func(t *testing.T) {
		originX := lwRunBullet(0.0)
		testEnsure(t, originX < 5.0, "originX < 5.0")
	})

	t.Run("LargeWorldQueryTest", func(t *testing.T) {
		origin := lwRunQueries(0.0)
		testEnsure(t, origin.castHit, "origin.castHit")
		testEnsure(t, origin.overlapHit, "origin.overlapHit")
		testEnsure(t, origin.moverFraction < 1.0, "origin.moverFraction < 1.0")
		testEnsure(t, origin.planeCount > 0, "origin.planeCount > 0")
		testEnsureSmall(t, origin.castRelX+1.0, 0.05, "origin.castRelX + 1.0")
		testEnsure(t, origin.rayHit, "origin.rayHit")
		testEnsureSmall(t, origin.rayRelX+1.0, 0.05, "origin.rayRelX + 1.0")
		testEnsure(t, origin.shapeRayHit, "origin.shapeRayHit")
		testEnsureSmall(t, origin.shapeRayRelX+1.0, 0.05, "origin.shapeRayRelX + 1.0")
	})
}
