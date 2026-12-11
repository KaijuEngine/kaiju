// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "testing"

func bpCheckPairSet(t *testing.T, worldId WorldId) bool {
	world := b3GetWorldFromId(worldId)
	bp := &world.broadPhase
	shapes := world.shapes.data
	fatAABBs := world.fatAABBs.data
	shapeCount := world.shapes.count()

	for i := 0; i < shapeCount; i++ {
		shapeA := &shapes[i]
		if shapeA.id == NullIndex || shapeA.proxyKey == NullIndex || shapeA.sensorIndex != NullIndex {
			continue
		}

		bodyA := &world.bodies.data[shapeA.bodyId]

		for j := i + 1; j < shapeCount; j++ {
			shapeB := &shapes[j]
			if shapeB.id == NullIndex || shapeB.proxyKey == NullIndex || shapeB.sensorIndex != NullIndex {
				continue
			}

			if shapeA.bodyId == shapeB.bodyId {
				continue
			}

			bodyB := &world.bodies.data[shapeB.bodyId]

			expected := b3ShouldShapesCollide(shapeA.filter, shapeB.filter) &&
				b3ShouldBodiesCollide(world, bodyA, bodyB) && AABBOverlaps(fatAABBs[i], fatAABBs[j])

			actual := b3ContainsKey(&bp.pairSet, b3ShapePairKey(i, j, 0))

			if world.enableSleep && actual && !expected {
				continue
			}

			if expected != actual {
				t.Logf("  pair mismatch: shapes %d (body %d type %d set %d) and %d (body %d type %d set %d), expected %v, actual %v",
					i, shapeA.bodyId, bodyA.bodyType, bodyA.setIndex, j, shapeB.bodyId, bodyB.bodyType, bodyB.setIndex,
					expected, actual)
				return false
			}
		}
	}

	return true
}

type bpRandomState struct {
	seed uint32
}

func (s *bpRandomState) nextRandom() uint32 {
	x := s.seed
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	s.seed = x
	return x
}

func (s *bpRandomState) randomFloat(lower, upper float32) float32 {
	u := float32(s.nextRandom()&0xFFFFFF) / float32(0x1000000)
	return lower + (upper-lower)*u
}

func (s *bpRandomState) randomInt(count int) int {
	return int(s.nextRandom() % uint32(count))
}

const (
	bpMaxBodies   = 64
	bpStaticCount = 60
	bpTileCount   = 9
)

type bpBodySlot struct {
	bodyId BodyId
	active bool
}

type bpStressContext struct {
	worldId    WorldId
	random     bpRandomState
	origin     Pos
	extent     float32
	slots      [bpMaxBodies]bpBodySlot
	joints     [4]JointId
	jointCount int
	box        BoxHull
}

func bpRandomPosition(context *bpStressContext) Pos {
	e := context.extent
	offset := Vec3{
		X: context.random.randomFloat(-e, e),
		Y: context.random.randomFloat(-e, e),
		Z: context.random.randomFloat(-e, e),
	}
	return OffsetPos(context.origin, offset)
}

func bpRandomVelocity(context *bpStressContext) Vec3 {
	var s float32 = 12.0
	if context.random.randomInt(4) == 0 {
		s = 40.0
	}
	return Vec3{
		X: context.random.randomFloat(-s, s),
		Y: context.random.randomFloat(-s, s),
		Z: context.random.randomFloat(-s, s),
	}
}

func bpCreateSlotBody(context *bpStressContext, slot int) {
	random := &context.random

	bodyDef := DefaultBodyDef()
	if random.randomInt(10) == 0 {
		bodyDef.Type = KinematicBody
	} else {
		bodyDef.Type = DynamicBody
	}
	bodyDef.Position = bpRandomPosition(context)
	bodyDef.LinearVelocity = bpRandomVelocity(context)
	bodyDef.IsBullet = random.randomInt(3) == 0
	bodyDef.GravityScale = 0.0
	bodyId := CreateBody(context.worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	shapeDef.Filter.CategoryBits = 1 << random.randomInt(3)
	if random.randomInt(4) == 0 {
		shapeDef.Filter.MaskBits = 0x5
	} else {
		shapeDef.Filter.MaskBits = DefaultMaskBits
	}

	shapeCount := 1 + random.randomInt(2)
	for i := 0; i < shapeCount; i++ {
		if random.randomInt(2) == 0 {
			sphere := Sphere{Center: Vec3{random.randomFloat(-1.0, 1.0), 0.0, 0.0}, Radius: random.randomFloat(0.2, 1.5)}
			CreateSphereShape(bodyId, &shapeDef, &sphere)
		} else {
			CreateHullShape(bodyId, &shapeDef, &context.box.Base)
		}
	}

	context.slots[slot].bodyId = bodyId
	context.slots[slot].active = true
}

func runBroadPhaseStress(t *testing.T, workerCount int, seed uint32, enableSleep bool) bool {
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = uint32(workerCount)
	worldDef.EnableSleep = enableSleep
	worldDef.Gravity = Vec3Zero
	worldId := CreateWorld(&worldDef)

	var context bpStressContext
	context.worldId = worldId
	context.random.seed = seed
	context.origin = Pos{-1900.0, 0.0, 1330.0}
	context.extent = 12.0
	context.box = MakeBoxHull(0.95, 0.6, 2.2)

	tile := CreateGrid(65, 65, Vec3{16.0, 1.0, 16.0}, false)
	for i := 0; i < bpTileCount; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = StaticBody
		bodyDef.Position = Pos{-3072.0 + 1024.0*float32(i%3), -30.0, 1024.0 * float32(i/3)}
		tileId := CreateBody(worldId, &bodyDef)
		shapeDef := DefaultShapeDef()
		shapeDef.EnableSpeculativeContact = false
		CreateHeightFieldShape(tileId, &shapeDef, tile)
	}

	var staticIds [bpStaticCount]BodyId
	grid := CreateGrid(5, 5, Vec3{2.0, 1.0, 2.0}, false)
	staticBox := MakeBoxHull(3.0, 0.5, 3.0)
	for i := 0; i < bpStaticCount; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = StaticBody
		bodyDef.Position = bpRandomPosition(&context)
		staticIds[i] = CreateBody(worldId, &bodyDef)

		shapeDef := DefaultShapeDef()
		shapeDef.InvokeContactCreation = (i % 4) == 0
		shapeDef.EnableSpeculativeContact = (i % 2) == 0

		if i%3 == 0 {
			CreateHeightFieldShape(staticIds[i], &shapeDef, grid)
		} else {
			CreateHullShape(staticIds[i], &shapeDef, &staticBox.Base)
		}
	}

	for i := 0; i < bpMaxBodies; i++ {
		if context.random.randomInt(4) != 0 {
			bpCreateSlotBody(&context, i)
		}
	}

	const timeStep float32 = 1.0 / 60.0
	const stepCount = 400

	for step := 0; step < stepCount; step++ {
		random := &context.random

		mutationCount := random.randomInt(4)
		for m := 0; m < mutationCount; m++ {
			slot := random.randomInt(bpMaxBodies)
			body := &context.slots[slot]
			action := random.randomInt(12)

			if !body.active {
				if action < 6 {
					bpCreateSlotBody(&context, slot)
				}
				continue
			}

			switch action {
			case 0:
				DestroyBody(body.bodyId)
				body.active = false

			case 1, 2:
				BodySetTransform(body.bodyId, bpRandomPosition(&context), QuatIdentity)

			case 3:
				BodySetLinearVelocity(body.bodyId, bpRandomVelocity(&context))

			case 4:
				BodyDisable(body.bodyId)

			case 5:
				BodyEnable(body.bodyId)

			case 6:
				BodySetBullet(body.bodyId, random.randomInt(2) == 0)

			case 7:
				types := [3]BodyType{StaticBody, KinematicBody, DynamicBody}
				BodySetType(body.bodyId, types[random.randomInt(3)])
				if BodyGetType(body.bodyId) != StaticBody {
					BodySetLinearVelocity(body.bodyId, bpRandomVelocity(&context))
				}

			case 8:
				if context.jointCount < 4 {
					otherSlot := random.randomInt(bpMaxBodies)
					other := &context.slots[otherSlot]
					if otherSlot != slot && other.active && BodyGetType(body.bodyId) == DynamicBody &&
						BodyGetType(other.bodyId) == DynamicBody {
						jointDef := DefaultWeldJointDef()
						jointDef.Base.BodyIdA = body.bodyId
						jointDef.Base.BodyIdB = other.bodyId
						jointDef.Base.CollideConnected = false
						context.joints[context.jointCount] = CreateWeldJoint(worldId, &jointDef)
						context.jointCount++
					}
				} else {
					jointId := context.joints[random.randomInt(context.jointCount)]
					if JointIsValid(jointId) {
						JointSetCollideConnected(jointId, random.randomInt(2) == 0)
					}
				}

			case 9:
				staticIndex := random.randomInt(bpStaticCount)
				BodySetTransform(staticIds[staticIndex], bpRandomPosition(&context), QuatIdentity)

			case 10:
				WorldRebuildStaticTree(worldId)
			}
		}

		for j := 0; j < context.jointCount; {
			if !JointIsValid(context.joints[j]) {
				context.joints[j] = context.joints[context.jointCount-1]
				context.jointCount -= 1
			} else {
				j += 1
			}
		}

		for i := 0; i < bpMaxBodies; i++ {
			body := &context.slots[i]
			if !body.active || !BodyIsEnabled(body.bodyId) {
				continue
			}

			p := BodyGetPosition(body.bodyId)
			d := SubPos(p, context.origin)
			if AbsFloat(d.X) > 2.0*context.extent || AbsFloat(d.Y) > 2.0*context.extent ||
				AbsFloat(d.Z) > 2.0*context.extent {
				BodySetTransform(body.bodyId, bpRandomPosition(&context), QuatIdentity)
				BodySetLinearVelocity(body.bodyId, bpRandomVelocity(&context))
			}
		}

		WorldStep(worldId, timeStep, 4)

		WorldStep(worldId, 0.0, 1)

		if !bpCheckPairSet(t, worldId) {
			t.Logf("  workers=%d seed=%d sleep=%v step=%d", workerCount, seed, enableSleep, step)
			DestroyWorld(worldId)
			DestroyHeightField(grid)
			DestroyHeightField(tile)
			return false
		}
	}

	DestroyWorld(worldId)
	DestroyHeightField(grid)
	DestroyHeightField(tile)
	return true
}

func broadPhaseStressTest(t *testing.T) {
	seeds := [3]uint32{12345, 0xC0FFEE, 777}
	for i := 0; i < 3; i++ {
		testEnsure(t, runBroadPhaseStress(t, 1, seeds[i], false), "RunBroadPhaseStress 1 worker")
		testEnsure(t, runBroadPhaseStress(t, 4, seeds[i], false), "RunBroadPhaseStress 4 workers")
		testEnsure(t, runBroadPhaseStress(t, 3, seeds[i], true), "RunBroadPhaseStress 3 workers sleep")
	}
}

func runStaticRebuildKeepsMarks(t *testing.T, useInvoke bool) {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3Zero
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{0.0, 1.0, 0.0}
	sphereId := CreateBody(worldId, &bodyDef)
	shapeDef := DefaultShapeDef()
	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
	CreateSphereShape(sphereId, &shapeDef, &sphere)

	bodyDef.Type = StaticBody
	bodyDef.Position = Pos{100.0, 0.0, 0.0}
	groundId := CreateBody(worldId, &bodyDef)
	box := MakeBoxHull(2.0, 0.5, 2.0)
	if !useInvoke {
		CreateHullShape(groundId, &shapeDef, &box.Base)
	}

	for i := 0; i < 3; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	BodySetTransform(groundId, PosZero, QuatIdentity)
	if useInvoke {
		invokeDef := DefaultShapeDef()
		invokeDef.InvokeContactCreation = true
		CreateHullShape(groundId, &invokeDef, &box.Base)
	}

	WorldRebuildStaticTree(worldId)
	WorldStep(worldId, 1.0/60.0, 4)

	testEnsure(t, BodyGetContactCapacity(sphereId) == 1, "BodyGetContactCapacity(sphereId) == 1")

	DestroyWorld(worldId)
}

func staticRebuildKeepsMarks(t *testing.T) {
	runStaticRebuildKeepsMarks(t, false)
	runStaticRebuildKeepsMarks(t, true)
}

func TestBroadPhase(t *testing.T) {
	SetAssertFcn(b3DefaultAssertFcn)

	t.Run("StaticRebuildKeepsMarks", staticRebuildKeepsMarks)
	t.Run("BroadPhaseStressTest", broadPhaseStressTest)
}
