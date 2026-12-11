package box3d

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

type wtOverflowColorPileData struct {
	hubId         BodyId
	groundShapeId ShapeId
	neighborCount int
}

func wtCreateOverflowColorPile(worldId WorldId) wtOverflowColorPileData {
	const ringCount = 5
	const perRing = 5

	var data wtOverflowColorPileData
	data.neighborCount = ringCount * perRing

	{
		bodyDef := DefaultBodyDef()
		bodyDef.Position = Pos{0.0, -1.0, 0.0}
		groundId := CreateBody(worldId, &bodyDef)

		box := MakeBoxHull(20.0, 1.0, 20.0)
		shapeDef := DefaultShapeDef()
		data.groundShapeId = CreateHullShape(groundId, &shapeDef, &box.Base)
	}

	const hubHalfX, hubHalfY, hubHalfZ float32 = 0.5, 2.5, 0.5
	{
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, hubHalfY, 0.0}
		data.hubId = CreateBody(worldId, &bodyDef)

		box := MakeBoxHull(hubHalfX, hubHalfY, hubHalfZ)
		shapeDef := DefaultShapeDef()
		shapeDef.Density = 50.0
		CreateHullShape(data.hubId, &shapeDef, &box.Base)
	}

	const neighborHalf float32 = 0.2
	ringRadius := hubHalfX + neighborHalf - 0.03
	neighborBox := MakeBoxHull(neighborHalf, neighborHalf, neighborHalf)
	neighborShape := DefaultShapeDef()

	const ringSpacing float32 = 0.5
	baseY := neighborHalf + 0.05

	for ring := 0; ring < ringCount; ring++ {
		y := baseY + ringSpacing*float32(ring)
		var thetaOffset float32
		if (ring & 1) != 0 {
			thetaOffset = PI / float32(perRing)
		}

		for slot := 0; slot < perRing; slot++ {
			theta := thetaOffset + (2.0*PI*float32(slot))/float32(perRing)
			bodyDef := DefaultBodyDef()
			bodyDef.Type = DynamicBody
			bodyDef.Position = Pos{
				X: float32(ringRadius * float32(math.Cos(float64(theta)))),
				Y: float32(y),
				Z: float32(ringRadius * float32(math.Sin(float64(theta)))),
			}
			bodyId := CreateBody(worldId, &bodyDef)
			CreateHullShape(bodyId, &neighborShape, &neighborBox.Base)
		}
	}

	return data
}

type wtJunkyardData struct {
	pusherId BodyId
	degrees  float32
	radius   float32
}

func wtCreateJunkyard(worldId WorldId) wtJunkyardData {
	var jd wtJunkyardData

	bodyDef := DefaultBodyDef()
	bodyDef.Position.Y = -1.0
	groundId := CreateBody(worldId, &bodyDef)

	{
		shapeDef := DefaultShapeDef()
		box := MakeBoxHull(120.0, 1.0, 120.0)
		CreateHullShape(groundId, &shapeDef, &box.Base)

		b1 := MakeOffsetBoxHull(1.0, 8.0, 50.0, Vec3{-50.0, 8.0, 0.0})
		CreateHullShape(groundId, &shapeDef, &b1.Base)

		b2 := MakeOffsetBoxHull(1.0, 8.0, 50.0, Vec3{50.0, 8.0, 0.0})
		CreateHullShape(groundId, &shapeDef, &b2.Base)

		b3 := MakeOffsetBoxHull(50.0, 8.0, 1.0, Vec3{0.0, 8.0, -50.0})
		CreateHullShape(groundId, &shapeDef, &b3.Base)

		b4 := MakeOffsetBoxHull(50.0, 8.0, 1.0, Vec3{0.0, 8.0, 50.0})
		CreateHullShape(groundId, &shapeDef, &b4.Base)
	}

	{
		rockHull := CreateRock(1.5)
		count := 2
		const height float32 = 24.0
		bd := DefaultBodyDef()
		bd.Type = DynamicBody
		sd := DefaultShapeDef()
		for y := 0; y < count; y++ {
			for x := 0; x <= 20; x++ {
				for z := 0; z <= 20; z++ {
					bd.Position.X = float32(-40.0 + 4.0*float32(x))
					bd.Position.Y = float32(4.0*float32(y) + height + 1.0)
					bd.Position.Z = float32(-40.0 + 4.0*float32(z))
					bodyId := CreateBody(worldId, &bd)
					CreateHullShape(bodyId, &sd, rockHull)
				}
			}
		}
		DestroyHull(rockHull)
	}

	jd.radius = 35.0
	hull := CreateCylinder(24.0, 4.0, 0.0, 16)
	bd := DefaultBodyDef()
	bd.Type = KinematicBody
	bd.Position = Pos{float32(jd.radius), 0.0, 0.0}
	jd.pusherId = CreateBody(worldId, &bd)
	jd.degrees = 0.0
	sd := DefaultShapeDef()
	CreateHullShape(jd.pusherId, &sd, hull)
	DestroyHull(hull)

	return jd
}

func wtStepJunkyard(jd *wtJunkyardData, worldId WorldId) {
	const timeStep float32 = 1.0 / 60.0
	const omega float32 = -6.0
	jd.degrees += omega * timeStep
	cs := ComputeCosSin(jd.degrees * PI / 180.0)
	r := jd.radius
	target := WorldTransform{
		P: Pos{float32(r * cs.Cosine), 0.0, float32(r * cs.Sine)},
		Q: QuatIdentity,
	}
	BodySetTargetTransform(jd.pusherId, target, timeStep, false)
	WorldStep(worldId, timeStep, 4)
}

func wtCountMovedNodes(tree *DynamicTree) int {
	count := 0
	for i := 0; i < int(tree.NodeEnd); i++ {
		node := &tree.Nodes[i]
		if !b3IsEmptyNode(node) && b3IsNodeMoved(node) {
			count++
		}
	}
	return count
}

type wtExplosionResult struct {
	linearVelocity  Vec3
	angularVelocity Vec3
}

func wtRunExplosion(base Pos) wtExplosionResult {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3Zero
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = base
	bodyId := CreateBody(worldId, &bodyDef)

	sphere := Sphere{Center: Vec3Zero, Radius: 1.0}
	shapeDef := DefaultShapeDef()
	CreateSphereShape(bodyId, &shapeDef, &sphere)

	explosionDef := DefaultExplosionDef()
	explosionDef.Position = OffsetPos(base, Vec3{3.0, 0.0, 0.0})
	explosionDef.Radius = 5.0
	explosionDef.Falloff = 0.0
	explosionDef.ImpulsePerArea = 10.0
	WorldExplode(worldId, &explosionDef)

	res := wtExplosionResult{
		linearVelocity:  BodyGetLinearVelocity(bodyId),
		angularVelocity: BodyGetAngularVelocity(bodyId),
	}
	DestroyWorld(worldId)
	return res
}

func wtRunRecycledApproach(capsuleTarget bool) float32 {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3Zero
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = StaticBody
	targetId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	const targetRadius float32 = 0.5
	if capsuleTarget {
		capsule := Capsule{Center1: Vec3{-1.0, 0.0, 0.0}, Center2: Vec3{1.0, 0.0, 0.0}, Radius: targetRadius}
		CreateCapsuleShape(targetId, &shapeDef, &capsule)
	} else {
		sphere := Sphere{Center: Vec3Zero, Radius: targetRadius}
		CreateSphereShape(targetId, &shapeDef, &sphere)
	}

	const radius float32 = 0.25
	totalRadius := targetRadius + radius
	const timeStep float32 = 1.0 / 60.0
	speed := 0.5 * SpeculativeDistance() / timeStep

	bodyDef = DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{0.0, float32(totalRadius + 0.25*SpeculativeDistance()), 0.0}
	bodyDef.LinearVelocity = Vec3{0.0, -speed, 0.0}
	bodyId := CreateBody(worldId, &bodyDef)

	sphere := Sphere{Center: Vec3Zero, Radius: radius}
	CreateSphereShape(bodyId, &shapeDef, &sphere)

	minSeparation := float32(math.MaxFloat32)
	for i := 0; i < 20; i++ {
		WorldStep(worldId, timeStep, 4)
		p := BodyGetPosition(bodyId)
		minSeparation = MinFloat(minSeparation, float32(p.Y)-totalRadius)
	}

	DestroyWorld(worldId)
	return minSeparation
}

func wtCountRecycledResting(enableSpeculative bool) int {
	worldDef := DefaultWorldDef()
	worldDef.EnableSleep = false
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = StaticBody
	bodyDef.Position = Pos{0.0, -0.5, 0.0}
	groundId := CreateBody(worldId, &bodyDef)
	groundBox := MakeBoxHull(10.0, 0.5, 10.0)
	shapeDef := DefaultShapeDef()
	CreateHullShape(groundId, &shapeDef, &groundBox.Base)

	bodyDef = DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{0.0, 0.5, 0.0}
	bodyId := CreateBody(worldId, &bodyDef)

	shapeDef.EnableSpeculativeContact = enableSpeculative
	box := MakeBoxHull(0.5, 0.5, 0.5)
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	recycledCount := 0
	for i := 0; i < 60; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
		recycledCount += WorldGetCounters(worldId).RecycledContactCount
	}

	DestroyWorld(worldId)
	return recycledCount
}

func wtCreateLocatorWorld(workerCount int) WorldId {
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = uint32(workerCount)
	return CreateWorld(&worldDef)
}

func wtCreateLocatorBody(worldId WorldId, bodyType BodyType, position Pos, hx, hy, hz float32) BodyId {
	bodyDef := DefaultBodyDef()
	bodyDef.Type = bodyType
	bodyDef.Position = position
	bodyId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	box := MakeBoxHull(hx, hy, hz)
	CreateHullShape(bodyId, &shapeDef, &box.Base)
	return bodyId
}

func wtStepLocatorWorld(worldId WorldId, stepCount int) {
	for i := 0; i < stepCount; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}
}

func wtStepUntilAsleep(worldId WorldId, bodyId BodyId, maxSteps int) int {
	for i := 0; i < maxSteps; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
		if !BodyIsAwake(bodyId) {
			return i + 1
		}
	}
	return maxSteps
}

func wtLocatorSleepWakeScene(workerCount int, failed *int) uint64 {
	worldId := wtCreateLocatorWorld(workerCount)
	wtCreateLocatorBody(worldId, StaticBody, Pos{0.0, -1.0, 0.0}, 5.0, 1.0, 5.0)

	var stackId [3]BodyId
	for i := 0; i < 3; i++ {
		stackId[i] = wtCreateLocatorBody(worldId, DynamicBody, Pos{0.0, float32(0.5 + float32(i)), 0.0}, 0.5, 0.5, 0.5)
	}

	plateId := wtCreateLocatorBody(worldId, KinematicBody, Pos{1.04, 2.5, 0.0}, 0.5, 0.5, 0.5)
	BodyEnableSleep(plateId, false)

	steps := wtStepUntilAsleep(worldId, stackId[0], 300)
	if steps == 300 || BodyIsAwake(stackId[2]) {
		*failed = 1
	}

	BodySetAwake(stackId[0], true)
	wtStepLocatorWorld(worldId, 5)
	if !BodyIsAwake(stackId[2]) {
		*failed = 1
	}

	steps = wtStepUntilAsleep(worldId, stackId[0], 300)
	if steps == 300 {
		*failed = 1
	}

	wtCreateLocatorBody(worldId, DynamicBody, Pos{0.0, 8.0, 0.0}, 0.5, 0.5, 0.5)

	woke := false
	for i := 0; i < 180; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
		woke = woke || BodyIsAwake(stackId[0])
	}
	if !woke {
		*failed = 1
	}

	hash := b3HashWorldState(b3GetWorldFromId(worldId))
	DestroyWorld(worldId)
	return hash
}

func wtLocatorAwakeNeighborScene(workerCount int, failed *int) uint64 {
	worldId := wtCreateLocatorWorld(workerCount)
	wtCreateLocatorBody(worldId, StaticBody, Pos{0.0, -1.0, 0.0}, 30.0, 1.0, 5.0)

	var sleeperId [2]BodyId
	for i := 0; i < 2; i++ {
		sleeperId[i] = wtCreateLocatorBody(worldId, DynamicBody, Pos{-10.0, float32(0.5 + float32(i)), 0.0}, 0.5, 0.5, 0.5)
	}

	spareId := wtCreateLocatorBody(worldId, DynamicBody, Pos{20.0, 0.5, 0.0}, 0.5, 0.5, 0.5)
	BodyEnableSleep(spareId, false)

	var awakeId [3]BodyId
	for i := 0; i < 3; i++ {
		awakeId[i] = wtCreateLocatorBody(worldId, DynamicBody, Pos{10.0, float32(0.5 + float32(i)), 0.0}, 0.5, 0.5, 0.5)
		BodyEnableSleep(awakeId[i], false)
	}

	steps := wtStepUntilAsleep(worldId, sleeperId[0], 300)
	if steps == 300 || !BodyIsAwake(awakeId[0]) {
		*failed = 1
	}

	wtStepLocatorWorld(worldId, 10)
	BodyDisable(spareId)
	wtStepLocatorWorld(worldId, 10)
	BodyEnable(spareId)
	wtStepLocatorWorld(worldId, 10)

	hash := b3HashWorldState(b3GetWorldFromId(worldId))
	DestroyWorld(worldId)
	return hash
}

func wtLocatorDestroyScene(workerCount int, _ *int) uint64 {
	worldId := wtCreateLocatorWorld(workerCount)
	wtCreateLocatorBody(worldId, StaticBody, Pos{0.0, -1.0, 0.0}, 5.0, 1.0, 5.0)

	var stackId [4]BodyId
	for i := 0; i < 4; i++ {
		stackId[i] = wtCreateLocatorBody(worldId, DynamicBody, Pos{0.0, float32(0.5 + float32(i)), 0.0}, 0.5, 0.5, 0.5)
	}

	wtStepLocatorWorld(worldId, 30)
	DestroyBody(stackId[0])
	wtStepLocatorWorld(worldId, 30)

	var staticId [3]BodyId
	for i := 0; i < 3; i++ {
		x := 10.0 + 4.0*float32(i)
		staticId[i] = wtCreateLocatorBody(worldId, StaticBody, Pos{float32(x), -1.0, 0.0}, 1.0, 1.0, 1.0)
		wtCreateLocatorBody(worldId, DynamicBody, Pos{float32(x), 0.5, 0.0}, 0.5, 0.5, 0.5)
	}

	wtStepLocatorWorld(worldId, 30)
	DestroyBody(staticId[0])
	wtStepLocatorWorld(worldId, 30)

	hash := b3HashWorldState(b3GetWorldFromId(worldId))
	DestroyWorld(worldId)
	return hash
}

func wtLocatorKinematicScene(workerCount int, failed *int) uint64 {
	worldId := wtCreateLocatorWorld(workerCount)
	wtCreateLocatorBody(worldId, StaticBody, Pos{0.0, -1.0, 0.0}, 5.0, 1.0, 5.0)

	boxId := wtCreateLocatorBody(worldId, DynamicBody, Pos{0.0, 0.5, 0.0}, 0.5, 0.5, 0.5)
	plateId := wtCreateLocatorBody(worldId, KinematicBody, Pos{0.0, 1.52, 0.0}, 1.0, 0.5, 1.0)

	steps := wtStepUntilAsleep(worldId, boxId, 300)
	if steps == 300 {
		*failed = 1
	}

	BodySetLinearVelocity(plateId, Vec3{0.0, -1.0, 0.0})
	wtStepLocatorWorld(worldId, 60)
	if !BodyIsAwake(boxId) {
		*failed = 1
	}

	hash := b3HashWorldState(b3GetWorldFromId(worldId))
	DestroyWorld(worldId)
	return hash
}

func wtLocatorTransferScene(workerCount int, failed *int) uint64 {
	worldId := wtCreateLocatorWorld(workerCount)
	wtCreateLocatorBody(worldId, StaticBody, Pos{0.0, -1.0, 0.0}, 20.0, 1.0, 5.0)

	boxId := wtCreateLocatorBody(worldId, DynamicBody, Pos{0.0, 0.5, 0.0}, 0.5, 0.5, 0.5)
	wtStepLocatorWorld(worldId, 30)

	BodySetType(boxId, StaticBody)
	wtStepLocatorWorld(worldId, 5)
	BodySetType(boxId, DynamicBody)
	wtStepLocatorWorld(worldId, 5)

	BodyDisable(boxId)
	wtStepLocatorWorld(worldId, 5)
	BodyEnable(boxId)
	wtStepLocatorWorld(worldId, 30)

	var sleeperId [2]BodyId
	sleeperId[0] = wtCreateLocatorBody(worldId, DynamicBody, Pos{-12.0, 0.5, 0.0}, 0.5, 0.5, 0.5)
	sleeperId[1] = wtCreateLocatorBody(worldId, DynamicBody, Pos{12.0, 0.5, 0.0}, 0.5, 0.5, 0.5)

	steps := wtStepUntilAsleep(worldId, sleeperId[0], 300)
	if steps == 300 || BodyIsAwake(sleeperId[1]) {
		*failed = 1
	}

	jointDef := DefaultSphericalJointDef()
	jointDef.Base.BodyIdA = sleeperId[0]
	jointDef.Base.BodyIdB = sleeperId[1]
	CreateSphericalJoint(worldId, &jointDef)

	wtStepLocatorWorld(worldId, 30)

	hash := b3HashWorldState(b3GetWorldFromId(worldId))
	DestroyWorld(worldId)
	return hash
}

type wtStaticQueryHits struct {
	worldId   WorldId
	count     int
	nonStatic bool
}

func wtStaticQueryFcn(shapeId ShapeId, context any) bool {
	hits := context.(*wtStaticQueryHits)
	bodyId := ShapeGetBody(shapeId)
	hits.count++
	if BodyGetType(bodyId) != StaticBody {
		hits.nonStatic = true
	}
	return true
}

type wtStaticCastHit struct {
	count     int
	fraction  float32
	nonStatic bool
}

func wtStaticCastFcn(shapeId ShapeId, _ Pos, _ Vec3, fraction float32, _ uint64, _ int, _ int, context any) float32 {
	hit := context.(*wtStaticCastHit)
	hit.count++
	hit.fraction = fraction
	if BodyGetType(ShapeGetBody(shapeId)) != StaticBody {
		hit.nonStatic = true
	}
	return fraction
}

func wtCheckStaticQueries(worldId WorldId, expectedCount int) bool {
	filter := DefaultQueryFilter()

	var corners [8]Vec3
	for i := 0; i < 8; i++ {
		var x, y, z float32 = -100.0, -10.0, -100.0
		if (i & 1) != 0 {
			x = 100.0
		}
		if (i & 2) != 0 {
			y = 10.0
		}
		if (i & 4) != 0 {
			z = 100.0
		}
		corners[i] = Vec3{x, y, z}
	}
	boxProxy := ShapeProxy{Points: corners[:], Radius: 0.0}

	hits := wtStaticQueryHits{worldId: worldId}
	WorldOverlapShapeStatic(worldId, PosZero, &boxProxy, filter, wtStaticQueryFcn, &hits)
	if hits.count != expectedCount || hits.nonStatic {
		return false
	}

	origin := Pos{0.5, 5.0, -9.5}
	translation := Vec3{0.0, -10.0, 0.0}

	rayHit := wtStaticCastHit{fraction: 1.0}
	WorldCastRayStatic(worldId, origin, translation, filter, wtStaticCastFcn, &rayHit)
	if rayHit.count == 0 || rayHit.nonStatic || AbsFloat(rayHit.fraction-0.5) > 0.001 {
		return false
	}

	center := []Vec3{Vec3Zero}
	sphereProxy := ShapeProxy{Points: center, Radius: 0.25}
	shapeHit := wtStaticCastHit{fraction: 1.0}
	WorldCastShapeStatic(worldId, origin, &sphereProxy, translation, filter, wtStaticCastFcn, &shapeHit)
	if shapeHit.count == 0 || shapeHit.nonStatic || AbsFloat(shapeHit.fraction-0.475) > 0.001 {
		return false
	}

	return true
}

func TestWorld(t *testing.T) {
	t.Run("HelloWorld", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldDef.Gravity = Vec3{0.0, -10.0, 0.0}
		worldId := CreateWorld(&worldDef)
		testEnsure(t, WorldIsValid(worldId), "world valid")

		groundBodyDef := DefaultBodyDef()
		groundBodyDef.Position = Pos{0.0, -10.0, 0.0}
		groundId := CreateBody(worldId, &groundBodyDef)
		testEnsure(t, BodyIsValid(groundId), "ground valid")

		groundBox := MakeBoxHull(50.0, 10.0, 50.0)
		groundShapeDef := DefaultShapeDef()
		CreateHullShape(groundId, &groundShapeDef, &groundBox.Base)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, 4.0, 0.0}
		bodyId := CreateBody(worldId, &bodyDef)

		dynamicBox := MakeCubeHull(1.0)
		shapeDef := DefaultShapeDef()
		shapeDef.Density = 1.0
		shapeDef.BaseMaterial.Friction = 0.3
		CreateHullShape(bodyId, &shapeDef, &dynamicBox.Base)

		position := BodyGetPosition(bodyId)
		rotation := BodyGetRotation(bodyId)

		for i := 0; i < 90; i++ {
			WorldStep(worldId, 1.0/60.0, 4)
			position = BodyGetPosition(bodyId)
			rotation = BodyGetRotation(bodyId)
		}

		DestroyWorld(worldId)

		testEnsureSmall(t, float32(position.Y)-1.0, 0.01, "pos.y")
		testEnsureSmall(t, rotation.V.X, 0.01, "rot.x")
		testEnsureSmall(t, rotation.V.Z, 0.01, "rot.z")
	})

	t.Run("EmptyWorld", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)
		testEnsure(t, WorldIsValid(worldId), "world valid")

		for i := 0; i < 60; i++ {
			WorldStep(worldId, 1.0/60.0, 1)
		}

		DestroyWorld(worldId)
		testEnsure(t, !WorldIsValid(worldId), "world destroyed")
	})

	t.Run("DestroyAllBodiesWorld", func(t *testing.T) {
		const bodyCount = 10
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)
		testEnsure(t, WorldIsValid(worldId), "world valid")

		count := 0
		creating := true
		var bodyIds [bodyCount]BodyId
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		cube := MakeCubeHull(0.5)

		for i := 0; i < 2*bodyCount+10; i++ {
			if creating {
				if count < bodyCount {
					bodyIds[count] = CreateBody(worldId, &bodyDef)
					shapeDef := DefaultShapeDef()
					CreateHullShape(bodyIds[count], &shapeDef, &cube.Base)
					count++
				} else {
					creating = false
				}
			} else if count > 0 {
				DestroyBody(bodyIds[count-1])
				bodyIds[count-1] = NullBodyId
				count--
			}
			WorldStep(worldId, 1.0/60.0, 3)
		}

		counters := WorldGetCounters(worldId)
		testEnsure(t, counters.BodyCount == 0, "bodyCount == 0")

		DestroyWorld(worldId)
		testEnsure(t, !WorldIsValid(worldId), "world destroyed")
	})

	t.Run("TestIsValid", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)
		testEnsure(t, WorldIsValid(worldId), "world valid")

		bodyDef := DefaultBodyDef()
		bodyId1 := CreateBody(worldId, &bodyDef)
		testEnsure(t, BodyIsValid(bodyId1), "body1 valid")
		bodyId2 := CreateBody(worldId, &bodyDef)
		testEnsure(t, BodyIsValid(bodyId2), "body2 valid")

		DestroyBody(bodyId1)
		testEnsure(t, !BodyIsValid(bodyId1), "body1 invalid")
		DestroyBody(bodyId2)
		testEnsure(t, !BodyIsValid(bodyId2), "body2 invalid")

		DestroyWorld(worldId)
		testEnsure(t, !WorldIsValid(worldId), "world invalid")
		testEnsure(t, !BodyIsValid(bodyId2), "body2 invalid after world destroy")
		testEnsure(t, !BodyIsValid(bodyId1), "body1 invalid after world destroy")
	})

	t.Run("TestWorldRecycle", func(t *testing.T) {
		const worldCount = MaxWorlds / 2
		var worldIds [worldCount]WorldId

		for i := 0; i < 100; i++ {
			worldDef := DefaultWorldDef()
			for j := 0; j < worldCount; j++ {
				worldIds[j] = CreateWorld(&worldDef)
				testEnsure(t, WorldIsValid(worldIds[j]), "world valid")
				bodyDef := DefaultBodyDef()
				CreateBody(worldIds[j], &bodyDef)
			}

			for j := 0; j < worldCount; j++ {
				for k := 0; k < 10; k++ {
					WorldStep(worldIds[j], 1.0/60.0, 1)
				}
			}

			for j := worldCount - 1; j >= 0; j-- {
				DestroyWorld(worldIds[j])
				testEnsure(t, !WorldIsValid(worldIds[j]), "world invalid")
				worldIds[j] = NullWorldId
			}
		}
	})

	t.Run("TestWorldCoverage", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)
		testEnsure(t, WorldIsValid(worldId), "world valid")

		WorldEnableSleeping(worldId, true)
		WorldEnableSleeping(worldId, false)
		testEnsure(t, !WorldIsSleepingEnabled(worldId), "sleeping disabled")

		WorldEnableContinuous(worldId, false)
		WorldEnableContinuous(worldId, true)
		testEnsure(t, WorldIsContinuousEnabled(worldId), "continuous enabled")

		WorldSetRestitutionThreshold(worldId, 0.0)
		WorldSetRestitutionThreshold(worldId, 2.0)
		testEnsure(t, WorldGetRestitutionThreshold(worldId) == 2.0, "restitution threshold")

		WorldSetHitEventThreshold(worldId, 0.0)
		WorldSetHitEventThreshold(worldId, 100.0)
		testEnsure(t, WorldGetHitEventThreshold(worldId) == 100.0, "hit event threshold")

		WorldSetCustomFilterCallback(worldId, func(_ ShapeId, _ ShapeId, ctx any) bool {
			testEnsure(t, ctx == nil, "ctx nil")
			return true
		}, nil)
		WorldSetPreSolveCallback(worldId, func(_ ShapeId, _ ShapeId, _ Pos, _ Vec3, ctx any) bool {
			testEnsure(t, ctx == nil, "ctx nil")
			return false
		}, nil)

		g := Vec3{1.0, 2.0, 0.0}
		WorldSetGravity(worldId, g)
		v := WorldGetGravity(worldId)
		testEnsure(t, v.X == g.X && v.Y == g.Y, "gravity")

		explosionDef := DefaultExplosionDef()
		WorldExplode(worldId, &explosionDef)

		WorldSetContactTuning(worldId, 10.0, 2.0, 4.0)

		WorldSetMaximumLinearSpeed(worldId, 10.0)
		testEnsure(t, WorldGetMaximumLinearSpeed(worldId) == 10.0, "max linear speed")

		WorldSetIsotropicInertiaTolerance(worldId, 0.5)
		testEnsure(t, WorldGetIsotropicInertiaTolerance(worldId) == 0.5, "iso tol 0.5")

		WorldSetIsotropicInertiaTolerance(worldId, 2.0)
		testEnsure(t, WorldGetIsotropicInertiaTolerance(worldId) == 1.0, "iso tol clamped 1.0")

		WorldEnableWarmStarting(worldId, true)
		testEnsure(t, WorldIsWarmStartingEnabled(worldId), "warm starting")

		testEnsure(t, WorldGetAwakeBodyCount(worldId) == 0, "awake count 0")

		val := float32(42.0)
		WorldSetUserData(worldId, &val)
		testEnsure(t, WorldGetUserData(worldId) == &val, "user data")

		WorldStep(worldId, 1.0, 1)
		DestroyWorld(worldId)
	})

	t.Run("TestExplosion", func(t *testing.T) {
		origin := wtRunExplosion(PosZero)
		testEnsure(t, origin.linearVelocity.X < -1.0e-4, "pushed -x")
		testEnsureSmall(t, origin.linearVelocity.Y, 1.0e-6, "vy")
		testEnsureSmall(t, origin.linearVelocity.Z, 1.0e-6, "vz")
		testEnsureSmall(t, Length(origin.angularVelocity), 1.0e-6, "omega")

		far := wtRunExplosion(Pos{1.0e7, 1.0e7, 1.0e7})
		testEnsureSmall(t, far.linearVelocity.X-origin.linearVelocity.X, 1.0e-5, "far vx")
		testEnsureSmall(t, far.linearVelocity.Y-origin.linearVelocity.Y, 1.0e-5, "far vy")
		testEnsureSmall(t, far.linearVelocity.Z-origin.linearVelocity.Z, 1.0e-5, "far vz")
	})

	t.Run("TestSensor", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = StaticBody
		bodyDef.Position = Pos{1.5, 11.0, 0.0}
		wallId := CreateBody(worldId, &bodyDef)
		box := MakeBoxHull(0.5, 10.0, 1.0)
		shapeDef := DefaultShapeDef()
		shapeDef.EnableSensorEvents = true
		CreateHullShape(wallId, &shapeDef, &box.Base)

		bodyDef = DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.IsBullet = true
		bodyDef.GravityScale = 0.0
		bodyDef.Position = Pos{7.39814, 4.0, 0.0}
		bodyDef.LinearVelocity = Vec3{-20.0, 0.0, 0.0}
		bulletId := CreateBody(worldId, &bodyDef)
		shapeDef = DefaultShapeDef()
		shapeDef.IsSensor = true
		shapeDef.EnableSensorEvents = true
		sphere := Sphere{Center: Vec3Zero, Radius: 0.1}
		CreateSphereShape(bulletId, &shapeDef, &sphere)

		beginCount := 0
		endCount := 0
		for {
			WorldStep(worldId, 1.0/60.0, 4)
			bulletPos := BodyGetPosition(bulletId)
			events := WorldGetSensorEvents(worldId)
			if len(events.BeginEvents) > 0 {
				beginCount++
			}
			if len(events.EndEvents) > 0 {
				endCount++
			}
			if bulletPos.X < -1.0 {
				break
			}
		}

		DestroyWorld(worldId)
		testEnsure(t, beginCount == 1, "beginCount == 1")
		testEnsure(t, endCount == 1, "endCount == 1")
	})

	t.Run("TestContinuousMoveEvent", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)
		WorldEnableContinuous(worldId, true)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = StaticBody
		wallId := CreateBody(worldId, &bodyDef)
		wallBox := MakeBoxHull(0.1, 5.0, 5.0)
		shapeDef := DefaultShapeDef()
		CreateHullShape(wallId, &shapeDef, &wallBox.Base)

		bodyDef = DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.GravityScale = 0.0
		bodyDef.Position = Pos{3.0, 0.0, 0.0}
		bodyDef.LinearVelocity = Vec3{-30.0, 0.0, 0.0}
		ballId := CreateBody(worldId, &bodyDef)
		shapeDef = DefaultShapeDef()
		shapeDef.Density = 1.0
		sphere := Sphere{Center: Vec3Zero, Radius: 0.25}
		CreateSphereShape(ballId, &shapeDef, &sphere)

		haveMove := false
		for step := 0; step < 30; step++ {
			WorldStep(worldId, 1.0/60.0, 4)
			xf := BodyGetTransform(ballId)
			events := WorldGetBodyEvents(worldId)
			for i := range events.MoveEvents {
				ev := &events.MoveEvents[i]
				if ev.BodyId != ballId {
					continue
				}
				haveMove = true
				testEnsure(t, ev.Transform.P == xf.P, "move event P matches xf.P")
				testEnsure(t, ev.Transform.Q == xf.Q, "move event Q matches xf.Q")
			}
		}

		testEnsure(t, haveMove, "haveMove")
		finalPos := BodyGetPosition(ballId)
		testEnsure(t, 0.2 < finalPos.X && finalPos.X < 0.8, "no tunnel")

		DestroyWorld(worldId)
	})

	t.Run("TestContactEvents", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = StaticBody
		bodyDef.Position = Pos{0.0, -0.5, 0.0}
		groundId := CreateBody(worldId, &bodyDef)
		groundBox := MakeBoxHull(10.0, 0.5, 10.0)
		groundShapeDef := DefaultShapeDef()
		groundShapeId := CreateHullShape(groundId, &groundShapeDef, &groundBox.Base)

		bodyDef = DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, 5.0, 0.0}
		sphereBodyId := CreateBody(worldId, &bodyDef)
		shapeDef := DefaultShapeDef()
		shapeDef.Density = 1.0
		shapeDef.EnableContactEvents = true
		shapeDef.BaseMaterial.Restitution = 0.6
		sphere := Sphere{Center: Vec3Zero, Radius: 0.5}
		sphereShapeId := CreateSphereShape(sphereBodyId, &shapeDef, &sphere)

		beginCount := 0
		endCount := 0
		idsChecked := false

		for i := 0; i < 120; i++ {
			WorldStep(worldId, 1.0/60.0, 4)
			events := WorldGetContactEvents(worldId)
			if len(events.BeginEvents) > 0 && !idsChecked {
				be := events.BeginEvents[0]
				aIsSphere := be.ShapeIdA == sphereShapeId
				bIsSphere := be.ShapeIdB == sphereShapeId
				aIsGround := be.ShapeIdA == groundShapeId
				bIsGround := be.ShapeIdB == groundShapeId
				testEnsure(t, (aIsSphere && bIsGround) || (aIsGround && bIsSphere), "contact shape IDs")
				testEnsure(t, ContactIsValid(be.ContactId), "contact valid")
				idsChecked = true
			}
			beginCount += len(events.BeginEvents)
			endCount += len(events.EndEvents)
		}

		DestroyWorld(worldId)
		testEnsure(t, idsChecked, "idsChecked")
		testEnsure(t, beginCount >= 1, "beginCount >= 1")
		testEnsure(t, endCount >= 1, "endCount >= 1")
	})

	t.Run("TestHitEvents", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldDef.HitEventThreshold = 1.0
		worldId := CreateWorld(&worldDef)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = StaticBody
		bodyDef.Position = Pos{0.0, -0.5, 0.0}
		groundId := CreateBody(worldId, &bodyDef)
		groundBox := MakeBoxHull(10.0, 0.5, 10.0)
		groundShapeDef := DefaultShapeDef()
		CreateHullShape(groundId, &groundShapeDef, &groundBox.Base)

		bodyDef = DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.GravityScale = 0.0
		bodyDef.Position = Pos{0.0, 2.0, 0.0}
		bodyDef.LinearVelocity = Vec3{0.0, -30.0, 0.0}
		sphereBodyId := CreateBody(worldId, &bodyDef)
		shapeDef := DefaultShapeDef()
		shapeDef.Density = 1.0
		shapeDef.EnableHitEvents = true
		shapeDef.BaseMaterial.UserMaterialId = 7
		sphere := Sphere{Center: Vec3Zero, Radius: 0.5}
		CreateSphereShape(sphereBodyId, &shapeDef, &sphere)

		hitCount := 0
		var capturedSpeed float32
		var capturedMaterialA, capturedMaterialB uint64
		var capturedNormal Vec3

		for i := 0; i < 30; i++ {
			WorldStep(worldId, 1.0/60.0, 4)
			events := WorldGetContactEvents(worldId)
			if len(events.HitEvents) > 0 && hitCount == 0 {
				hit := events.HitEvents[0]
				capturedSpeed = hit.ApproachSpeed
				capturedNormal = hit.Normal
				capturedMaterialA = hit.UserMaterialIdA
				capturedMaterialB = hit.UserMaterialIdB
			}
			hitCount += len(events.HitEvents)
		}

		DestroyWorld(worldId)
		testEnsure(t, hitCount >= 1, "hitCount >= 1")
		testEnsure(t, capturedSpeed > 1.0, "capturedSpeed > 1.0")
		testEnsureSmall(t, capturedNormal.X, 0.01, "normal.x")
		testEnsureSmall(t, capturedNormal.Z, 0.01, "normal.z")
		testEnsure(t, capturedMaterialA == 7 || capturedMaterialB == 7, "material 7")
	})

	t.Run("TestCompoundHitEvents", func(t *testing.T) {
		const (
			kHullMaterialA  uint64  = 11
			kHullMaterialB  uint64  = 22
			kSphereMaterial uint64  = 99
			kHullCenterX    float32 = 3.0
		)

		for side := 0; side < 2; side++ {
			expectedHullMaterial := kHullMaterialA
			spawnX := -kHullCenterX
			if side == 1 {
				expectedHullMaterial = kHullMaterialB
				spawnX = kHullCenterX
			}

			worldDef := DefaultWorldDef()
			worldDef.HitEventThreshold = 1.0
			worldId := CreateWorld(&worldDef)

			boxA := MakeBoxHull(1.0, 1.0, 1.0)
			boxB := MakeBoxHull(1.0, 1.0, 1.0)
			matA := DefaultSurfaceMaterial()
			matA.UserMaterialId = kHullMaterialA
			matB := DefaultSurfaceMaterial()
			matB.UserMaterialId = kHullMaterialB

			hulls := []CompoundHullDef{
				{Hull: &boxA.Base, Transform: Transform{P: Vec3{-kHullCenterX, 0.0, 0.0}, Q: QuatIdentity}, Material: matA},
				{Hull: &boxB.Base, Transform: Transform{P: Vec3{kHullCenterX, 0.0, 0.0}, Q: QuatIdentity}, Material: matB},
			}
			compoundDef := CompoundDef{Hulls: hulls}
			compound := CreateCompound(&compoundDef)
			testEnsure(t, compound != nil, "compound != nil")

			bodyDef := DefaultBodyDef()
			bodyDef.Type = StaticBody
			compoundBodyId := CreateBody(worldId, &bodyDef)
			compoundShapeDef := DefaultShapeDef()
			CreateBakedCompoundShape(compoundBodyId, &compoundShapeDef, compound)

			bodyDef = DefaultBodyDef()
			bodyDef.Type = DynamicBody
			bodyDef.GravityScale = 0.0
			bodyDef.Position = Pos{float32(spawnX), 3.0, 0.0}
			bodyDef.LinearVelocity = Vec3{0.0, -30.0, 0.0}
			sphereBodyId := CreateBody(worldId, &bodyDef)
			sphereShapeDef := DefaultShapeDef()
			sphereShapeDef.Density = 1.0
			sphereShapeDef.EnableHitEvents = true
			sphereShapeDef.BaseMaterial.UserMaterialId = kSphereMaterial
			sphere := Sphere{Center: Vec3Zero, Radius: 0.5}
			CreateSphereShape(sphereBodyId, &sphereShapeDef, &sphere)

			hitCount := 0
			var capturedMaterialA, capturedMaterialB uint64
			for i := 0; i < 30; i++ {
				WorldStep(worldId, 1.0/60.0, 4)
				events := WorldGetContactEvents(worldId)
				if len(events.HitEvents) > 0 && hitCount == 0 {
					capturedMaterialA = events.HitEvents[0].UserMaterialIdA
					capturedMaterialB = events.HitEvents[0].UserMaterialIdB
				}
				hitCount += len(events.HitEvents)
			}

			DestroyWorld(worldId)
			DestroyCompound(compound)

			testEnsure(t, hitCount >= 1, "hitCount >= 1")
			testEnsure(t, capturedMaterialA == kSphereMaterial || capturedMaterialB == kSphereMaterial, "sphere material")
			testEnsure(t, capturedMaterialA == expectedHullMaterial || capturedMaterialB == expectedHullMaterial, "expected hull material")
		}
	})

	t.Run("TestCompoundContactMaterials", func(t *testing.T) {
		const (
			kChild0MaterialId uint64 = 101
			kChild1MaterialId uint64 = 202
			kProbeMaterialId  uint64 = 999
		)

		mat0 := DefaultSurfaceMaterial()
		mat0.Friction = 0.04
		mat0.UserMaterialId = kChild0MaterialId

		mat1 := DefaultSurfaceMaterial()
		mat1.Friction = 0.81
		mat1.UserMaterialId = kChild1MaterialId

		box := MakeBoxHull(0.5, 0.5, 0.5)

		spheres := []CompoundSphereDef{
			{Sphere: Sphere{Center: Vec3{-3.0, 0.0, 0.0}, Radius: 0.5}, Material: mat0},
			{Sphere: Sphere{Center: Vec3{3.0, 0.0, 0.0}, Radius: 0.5}, Material: mat1},
		}
		capsules := []CompoundCapsuleDef{
			{Capsule: Capsule{Center1: Vec3{-3.0, 0.0, -0.5}, Center2: Vec3{-3.0, 0.0, 0.5}, Radius: 0.5}, Material: mat0},
			{Capsule: Capsule{Center1: Vec3{3.0, 0.0, -0.5}, Center2: Vec3{3.0, 0.0, 0.5}, Radius: 0.5}, Material: mat1},
		}
		hulls := []CompoundHullDef{
			{Hull: &box.Base, Transform: Transform{P: Vec3{-3.0, 0.0, 0.0}, Q: QuatIdentity}, Material: mat0},
			{Hull: &box.Base, Transform: Transform{P: Vec3{3.0, 0.0, 0.0}, Q: QuatIdentity}, Material: mat1},
		}

		for childType := 0; childType < 3; childType++ {
			var compoundDef CompoundDef
			switch childType {
			case 0:
				compoundDef.Spheres = spheres
			case 1:
				compoundDef.Capsules = capsules
			default:
				compoundDef.Hulls = hulls
			}
			compound := CreateCompound(&compoundDef)
			testEnsure(t, compound != nil, "compound != nil")

			var callCount int
			var sawChild0, sawChild1 bool
			var mixedFriction float32

			worldDef := DefaultWorldDef()
			worldDef.FrictionCallback = func(frictionA float32, userMaterialIdA uint64, frictionB float32, userMaterialIdB uint64) float32 {
				callCount++
				if userMaterialIdA == kChild0MaterialId || userMaterialIdB == kChild0MaterialId {
					sawChild0 = true
				}
				if userMaterialIdA == kChild1MaterialId || userMaterialIdB == kChild1MaterialId {
					sawChild1 = true
					mixedFriction = float32(math.Sqrt(float64(frictionA * frictionB)))
				}
				return float32(math.Sqrt(float64(frictionA * frictionB)))
			}
			worldId := CreateWorld(&worldDef)

			bodyDef := DefaultBodyDef()
			bodyDef.Type = StaticBody
			compoundBodyId := CreateBody(worldId, &bodyDef)
			compoundShapeDef := DefaultShapeDef()
			CreateBakedCompoundShape(compoundBodyId, &compoundShapeDef, compound)

			bodyDef = DefaultBodyDef()
			bodyDef.Type = DynamicBody
			bodyDef.GravityScale = 0.0
			bodyDef.Position = Pos{3.0, 3.0, 0.0}
			bodyDef.LinearVelocity = Vec3{0.0, -30.0, 0.0}
			sphereBodyId := CreateBody(worldId, &bodyDef)
			sphereShapeDef := DefaultShapeDef()
			sphereShapeDef.Density = 1.0
			sphereShapeDef.BaseMaterial.Friction = 1.0
			sphereShapeDef.BaseMaterial.UserMaterialId = kProbeMaterialId
			sphere := Sphere{Center: Vec3Zero, Radius: 0.5}
			CreateSphereShape(sphereBodyId, &sphereShapeDef, &sphere)

			for i := 0; i < 30; i++ {
				WorldStep(worldId, 1.0/60.0, 4)
			}

			DestroyWorld(worldId)
			DestroyCompound(compound)

			testEnsure(t, callCount > 0, "callCount > 0")
			testEnsure(t, !sawChild0, "!sawChild0")
			testEnsure(t, sawChild1, "sawChild1")
			testEnsureSmall(t, mixedFriction-0.9, 1e-5, "mixedFriction")
		}
	})

	t.Run("TestOverflowColorPile", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldDef.WorkerCount = 1
		worldId := CreateWorld(&worldDef)

		_ = wtCreateOverflowColorPile(worldId)

		for i := 0; i < 10; i++ {
			WorldStep(worldId, 1.0/60.0, 4)
		}

		counters := WorldGetCounters(worldId)
		overflowContacts := counters.ColorCounts[GraphColorCount-1]
		DestroyWorld(worldId)

		testEnsure(t, overflowContacts > 0, "overflowContacts > 0")
	})

	t.Run("TestOverflowColorLarge", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldDef.Gravity = Vec3Zero
		worldDef.WorkerCount = 1
		worldId := CreateWorld(&worldDef)

		const side = 260
		const spacing float32 = 1.5
		extent := 0.5 * spacing * float32(side)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		slabId := CreateBody(worldId, &bodyDef)
		shapeDef := DefaultShapeDef()
		slab := MakeBoxHull(extent, 0.5, extent)
		CreateHullShape(slabId, &shapeDef, &slab.Base)

		bodyDef.Position = Pos{0.0, 0.99, 0.0}
		bedId := CreateBody(worldId, &bodyDef)
		shapeDef.UpdateBodyMass = false
		for i := 0; i < side; i++ {
			for j := 0; j < side; j++ {
				sphere := Sphere{
					Center: Vec3{-extent + spacing*(float32(i)+0.5), 0.0, -extent + spacing*(float32(j)+0.5)},
					Radius: 0.5,
				}
				CreateSphereShape(bedId, &shapeDef, &sphere)
			}
		}
		BodyApplyMassFromShapes(bedId)

		for i := 0; i < 2; i++ {
			WorldStep(worldId, 1.0/60.0, 4)
		}

		counters := WorldGetCounters(worldId)
		overflowContacts := counters.ColorCounts[GraphColorCount-1]
		DestroyWorld(worldId)

		testEnsure(t, overflowContacts > 65535, "overflowContacts > UINT16_MAX")
	})

	t.Run("SetBulletDriftTest", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)

		{
			bodyDef := DefaultBodyDef()
			bodyDef.Type = DynamicBody
			bodyDef.IsBullet = false
			bodyId := CreateBody(worldId, &bodyDef)
			testEnsure(t, !BodyIsBullet(bodyId), "not bullet")
			BodySetBullet(bodyId, true)
			testEnsure(t, BodyIsBullet(bodyId), "is bullet")
			BodySetFixedRotation(bodyId, true)
			testEnsure(t, BodyIsBullet(bodyId), "still bullet")
		}
		{
			bodyDef := DefaultBodyDef()
			bodyDef.Type = DynamicBody
			bodyDef.IsBullet = true
			bodyId := CreateBody(worldId, &bodyDef)
			testEnsure(t, BodyIsBullet(bodyId), "is bullet")
			BodySetBullet(bodyId, false)
			testEnsure(t, !BodyIsBullet(bodyId), "not bullet")
			BodySetFixedRotation(bodyId, true)
			testEnsure(t, !BodyIsBullet(bodyId), "still not bullet")
		}

		DestroyWorld(worldId)
	})

	t.Run("EnableSleepFlagSyncTest", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.EnableSleep = false
		bodyId := CreateBody(worldId, &bodyDef)
		testEnsure(t, !BodyIsSleepEnabled(bodyId), "sleep disabled")

		BodyEnableSleep(bodyId, true)
		testEnsure(t, BodyIsSleepEnabled(bodyId), "sleep enabled")

		WorldStep(worldId, 1.0/60.0, 4)
		DestroyWorld(worldId)
	})

	t.Run("EnableSleepNoopUnlockTest", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.EnableSleep = true
		bodyId := CreateBody(worldId, &bodyDef)

		BodyEnableSleep(bodyId, true)
		BodyEnableSleep(bodyId, false)
		testEnsure(t, !BodyIsSleepEnabled(bodyId), "sleep disabled")

		DestroyWorld(worldId)
	})

	t.Run("EnableContactRecyclingTest", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody

		bodyA := CreateBody(worldId, &bodyDef)
		testEnsure(t, BodyIsContactRecyclingEnabled(bodyA), "default true")
		BodyEnableContactRecycling(bodyA, false)
		testEnsure(t, !BodyIsContactRecyclingEnabled(bodyA), "false")
		BodyEnableContactRecycling(bodyA, true)
		testEnsure(t, BodyIsContactRecyclingEnabled(bodyA), "true")

		bodyDef.EnableContactRecycling = false
		bodyB := CreateBody(worldId, &bodyDef)
		testEnsure(t, !BodyIsContactRecyclingEnabled(bodyB), "opt-out false")

		WorldStep(worldId, 1.0/60.0, 4)
		DestroyWorld(worldId)
	})

	t.Run("RecycledSphereApproachTest", func(t *testing.T) {
		testEnsure(t, wtRunRecycledApproach(false) > -LinearSlop(), "sphere target")
		testEnsure(t, wtRunRecycledApproach(true) > -LinearSlop(), "capsule target")
	})

	t.Run("PreSolveRejectRecycleTest", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldDef.EnableSleep = false
		worldId := CreateWorld(&worldDef)

		reject := true
		WorldSetPreSolveCallback(worldId, func(_ ShapeId, _ ShapeId, _ Pos, _ Vec3, _ any) bool {
			return !reject
		}, nil)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = StaticBody
		bodyDef.Position = Pos{0.0, -0.5, 0.0}
		groundId := CreateBody(worldId, &bodyDef)
		groundBox := MakeBoxHull(10.0, 0.5, 10.0)
		shapeDef := DefaultShapeDef()
		CreateHullShape(groundId, &shapeDef, &groundBox.Base)

		const radius float32 = 0.25
		bodyDef = DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, float32(radius), 0.0}
		bodyId := CreateBody(worldId, &bodyDef)

		shapeDef.EnablePreSolveEvents = true
		sphere := Sphere{Center: Vec3Zero, Radius: radius}
		CreateSphereShape(bodyId, &shapeDef, &sphere)

		WorldStep(worldId, 1.0/60.0, 4)
		reject = false

		minSeparation := float32(math.MaxFloat32)
		for i := 0; i < 30; i++ {
			WorldStep(worldId, 1.0/60.0, 4)
			p := BodyGetPosition(bodyId)
			minSeparation = MinFloat(minSeparation, float32(p.Y)-radius)
		}

		DestroyWorld(worldId)
		testEnsure(t, minSeparation > -LinearSlop(), "minSeparation > -LinearSlop")
	})

	t.Run("SpeculativeOffRecycleTest", func(t *testing.T) {
		testEnsure(t, wtCountRecycledResting(true) > 0, "speculative on recycles")
		testEnsure(t, wtCountRecycledResting(false) == 0, "speculative off does not recycle")
	})

	t.Run("TestSetWorkerCount", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldDef.WorkerCount = 1
		worldId := CreateWorld(&worldDef)
		testEnsure(t, WorldIsValid(worldId), "world valid")
		testEnsure(t, WorldGetWorkerCount(worldId) == 1, "workerCount == 1")

		jd := wtCreateJunkyard(worldId)
		wtStepJunkyard(&jd, worldId)

		WorldSetWorkerCount(worldId, 4)
		testEnsure(t, WorldGetWorkerCount(worldId) == 4, "workerCount == 4")
		wtStepJunkyard(&jd, worldId)

		WorldSetWorkerCount(worldId, 4)
		testEnsure(t, WorldGetWorkerCount(worldId) == 4, "workerCount == 4 again")
		wtStepJunkyard(&jd, worldId)

		WorldSetWorkerCount(worldId, 0)
		testEnsure(t, WorldGetWorkerCount(worldId) == 1, "workerCount clamped to 1")
		wtStepJunkyard(&jd, worldId)

		WorldSetWorkerCount(worldId, -5)
		testEnsure(t, WorldGetWorkerCount(worldId) == 1, "workerCount clamped to 1 neg")
		wtStepJunkyard(&jd, worldId)

		WorldSetWorkerCount(worldId, MaxWorkers+10)
		testEnsure(t, WorldGetWorkerCount(worldId) == MaxWorkers, "workerCount clamped to MaxWorkers")
		wtStepJunkyard(&jd, worldId)

		DestroyWorld(worldId)
	})

	t.Run("TestHullDatabase", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)

		box := MakeBoxHull(0.5, 0.5, 0.5)
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyA := CreateBody(worldId, &bodyDef)
		bodyB := CreateBody(worldId, &bodyDef)

		shapeDef := DefaultShapeDef()
		shapeA := CreateHullShape(bodyA, &shapeDef, &box.Base)
		shapeB := CreateHullShape(bodyB, &shapeDef, &box.Base)

		gotA := ShapeGetHull(shapeA)
		gotB := ShapeGetHull(shapeB)
		testEnsure(t, gotA == gotB, "shared hull copy")
		testEnsure(t, gotA != &box.Base, "world owns copy")

		box2 := MakeBoxHull(0.5, 0.5, 0.5)
		bodyC := CreateBody(worldId, &bodyDef)
		shapeC := CreateHullShape(bodyC, &shapeDef, &box2.Base)
		testEnsure(t, ShapeGetHull(shapeC) == gotA, "dedup across independent box")
		DestroyShape(shapeC, true)

		box3 := MakeBoxHull(0.3, 0.3, 0.3)
		bodyD := CreateBody(worldId, &bodyDef)
		shapeD := CreateHullShape(bodyD, &shapeDef, &box3.Base)
		gotD := ShapeGetHull(shapeD)
		ShapeSetHull(shapeD, gotD)
		testEnsure(t, ShapeGetHull(shapeD) == gotD, "self set hull survives")
		DestroyShape(shapeD, true)

		DestroyShape(shapeA, true)
		testEnsure(t, ShapeGetHull(shapeB) == gotB, "ref still alive")
		DestroyShape(shapeB, true)

		DestroyWorld(worldId)
	})

	t.Run("TestEnlargedProxyDestroyed", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldDef.Gravity = Vec3Zero
		worldId := CreateWorld(&worldDef)

		world := b3GetWorldFromId(worldId)
		tree := &world.broadPhase.trees[DynamicBody]

		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		shapeDef := DefaultShapeDef()
		sphere := Sphere{Center: Vec3Zero, Radius: 0.25}

		for i := 0; i < 8; i++ {
			bodyDef.Position = Pos{float32(2.0 * float32(i)), 0.0, 0.0}
			restingId := CreateBody(worldId, &bodyDef)
			CreateSphereShape(restingId, &shapeDef, &sphere)
		}

		bodyDef.Position = Pos{7.0, 1.0, 0.0}
		bodyDef.LinearVelocity = Vec3{6.0, 0.0, 0.0}
		moverId := CreateBody(worldId, &bodyDef)
		CreateSphereShape(moverId, &shapeDef, &sphere)

		WorldStep(worldId, 1.0/60.0, 4)
		testEnsure(t, wtCountMovedNodes(tree) > 0, "moved nodes > 0")

		DestroyBody(moverId)
		DynamicTreeValidate(tree)
		testEnsure(t, wtCountMovedNodes(tree) == 0, "moved nodes == 0 after destroy")

		WorldStep(worldId, 1.0/60.0, 4)
		testEnsure(t, wtCountMovedNodes(tree) == 0, "moved nodes == 0 after step")
		testEnsure(t, tree.DFSOrdered, "dfsOrdered")

		DestroyWorld(worldId)
	})

	t.Run("TestCompoundShapeCount", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)

		world := b3GetWorldFromId(worldId)
		testEnsure(t, world.compoundShapeCount == 0, "initial 0")

		box := MakeBoxHull(1.0, 1.0, 1.0)
		hull := CompoundHullDef{
			Hull:      &box.Base,
			Transform: TransformIdentity,
			Material:  DefaultSurfaceMaterial(),
		}
		compoundDef := CompoundDef{Hulls: []CompoundHullDef{hull}}
		compound := CreateCompound(&compoundDef)
		testEnsure(t, compound != nil, "compound != nil")

		bodyDef := DefaultBodyDef()
		bodyDef.Type = StaticBody
		shapeDef := DefaultShapeDef()

		bodyId := CreateBody(worldId, &bodyDef)
		shapeId := CreateBakedCompoundShape(bodyId, &shapeDef, compound)
		testEnsure(t, world.compoundShapeCount == 1, "count == 1")
		DestroyShape(shapeId, true)
		testEnsure(t, world.compoundShapeCount == 0, "count == 0 after shape destroy")
		DestroyBody(bodyId)

		bodyId = CreateBody(worldId, &bodyDef)
		CreateBakedCompoundShape(bodyId, &shapeDef, compound)
		testEnsure(t, world.compoundShapeCount == 1, "count == 1 again")
		DestroyBody(bodyId)
		testEnsure(t, world.compoundShapeCount == 0, "count == 0 after body destroy")

		DestroyWorld(worldId)
		DestroyCompound(compound)
	})

	t.Run("BodySimLocatorTest", func(t *testing.T) {
		scenes := []func(int, *int) uint64{
			wtLocatorSleepWakeScene,
			wtLocatorAwakeNeighborScene,
			wtLocatorDestroyScene,
			wtLocatorKinematicScene,
			wtLocatorTransferScene,
		}
		for i, scene := range scenes {
			failed := 0
			hash1 := scene(1, &failed)
			hash4 := scene(4, &failed)
			testEnsure(t, failed == 0, "locator scene failed")
			if hash1 != hash4 {
				t.Fatalf("locator scene %d hash mismatch: w1=0x%x w4=0x%x", i, hash1, hash4)
			}
		}

		// LocatorFastFlagTest
		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)
		wtCreateLocatorBody(worldId, StaticBody, Pos{0.0, -1.0, 0.0}, 5.0, 1.0, 5.0)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{-20.0, 2.0, 0.0}
		bodyDef.LinearVelocity = Vec3{400.0, 0.0, 0.0}
		bulletId := CreateBody(worldId, &bodyDef)
		shapeDef := DefaultShapeDef()
		sphere := Sphere{Center: Vec3Zero, Radius: 0.1}
		CreateSphereShape(bulletId, &shapeDef, &sphere)

		WorldStep(worldId, 1.0/60.0, 4)

		world := b3GetWorldFromId(worldId)
		body := b3GetBodyFullId(world, bulletId)
		sim := b3GetBodySim(world, body)
		testEnsure(t, (sim.flags&b3IsFast) != 0, "isFast set")

		BodySetFixedRotation(bulletId, true)
		sim = b3GetBodySim(world, b3GetBodyFullId(world, bulletId))
		testEnsure(t, (sim.flags&b3IsFast) != 0, "isFast preserved after SetFixedRotation")

		WorldStep(worldId, 1.0/60.0, 4)
		DestroyWorld(worldId)
	})

	t.Run("TestOverlapStaticDuringStep", func(t *testing.T) {
		worldDef := DefaultWorldDef()
		worldDef.WorkerCount = 4
		worldId := CreateWorld(&worldDef)

		shapeDef := DefaultShapeDef()
		tile := MakeBoxHull(1.0, 0.5, 1.0)
		staticCount := 0

		for i := -10; i < 10; i++ {
			for j := -10; j < 10; j++ {
				bodyDef := DefaultBodyDef()
				bodyDef.Position = Pos{float32(2.0*float32(i) + 1.0), -0.5, float32(2.0*float32(j) + 1.0)}
				bodyId := CreateBody(worldId, &bodyDef)
				CreateHullShape(bodyId, &shapeDef, &tile.Base)
				staticCount++
			}
		}

		cube := MakeBoxHull(0.4, 0.4, 0.4)
		for i := 0; i < 400; i++ {
			bodyDef := DefaultBodyDef()
			bodyDef.Type = DynamicBody
			bodyDef.Position = Pos{
				float32(-9.5 + float32(i%20)),
				float32(1.0 + 0.9*float32(i/100)),
				float32(-9.5 + float32((i/20)%5)*4.0),
			}
			bodyId := CreateBody(worldId, &bodyDef)
			CreateHullShape(bodyId, &shapeDef, &cube.Base)
		}

		var stepping, quit, idle, started, expectedCount, queryCount, failCount atomic.Int32
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			box := AABB{LowerBound: Vec3{-100.0, -10.0, -100.0}, UpperBound: Vec3{100.0, 10.0, 100.0}}
			filter := DefaultQueryFilter()
			for quit.Load() == 0 {
				if stepping.Load() == 0 {
					idle.Store(1)
					runtime.Gosched()
					continue
				}
				idle.Store(0)
				started.Store(1)
				expected := int(expectedCount.Load())

				hits := wtStaticQueryHits{worldId: worldId}
				WorldOverlapAABBStatic(worldId, box, filter, wtStaticQueryFcn, &hits)
				castsPassed := wtCheckStaticQueries(worldId, expected)
				queryCount.Add(1)

				if hits.count != expected || hits.nonStatic || !castsPassed {
					failCount.Add(1)
				}
			}
		}()

		post := MakeBoxHull(0.1, 1.0, 0.1)
		for step := 0; step < 120; step++ {
			bodyDef := DefaultBodyDef()
			bodyDef.Position = Pos{float32(-50.0 + float32(step)), 1.0, 50.0}
			bodyId := CreateBody(worldId, &bodyDef)
			CreateHullShape(bodyId, &shapeDef, &post.Base)
			staticCount++

			testEnsure(t, b3HasTreeMoved(&b3GetWorldFromId(worldId).broadPhase.trees[StaticBody]), "static tree moved")

			expectedCount.Store(int32(staticCount))
			started.Store(0)
			stepping.Store(1)

			for started.Load() == 0 {
				runtime.Gosched()
			}

			WorldStep(worldId, 1.0/60.0, 4)

			stepping.Store(0)
			idle.Store(0)
			for idle.Load() == 0 {
				runtime.Gosched()
			}

			testEnsure(t, !b3HasTreeMoved(&b3GetWorldFromId(worldId).broadPhase.trees[StaticBody]), "static tree cleared")
		}

		quit.Store(1)
		wg.Wait()

		testEnsure(t, queryCount.Load() >= 120, "queryCount >= 120")
		testEnsure(t, failCount.Load() == 0, "failCount == 0")

		hits := wtStaticQueryHits{worldId: worldId}
		box := AABB{LowerBound: Vec3{-100.0, -10.0, -100.0}, UpperBound: Vec3{100.0, 10.0, 100.0}}
		WorldOverlapAABBStatic(worldId, box, DefaultQueryFilter(), wtStaticQueryFcn, &hits)
		testEnsure(t, hits.count == staticCount, "serial static overlap count")
		testEnsure(t, !hits.nonStatic, "serial no non-static")
		testEnsure(t, wtCheckStaticQueries(worldId, staticCount), "serial static queries")

		DestroyWorld(worldId)
	})
}
