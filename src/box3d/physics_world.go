// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"unsafe"
)

var b3Worlds [MaxWorlds]b3World
var b3WorldPoolMu sync.Mutex
var b3WorldCount atomic.Int32
var b3MaxWorldCount int

func b3ArrayByteCount[T any](a *b3Array[T]) int {
	var zero T
	return a.capacity() * int(unsafe.Sizeof(zero))
}

func b3AddHullToDatabase(world *b3World, src *HullData) *HullData {
	database := world.hullDatabase

	// Compare by content to de-duplicate. Not trusting the hash.
	entry := b3HullMapGet(database, src)
	if entry != nil {
		// Bump reference count.
		entry.Val += 1
		return entry.Key
	}

	clone := CloneHull(src)
	b3Assert(clone != nil, "clone != nil")

	// Start with reference count of 1.
	b3HullMapInsert(database, clone, 1)
	return clone
}

func b3AddOwnedHullToDatabase(world *b3World, owned *HullData) *HullData {
	database := world.hullDatabase

	entry := b3HullMapGet(database, owned)
	if entry != nil {
		entry.Val += 1
		DestroyHull(owned)
		return entry.Key
	}

	// Take ownership of input hull.
	b3HullMapInsert(database, owned, 1)
	return owned
}

func b3RemoveHullFromDatabase(world *b3World, data *HullData) {
	database := world.hullDatabase

	entry := b3HullMapGet(database, data)
	b3Assert(entry != nil, "hull present in database")

	entry.Val -= 1
	if entry.Val == 0 {
		owned := entry.Key
		b3HullMapErase(database, owned)
		DestroyHull(owned)
	}
}

func b3GetUnlockedWorldFromId(id WorldId) *b3World {
	b3Assert(1 <= int(id.Index1) && int(id.Index1) <= MaxWorlds, "1 <= id.Index1 && id.Index1 <= MaxWorlds")
	world := &b3Worlds[int(id.Index1)-1]
	b3Assert(int(id.Index1) == int(world.worldId)+1, "id.Index1 == world.worldId + 1")
	b3Assert(id.Generation == world.generation, "id.Generation == world.generation")

	// A world accessed from an id should not be locked.
	if world.locked {
		b3Assert(false, "world is locked")
		return nil
	}
	return world
}

func b3GetWorldFromId(id WorldId) *b3World {
	b3Assert(1 <= int(id.Index1) && int(id.Index1) <= MaxWorlds, "1 <= id.Index1 && id.Index1 <= MaxWorlds")
	world := &b3Worlds[int(id.Index1)-1]
	b3Assert(int(id.Index1) == int(world.worldId)+1, "id.Index1 == world.worldId + 1")
	b3Assert(id.Generation == world.generation, "id.Generation == world.generation")
	return world
}

func b3GetWorld(index int) *b3World {
	b3Assert(0 <= index && index < MaxWorlds, "0 <= index && index < MaxWorlds")
	world := &b3Worlds[index]
	b3Assert(int(world.worldId) == index, "world.worldId == index")
	return world
}

func b3GetUnlockedWorld(index int) *b3World {
	b3Assert(0 <= index && index < MaxWorlds, "0 <= index && index < MaxWorlds")
	world := &b3Worlds[index]
	b3Assert(int(world.worldId) == index, "world.worldId == index")
	if world.locked {
		b3Assert(false, "world is locked")
		return nil
	}

	return world
}

func b3DefaultAddTaskFcn(task TaskCallback, taskContext any, userContext any, taskType TaskType) any {
	_ = userContext
	_ = taskType
	task(taskContext)
	return nil
}

func b3DefaultFinishTaskFcn(userTask any, userContext any) {
	_ = userTask
	_ = userContext
}

func b3DefaultFrictionCallback(frictionA float32, materialA uint64, frictionB float32, materialB uint64) float32 {
	_ = materialA
	_ = materialB
	return b3Sqrtf(frictionA * frictionB)
}

func b3DefaultRestitutionCallback(restitutionA float32, materialA uint64, restitutionB float32, materialB uint64) float32 {
	_ = materialA
	_ = materialB
	return MaxFloat(restitutionA, restitutionB)
}

func b3CreateWorkerContexts(world *b3World) {
	world.taskContexts.resize(world.workerCount)
	clear(world.taskContexts.data)

	world.sensorTaskContexts.resize(world.workerCount)
	clear(world.sensorTaskContexts.data)

	for i := 0; i < world.workerCount; i++ {
		world.taskContexts.data[i].sensorHits.reserve(8)
		world.taskContexts.data[i].pairKeys.reserve(64)
		world.taskContexts.data[i].contactStateBitSet = b3CreateBitSet(1024)
		world.taskContexts.data[i].hitEventBitSet = b3CreateBitSet(1024)
		world.taskContexts.data[i].hasHitEvents = false
		world.taskContexts.data[i].jointStateBitSet = b3CreateBitSet(1024)
		world.taskContexts.data[i].awakeIslandBitSet = b3CreateBitSet(256)
		world.taskContexts.data[i].splitIslandId = NullIndex

		world.sensorTaskContexts.data[i].eventBits = b3CreateBitSet(128)
	}
}

func b3DestroyWorkerContexts(world *b3World) {
	for i := 0; i < world.workerCount; i++ {
		world.taskContexts.data[i].sensorHits.destroy()
		world.taskContexts.data[i].pairKeys.destroy()
		b3DestroyBitSet(&world.taskContexts.data[i].contactStateBitSet)
		b3DestroyBitSet(&world.taskContexts.data[i].hitEventBitSet)
		b3DestroyBitSet(&world.taskContexts.data[i].jointStateBitSet)
		b3DestroyBitSet(&world.taskContexts.data[i].awakeIslandBitSet)

		b3DestroyBitSet(&world.sensorTaskContexts.data[i].eventBits)
	}

	world.taskContexts.destroy()
	world.sensorTaskContexts.destroy()
}

// CreateWorld creates a world for rigid body simulation.
func CreateWorld(def *WorldDef) WorldId {
	b3Assert(def != nil && def.internalValue == b3SecretCookie, "def.internalValue == b3SecretCookie")
	if !IsValidVec3(def.Gravity) {
		b3Log("invalid input: IsValidVec3(def.Gravity) in CreateWorld\n")
		b3Assert(false, "IsValidVec3(def.Gravity)")
		return NullWorldId
	}
	if !IsValidFloat(def.RestitutionThreshold) {
		b3Log("invalid input: IsValidFloat(def.RestitutionThreshold) in CreateWorld\n")
		b3Assert(false, "IsValidFloat(def.RestitutionThreshold)")
		return NullWorldId
	}
	if def.RestitutionIterations < 0 {
		b3Log("invalid input: def.RestitutionIterations >= 0 in CreateWorld\n")
		b3Assert(false, "def.RestitutionIterations >= 0")
		return NullWorldId
	}
	if !IsValidFloat(def.HitEventThreshold) {
		b3Log("invalid input: IsValidFloat(def.HitEventThreshold) in CreateWorld\n")
		b3Assert(false, "IsValidFloat(def.HitEventThreshold)")
		return NullWorldId
	}
	if !IsValidFloat(def.ContactHertz) {
		b3Log("invalid input: IsValidFloat(def.ContactHertz) in CreateWorld\n")
		b3Assert(false, "IsValidFloat(def.ContactHertz)")
		return NullWorldId
	}
	if !IsValidFloat(def.ContactDampingRatio) {
		b3Log("invalid input: IsValidFloat(def.ContactDampingRatio) in CreateWorld\n")
		b3Assert(false, "IsValidFloat(def.ContactDampingRatio)")
		return NullWorldId
	}
	if !IsValidFloat(def.ContactSpeed) {
		b3Log("invalid input: IsValidFloat(def.ContactSpeed) in CreateWorld\n")
		b3Assert(false, "IsValidFloat(def.ContactSpeed)")
		return NullWorldId
	}
	if !(IsValidFloat(def.MaximumLinearSpeed) && def.MaximumLinearSpeed > 0.0) {
		b3Log("invalid input: IsValidFloat(def.MaximumLinearSpeed) && def.MaximumLinearSpeed > 0.0 in CreateWorld\n")
		b3Assert(false, "IsValidFloat(def.MaximumLinearSpeed) && def.MaximumLinearSpeed > 0.0")
		return NullWorldId
	}
	if !IsValidFloat(def.IsotropicInertiaTolerance) {
		b3Log("invalid input: IsValidFloat(def.IsotropicInertiaTolerance) in CreateWorld\n")
		b3Assert(false, "IsValidFloat(def.IsotropicInertiaTolerance)")
		return NullWorldId
	}

	b3Assert(LinearSlop() <= MeshRestOffset(), "LinearSlop() <= MeshRestOffset()")
	b3Assert(MeshRestOffset() < SpeculativeDistance(), "MeshRestOffset() < SpeculativeDistance()")

	b3WorldPoolMu.Lock()
	worldId := NullIndex
	for i := 0; i < MaxWorlds; i++ {
		if !b3Worlds[i].inUse {
			worldId = i
			break
		}
	}

	if worldId == NullIndex {
		b3WorldPoolMu.Unlock()
		b3Log("MaxWorlds of %d exceeded!!!", MaxWorlds)
		b3Assert(worldId != NullIndex, "worldId != NullIndex")
		return NullWorldId
	}

	oldCount := int(b3WorldCount.Add(1) - 1)
	b3MaxWorldCount = MaxInt(b3MaxWorldCount, oldCount+1)

	b3InitializeContactRegisters()

	world := &b3Worlds[worldId]
	revision := world.generation

	*world = b3World{}

	world.simdWidth = b3GetSIMDWidth()

	world.worldId = uint16(worldId)
	world.generation = revision
	world.inUse = true
	b3WorldPoolMu.Unlock()

	world.stack = b3CreateStack(2048)

	world.manifoldAllocatorMutex = b3CreateMutex()

	b3CreateBroadPhase(&world.broadPhase, &def.Capacity)
	b3CreateGraph(&world.constraintGraph, 16)

	// pools
	world.bodyIdPool = b3CreateIdPool()

	bodyCapacity := MaxInt(16, def.Capacity.StaticBodyCount+def.Capacity.DynamicBodyCount)
	world.bodies.reserve(bodyCapacity)
	world.sleepingSets.reserve(8)

	// add empty static, active, and disabled body sets
	world.solverSetIdPool = b3CreateIdPool()

	// static set
	{
		set := b3SolverSet{setIndex: b3AllocId(&world.solverSetIdPool)}
		world.fixedSets[set.setIndex] = set
		b3GetSolverSet(world, b3StaticSet).bodySims.reserve(MaxInt(16, def.Capacity.StaticBodyCount))
		b3Assert(b3GetSolverSet(world, b3StaticSet).setIndex == b3StaticSet, "static set index")
	}

	// disabled set
	{
		set := b3SolverSet{setIndex: b3AllocId(&world.solverSetIdPool)}
		world.fixedSets[set.setIndex] = set
		b3Assert(b3GetSolverSet(world, b3DisabledSet).setIndex == b3DisabledSet, "disabled set index")
	}

	// awake set
	{
		set := b3SolverSet{setIndex: b3AllocId(&world.solverSetIdPool)}
		world.fixedSets[set.setIndex] = set
		b3GetSolverSet(world, b3AwakeSet).bodySims.reserve(MaxInt(16, def.Capacity.DynamicBodyCount))
		b3GetSolverSet(world, b3AwakeSet).bodyStates.reserve(MaxInt(16, def.Capacity.DynamicBodyCount))
		b3GetSolverSet(world, b3AwakeSet).contactIndices.reserve(MaxInt(16, def.Capacity.ContactCount))
		b3Assert(b3GetSolverSet(world, b3AwakeSet).setIndex == b3AwakeSet, "awake set index")
	}

	world.shapeIdPool = b3CreateIdPool()

	shapeCapacity := MaxInt(16, def.Capacity.StaticShapeCount+def.Capacity.DynamicShapeCount)
	world.shapes.reserve(shapeCapacity)
	world.fatAABBs.reserve(shapeCapacity)

	world.hullDatabase = &b3HullMap{}
	b3HullMapInit(world.hullDatabase)

	world.names = b3CreateNameCache()

	world.contactIdPool = b3CreateIdPool()
	world.contacts.reserve(MaxInt(16, def.Capacity.ContactCount))

	world.jointIdPool = b3CreateIdPool()
	world.joints.reserve(16)

	world.islandIdPool = b3CreateIdPool()
	world.islands.reserve(MaxInt(16, def.Capacity.DynamicBodyCount))

	world.sensors.reserve(4)

	world.bodyMoveEvents.reserve(4)
	world.sensorBeginEvents.reserve(4)
	world.sensorEndEvents[0].reserve(4)
	world.sensorEndEvents[1].reserve(4)
	world.contactBeginEvents.reserve(4)
	world.contactEndEvents[0].reserve(4)
	world.contactEndEvents[1].reserve(4)
	world.contactHitEvents.reserve(4)
	world.jointEvents.reserve(4)
	world.endEventArrayIndex = 0

	world.stepIndex = 0
	world.splitIslandId = NullIndex
	world.gravity = def.Gravity
	world.hitEventThreshold = def.HitEventThreshold
	world.restitutionThreshold = def.RestitutionThreshold
	world.restitutionIterations = ClampInt(def.RestitutionIterations, 0, MaxRestitutionIterations)
	world.enableRestitutionPropagation = def.EnableRestitutionPropagation
	world.maxLinearSpeed = def.MaximumLinearSpeed
	world.isotropicInertiaTolerance = ClampFloat(def.IsotropicInertiaTolerance, 0.0, 1.0)
	world.contactSpeed = def.ContactSpeed
	world.contactHertz = def.ContactHertz
	world.contactDampingRatio = def.ContactDampingRatio
	world.contactRecycleDistance = ContactRecycleDistance()

	if def.FrictionCallback == nil {
		world.frictionCallback = b3DefaultFrictionCallback
	} else {
		world.frictionCallback = def.FrictionCallback
	}

	if def.RestitutionCallback == nil {
		world.restitutionCallback = b3DefaultRestitutionCallback
	} else {
		world.restitutionCallback = def.RestitutionCallback
	}

	world.enableSleep = def.EnableSleep
	world.locked = false
	world.enableWarmStarting = true
	world.enableContinuous = def.EnableContinuous
	world.enableSpeculative = true
	world.useScheduler = false
	world.userData = def.UserData

	if def.WorkerCount > 0 && def.EnqueueTask != nil {
		// External task system
		world.workerCount = MinInt(int(def.WorkerCount), MaxWorkers)
		world.enqueueTaskFcn = def.EnqueueTask
		world.finishTaskFcn = def.FinishTask
		world.userTaskContext = def.UserTaskContext
		world.scheduler = nil
	} else if def.WorkerCount > 1 {
		// Built-in scheduler, created on the first WorldStep
		world.workerCount = MinInt(int(def.WorkerCount), MaxWorkers)
		world.useScheduler = true
		world.scheduler = nil
		world.enqueueTaskFcn = b3SchedulerEnqueueTask
		world.finishTaskFcn = b3SchedulerFinishTask
		world.userTaskContext = nil
	} else {
		// Serial fallback
		world.workerCount = 1
		world.enqueueTaskFcn = b3DefaultAddTaskFcn
		world.finishTaskFcn = b3DefaultFinishTaskFcn
		world.userTaskContext = nil
		world.scheduler = nil
	}

	b3CreateWorkerContexts(world)

	world.stepContext = &b3StepContext{}

	if world.finishTaskFcn == nil {
		world.stepContext.batchSemaphore = b3CreateSemaphore(0)
		world.stepContext.treeSemaphore = b3CreateSemaphore(0)
	}

	world.debugBodySet = b3CreateBitSet(256)
	world.debugJointSet = b3CreateBitSet(256)
	world.debugContactSet = b3CreateBitSet(256)
	world.debugIslandSet = b3CreateBitSet(256)
	world.createDebugShape = def.CreateDebugShape
	world.destroyDebugShape = def.DestroyDebugShape
	world.userDebugShapeContext = def.UserDebugShapeContext

	// add one to worldId so that 0 represents a null WorldId
	return WorldId{Index1: uint16(worldId + 1), Generation: world.generation}
}

// DestroyWorld destroys a world.
func DestroyWorld(worldId WorldId) {
	b3WorldCount.Add(-1)

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	world.locked = true

	// Detach any recording before teardown. The user owns and frees the recording buffer.
	b3StopRecordingInternal(world)

	if world.scheduler != nil {
		b3DestroyScheduler(world.scheduler)
		world.scheduler = nil
	}

	if world.stepContext.batchSemaphore != nil {
		b3DestroySemaphore(world.stepContext.batchSemaphore)
		b3DestroySemaphore(world.stepContext.treeSemaphore)
	}

	world.stepContext = nil

	b3DestroyBitSet(&world.debugBodySet)
	b3DestroyBitSet(&world.debugJointSet)
	b3DestroyBitSet(&world.debugContactSet)
	b3DestroyBitSet(&world.debugIslandSet)

	b3DestroyWorkerContexts(world)

	world.bodyMoveEvents.destroy()
	world.sensorBeginEvents.destroy()
	world.sensorEndEvents[0].destroy()
	world.sensorEndEvents[1].destroy()
	world.contactBeginEvents.destroy()
	world.contactEndEvents[0].destroy()
	world.contactEndEvents[1].destroy()
	world.contactHitEvents.destroy()
	world.jointEvents.destroy()

	sensorCount := world.sensors.count()
	for i := 0; i < sensorCount; i++ {
		world.sensors.data[i].hits.destroy()
		world.sensors.data[i].overlaps1.destroy()
		world.sensors.data[i].overlaps2.destroy()
	}

	world.sensors.destroy()
	world.bodies.destroy()

	shapeCapacity := world.shapes.count()
	shapes := world.shapes.data
	for i := 0; i < shapeCapacity; i++ {
		shape := &shapes[i]
		if shape.id != NullIndex {
			b3DestroyShapeAllocations(world, shape)
		}
	}

	contactCapacity := world.contacts.count()
	contacts := world.contacts.data
	for i := 0; i < contactCapacity; i++ {
		contact := &contacts[i]
		if contact.contactId != NullIndex {
			if (contact.flags & b3SimMeshContact) != 0 {
				contact.meshContact.triangleCache.destroy()
			}
		}
	}

	// Destroying every shape above released all hull references, so the database is empty.
	b3Assert(b3HullMapSize(world.hullDatabase) == 0, "hull database empty")
	b3HullMapCleanup(world.hullDatabase)
	world.hullDatabase = nil

	b3DestroyNameCache(&world.names)

	world.shapes.destroy()
	world.fatAABBs.destroy()
	world.contacts.destroy()
	world.joints.destroy()

	for i := 0; i < world.islands.count(); i++ {
		world.islands.data[i].bodies.destroy()
		world.islands.data[i].contacts.destroy()
		world.islands.data[i].joints.destroy()
	}
	world.islands.destroy()

	// Destroy solver sets
	setCapacity := b3GetSolverSetCount(world)
	for i := 0; i < setCapacity; i++ {
		set := b3GetSolverSet(world, i)
		if set.setIndex != NullIndex {
			b3DestroySolverSet(world, i)
		}
	}

	world.sleepingSets.destroy()

	b3DestroyGraph(&world.constraintGraph)
	b3DestroyBroadPhase(&world.broadPhase)

	b3DestroyIdPool(&world.bodyIdPool)
	b3DestroyIdPool(&world.shapeIdPool)
	b3DestroyIdPool(&world.contactIdPool)
	b3DestroyIdPool(&world.jointIdPool)
	b3DestroyIdPool(&world.islandIdPool)
	b3DestroyIdPool(&world.solverSetIdPool)

	b3DestroyMutex(world.manifoldAllocatorMutex)

	b3DestroyStack(&world.stack)

	// Wipe world but preserve generation
	b3WorldPoolMu.Lock()
	generation := world.generation
	*world = b3World{}
	world.generation = generation + 1
	b3WorldPoolMu.Unlock()
}

// GetWorldCount returns the current number of worlds.
func GetWorldCount() int {
	return int(b3WorldCount.Load())
}

// GetMaxWorldCount returns the maximum number of simultaneous worlds that have been created.
func GetMaxWorldCount() int {
	return b3MaxWorldCount
}

func b3ResolveContactBodySim(world *b3World, awakeSims, staticSims []b3BodySim, encodedIndex, bodyId int) *b3BodySim {
	if encodedIndex >= 0 {
		return &awakeSims[encodedIndex]
	}

	if b3IsStaticSimIndex(encodedIndex) {
		return &staticSims[-encodedIndex-2]
	}

	body := &world.bodies.data[bodyId]
	set := b3GetSolverSet(world, body.setIndex)
	return &set.bodySims.data[body.localIndex]
}

func b3CollideTask(startIndex, endIndex, workerIndex int, context any) {
	stepContext := context.(*b3StepContext)
	world := stepContext.world
	graph := &world.constraintGraph
	taskContext := &world.taskContexts.data[workerIndex]
	contactIndices := stepContext.awakeContactIndices
	contacts := world.contacts.data
	shapes := world.shapes.data
	fatAABBs := world.fatAABBs.data
	awakeSims := b3GetSolverSet(world, b3AwakeSet).bodySims.data
	staticSims := b3GetSolverSet(world, b3StaticSet).bodySims.data

	b3Assert(startIndex < endIndex, "startIndex < endIndex")

	recycleDistance := world.contactRecycleDistance
	speculativeDistance := SpeculativeDistance()
	recycleDistanceNonTouching := MinFloat(recycleDistance, speculativeDistance)

	for i := startIndex; i < endIndex; i++ {
		contactIndex := contactIndices[i]
		b3Assert(contactIndex < world.contacts.count(), "contactIndex < world.contacts.count()")

		contact := &contacts[contactIndex]
		b3Validate(contact.contactId == contactIndex, "contact.contactId == contactIndex")

		shapeIdA := contact.shapeIdA
		shapeIdB := contact.shapeIdB

		// Do proxies still overlap?
		overlap := AABBOverlaps(fatAABBs[shapeIdA], fatAABBs[shapeIdB])
		if !overlap {
			// This contact will be destroyed
			contact.flags |= b3SimDisjoint
			contact.flags &^= b3SimTouchingFlag
			b3SetBit(&taskContext.contactStateBitSet, uint32(contactIndex))
			continue
		}

		shapeA := &shapes[shapeIdA]
		shapeB := &shapes[shapeIdB]

		// Update contact respecting shape/body order (A,B)
		encodedA := contact.encodedBodySimA
		encodedB := contact.encodedBodySimB
		bodySimA := b3ResolveContactBodySim(world, awakeSims, staticSims, encodedA, contact.edges[0].bodyId)
		bodySimB := b3ResolveContactBodySim(world, awakeSims, staticSims, encodedB, contact.edges[1].bodyId)

		wasTouching := (contact.flags & b3SimTouchingFlag) != 0

		transformA := bodySimA.transform
		transformB := bodySimB.transform

		// This is really just needed for mesh collision to prevent tunneling.
		isFast := ((bodySimA.flags | bodySimB.flags) & b3IsFast) != 0

		recycleTolerance := recycleDistanceNonTouching
		if wasTouching {
			recycleTolerance = recycleDistance
		}

		// Contact recycling optimization.
		if !isFast && recycleDistance > 0.0 && (contact.flags&b3RelativeTransformValid) != 0 &&
			(contact.flags&b3ContactRecycleFlag) != 0 {
			angleA := DotQuat(transformA.Q, contact.cachedRotationA)
			angleB := DotQuat(transformB.Q, contact.cachedRotationB)
			angularDistance := MinFloat(angleA*angleA, angleB*angleB)

			xf := InvMulWorldTransforms(transformA, transformB)
			xfc := contact.cachedRelativePose
			maxExtentA := Vec3Zero
			if !b3IsStaticSimIndex(encodedA) {
				maxExtentA = bodySimA.maxExtent
			}
			maxExtentB := Vec3Zero
			if !b3IsStaticSimIndex(encodedB) {
				maxExtentB = bodySimB.maxExtent
			}
			maxExtent := Max(maxExtentA, maxExtentB)

			// Variation of Conservative Advancement
			// distance + 2 * length(modified_cross(|qr.v|, maxExtent)) < recycleTolerance.
			// 2*|qr.v| == 2*|sin(theta/2)| ~= theta for small angles.
			distSquared := DistanceSquared(xf.P, xfc.P)

			if angularDistance > ContactRecycleAngularDist && distSquared < recycleTolerance*recycleTolerance {
				distance := b3Sqrtf(distSquared)
				slack := recycleTolerance - distance

				qr := InvMulQuat(xfc.Q, xf.Q)
				arc := b3ModifiedCross(Abs(qr.V), maxExtent)

				arcSq := 4.0 * LengthSquared(arc)
				if arcSq < slack*slack {
					dqA := MulQuat(transformA.Q, Conjugate(contact.cachedRotationA))
					dqB := MulQuat(transformB.Q, Conjugate(contact.cachedRotationB))
					matrixA := MakeMatrixFromQuat(dqA)
					matrixB := MakeMatrixFromQuat(dqB)

					// Minimize round-off
					dc := SubPos(bodySimB.center, bodySimA.center)

					manifoldCount := contact.manifoldCount
					for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
						manifold := &contact.manifolds[manifoldIndex]
						normal := manifold.Normal

						pointCount := manifold.PointCount
						for pointIndex := 0; pointIndex < pointCount; pointIndex++ {
							// Keep anchors but update separation, same as sub-stepping. This eliminates jitter.
							mp := &manifold.Points[pointIndex]
							rA := MulMV(matrixA, mp.AnchorA)
							rB := MulMV(matrixB, mp.AnchorB)
							dp := Add(dc, Sub(rB, rA))
							mp.Separation = mp.BaseSeparation + Dot(dp, normal)
							mp.NormalVelocity = 0.0
							mp.Persisted = true
						}
					}

					// Diagnostics
					taskContext.recycledContactCount += 1
					bucketIndex := MinInt(manifoldCount, MaxManifolds)
					if bucketIndex > 0 {
						taskContext.manifoldCounts[bucketIndex-1] += 1
					}

					// Contact is recycled. This also skips updating other aspects of the contact
					// such as material parameters.
					continue
				}
			}
		}

		// Caching for contact recycling.
		contact.cachedRotationA = transformA.Q
		contact.cachedRotationB = transformB.Q
		contact.cachedRelativePose = InvMulWorldTransforms(transformA, transformB)
		contact.flags |= b3RelativeTransformValid

		// This updates solid contacts
		touching := b3UpdateContact(world, workerIndex, contact, shapeA, bodySimA.localCenter,
			transformA, shapeB, bodySimB.localCenter, transformB, isFast)

		bucketIndex := MinInt(contact.manifoldCount, MaxManifolds)
		if bucketIndex > 0 {
			taskContext.manifoldCounts[bucketIndex-1] += 1
		}

		// Update the mesh contact spec
		if touching && wasTouching && (contact.flags&b3SimMeshContact) != 0 {
			b3Assert(contact.colorIndex != NullIndex, "contact.colorIndex != NullIndex")
			b3Assert(0 <= contact.colorIndex && contact.colorIndex < GraphColorCount, "valid colorIndex")
			color := &graph.colors[contact.colorIndex]
			spec := &color.contacts.data[contact.localIndex]
			spec.manifoldCount = uint16(contact.manifoldCount)
		}

		// State changes that affect island connectivity. Also affects contact events.
		if touching && !wasTouching {
			contact.flags |= b3SimStartedTouching
			b3SetBit(&taskContext.contactStateBitSet, uint32(contactIndex))
		} else if !touching && wasTouching {
			contact.flags |= b3SimStoppedTouching
			b3SetBit(&taskContext.contactStateBitSet, uint32(contactIndex))
		}

		if touching {
			manifoldCount := contact.manifoldCount
			for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
				manifold := &contact.manifolds[manifoldIndex]
				pointCount := manifold.PointCount
				for pointIndex := 0; pointIndex < pointCount; pointIndex++ {
					// Cache separation
					mp := &manifold.Points[pointIndex]
					mp.BaseSeparation = mp.Separation
				}
			}
		}
	}
}

func b3AddNonTouchingContact(world *b3World, contact *b3Contact) {
	b3Assert(contact.setIndex == b3AwakeSet, "contact.setIndex == b3AwakeSet")
	set := b3GetSolverSet(world, b3AwakeSet)
	contact.colorIndex = NullIndex
	contact.localIndex = set.contactIndices.count()
	set.contactIndices.push(contact.contactId)
}

func b3RemoveNonTouchingContact(world *b3World, setIndex, localIndex int) {
	set := b3GetSolverSet(world, setIndex)
	movedIndex := set.contactIndices.removeSwap(localIndex)
	if movedIndex != NullIndex {
		movedContactIndex := set.contactIndices.data[localIndex]
		movedContact := &world.contacts.data[movedContactIndex]
		b3Assert(movedContact.setIndex == setIndex, "movedContact.setIndex == setIndex")
		b3Assert(movedContact.colorIndex == NullIndex, "movedContact.colorIndex == NullIndex")
		b3Assert(movedContact.localIndex == movedIndex, "movedContact.localIndex == movedIndex")
		movedContact.localIndex = localIndex
	}
}

// Narrow-phase collision
func b3BeginCollide(context *b3StepContext) {
	world := context.world

	b3Assert(world.workerCount > 0, "world.workerCount > 0")

	// Gather contacts from all the graph colors into a single array for easier parallel-for
	touchingCount := 0

	graphColors := &world.constraintGraph.colors
	for i := 0; i < GraphColorCount; i++ {
		touchingCount += graphColors[i].convexContacts.count() + graphColors[i].contacts.count()
	}

	awakeSet := b3GetSolverSet(world, b3AwakeSet)
	nonTouchingCount := awakeSet.contactIndices.count()

	contactCount := touchingCount + nonTouchingCount
	context.collideContactCount = contactCount

	if contactCount == 0 {
		return
	}

	contactIndices := make([]int, contactCount)

	contactIndex := 0
	for i := 0; i < GraphColorCount; i++ {
		color := &graphColors[i]
		count := color.convexContacts.count()
		for j := 0; j < count; j++ {
			contactIndices[contactIndex] = color.convexContacts.data[j]
			contactIndex += 1
		}

		count = color.contacts.count()
		for j := 0; j < count; j++ {
			contactIndices[contactIndex] = color.contacts.data[j].contactId
			contactIndex += 1
		}
	}

	b3Assert(contactIndex == touchingCount, "contactIndex == touchingCount")

	if nonTouchingCount > 0 {
		copy(contactIndices[touchingCount:], awakeSet.contactIndices.data[:nonTouchingCount])
	}

	context.awakeContactIndices = contactIndices

	// Contact bit set on ids because contact pointers are unstable as they move between touching and not touching.
	contactIdCapacity := b3GetIdCapacity(&world.contactIdPool)
	for i := 0; i < world.workerCount; i++ {
		taskContext := &world.taskContexts.data[i]
		b3SetBitCountAndClear(&taskContext.contactStateBitSet, uint32(contactIdCapacity))
		taskContext.satCallCount = 0
		taskContext.satCacheHitCount = 0
		taskContext.recycledContactCount = 0
		taskContext.manifoldCounts = [MaxManifolds]int{}
	}

	// Task should take at least 40us on a 4GHz CPU (10K cycles)
	minRange := 20
	b3StageParallelFor(world, TaskCollide, b3CollideTask, contactCount, minRange, context)
}

func b3EndCollide(context *b3StepContext) {
	world := context.world

	if context.collideContactCount == 0 {
		return
	}

	context.awakeContactIndices = nil

	// Serially update contact state
	satMultiplier := 0
	if context.dt > 0.0 {
		satMultiplier = 1
	}

	// Bitwise OR all contact bits
	bitSet := &world.taskContexts.data[0].contactStateBitSet
	world.satCallCount = satMultiplier * world.taskContexts.data[0].satCallCount
	world.satCacheHitCount = satMultiplier * world.taskContexts.data[0].satCacheHitCount
	world.manifoldCounts = world.taskContexts.data[0].manifoldCounts

	for i := 1; i < world.workerCount; i++ {
		b3InPlaceUnion(bitSet, &world.taskContexts.data[i].contactStateBitSet)
		world.satCallCount += world.taskContexts.data[i].satCallCount
		world.satCacheHitCount += world.taskContexts.data[i].satCacheHitCount
		for j := 0; j < MaxManifolds; j++ {
			world.manifoldCounts[j] += world.taskContexts.data[i].manifoldCounts[j]
		}
	}

	endEventArrayIndex := world.endEventArrayIndex

	shapes := world.shapes.data
	worldId := world.worldId

	// Process contact state changes. Iterate over set bits
	for k := uint32(0); k < bitSet.blockCount; k++ {
		bits := bitSet.bits[k]
		for bits != 0 {
			ctz := b3CTZ64(bits)
			contactId := int(64*k + ctz)

			contact := &world.contacts.data[contactId]
			b3Assert(contact.setIndex == b3AwakeSet, "contact.setIndex == b3AwakeSet")

			shapeA := &shapes[contact.shapeIdA]
			shapeB := &shapes[contact.shapeIdB]
			shapeIdA := ShapeId{Index1: int32(shapeA.id + 1), World0: worldId, Generation: shapeA.generation}
			shapeIdB := ShapeId{Index1: int32(shapeB.id + 1), World0: worldId, Generation: shapeB.generation}
			contactFullId := ContactId{
				Index1:     int32(contactId + 1),
				World0:     worldId,
				Padding:    0,
				Generation: contact.generation,
			}
			flags := contact.flags

			if (flags & b3SimDisjoint) != 0 {
				// Bounding boxes no longer overlap
				b3DestroyContact(world, contact, false)
				contact = nil
			} else if (flags & b3SimStartedTouching) != 0 {
				b3Assert(contact.islandId == NullIndex, "contact.islandId == NullIndex")

				if (flags & b3ContactEnableContactEvents) != 0 {
					event := ContactBeginTouchEvent{ShapeIdA: shapeIdA, ShapeIdB: shapeIdB, ContactId: contactFullId}
					world.contactBeginEvents.push(event)
				}

				b3Assert(contact.manifoldCount > 0, "contact.manifoldCount > 0")
				b3Assert(contact.setIndex == b3AwakeSet, "contact.setIndex == b3AwakeSet")

				// Link first because this wakes colliding bodies and ensures the body sims
				// are in the correct place.
				contact.flags &^= b3SimStartedTouching
				contact.flags |= b3ContactTouchingFlag
				b3LinkContact(world, contact)

				// Make sure these didn't change
				b3Assert(contact.colorIndex == NullIndex, "contact.colorIndex == NullIndex")

				oldLocalIndex := contact.localIndex

				b3AddContactToGraph(world, contact)
				b3RemoveNonTouchingContact(world, b3AwakeSet, oldLocalIndex)
			} else if (flags & b3SimStoppedTouching) != 0 {
				contact.flags &^= b3SimStoppedTouching
				contact.flags &^= b3ContactTouchingFlag

				if (contact.flags & b3ContactEnableContactEvents) != 0 {
					event := ContactEndTouchEvent{ShapeIdA: shapeIdA, ShapeIdB: shapeIdB, ContactId: contactFullId}
					world.contactEndEvents[endEventArrayIndex].push(event)
				}

				b3Assert(contact.manifoldCount == 0, "contact.manifoldCount == 0")

				// Cache these here for the remove below
				colorIndex := contact.colorIndex
				localIndex := contact.localIndex

				b3UnlinkContact(world, contact)
				bodyIdA := contact.edges[0].bodyId
				bodyIdB := contact.edges[1].bodyId

				b3AddNonTouchingContact(world, contact)

				isMeshContact := (contact.flags & b3SimMeshContact) != 0
				b3RemoveContactFromGraph(world, bodyIdA, bodyIdB, colorIndex, localIndex, isMeshContact)
				contact = nil
			}

			// Clear the smallest set bit
			bits = bits & (bits - 1)
		}
	}

	b3ValidateSolverSets(world)
	b3ValidateContacts(world)
}

func b3PrepareStepContext(world *b3World, context *b3StepContext) {
	timeStep := context.dt
	context.subStepCount = MaxInt(1, context.subStepCount)

	if timeStep > 0.0 {
		context.invDt = 1.0 / timeStep
		context.h = timeStep / float32(context.subStepCount)
		context.invH = float32(context.subStepCount) * context.invDt
	} else {
		context.invDt = 0.0
		context.h = 0.0
		context.invH = 0.0
	}

	world.invH = context.invH
	world.invDt = context.invDt

	// Hertz values get reduced for large time steps
	contactHertz := MinFloat(world.contactHertz, 0.125*context.invH)
	context.contactSoftness = b3MakeSoft(contactHertz, world.contactDampingRatio, context.h)
	context.staticSoftness = b3MakeSoft(2.0*contactHertz, float32(0.5*world.contactDampingRatio), context.h)

	context.maxLinearVelocity = world.maxLinearSpeed
	context.enableWarmStarting = world.enableWarmStarting
}

func b3MakeTaskBatch(context *b3StepContext) TaskBatch {
	deferredCount := 0
	if context.batchTaskBase == 0 && context.tasks[0].Deferred {
		deferredCount = 1
	}
	context.pendingCount.Store(int32(context.batchTaskCount - deferredCount))

	var joinTasks []Task
	if context.joinTree {
		joinTasks = context.tasks[0:1]
	}

	return TaskBatch{
		Tasks:     context.tasks[context.batchTaskBase : context.batchTaskBase+context.batchTaskCount],
		JoinTasks: joinTasks,
	}
}

func b3LaunchTreeTask(context *b3StepContext, deferred bool) {
	b3Assert(context.treeStaged && !context.treeLaunched, "context.treeStaged && !context.treeLaunched")
	context.batchTaskBase = 0
	context.batchTaskCount += 1
	context.treeLaunched = true

	if !deferred {
		context.tasks[0].Deferred = false
		context.treePending.Store(0)
	}
}

func b3JoinTreeTask(context *b3StepContext) {
	if context.treeStaged {
		b3Assert(context.treePending.Load() == 0, "treePending == 0")
		context.treeStaged = false
		b3ValidateNoMoved(&context.world.broadPhase)
	}
}

func b3EnterSensors(world *b3World, context *b3StepContext) {
	context.phase = b3StepSensors
	context.sensorTicks = GetTicks()
	b3BeginSensors(world)
}

func b3EndStep(world *b3World) {
	context := world.stepContext
	b3Assert(!context.treeStaged, "!context.treeStaged")

	world.profile.Step = GetMilliseconds(context.stepTicks)

	b3Assert(world.stack.allocation == 0, "world.stack.allocation == 0")

	// Ensure stack is large enough
	b3GrowStack(&world.stack)

	// Swap end event array buffers
	world.endEventArrayIndex = 1 - world.endEventArrayIndex
	world.sensorEndEvents[world.endEventArrayIndex].clear()
	world.contactEndEvents[world.endEventArrayIndex].clear()

	if world.recording != nil {
		worldId := WorldId{Index1: world.worldId + 1, Generation: world.generation}
		hash := b3HashWorldState(world)
		stateHash := b3RecArgs_StateHash{world: worldId, hash: hash}
		b3RecWrite_StateHash(world.recording, &stateHash)

		// Fold this step's world bounds into the recording so a viewer can frame the whole motion.
		var worldBounds AABB
		haveBounds := false
		for i := 0; i < int(BodyTypeCount); i++ {
			tree := &world.broadPhase.trees[i]
			if DynamicTreeGetProxyCount(tree) == 0 {
				continue
			}
			bounds := DynamicTreeGetRootBounds(tree)
			if haveBounds {
				worldBounds = AABBUnion(worldBounds, bounds)
			} else {
				worldBounds = bounds
				haveBounds = true
			}
		}
		if haveBounds {
			b3RecAccumulateBounds(world.recording, worldBounds)
		}
	}

	context.phase = b3StepIdle
	world.locked = false
}

func b3AdvanceStep(world *b3World) TaskBatch {
	context := world.stepContext

	for {
		b3ResetTaskBatch(context)

		switch context.phase {
		case b3StepBegin:
			context.phase = b3StepCrossPairs
			context.pairTicks = GetTicks()
			context.pairsUpdated = b3BeginPairs(world)

		case b3StepCrossPairs:
			context.phase = b3StepSelfPairs
			if context.pairsUpdated {
				b3StageSelfPairs(world)
			}

		case b3StepSelfPairs:
			if context.pairsUpdated {
				b3EndPairs(world)
			}
			world.profile.Pairs = GetMilliseconds(context.pairTicks)

			b3PrepareStepContext(world, context)

			context.phase = b3StepCollide
			context.collideTicks = GetTicks()
			context.solveSkipped = !(context.dt > 0.0) || b3GetSolverSet(world, b3AwakeSet).bodySims.count() == 0

			b3BeginCollide(context)

			if context.treeStaged && (context.batchTaskCount > 0 || context.solveSkipped) {
				b3LaunchTreeTask(context, !context.solveSkipped)
			}

		case b3StepCollide:
			b3EndCollide(context)
			world.profile.Collide = GetMilliseconds(context.collideTicks)

			// Integrate velocities, solve velocity constraints, and integrate positions.
			if context.dt > 0.0 {
				context.phase = b3StepSolve
				context.solveTicks = GetTicks()
				if b3BeginSolve(world, context) {
					b3Assert(!context.solveSkipped, "!context.solveSkipped")
					if context.treeStaged {
						if context.treeLaunched {
							context.joinTree = true
						} else {
							b3LaunchTreeTask(context, false)
						}
					}
					break
				}

				world.profile.Solve = GetMilliseconds(context.solveTicks)
			}

			b3Assert(context.solveSkipped, "context.solveSkipped")
			b3JoinTreeTask(context)
			b3EnterSensors(world, context)

		case b3StepSolve:
			b3JoinTreeTask(context)
			context.phase = b3StepFinalize
			b3BeginFinalize(world, context)

		case b3StepFinalize:
			context.phase = b3StepBullets
			b3BeginBullets(world, context)

		case b3StepBullets:
			b3EndBullets(world, context)
			world.profile.Solve = GetMilliseconds(context.solveTicks)
			b3EnterSensors(world, context)

		case b3StepSensors:
			b3EndSensors(world)
			world.profile.Sensors = GetMilliseconds(context.sensorTicks)
			b3EndStep(world)
			return TaskBatch{}

		default:
			b3Assert(false, "invalid step phase")
			return TaskBatch{}
		}

		if context.batchTaskCount > 0 {
			return b3MakeTaskBatch(context)
		}
	}
}

func b3StartStep(world *b3World, worldId WorldId, timeStep float32, subStepCount int, signalSemaphores bool) TaskBatch {
	// Record step inputs before simulation runs
	if world.recording != nil {
		recArgs := b3RecArgs_Step{world: worldId, dt: timeStep, subStepCount: int32(subStepCount)}
		b3RecWrite_Step(world.recording, &recArgs)
	}

	// Clear debug buffers
	for i := 0; i < world.workerCount; i++ {
		world.taskContexts.data[i].pointCount = 0
		world.taskContexts.data[i].lineCount = 0
	}

	// Prepare to capture events
	// Ensure user does not access stale data if there is an early return
	world.bodyMoveEvents.clear()
	world.sensorBeginEvents.clear()
	world.contactBeginEvents.clear()
	world.contactHitEvents.clear()
	world.jointEvents.clear()

	world.profile = Profile{}

	world.locked = true

	context := world.stepContext
	batchSemaphore := context.batchSemaphore
	treeSemaphore := context.treeSemaphore
	*context = b3StepContext{}
	context.batchSemaphore = batchSemaphore
	context.treeSemaphore = treeSemaphore
	context.signalSemaphores = signalSemaphores
	b3Assert(!signalSemaphores || (batchSemaphore != nil && treeSemaphore != nil), "semaphores valid")

	context.world = world
	context.dt = timeStep
	context.subStepCount = subStepCount
	context.phase = b3StepBegin
	context.stepTicks = GetTicks()

	{
		c := &world.maxCapacity
		c.StaticShapeCount = MaxInt(c.StaticShapeCount, int(world.broadPhase.trees[StaticBody].ProxyCount))
		c.DynamicShapeCount = MaxInt(c.DynamicShapeCount, int(world.broadPhase.trees[DynamicBody].ProxyCount))

		staticBodyCount := b3GetSolverSet(world, b3StaticSet).bodySims.count()
		c.StaticBodyCount = MaxInt(c.StaticBodyCount, staticBodyCount)

		// this includes kinematic bodies
		totalBodyCount := b3GetIdCount(&world.bodyIdPool)
		c.DynamicBodyCount = MaxInt(c.DynamicBodyCount, totalBodyCount-staticBodyCount)

		totalContactCount := b3GetIdCount(&world.contactIdPool)
		c.ContactCount = MaxInt(c.ContactCount, totalContactCount)
	}

	return b3AdvanceStep(world)
}

func b3ContinueStepInternal(world *b3World) TaskBatch {
	context := world.stepContext
	b3Assert(context.pendingCount.Load() == 0, "pendingCount == 0")
	b3Assert(!context.joinTree || context.treePending.Load() == 0, "treePending == 0")
	return b3AdvanceStep(world)
}

type b3StepDriver struct {
	world        *b3World
	treeTask     any
	enqueueCount int
	useFinish    bool
}

func b3RunTaskBatch(driver *b3StepDriver, batch TaskBatch) {
	world := driver.world
	userContext := world.userTaskContext

	var handles [b3StepTaskCapacity]any
	waitBatch := false
	lastIndex := len(batch.Tasks) - 1
	b3Assert(0 <= lastIndex && lastIndex < b3StepTaskCapacity, "valid lastIndex")

	for i := 0; i < lastIndex; i++ {
		task := &batch.Tasks[i]
		var handle any
		if driver.enqueueCount < MaxTasks {
			handle = world.enqueueTaskFcn(task.Fcn, task.Context, userContext, task.Type)
			driver.enqueueCount += 1
		} else {
			task.Fcn(task.Context)
		}

		if task.Deferred {
			b3Assert(driver.treeTask == nil, "driver.treeTask == nil")
			driver.treeTask = handle
			handles[i] = nil
		} else {
			handles[i] = handle
			waitBatch = true
		}
	}

	lastTask := &batch.Tasks[lastIndex]
	waitBatch = waitBatch || !lastTask.Deferred
	lastTask.Fcn(lastTask.Context)

	if driver.useFinish {
		for i := 0; i < lastIndex; i++ {
			if handles[i] != nil {
				world.finishTaskFcn(handles[i], userContext)
			}
		}
	} else if waitBatch {
		b3WaitSemaphore(world.stepContext.batchSemaphore)
	}

	if len(batch.JoinTasks) > 0 {
		if driver.useFinish {
			if driver.treeTask != nil {
				world.finishTaskFcn(driver.treeTask, userContext)
			}
		} else {
			b3WaitSemaphore(world.stepContext.treeSemaphore)
		}

		driver.treeTask = nil
	}
}

// WorldStep simulates a world for one time step.
func WorldStep(worldId WorldId, timeStep float32, subStepCount int) {
	if !IsValidFloat(timeStep) {
		b3Log("invalid input: IsValidFloat(timeStep) in WorldStep\n")
		b3Assert(false, "IsValidFloat(timeStep)")
		return
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if world.useScheduler {
		if world.scheduler == nil {
			world.scheduler = b3CreateScheduler(world.workerCount)
			world.userTaskContext = world.scheduler
		}

		b3ResetScheduler(world.scheduler)
	}

	driver := b3StepDriver{
		world:        world,
		treeTask:     nil,
		enqueueCount: 0,
		useFinish:    world.finishTaskFcn != nil,
	}

	batch := b3StartStep(world, worldId, timeStep, subStepCount, !driver.useFinish)
	for len(batch.Tasks) > 0 {
		switch world.stepContext.phase {
		case b3StepCrossPairs, b3StepSelfPairs, b3StepCollide, b3StepSolve, b3StepFinalize, b3StepBullets, b3StepSensors:
			b3RunTaskBatch(&driver, batch)
		default:
			b3Assert(false, "unexpected step phase")
		}

		batch = b3ContinueStepInternal(world)
	}

	b3Assert(driver.treeTask == nil, "driver.treeTask == nil")
	world.stepContext.enqueueCount = driver.enqueueCount
}

// WorldBeginStep begins a step in the pull model for tasking.
func WorldBeginStep(worldId WorldId, timeStep float32, subStepCount int) TaskBatch {
	if !IsValidFloat(timeStep) {
		b3Log("invalid input: IsValidFloat(timeStep) in WorldBeginStep\n")
		b3Assert(false, "IsValidFloat(timeStep)")
		return TaskBatch{}
	}

	world := b3GetWorldFromId(worldId)
	b3Assert(!world.locked, "!world.locked")
	if world.locked {
		return TaskBatch{}
	}

	return b3StartStep(world, worldId, timeStep, subStepCount, false)
}

// WorldContinueStep continues a step in the pull model after executing a task batch.
func WorldContinueStep(worldId WorldId) TaskBatch {
	world := b3GetWorldFromId(worldId)
	context := world.stepContext
	b3Assert(world.locked && context.phase != b3StepIdle, "world.locked && context.phase != b3StepIdle")
	if context.phase == b3StepIdle {
		return TaskBatch{}
	}

	return b3ContinueStepInternal(world)
}

type b3DrawContext struct {
	world *b3World
	draw  *DebugDraw
}

func b3DrawQueryCallback(proxyId int, userData uint64, context any) bool {
	shapeId := int(userData)
	_ = proxyId

	drawContext := context.(*b3DrawContext)
	world := drawContext.world
	draw := drawContext.draw

	shape := &world.shapes.data[shapeId]
	b3Assert(shape.id == shapeId, "shape.id == shapeId")

	b3SetBit(&world.debugBodySet, uint32(shape.bodyId))

	if draw.DrawShapes {
		body := &world.bodies.data[shape.bodyId]
		bodySim := b3GetBodySim(world, body)

		var color HexColor

		surfaceMaterial := b3GetShapeMaterials(shape)
		if surfaceMaterial[0].CustomColor != 0 {
			// May already carry a packed material preset, pass through unchanged
			color = HexColor(surfaceMaterial[0].CustomColor)
		} else {
			// Hue carries the state, material carries its energy. Calm matte for the
			// resting masses, glossy for fast bodies, metallic for the driven kinematic.
			// Diagnostic states keep a saturated hue and the default material so they pop.
			var rgb HexColor
			material := DebugMaterialDefault

			if body.bodyType == DynamicBody && body.mass == 0.0 {
				// Bad body
				rgb = ColorRed
			} else if body.setIndex == b3DisabledSet {
				rgb = ColorSlateGray
			} else if shape.sensorIndex != NullIndex {
				rgb = ColorWheat
			} else if (bodySim.flags & b3HadTimeOfImpact) != 0 {
				rgb = ColorLime
			} else if (bodySim.flags&b3IsBullet) != 0 && body.setIndex == b3AwakeSet {
				rgb = ColorTurquoise
			} else if (body.flags & b3IsSpeedCapped) != 0 {
				rgb = ColorYellow
			} else if (bodySim.flags & b3IsFast) != 0 {
				rgb = ColorOrange
				material = DebugMaterialGlossy
			} else if body.bodyType == StaticBody {
				rgb = ColorDarkGray
				material = DebugMaterialMatte
			} else if body.bodyType == KinematicBody {
				if body.setIndex == b3AwakeSet {
					rgb = ColorSteelBlue
					material = DebugMaterialMetallic
				} else {
					rgb = ColorLightSteelBlue
					material = DebugMaterialMatte
				}
			} else if body.setIndex == b3AwakeSet {
				rgb = ColorTan
				material = DebugMaterialSoft
			} else {
				rgb = ColorLightSlateGray
				material = DebugMaterialDead
			}

			color = HexColor(MakeDebugColor(rgb, material))
		}

		if shape.userShape == nil && world.createDebugShape != nil {
			debugShape := DebugShape{
				ShapeId: ShapeId{
					World0:     world.worldId,
					Index1:     int32(shapeId + 1),
					Generation: shape.generation,
				},
				Type: shape.shapeType,
			}

			switch shape.shapeType {
			case CapsuleShape:
				debugShape.Capsule = &shape.capsule
				shape.userShape = world.createDebugShape(&debugShape, world.userDebugShapeContext)
			case CompoundShape:
				debugShape.Compound = shape.compound
				shape.userShape = world.createDebugShape(&debugShape, world.userDebugShapeContext)
			case HeightShape:
				debugShape.HeightField = shape.heightField
				shape.userShape = world.createDebugShape(&debugShape, world.userDebugShapeContext)
			case HullShape:
				debugShape.Hull = shape.hull
				shape.userShape = world.createDebugShape(&debugShape, world.userDebugShapeContext)
			case MeshShape:
				debugShape.Mesh = &shape.mesh
				shape.userShape = world.createDebugShape(&debugShape, world.userDebugShapeContext)
			case SphereShape:
				debugShape.Sphere = &shape.sphere
				shape.userShape = world.createDebugShape(&debugShape, world.userDebugShapeContext)
			default:
				b3Assert(false, "invalid shapeType")
			}
		}

		if shape.userShape != nil {
			draw.DrawShapeFcn(shape.userShape, bodySim.transform, color, draw.Context)
		}
	}

	if draw.DrawBounds {
		draw.DrawBoundsFcn(world.fatAABBs.data[shapeId], ColorGold, draw.Context)
	}

	return true
}

// WorldDraw draws shapes and other debug draw data.
func WorldDraw(worldId WorldId, draw *DebugDraw, maskBits uint64) {
	if !IsValidAABB(draw.DrawingBounds) {
		b3Log("invalid input: IsValidAABB(draw.DrawingBounds) in WorldDraw\n")
		b3Assert(false, "IsValidAABB(draw.DrawingBounds)")
		return
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	lengthScale := GetLengthUnitsPerMeter()
	axisScale := 0.3 * lengthScale
	farColor := ColorDarkBlue
	speculativeColor := ColorBlue
	addColor := ColorLimeGreen
	persistColor := ColorLightBlue
	impulseColor := ColorMagenta
	frictionColor := ColorYellow

	graphColors := [GraphColorCount]HexColor{
		ColorRed, ColorOrange, ColorYellow, ColorGreen, ColorCyan, ColorBlue,
		ColorViolet, ColorPink, ColorChocolate, ColorGoldenRod, ColorCoral, ColorRosyBrown,
		ColorAqua, ColorPeru, ColorLime, ColorGold, ColorPlum, ColorSnow,
		ColorTeal, ColorKhaki, ColorSalmon, ColorPeachPuff, ColorHoneyDew, ColorBlack,
	}

	bodyCapacity := b3GetIdCapacity(&world.bodyIdPool)
	b3SetBitCountAndClear(&world.debugBodySet, uint32(bodyCapacity))

	jointCapacity := b3GetIdCapacity(&world.jointIdPool)
	b3SetBitCountAndClear(&world.debugJointSet, uint32(jointCapacity))

	contactCapacity := b3GetIdCapacity(&world.contactIdPool)
	b3SetBitCountAndClear(&world.debugContactSet, uint32(contactCapacity))

	islandCapacity := b3GetIdCapacity(&world.islandIdPool)
	b3SetBitCountAndClear(&world.debugIslandSet, uint32(islandCapacity))

	drawContext := b3DrawContext{world: world, draw: draw}

	for i := 0; i < int(BodyTypeCount); i++ {
		DynamicTreeQuery(&world.broadPhase.trees[i], draw.DrawingBounds, maskBits, false, b3DrawQueryCallback, &drawContext)
	}

	wordCount := world.debugBodySet.blockCount
	bits := world.debugBodySet.bits
	for wordIndex := uint32(0); wordIndex < wordCount; wordIndex++ {
		word := bits[wordIndex]
		for word != 0 {
			ctz := b3CTZ64(word)
			bodyId := int(64*wordIndex + ctz)

			body := &world.bodies.data[bodyId]
			bodySim := b3GetBodySim(world, body)

			if draw.DrawBodyNames && body.nameId != b3NullName {
				offset := Vec3{X: 0.05, Y: 0.05, Z: 0.05}
				transform := WorldTransform{P: bodySim.center, Q: bodySim.transform.Q}
				p := TransformWorldPoint(transform, offset)
				if name, ok := b3FindName(&world.names, body.nameId); ok {
					draw.DrawStringFcn(p, name, ColorWhite, draw.Context)
				}
			}

			if draw.DrawMass {
				transform := WorldTransform{P: bodySim.center, Q: bodySim.transform.Q}
				draw.DrawTransformFcn(transform, draw.Context)

				if body.bodyType == DynamicBody {
					offset := Vec3{X: 0.05, Y: 0.05, Z: 0.05}
					p := TransformWorldPoint(transform, offset)
					draw.DrawStringFcn(p, fmt.Sprintf("%.2f", body.mass), ColorWhite, draw.Context)
				}
			}

			if draw.DrawSleep {
				bodyState := b3GetBodyState(world, body)

				if bodyState != nil {
					colors := [4]HexColor{ColorBlue, ColorSkyBlue, ColorOrange, ColorRed}

					color := ColorBlack
					if body.sleepThreshold > 0.0 {
						ratio := body.sleepVelocity / body.sleepThreshold
						index := ClampInt(int(ratio), 0, 3)
						color = colors[index]
					}

					center := bodySim.center
					draw.DrawPointFcn(center, 10.0, color, draw.Context)

					offset := Vec3{X: 0.1, Y: 0.1, Z: 0.1}
					p := OffsetPos(center, offset)

					draw.DrawStringFcn(p, fmt.Sprintf("  %.3f", body.sleepVelocity), color, draw.Context)
				}
			}

			if draw.DrawJoints {
				jointKey := body.headJointKey
				for jointKey != NullIndex {
					jointId := jointKey >> 1
					edgeIndex := jointKey & 1
					joint := &world.joints.data[jointId]

					// avoid double draw
					if !b3GetBit(&world.debugJointSet, uint32(jointId)) {
						b3DrawJoint(draw, world, joint)
						b3SetBit(&world.debugJointSet, uint32(jointId))
					}

					jointKey = joint.edges[edgeIndex].nextKey
				}
			}

			speculativeDistance := SpeculativeDistance()
			if draw.DrawContacts && body.bodyType == DynamicBody && body.setIndex == b3AwakeSet {
				contactKey := body.headContactKey
				for contactKey != NullIndex {
					contactId := contactKey >> 1
					edgeIndex := contactKey & 1
					contact := &world.contacts.data[contactId]
					contactKey = contact.edges[edgeIndex].nextKey

					if contact.setIndex != b3AwakeSet || contact.colorIndex == NullIndex {
						continue
					}

					// avoid double draw
					if !b3GetBit(&world.debugContactSet, uint32(contactId)) {
						bodyA := &world.bodies.data[contact.edges[0].bodyId]
						bodySimA := b3GetBodySim(world, bodyA)
						bodyB := &world.bodies.data[contact.edges[1].bodyId]
						bodySimB := b3GetBodySim(world, bodyB)

						for manifoldIndex := 0; manifoldIndex < contact.manifoldCount; manifoldIndex++ {
							manifold := &contact.manifolds[manifoldIndex]
							b3Assert(manifold.PointCount > 0, "manifold.PointCount > 0")

							normal := manifold.Normal

							// Average the anchors not the world points so the friction center stays exact far from the origin
							contactCenter := bodySimB.center
							if draw.DrawAnchorA {
								contactCenter = bodySimA.center
							}
							frictionAnchor := Vec3Zero
							totalWeight := float32(0.0)
							invTau := float32(1.0) / SpeculativeDistance()

							points := &manifold.Points
							for pointIndex := 0; pointIndex < manifold.PointCount; pointIndex++ {
								mp := &points[pointIndex]

								anchor := mp.AnchorB
								if draw.DrawAnchorA {
									anchor = mp.AnchorA
								}
								p := OffsetPos(contactCenter, anchor)

								// See similar friction anchor weights in b3PrepareContacts_Mesh.
								weight := ClampFloat(2.0-float32(mp.Separation*invTau), MinFrictionWeight, 1.0)
								frictionAnchor = MulAdd(frictionAnchor, weight, anchor)
								totalWeight += weight

								if draw.DrawContactNormals {
									p1 := p
									p2 := OffsetPos(p1, MulSV(axisScale, normal))
									draw.DrawSegmentFcn(p1, p2, ColorLightGray, draw.Context)
									draw.DrawStringFcn(p, fmt.Sprintf("   %.2f", 100.0*mp.Separation), ColorWhite, draw.Context)
								} else if draw.DrawContactForces {
									// Hack invDt for single step debugging
									invDt := float32(60.0)
									if world.invDt > 0.0 {
										invDt = world.invDt
									}
									force := mp.TotalNormalImpulse * invDt
									p1 := p
									p2 := OffsetPos(p1, MulSV(draw.ForceScale*force, normal))
									draw.DrawSegmentFcn(p1, p2, impulseColor, draw.Context)
									draw.DrawStringFcn(p1, fmt.Sprintf("  %.1f", force), ColorWhite, draw.Context)
								} else if draw.DrawContactFeatures {
									draw.DrawStringFcn(p, fmt.Sprintf("   %#X", mp.FeatureId), ColorWhite, draw.Context)
								}

								if draw.DrawGraphColors {
									// graph color
									pointSize := float32(10.0)
									if contact.colorIndex == b3OverflowIndex {
										pointSize = 15.0
									}
									draw.DrawPointFcn(p, pointSize, graphColors[contact.colorIndex], draw.Context)
								} else if !mp.Persisted {
									// Add
									draw.DrawPointFcn(p, 20.0, addColor, draw.Context)
								} else if mp.Separation > speculativeDistance {
									// Speculative
									draw.DrawPointFcn(p, 10.0, farColor, draw.Context)
								} else if mp.Separation > 0.0 {
									// Speculative
									draw.DrawPointFcn(p, 10.0, speculativeColor, draw.Context)
								} else {
									// Persist
									draw.DrawPointFcn(p, 10.0, persistColor, draw.Context)
								}
							}

							if draw.DrawContactForces {
								// Hack invDt for single step debugging
								invDt := float32(60.0)
								if world.invDt > 0.0 {
									invDt = world.invDt
								}
								frictionAnchor = MulSV(1.0/totalWeight, frictionAnchor)
								p1 := OffsetPos(contactCenter, frictionAnchor)
								frictionForce := MulSV(0.5*invDt, manifold.FrictionImpulse)
								p2 := OffsetPos(p1, MulSV(draw.ForceScale, frictionForce))
								draw.DrawSegmentFcn(p1, p2, frictionColor, draw.Context)
								draw.DrawPointFcn(p1, 5.0, frictionColor, draw.Context)

								p1 = OffsetPos(p1, MulSV(0.05*lengthScale, normal))
								draw.DrawStringFcn(p1, fmt.Sprintf("%.2f", Length(frictionForce)), ColorWhite, draw.Context)
							}
						}

						b3SetBit(&world.debugContactSet, uint32(contactId))
					}

					contactKey = contact.edges[edgeIndex].nextKey
				}
			}

			if draw.DrawIslands {
				islandId := body.islandId
				if islandId != NullIndex && !b3GetBit(&world.debugIslandSet, uint32(islandId)) {
					island := &world.islands.data[islandId]
					if island.setIndex != NullIndex {
						shapeCount := 0
						aabb := AABB{
							LowerBound: Vec3{X: fltMax, Y: fltMax, Z: fltMax},
							UpperBound: Vec3{X: -fltMax, Y: -fltMax, Z: -fltMax},
						}

						for b := 0; b < island.bodies.count(); b++ {
							islandBodyId := island.bodies.data[b]
							islandBody := &world.bodies.data[islandBodyId]
							shapeId := islandBody.headShapeId
							for shapeId != NullIndex {
								shape := &world.shapes.data[shapeId]
								aabb = AABBUnion(aabb, world.fatAABBs.data[shapeId])
								shapeCount += 1
								shapeId = shape.nextShapeId
							}
						}

						if shapeCount > 0 {
							draw.DrawBoundsFcn(aabb, ColorOrangeRed, draw.Context)
						}

						b3SetBit(&world.debugIslandSet, uint32(islandId))
					}
				}
			}

			// Clear the smallest set bit
			word = word & (word - 1)
		}
	}

	slop := float32(0.002 * GetLengthUnitsPerMeter())
	offset := Vec3{X: slop, Y: slop, Z: slop}
	for i := 0; i < world.workerCount; i++ {
		pointCount := world.taskContexts.data[i].pointCount
		points := &world.taskContexts.data[i].points
		for j := 0; j < pointCount; j++ {
			point := &points[j]
			p := point.p
			draw.DrawPointFcn(p, 5.0, point.color, draw.Context)
			ps := OffsetPos(p, offset)
			draw.DrawStringFcn(ps, fmt.Sprintf("   %d, %.2f", point.label, point.value), point.color, draw.Context)
		}

		lineCount := world.taskContexts.data[i].lineCount
		lines := &world.taskContexts.data[i].lines
		for j := 0; j < lineCount; j++ {
			line := &lines[j]
			p1 := line.p1
			p2 := line.p2
			draw.DrawSegmentFcn(p1, p2, line.color, draw.Context)
			draw.DrawPointFcn(p1, 10.0, line.color, draw.Context)
			ps := OffsetPos(p1, offset)
			draw.DrawStringFcn(ps, fmt.Sprintf("%d", line.label), line.color, draw.Context)
		}
	}
}

// WorldGetBounds returns the bounding box that covers the current simulation.
func WorldGetBounds(worldId WorldId) AABB {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return AABB{}
	}

	var worldBounds AABB
	haveBounds := false

	for i := 0; i < int(BodyTypeCount); i++ {
		tree := &world.broadPhase.trees[i]
		if DynamicTreeGetProxyCount(tree) == 0 {
			continue
		}

		bounds := DynamicTreeGetRootBounds(tree)

		if haveBounds {
			worldBounds = AABBUnion(worldBounds, bounds)
		} else {
			worldBounds = bounds
			haveBounds = true
		}
	}

	return worldBounds
}

// WorldGetBodyEvents returns the body events for the current time step.
func WorldGetBodyEvents(worldId WorldId) BodyEvents {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return BodyEvents{}
	}

	return BodyEvents{
		MoveEvents: world.bodyMoveEvents.data,
	}
}

// WorldGetSensorEvents returns sensor events for the current time step.
func WorldGetSensorEvents(worldId WorldId) SensorEvents {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return SensorEvents{}
	}

	// Careful to use previous buffer
	endEventArrayIndex := 1 - world.endEventArrayIndex

	return SensorEvents{
		BeginEvents: world.sensorBeginEvents.data,
		EndEvents:   world.sensorEndEvents[endEventArrayIndex].data,
	}
}

// WorldGetContactEvents returns contact events for the current time step.
func WorldGetContactEvents(worldId WorldId) ContactEvents {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return ContactEvents{}
	}

	// Careful to use previous buffer
	endEventArrayIndex := 1 - world.endEventArrayIndex

	return ContactEvents{
		BeginEvents: world.contactBeginEvents.data,
		EndEvents:   world.contactEndEvents[endEventArrayIndex].data,
		HitEvents:   world.contactHitEvents.data,
	}
}

// WorldGetJointEvents returns joint events for the current time step.
func WorldGetJointEvents(worldId WorldId) JointEvents {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointEvents{}
	}

	return JointEvents{
		JointEvents: world.jointEvents.data,
	}
}

// WorldIsValid validates a world identifier.
func WorldIsValid(id WorldId) bool {
	if id.Index1 < 1 || MaxWorlds < int(id.Index1) {
		return false
	}

	world := &b3Worlds[int(id.Index1)-1]

	if int(world.worldId) != int(id.Index1)-1 {
		// world is not allocated
		return false
	}

	return id.Generation == world.generation
}

// BodyIsValid validates a body identifier.
func BodyIsValid(id BodyId) bool {
	if MaxWorlds <= int(id.World0) {
		// invalid world
		return false
	}

	world := &b3Worlds[id.World0]
	if world.worldId != id.World0 {
		// world is free
		return false
	}

	if id.Index1 < 1 || world.bodies.count() < int(id.Index1) {
		// invalid index
		return false
	}

	body := &world.bodies.data[id.Index1-1]
	if body.setIndex == NullIndex {
		// this was freed
		return false
	}

	b3Assert(body.localIndex != NullIndex, "body.localIndex != NullIndex")

	if body.generation != id.Generation {
		// this id is orphaned
		return false
	}

	return true
}

// ShapeIsValid validates a shape identifier.
func ShapeIsValid(id ShapeId) bool {
	if MaxWorlds <= int(id.World0) {
		return false
	}

	world := &b3Worlds[id.World0]
	if world.worldId != id.World0 {
		// world is free
		return false
	}

	shapeId := int(id.Index1) - 1
	if shapeId < 0 || world.shapes.count() <= shapeId {
		return false
	}

	shape := &world.shapes.data[shapeId]
	if shape.id == NullIndex {
		// shape is free
		return false
	}

	b3Assert(shape.id == shapeId, "shape.id == shapeId")

	return id.Generation == shape.generation
}

// JointIsValid validates a joint identifier.
func JointIsValid(id JointId) bool {
	if MaxWorlds <= int(id.World0) {
		return false
	}

	world := &b3Worlds[id.World0]
	if world.worldId != id.World0 {
		// world is free
		return false
	}

	jointId := int(id.Index1) - 1
	if jointId < 0 || world.joints.count() <= jointId {
		return false
	}

	joint := &world.joints.data[jointId]
	if joint.jointId == NullIndex {
		// joint is free
		return false
	}

	b3Assert(joint.jointId == jointId, "joint.jointId == jointId")

	return id.Generation == joint.generation
}

// ContactIsValid validates a contact identifier.
func ContactIsValid(id ContactId) bool {
	if MaxWorlds <= int(id.World0) {
		return false
	}

	world := &b3Worlds[id.World0]
	if world.worldId != id.World0 {
		// world is free
		return false
	}

	contactId := int(id.Index1) - 1
	if contactId < 0 || world.contacts.count() <= contactId {
		return false
	}

	contact := &world.contacts.data[contactId]
	if contact.contactId == NullIndex {
		// contact is free
		return false
	}

	b3Assert(contact.contactId == contactId, "contact.contactId == contactId")

	return id.Generation == contact.generation
}

// WorldEnableSleeping enables or disables sleeping at the world level.
func WorldEnableSleeping(worldId WorldId, flag bool) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if flag == world.enableSleep {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldEnableSleeping{world: worldId, flag: flag}
		b3RecWrite_WorldEnableSleeping(world.recording, &recArgs)
	}

	world.enableSleep = flag

	if !flag {
		setCount := b3GetSolverSetCount(world)
		for i := b3FirstSleepingSet; i < setCount; i++ {
			set := b3GetSolverSet(world, i)
			if set.bodySims.count() > 0 {
				b3WakeSolverSet(world, i)
			}
		}
	}
}

// WorldIsSleepingEnabled reports whether body sleeping is enabled.
func WorldIsSleepingEnabled(worldId WorldId) bool {
	world := b3GetWorldFromId(worldId)
	return world.enableSleep
}

// WorldEnableWarmStarting enables or disables constraint warm starting.
func WorldEnableWarmStarting(worldId WorldId, flag bool) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldEnableWarmStarting{world: worldId, flag: flag}
		b3RecWrite_WorldEnableWarmStarting(world.recording, &recArgs)
	}

	world.enableWarmStarting = flag
}

// WorldIsWarmStartingEnabled reports whether constraint warm starting is enabled.
func WorldIsWarmStartingEnabled(worldId WorldId) bool {
	world := b3GetWorldFromId(worldId)
	return world.enableWarmStarting
}

// WorldEnableSSE2Fallback enables the width-4 fallback even when AVX2 is available.
func WorldEnableSSE2Fallback(worldId WorldId, flag bool) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if flag {
		world.simdWidth = b3SIMDWidth4
	} else {
		world.simdWidth = b3GetSIMDWidth()
	}
}

// WorldGetAwakeBodyCount returns the number of awake bodies.
func WorldGetAwakeBodyCount(worldId WorldId) int {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return 0
	}
	awakeSet := b3GetSolverSet(world, b3AwakeSet)
	return awakeSet.bodySims.count()
}

// WorldEnableContinuous enables or disables continuous collision.
func WorldEnableContinuous(worldId WorldId, flag bool) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldEnableContinuous{world: worldId, flag: flag}
		b3RecWrite_WorldEnableContinuous(world.recording, &recArgs)
	}

	world.enableContinuous = flag
}

// WorldIsContinuousEnabled reports whether continuous collision is enabled.
func WorldIsContinuousEnabled(worldId WorldId) bool {
	world := b3GetWorldFromId(worldId)
	return world.enableContinuous
}

// WorldSetRestitutionThreshold adjusts the restitution speed threshold.
func WorldSetRestitutionThreshold(worldId WorldId, value float32) {
	if !IsValidFloat(value) {
		b3Log("invalid input: IsValidFloat(value) in WorldSetRestitutionThreshold\n")
		b3Assert(false, "IsValidFloat(value)")
		return
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldSetRestitutionThreshold{world: worldId, value: value}
		b3RecWrite_WorldSetRestitutionThreshold(world.recording, &recArgs)
	}

	world.restitutionThreshold = ClampFloat(value, 0.0, fltMax)
}

// WorldGetRestitutionThreshold returns the restitution speed threshold.
func WorldGetRestitutionThreshold(worldId WorldId) float32 {
	world := b3GetWorldFromId(worldId)
	return world.restitutionThreshold
}

// WorldSetRestitutionIterations sets the number of iterations used by the restitution solver.
func WorldSetRestitutionIterations(worldId WorldId, iterations int) {
	if iterations < 0 {
		b3Log("invalid input: iterations >= 0 in WorldSetRestitutionIterations\n")
		b3Assert(false, "iterations >= 0")
		return
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	iterations = ClampInt(iterations, 0, MaxRestitutionIterations)
	if iterations == world.restitutionIterations {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldSetRestitutionIterations{world: worldId, iterations: int32(iterations)}
		b3RecWrite_WorldSetRestitutionIterations(world.recording, &recArgs)
	}

	world.restitutionIterations = iterations
}

// WorldGetRestitutionIterations returns the number of iterations used by the restitution solver.
func WorldGetRestitutionIterations(worldId WorldId) int {
	world := b3GetWorldFromId(worldId)
	return world.restitutionIterations
}

// WorldEnableRestitutionPropagation enables or disables restitution propagation.
func WorldEnableRestitutionPropagation(worldId WorldId, flag bool) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if flag == world.enableRestitutionPropagation {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldEnableRestitutionPropagation{world: worldId, flag: flag}
		b3RecWrite_WorldEnableRestitutionPropagation(world.recording, &recArgs)
	}

	world.enableRestitutionPropagation = flag
}

// WorldIsRestitutionPropagationEnabled reports whether restitution propagation is enabled.
func WorldIsRestitutionPropagationEnabled(worldId WorldId) bool {
	world := b3GetWorldFromId(worldId)
	return world.enableRestitutionPropagation
}

// WorldSetHitEventThreshold adjusts the hit event speed threshold.
func WorldSetHitEventThreshold(worldId WorldId, value float32) {
	if !IsValidFloat(value) {
		b3Log("invalid input: IsValidFloat(value) in WorldSetHitEventThreshold\n")
		b3Assert(false, "IsValidFloat(value)")
		return
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldSetHitEventThreshold{world: worldId, value: value}
		b3RecWrite_WorldSetHitEventThreshold(world.recording, &recArgs)
	}

	world.hitEventThreshold = ClampFloat(value, 0.0, fltMax)
}

// WorldGetHitEventThreshold returns the hit event speed threshold.
func WorldGetHitEventThreshold(worldId WorldId) float32 {
	world := b3GetWorldFromId(worldId)
	return world.hitEventThreshold
}

// WorldSetContactTuning adjusts contact tuning parameters.
func WorldSetContactTuning(worldId WorldId, hertz, dampingRatio, contactSpeed float32) {
	if !IsValidFloat(hertz) {
		b3Log("invalid input: IsValidFloat(hertz) in WorldSetContactTuning\n")
		b3Assert(false, "IsValidFloat(hertz)")
		return
	}
	if !IsValidFloat(dampingRatio) {
		b3Log("invalid input: IsValidFloat(dampingRatio) in WorldSetContactTuning\n")
		b3Assert(false, "IsValidFloat(dampingRatio)")
		return
	}
	if !IsValidFloat(contactSpeed) {
		b3Log("invalid input: IsValidFloat(contactSpeed) in WorldSetContactTuning\n")
		b3Assert(false, "IsValidFloat(contactSpeed)")
		return
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldSetContactTuning{
			world:        worldId,
			hertz:        hertz,
			dampingRatio: dampingRatio,
			contactSpeed: contactSpeed,
		}
		b3RecWrite_WorldSetContactTuning(world.recording, &recArgs)
	}

	world.contactHertz = ClampFloat(hertz, 0.0, fltMax)
	world.contactDampingRatio = ClampFloat(dampingRatio, 0.0, fltMax)
	world.contactSpeed = ClampFloat(contactSpeed, 0.0, fltMax)
}

// WorldSetContactRecycleDistance sets the contact point recycling distance.
func WorldSetContactRecycleDistance(worldId WorldId, recycleDistance float32) {
	if !IsValidFloat(recycleDistance) {
		b3Log("invalid input: IsValidFloat(recycleDistance) in WorldSetContactRecycleDistance\n")
		b3Assert(false, "IsValidFloat(recycleDistance)")
		return
	}

	world := b3GetWorldFromId(worldId)
	b3Assert(!world.locked, "!world.locked")
	if world.locked {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldSetContactRecycleDistance{world: worldId, recycleDistance: recycleDistance}
		b3RecWrite_WorldSetContactRecycleDistance(world.recording, &recArgs)
	}

	world.contactRecycleDistance = ClampFloat(recycleDistance, 0.0, fltMax)
}

// WorldGetContactRecycleDistance returns the contact point recycling distance.
func WorldGetContactRecycleDistance(worldId WorldId) float32 {
	world := b3GetWorldFromId(worldId)
	return world.contactRecycleDistance
}

// WorldSetMaximumLinearSpeed sets the maximum linear speed.
func WorldSetMaximumLinearSpeed(worldId WorldId, maximumLinearSpeed float32) {
	if !(IsValidFloat(maximumLinearSpeed) && maximumLinearSpeed > 0.0) {
		b3Log("invalid input: IsValidFloat(maximumLinearSpeed) && maximumLinearSpeed > 0.0 in WorldSetMaximumLinearSpeed\n")
		b3Assert(false, "IsValidFloat(maximumLinearSpeed) && maximumLinearSpeed > 0.0")
		return
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldSetMaximumLinearSpeed{world: worldId, maximumLinearSpeed: maximumLinearSpeed}
		b3RecWrite_WorldSetMaximumLinearSpeed(world.recording, &recArgs)
	}

	world.maxLinearSpeed = maximumLinearSpeed
}

// WorldGetMaximumLinearSpeed returns the maximum linear speed.
func WorldGetMaximumLinearSpeed(worldId WorldId) float32 {
	world := b3GetWorldFromId(worldId)
	return world.maxLinearSpeed
}

// WorldSetIsotropicInertiaTolerance sets the tolerance for gyroscopic torque [0, 1].
func WorldSetIsotropicInertiaTolerance(worldId WorldId, tolerance float32) {
	if !IsValidFloat(tolerance) {
		b3Log("invalid input: IsValidFloat(tolerance) in WorldSetIsotropicInertiaTolerance\n")
		b3Assert(false, "IsValidFloat(tolerance)")
		return
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldSetIsotropicInertiaTolerance{world: worldId, tolerance: tolerance}
		b3RecWrite_WorldSetIsotropicInertiaTolerance(world.recording, &recArgs)
	}

	world.isotropicInertiaTolerance = ClampFloat(tolerance, 0.0, 1.0)
}

// WorldGetIsotropicInertiaTolerance returns the tolerance for gyroscopic torque [0, 1].
func WorldGetIsotropicInertiaTolerance(worldId WorldId) float32 {
	world := b3GetWorldFromId(worldId)
	return world.isotropicInertiaTolerance
}

// WorldGetProfile returns the current world performance profile.
func WorldGetProfile(worldId WorldId) Profile {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return Profile{}
	}
	return world.profile
}

// WorldGetMaxCapacity returns peak observed capacities.
func WorldGetMaxCapacity(worldId WorldId) Capacity {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return Capacity{}
	}
	return world.maxCapacity
}

// WorldSetUserData sets the user data pointer.
func WorldSetUserData(worldId WorldId, userData any) {
	world := b3GetWorldFromId(worldId)
	world.userData = userData
}

// WorldGetUserData returns the user data pointer.
func WorldGetUserData(worldId WorldId) any {
	world := b3GetWorldFromId(worldId)
	return world.userData
}

// WorldSetFrictionCallback sets the friction callback. Passing nil resets to default.
func WorldSetFrictionCallback(worldId WorldId, callback FrictionCallback) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if callback != nil {
		world.frictionCallback = callback
	} else {
		world.frictionCallback = b3DefaultFrictionCallback
	}
}

// WorldSetRestitutionCallback sets the restitution callback. Passing nil resets to default.
func WorldSetRestitutionCallback(worldId WorldId, callback RestitutionCallback) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if callback != nil {
		world.restitutionCallback = callback
	} else {
		world.restitutionCallback = b3DefaultRestitutionCallback
	}
}

// WorldSetWorkerCount sets the worker count in the range [1, MaxWorkers].
func WorldSetWorkerCount(worldId WorldId, count int) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	clampedCount := ClampInt(count, 1, MaxWorkers)

	if clampedCount == world.workerCount {
		return
	}

	isDefaultTaskFcn := world.enqueueTaskFcn != nil &&
		reflect.ValueOf(world.enqueueTaskFcn).Pointer() == reflect.ValueOf(EnqueueTaskCallback(b3DefaultAddTaskFcn)).Pointer()
	if isDefaultTaskFcn && clampedCount > 1 {
		world.useScheduler = true
		world.enqueueTaskFcn = b3SchedulerEnqueueTask
		world.finishTaskFcn = b3SchedulerFinishTask
	}

	b3DestroyWorkerContexts(world)
	world.workerCount = clampedCount
	b3CreateWorkerContexts(world)

	if world.scheduler != nil {
		// The scheduler will be recreated on the next world step.
		b3DestroyScheduler(world.scheduler)
		world.scheduler = nil
		world.userTaskContext = nil
	}
}

// WorldGetWorkerCount returns the worker count.
func WorldGetWorkerCount(worldId WorldId) int {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return 0
	}

	return world.workerCount
}

// WorldStartRecording begins recording world mutations into the provided buffer.
func WorldStartRecording(worldId WorldId, recording *Recording) {
	// Must be a step boundary, so refuse a locked world
	world := b3GetUnlockedWorldFromId(worldId)

	if world == nil || recording == nil || world.recording != nil {
		return
	}

	b3StartRecordingIntoBuffer(world, recording)
}

// WorldStopRecording ends the current recording session.
func WorldStopRecording(worldId WorldId) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	b3StopRecordingInternal(world)
}

func b3GetWorldByteCount(world *b3World, log bool) uint64 {
	var total uint64

	// id pools
	bodyIdBytes := b3GetIdBytes(&world.bodyIdPool)
	solverSetIdBytes := b3GetIdBytes(&world.solverSetIdPool)
	jointIdBytes := b3GetIdBytes(&world.jointIdPool)
	contactIdBytes := b3GetIdBytes(&world.contactIdPool)
	islandIdBytes := b3GetIdBytes(&world.islandIdPool)
	shapeIdBytes := b3GetIdBytes(&world.shapeIdPool)
	total += uint64(bodyIdBytes + solverSetIdBytes + jointIdBytes + contactIdBytes + islandIdBytes + shapeIdBytes)

	if log {
		b3Log("id pools")
		b3Log("body ids: %d", bodyIdBytes)
		b3Log("solver set ids: %d", solverSetIdBytes)
		b3Log("joint ids: %d", jointIdBytes)
		b3Log("contact ids: %d", contactIdBytes)
		b3Log("island ids: %d", islandIdBytes)
		b3Log("shape ids: %d", shapeIdBytes)
	}

	// Islands own per-island body/contact/joint link arrays
	islandLinkBytes := 0
	for i := 0; i < world.islands.count(); i++ {
		island := &world.islands.data[i]
		islandLinkBytes += b3ArrayByteCount(&island.bodies)
		islandLinkBytes += b3ArrayByteCount(&island.contacts)
		islandLinkBytes += b3ArrayByteCount(&island.joints)
	}

	// world arrays
	bodyArrayBytes := b3ArrayByteCount(&world.bodies)
	solverSetArrayBytes := b3ArrayByteCount(&world.sleepingSets)
	jointArrayBytes := b3ArrayByteCount(&world.joints)
	contactArrayBytes := b3ArrayByteCount(&world.contacts)
	islandArrayBytes := b3ArrayByteCount(&world.islands)
	shapeArrayBytes := b3ArrayByteCount(&world.shapes)
	sensorArrayBytes := b3ArrayByteCount(&world.sensors)
	total += uint64(bodyArrayBytes + solverSetArrayBytes + jointArrayBytes + contactArrayBytes + islandArrayBytes +
		islandLinkBytes + shapeArrayBytes + sensorArrayBytes)

	if log {
		b3Log("world arrays")
		b3Log("bodies: %d", bodyArrayBytes)
		b3Log("solver sets: %d", solverSetArrayBytes)
		b3Log("joints: %d", jointArrayBytes)
		b3Log("contacts: %d", contactArrayBytes)
		b3Log("islands: %d", islandArrayBytes)
		b3Log("island links: %d", islandLinkBytes)
		b3Log("shapes: %d", shapeArrayBytes)
		b3Log("sensors: %d", sensorArrayBytes)
	}

	// Sensors own overlap tracking arrays. The sensor array is dense.
	sensorOverlapBytes := 0
	for i := 0; i < world.sensors.count(); i++ {
		sensor := &world.sensors.data[i]
		sensorOverlapBytes += b3ArrayByteCount(&sensor.hits)
		sensorOverlapBytes += b3ArrayByteCount(&sensor.overlaps1)
		sensorOverlapBytes += b3ArrayByteCount(&sensor.overlaps2)
	}
	total += uint64(sensorOverlapBytes)

	if log {
		b3Log("owned arrays")
		b3Log("sensor overlaps: %d", sensorOverlapBytes)
	}

	// Shared hull database.
	hullDatabase := world.hullDatabase
	hullCount := b3HullMapSize(hullDatabase)
	hullBucketCount := b3HullMapBucketCount(hullDatabase)
	hullMapBytes := uint64(b3HullMapByteCount(hullDatabase))
	var hullDataBytes uint64
	for i := range hullDatabase.buckets {
		if hullDatabase.buckets[i].used {
			hullDataBytes += uint64(hullDatabase.buckets[i].Key.ByteCount)
		}
	}
	total += hullMapBytes + hullDataBytes

	if log {
		b3Log("hulls")
		b3Log("database: %d (%d, %d)", int(hullMapBytes), hullCount, hullBucketCount)
		b3Log("hull data: %d", int(hullDataBytes))
	}

	// broad-phase
	staticTreeBytes := DynamicTreeGetByteCount(&world.broadPhase.trees[StaticBody])
	kinematicTreeBytes := DynamicTreeGetByteCount(&world.broadPhase.trees[KinematicBody])
	dynamicTreeBytes := DynamicTreeGetByteCount(&world.broadPhase.trees[DynamicBody])
	pairSet := &world.broadPhase.pairSet
	pairSetBytes := b3GetHashSetBytes(pairSet)
	total += uint64(staticTreeBytes + kinematicTreeBytes + dynamicTreeBytes + pairSetBytes)

	if log {
		b3Log("broad-phase")
		b3Log("static tree: %d", staticTreeBytes)
		b3Log("kinematic tree: %d", kinematicTreeBytes)
		b3Log("dynamic tree: %d", dynamicTreeBytes)
		b3Log("pairSet: %d (%d, %d)", pairSetBytes, pairSet.count, pairSet.capacity)
	}

	stepContextBytes := int(unsafe.Sizeof(b3StepContext{}))
	total += uint64(stepContextBytes)

	if log {
		b3Log("step context: %d", stepContextBytes)
	}

	// solver sets
	bodySimCapacity := 0
	bodyStateCapacity := 0
	jointSimCapacity := 0
	contactIndexCapacity := 0
	islandSimCapacity := 0
	solverSetCapacity := b3GetSolverSetCount(world)
	for i := 0; i < solverSetCapacity; i++ {
		set := b3GetSolverSet(world, i)
		if set.setIndex == NullIndex {
			continue
		}

		bodySimCapacity += set.bodySims.capacity()
		bodyStateCapacity += set.bodyStates.capacity()
		jointSimCapacity += set.jointSims.capacity()
		contactIndexCapacity += set.contactIndices.capacity()
		islandSimCapacity += set.islandSims.capacity()
	}

	setBodySimBytes := bodySimCapacity * int(unsafe.Sizeof(b3BodySim{}))
	setBodyStateBytes := bodyStateCapacity * int(unsafe.Sizeof(b3BodyState{}))
	setJointSimBytes := jointSimCapacity * int(unsafe.Sizeof(b3JointSim{}))
	setContactSimBytes := contactIndexCapacity * int(unsafe.Sizeof(int(0)))
	setIslandSimBytes := islandSimCapacity * int(unsafe.Sizeof(b3IslandSim{}))
	total += uint64(setBodySimBytes + setBodyStateBytes + setJointSimBytes + setContactSimBytes + setIslandSimBytes)

	if log {
		b3Log("solver sets")
		b3Log("body sim: %d", setBodySimBytes)
		b3Log("body state: %d", setBodyStateBytes)
		b3Log("joint sim: %d", setJointSimBytes)
		b3Log("contact sim: %d", setContactSimBytes)
		b3Log("island sim: %d", setIslandSimBytes)
	}

	// constraint graph
	bodyBitSetBytes := 0
	graphContactBytes := 0
	graphJointSimBytes := 0
	for i := 0; i < GraphColorCount; i++ {
		c := &world.constraintGraph.colors[i]
		bodyBitSetBytes += b3GetBitSetBytes(&c.bodySet)
		graphContactBytes += b3ArrayByteCount(&c.convexContacts) + b3ArrayByteCount(&c.contacts)
		graphJointSimBytes += b3ArrayByteCount(&c.jointSims)
	}
	total += uint64(bodyBitSetBytes + graphJointSimBytes + graphContactBytes)

	if log {
		b3Log("constraint graph")
		b3Log("body bit sets: %d", bodyBitSetBytes)
		b3Log("joint sim: %d", graphJointSimBytes)
		b3Log("contact sim: %d", graphContactBytes)
	}

	// Per worker task storage and its bit sets
	taskContextBytes := b3ArrayByteCount(&world.taskContexts)
	for i := 0; i < world.taskContexts.count(); i++ {
		taskContext := &world.taskContexts.data[i]
		taskContextBytes += b3ArrayByteCount(&taskContext.sensorHits)
		taskContextBytes += b3ArrayByteCount(&taskContext.pairKeys)
		taskContextBytes += b3GetBitSetBytes(&taskContext.contactStateBitSet)
		taskContextBytes += b3GetBitSetBytes(&taskContext.jointStateBitSet)
		taskContextBytes += b3GetBitSetBytes(&taskContext.hitEventBitSet)
		taskContextBytes += b3GetBitSetBytes(&taskContext.awakeIslandBitSet)
	}

	sensorTaskContextBytes := b3ArrayByteCount(&world.sensorTaskContexts)
	for i := 0; i < world.sensorTaskContexts.count(); i++ {
		taskContext := &world.sensorTaskContexts.data[i]
		sensorTaskContextBytes += b3GetBitSetBytes(&taskContext.eventBits)
	}
	total += uint64(taskContextBytes + sensorTaskContextBytes)

	if log {
		b3Log("task contexts")
		b3Log("worker: %d", taskContextBytes)
		b3Log("sensor: %d", sensorTaskContextBytes)
	}

	// Double buffered event arrays
	eventBytes := 0
	eventBytes += b3ArrayByteCount(&world.bodyMoveEvents)
	eventBytes += b3ArrayByteCount(&world.sensorBeginEvents)
	eventBytes += b3ArrayByteCount(&world.contactBeginEvents)
	eventBytes += b3ArrayByteCount(&world.sensorEndEvents[0])
	eventBytes += b3ArrayByteCount(&world.sensorEndEvents[1])
	eventBytes += b3ArrayByteCount(&world.contactEndEvents[0])
	eventBytes += b3ArrayByteCount(&world.contactEndEvents[1])
	eventBytes += b3ArrayByteCount(&world.contactHitEvents)
	eventBytes += b3ArrayByteCount(&world.jointEvents)
	total += uint64(eventBytes)

	if log {
		b3Log("events: %d", eventBytes)
	}

	// Debug draw bit sets
	debugBytes := 0
	debugBytes += b3GetBitSetBytes(&world.debugBodySet)
	debugBytes += b3GetBitSetBytes(&world.debugJointSet)
	debugBytes += b3GetBitSetBytes(&world.debugContactSet)
	debugBytes += b3GetBitSetBytes(&world.debugIslandSet)
	total += uint64(debugBytes)

	if log {
		b3Log("debug draw: %d", debugBytes)
	}

	// stack allocator
	total += uint64(world.stack.capacity)

	if log {
		b3Log("stack allocator: %d", world.stack.capacity)
		b3Log("total: %d KB", uint32(total/1024))
	}

	return total
}

// WorldDumpMemoryStats dumps memory statistics to the log.
func WorldDumpMemoryStats(worldId WorldId) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	b3GetWorldByteCount(world, true)
}

// WorldGetCounters returns world counters and sizes.
func WorldGetCounters(worldId WorldId) Counters {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return Counters{}
	}

	var s Counters
	s.BodyCount = b3GetIdCount(&world.bodyIdPool)
	s.ShapeCount = b3GetIdCount(&world.shapeIdPool)
	s.ContactCount = b3GetIdCount(&world.contactIdPool)
	s.JointCount = b3GetIdCount(&world.jointIdPool)
	s.IslandCount = b3GetIdCount(&world.islandIdPool)

	staticTree := &world.broadPhase.trees[StaticBody]
	s.StaticTreeHeight = DynamicTreeGetHeight(staticTree)

	dynamicTree := &world.broadPhase.trees[DynamicBody]
	kinematicTree := &world.broadPhase.trees[KinematicBody]
	s.TreeHeight = MaxInt(DynamicTreeGetHeight(dynamicTree), DynamicTreeGetHeight(kinematicTree))

	s.SATCallCount = world.satCallCount
	s.SATCacheHitCount = world.satCacheHitCount
	s.ManifoldCounts = world.manifoldCounts
	s.StackUsed = world.stack.maxAllocation
	s.ByteCount = int64(b3GetWorldByteCount(world, false))
	s.TaskCount = world.stepContext.taskCount
	s.EnqueueCount = world.stepContext.enqueueCount

	s.AwakeContactCount = 0
	for i := 0; i < GraphColorCount; i++ {
		color := &world.constraintGraph.colors[i]
		colorContactCount := color.convexContacts.count() + color.contacts.count()
		s.ColorCounts[i] = colorContactCount + color.jointSims.count()
		s.AwakeContactCount += colorContactCount
	}
	s.AwakeContactCount += b3GetSolverSet(world, b3AwakeSet).contactIndices.count()

	s.RecycledContactCount = 0
	s.ArenaCapacity = 0
	s.DistanceIterations = 0
	s.PushBackIterations = 0
	s.RootIterations = 0
	for i := 0; i < world.workerCount; i++ {
		s.RecycledContactCount += world.taskContexts.data[i].recycledContactCount

		s.DistanceIterations = MaxInt(s.DistanceIterations, world.taskContexts.data[i].distanceIterations)
		s.PushBackIterations = MaxInt(s.PushBackIterations, world.taskContexts.data[i].pushBackIterations)
		s.RootIterations = MaxInt(s.RootIterations, world.taskContexts.data[i].rootIterations)
	}

	return s
}

type b3WorldQueryContext struct {
	world       *b3World
	fcn         OverlapResultFcn
	filter      QueryFilter
	userContext any
}

func b3TreeQueryCallback(proxyId int, userData uint64, context any) bool {
	_ = proxyId

	shapeId := int(userData)
	worldContext := context.(*b3WorldQueryContext)
	world := worldContext.world

	shape := &world.shapes.data[shapeId]

	shapeFilter := shape.filter
	queryFilter := worldContext.filter

	if !b3ShouldQueryCollide(&shapeFilter, &queryFilter) {
		return true
	}

	id := ShapeId{Index1: int32(shapeId + 1), World0: world.worldId, Generation: shape.generation}
	result := worldContext.fcn(id, worldContext.userContext)
	return result
}

// WorldOverlapAABB performs an overlap test for all shapes that potentially overlap the provided AABB.
func WorldOverlapAABB(worldId WorldId, aabb AABB, filter QueryFilter, fcn OverlapResultFcn, context any) TreeStats {
	var treeStats TreeStats

	if !IsValidAABB(aabb) {
		b3Log("invalid input: IsValidAABB(aabb) in WorldOverlapAABB\n")
		b3Assert(false, "IsValidAABB(aabb)")
		return treeStats
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return treeStats
	}

	var recWriter b3RecQueryWriter
	if world.recording != nil {
		b3RecQueryBegin(&recWriter, context, filter.Id, filter.Name)
		recWriter.overlapFcn = fcn
		b3RecW_WORLDID(&recWriter.buf, worldId)
		b3RecW_AABB(&recWriter.buf, aabb)
		b3RecW_QUERYFILTER(&recWriter.buf, filter)
		recWriter.countOffset = b3RecReserveU32(&recWriter.buf)
		fcn = b3RecOverlapTrampoline
		context = &recWriter
	}

	worldContext := b3WorldQueryContext{world: world, fcn: fcn, filter: filter, userContext: context}

	for i := 0; i < int(BodyTypeCount); i++ {
		treeResult := DynamicTreeQuery(&world.broadPhase.trees[i], aabb, filter.MaskBits, false, b3TreeQueryCallback, &worldContext)

		treeStats.NodeVisits += treeResult.NodeVisits
		treeStats.LeafVisits += treeResult.LeafVisits
	}

	if world.recording != nil {
		b3RecPatchU32(&recWriter.buf, recWriter.countOffset, recWriter.hitCount)
		b3RecW_TREESTATS(&recWriter.buf, treeStats)
		b3RecQueryCommit(world.recording, b3RecOpQueryOverlapAABB, &recWriter)
	}

	return treeStats
}

// WorldOverlapAABBStatic performs an overlap test against static bodies only.
func WorldOverlapAABBStatic(worldId WorldId, aabb AABB, filter QueryFilter, fcn OverlapResultFcn, context any) TreeStats {
	if !IsValidAABB(aabb) {
		b3Log("invalid input: IsValidAABB(aabb) in WorldOverlapAABBStatic\n")
		b3Assert(false, "IsValidAABB(aabb)")
		return TreeStats{}
	}

	world := b3GetWorldFromId(worldId)

	worldContext := b3WorldQueryContext{world: world, fcn: fcn, filter: filter, userContext: context}
	return b3DynamicTreeQueryRelaxed(&world.broadPhase.trees[StaticBody], aabb, filter.MaskBits, false,
		b3TreeQueryCallback, &worldContext)
}

type b3WorldOverlapContext struct {
	world       *b3World
	fcn         OverlapResultFcn
	filter      QueryFilter
	proxy       ShapeProxy
	origin      Pos
	userContext any
}

func b3TreeOverlapCallback(proxyId int, userData uint64, context any) bool {
	_ = proxyId

	shapeId := int(userData)
	worldContext := context.(*b3WorldOverlapContext)
	world := worldContext.world

	shape := &world.shapes.data[shapeId]

	shapeFilter := shape.filter
	queryFilter := worldContext.filter

	if !b3ShouldQueryCollide(&shapeFilter, &queryFilter) {
		return true
	}

	// Re-center on the query origin so the overlap test stays in float precision far from the origin
	body := &world.bodies.data[shape.bodyId]
	transform := ToRelativeTransform(b3GetBodyTransformQuick(world, body), worldContext.origin)

	overlapping := b3OverlapShape(shape, transform, &worldContext.proxy)
	if !overlapping {
		return true
	}

	id := ShapeId{Index1: int32(shape.id + 1), World0: world.worldId, Generation: shape.generation}
	result := worldContext.fcn(id, worldContext.userContext)
	return result
}

// WorldOverlapShape performs an overlap test for all shapes that overlap the provided shape proxy.
func WorldOverlapShape(worldId WorldId, origin Pos, proxy *ShapeProxy, filter QueryFilter, fcn OverlapResultFcn, context any) TreeStats {
	var treeStats TreeStats

	if !IsValidPosition(origin) {
		b3Log("invalid input: IsValidPosition(origin) in WorldOverlapShape\n")
		b3Assert(false, "IsValidPosition(origin)")
		return treeStats
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return treeStats
	}

	var recWriter b3RecQueryWriter
	if world.recording != nil {
		b3RecQueryBegin(&recWriter, context, filter.Id, filter.Name)
		recWriter.overlapFcn = fcn
		b3RecW_WORLDID(&recWriter.buf, worldId)
		b3RecW_POSITION(&recWriter.buf, origin)
		b3RecW_SHAPEPROXY(&recWriter.buf, *proxy)
		b3RecW_QUERYFILTER(&recWriter.buf, filter)
		recWriter.countOffset = b3RecReserveU32(&recWriter.buf)
		fcn = b3RecOverlapTrampoline
		context = &recWriter
	}

	// Bound the proxy in origin relative space then lift to a conservative world float box
	aabb := OffsetAABB(MakeAABB(proxy.Points, proxy.Radius), origin)
	worldContext := b3WorldOverlapContext{
		world:       world,
		fcn:         fcn,
		filter:      filter,
		proxy:       *proxy,
		origin:      origin,
		userContext: context,
	}

	for i := 0; i < int(BodyTypeCount); i++ {
		treeResult := DynamicTreeQuery(&world.broadPhase.trees[i], aabb, filter.MaskBits, false,
			b3TreeOverlapCallback, &worldContext)

		treeStats.NodeVisits += treeResult.NodeVisits
		treeStats.LeafVisits += treeResult.LeafVisits
	}

	if world.recording != nil {
		b3RecPatchU32(&recWriter.buf, recWriter.countOffset, recWriter.hitCount)
		b3RecW_TREESTATS(&recWriter.buf, treeStats)
		b3RecQueryCommit(world.recording, b3RecOpQueryOverlapShape, &recWriter)
	}

	return treeStats
}

// WorldOverlapShapeStatic performs a shape overlap test against static bodies only.
func WorldOverlapShapeStatic(worldId WorldId, origin Pos, proxy *ShapeProxy, filter QueryFilter, fcn OverlapResultFcn, context any) TreeStats {
	if !IsValidPosition(origin) {
		b3Log("invalid input: IsValidPosition(origin) in WorldOverlapShapeStatic\n")
		b3Assert(false, "IsValidPosition(origin)")
		return TreeStats{}
	}

	world := b3GetWorldFromId(worldId)

	aabb := OffsetAABB(MakeAABB(proxy.Points, proxy.Radius), origin)
	worldContext := b3WorldOverlapContext{
		world:       world,
		fcn:         fcn,
		filter:      filter,
		proxy:       *proxy,
		origin:      origin,
		userContext: context,
	}

	return b3DynamicTreeQueryRelaxed(&world.broadPhase.trees[StaticBody], aabb, filter.MaskBits, false,
		b3TreeOverlapCallback, &worldContext)
}

type b3WorldMoverContext struct {
	world       *b3World
	fcn         PlaneResultFcn
	filter      QueryFilter
	mover       Capsule
	origin      Pos
	userContext any
}

func b3TreeCollideCallback(proxyId int, userData uint64, context any) bool {
	_ = proxyId

	shapeId := int(userData)
	worldContext := context.(*b3WorldMoverContext)
	world := worldContext.world

	shape := &world.shapes.data[shapeId]

	shapeFilter := shape.filter
	queryFilter := worldContext.filter

	if !b3ShouldQueryCollide(&shapeFilter, &queryFilter) {
		return true
	}

	// Re-center on the query origin, the mover and the resulting planes are origin relative
	body := &world.bodies.data[shape.bodyId]
	bodyTransform := b3GetBodyTransformQuick(world, body)
	transform := ToRelativeTransform(bodyTransform, worldContext.origin)

	var buffer [64]PlaneResult
	count := b3CollideMover(buffer[:], shape, transform, &worldContext.mover)

	if count > 0 {
		id := ShapeId{Index1: int32(shape.id + 1), World0: world.worldId, Generation: shape.generation}
		return worldContext.fcn(id, buffer[:count], worldContext.userContext)
	}

	return true
}

// WorldCollideMover collides a capsule mover with the world, gathering collision planes.
func WorldCollideMover(worldId WorldId, origin Pos, mover *Capsule, filter QueryFilter, fcn PlaneResultFcn, context any) {
	if !IsValidPosition(origin) {
		b3Log("invalid input: IsValidPosition(origin) in WorldCollideMover\n")
		b3Assert(false, "IsValidPosition(origin)")
		return
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	var recWriter b3RecQueryWriter
	if world.recording != nil {
		b3RecQueryBegin(&recWriter, context, filter.Id, filter.Name)
		recWriter.planeFcn = fcn
		b3RecW_WORLDID(&recWriter.buf, worldId)
		b3RecW_POSITION(&recWriter.buf, origin)
		b3RecW_CAPSULE(&recWriter.buf, *mover)
		b3RecW_QUERYFILTER(&recWriter.buf, filter)
		recWriter.countOffset = b3RecReserveU32(&recWriter.buf)
		fcn = b3RecPlaneTrampoline
		context = &recWriter
	}

	r := Vec3{X: mover.Radius, Y: mover.Radius, Z: mover.Radius}

	relBox := AABB{
		LowerBound: Sub(Min(mover.Center1, mover.Center2), r),
		UpperBound: Add(Max(mover.Center1, mover.Center2), r),
	}
	aabb := OffsetAABB(relBox, origin)

	worldContext := b3WorldMoverContext{
		world:       world,
		fcn:         fcn,
		filter:      filter,
		mover:       *mover,
		origin:      origin,
		userContext: context,
	}

	for i := 0; i < int(BodyTypeCount); i++ {
		DynamicTreeQuery(&world.broadPhase.trees[i], aabb, filter.MaskBits, false, b3TreeCollideCallback, &worldContext)
	}

	if world.recording != nil {
		b3RecPatchU32(&recWriter.buf, recWriter.countOffset, recWriter.hitCount)
		b3RecQueryCommit(world.recording, b3RecOpQueryCollideMover, &recWriter)
	}
}

type b3WorldRayCastContext struct {
	compound    *b3CompoundRayScratch
	world       *b3World
	fcn         CastResultFcn
	filter      QueryFilter
	fraction    float32
	origin      Pos
	userContext any
}

func b3RayCastCallback(input *RayCastInput, proxyId int, userData uint64, context any) float32 {
	_ = proxyId

	shapeId := int(userData)
	worldContext := context.(*b3WorldRayCastContext)
	world := worldContext.world

	shape := &world.shapes.data[shapeId]
	shapeFilter := shape.filter
	queryFilter := worldContext.filter

	if !b3ShouldQueryCollide(&shapeFilter, &queryFilter) {
		return input.MaxFraction
	}

	body := &world.bodies.data[shape.bodyId]
	bodyTransform := b3GetBodyTransformQuick(world, body)
	transform := ToRelativeTransform(bodyTransform, worldContext.origin)

	localInput := *input
	localInput.Origin = Vec3Zero
	output := b3RayCastShapeScratch(shape, transform, &localInput, worldContext.compound)

	if output.Hit {
		b3Assert(output.Fraction <= input.MaxFraction, "output.Fraction <= input.MaxFraction")

		id := ShapeId{Index1: int32(shapeId + 1), World0: world.worldId, Generation: shape.generation}
		point := OffsetPos(worldContext.origin, output.Point)
		materialIndex := ClampInt(output.MaterialIndex, 0, shape.materialCount-1)
		userMaterialId := b3GetShapeMaterials(shape)[materialIndex].UserMaterialId

		triangleIndex := output.TriangleIndex
		childIndex := output.ChildIndex
		fraction := worldContext.fcn(id, point, output.Normal, output.Fraction, userMaterialId, triangleIndex, childIndex,
			worldContext.userContext)

		// The user may return -1 to skip this shape
		if 0.0 <= fraction && fraction <= 1.0 {
			worldContext.fraction = fraction
		}

		return fraction
	}

	return input.MaxFraction
}

// WorldCastRay casts a ray into the world to collect shapes in the path of the ray.
func WorldCastRay(worldId WorldId, origin Pos, translation Vec3, filter QueryFilter, fcn CastResultFcn, context any) TreeStats {
	var treeStats TreeStats

	if !IsValidPosition(origin) {
		b3Log("invalid input: IsValidPosition(origin) in WorldCastRay\n")
		b3Assert(false, "IsValidPosition(origin)")
		return treeStats
	}
	if !IsValidVec3(translation) {
		b3Log("invalid input: IsValidVec3(translation) in WorldCastRay\n")
		b3Assert(false, "IsValidVec3(translation)")
		return treeStats
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return treeStats
	}

	var recWriter b3RecQueryWriter
	if world.recording != nil {
		b3RecQueryBegin(&recWriter, context, filter.Id, filter.Name)
		recWriter.castFcn = fcn
		b3RecW_WORLDID(&recWriter.buf, worldId)
		b3RecW_POSITION(&recWriter.buf, origin)
		b3RecW_VEC3(&recWriter.buf, translation)
		b3RecW_QUERYFILTER(&recWriter.buf, filter)
		recWriter.countOffset = b3RecReserveU32(&recWriter.buf)
		fcn = b3RecCastTrampoline
		context = &recWriter
	}

	// The tree traverses in float relative to the world origin. Each shape is then re-differenced at
	// full precision against the origin, so a hit stays accurate far from the origin.
	input := RayCastInput{Origin: ToVec3(origin), Translation: translation, MaxFraction: 1.0}

	worldContext := b3WorldRayCastContext{
		world:       world,
		fcn:         fcn,
		filter:      filter,
		fraction:    1.0,
		origin:      origin,
		userContext: context,
	}

	for i := 0; i < int(BodyTypeCount); i++ {
		treeResult := DynamicTreeRayCast(&world.broadPhase.trees[i], &input, filter.MaskBits, false, b3RayCastCallback, &worldContext)
		treeStats.NodeVisits += treeResult.NodeVisits
		treeStats.LeafVisits += treeResult.LeafVisits

		if worldContext.fraction == 0.0 {
			break
		}

		input.MaxFraction = worldContext.fraction
	}

	if world.recording != nil {
		b3RecPatchU32(&recWriter.buf, recWriter.countOffset, recWriter.hitCount)
		b3RecW_TREESTATS(&recWriter.buf, treeStats)
		b3RecQueryCommit(world.recording, b3RecOpQueryCastRay, &recWriter)
	}

	return treeStats
}

// WorldCastRayStatic casts a ray against static bodies only.
func WorldCastRayStatic(worldId WorldId, origin Pos, translation Vec3, filter QueryFilter, fcn CastResultFcn, context any) TreeStats {
	if !IsValidPosition(origin) {
		b3Log("invalid input: IsValidPosition(origin) in WorldCastRayStatic\n")
		b3Assert(false, "IsValidPosition(origin)")
		return TreeStats{}
	}
	if !IsValidVec3(translation) {
		b3Log("invalid input: IsValidVec3(translation) in WorldCastRayStatic\n")
		b3Assert(false, "IsValidVec3(translation)")
		return TreeStats{}
	}

	world := b3GetWorldFromId(worldId)

	input := RayCastInput{Origin: ToVec3(origin), Translation: translation, MaxFraction: 1.0}
	worldContext := b3WorldRayCastContext{
		world:       world,
		fcn:         fcn,
		filter:      filter,
		fraction:    1.0,
		origin:      origin,
		userContext: context,
	}

	return b3DynamicTreeRayCastRelaxed(&world.broadPhase.trees[StaticBody], &input, filter.MaskBits, false,
		b3RayCastCallback, &worldContext)
}

// This callback finds the closest hit. This is the most common callback used in games.
func b3RayCastClosestFcn(shapeId ShapeId, point Pos, normal Vec3, fraction float32, userMaterialId uint64,
	triangleIndex, childIndex int, context any) float32 {
	// Ignore initial overlap
	if fraction == 0.0 {
		return -1.0
	}

	rayResult := context.(*RayResult)
	rayResult.ShapeId = shapeId
	rayResult.Point = point
	rayResult.Normal = normal
	rayResult.Fraction = fraction
	rayResult.UserMaterialId = userMaterialId
	rayResult.TriangleIndex = triangleIndex
	rayResult.ChildIndex = childIndex
	rayResult.Hit = true
	return fraction
}

// WorldCastRayClosest casts a ray into the world and returns the closest hit.
func WorldCastRayClosest(worldId WorldId, origin Pos, translation Vec3, filter QueryFilter) RayResult {
	var scratch RayCastScratch
	return scratch.CastRayClosest(worldId, origin, translation, filter)
}

// RayCastScratch holds reusable storage for synchronous closest-hit queries.
// The zero value is ready to use. Use separate scratch for concurrent callers.
type RayCastScratch struct {
	compound b3CompoundRayScratch
	context  b3WorldRayCastContext
	result   RayResult
	subInput RayCastInput
}

// CastRayClosest is equivalent to WorldCastRayClosest and reuses the callback
// state across calls, including compound traversal. Recording may still allocate.
func (s *RayCastScratch) CastRayClosest(worldId WorldId, origin Pos, translation Vec3, filter QueryFilter) RayResult {
	result := &s.result
	*result = RayResult{}

	if !IsValidPosition(origin) {
		b3Log("invalid input: IsValidPosition(origin) in WorldCastRayClosest\n")
		b3Assert(false, "IsValidPosition(origin)")
		return *result
	}
	if !IsValidVec3(translation) {
		b3Log("invalid input: IsValidVec3(translation) in WorldCastRayClosest\n")
		b3Assert(false, "IsValidVec3(translation)")
		return *result
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return *result
	}

	// The tree traverses in float relative to the world origin. Each shape is then re-differenced at
	// full precision against its body, so a hit stays accurate far from the origin.
	input := RayCastInput{Origin: ToVec3(origin), Translation: translation, MaxFraction: 1.0}
	worldContext := &s.context
	*worldContext = b3WorldRayCastContext{
		compound:    &s.compound,
		world:       world,
		fcn:         b3RayCastClosestFcn,
		filter:      filter,
		fraction:    1.0,
		origin:      origin,
		userContext: result,
	}

	for i := 0; i < int(BodyTypeCount); i++ {
		treeResult := b3RayCastDynamicTree(&world.broadPhase.trees[i], &input, filter.MaskBits, false, b3RayCastCallback, worldContext, false, &s.subInput)
		result.NodeVisits += treeResult.NodeVisits
		result.LeafVisits += treeResult.LeafVisits

		if worldContext.fraction == 0.0 {
			break
		}

		input.MaxFraction = worldContext.fraction
	}
	*worldContext = b3WorldRayCastContext{}

	// Closed query, no user callback: record the inputs and the single result for the replay compare.
	if world.recording != nil {
		var recWriter b3RecQueryWriter
		b3RecQueryBegin(&recWriter, nil, filter.Id, filter.Name)
		b3RecW_WORLDID(&recWriter.buf, worldId)
		b3RecW_POSITION(&recWriter.buf, origin)
		b3RecW_VEC3(&recWriter.buf, translation)
		b3RecW_QUERYFILTER(&recWriter.buf, filter)
		b3RecW_RAYRESULT(&recWriter.buf, *result)
		b3RecQueryCommit(world.recording, b3RecOpQueryCastRayClosest, &recWriter)
	}

	return *result
}

type b3WorldShapeCastContext struct {
	world       *b3World
	fcn         CastResultFcn
	filter      QueryFilter
	fraction    float32
	origin      Pos
	input       ShapeCastInput
	userContext any
}

func b3ShapeCastCallback(input *BoxCastInput, proxyId int, userData uint64, context any) float32 {
	_ = proxyId

	shapeId := int(userData)
	worldContext := context.(*b3WorldShapeCastContext)
	world := worldContext.world

	shape := &world.shapes.data[shapeId]
	shapeFilter := shape.filter
	queryFilter := worldContext.filter

	if !b3ShouldQueryCollide(&shapeFilter, &queryFilter) {
		return input.MaxFraction
	}

	// Rebuild from the origin relative input, taking only the advancing fraction from the tree.
	// The tree box is world float and would lose the cast far from the origin.
	localInput := worldContext.input
	localInput.MaxFraction = input.MaxFraction

	// Re-center on the query origin so the per-shape cast stays in float precision far from the origin
	body := &world.bodies.data[shape.bodyId]
	transform := ToRelativeTransform(b3GetBodyTransformQuick(world, body), worldContext.origin)

	output := b3ShapeCastShape(shape, transform, &localInput)

	if output.Hit {
		id := ShapeId{Index1: int32(shapeId + 1), World0: world.worldId, Generation: shape.generation}
		materialIndex := ClampInt(output.MaterialIndex, 0, shape.materialCount-1)
		userMaterialId := b3GetShapeMaterials(shape)[materialIndex].UserMaterialId

		triangleIndex := output.TriangleIndex
		childIndex := output.ChildIndex
		fraction := worldContext.fcn(id, OffsetPos(worldContext.origin, output.Point), output.Normal, output.Fraction,
			userMaterialId, triangleIndex, childIndex, worldContext.userContext)

		// The user may return -1 to skip this shape
		if 0.0 <= fraction && fraction <= 1.0 {
			worldContext.fraction = fraction
		}

		return fraction
	}

	return input.MaxFraction
}

// WorldCastShape casts a shape proxy through the world.
func WorldCastShape(worldId WorldId, origin Pos, proxy *ShapeProxy, translation Vec3,
	filter QueryFilter, fcn CastResultFcn, context any) TreeStats {
	var treeStats TreeStats

	if !IsValidPosition(origin) {
		b3Log("invalid input: IsValidPosition(origin) in WorldCastShape\n")
		b3Assert(false, "IsValidPosition(origin)")
		return treeStats
	}
	if !IsValidVec3(translation) {
		b3Log("invalid input: IsValidVec3(translation) in WorldCastShape\n")
		b3Assert(false, "IsValidVec3(translation)")
		return treeStats
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return treeStats
	}

	var recWriter b3RecQueryWriter
	if world.recording != nil {
		b3RecQueryBegin(&recWriter, context, filter.Id, filter.Name)
		recWriter.castFcn = fcn
		b3RecW_WORLDID(&recWriter.buf, worldId)
		b3RecW_POSITION(&recWriter.buf, origin)
		b3RecW_SHAPEPROXY(&recWriter.buf, *proxy)
		b3RecW_VEC3(&recWriter.buf, translation)
		b3RecW_QUERYFILTER(&recWriter.buf, filter)
		recWriter.countOffset = b3RecReserveU32(&recWriter.buf)
		fcn = b3RecCastTrampoline
		context = &recWriter
	}

	worldContext := b3WorldShapeCastContext{
		world:    world,
		fcn:      fcn,
		filter:   filter,
		fraction: 1.0,
		origin:   origin,
		input: ShapeCastInput{
			Proxy:       *proxy,
			Translation: translation,
			MaxFraction: 1.0,
			CanEncroach: false,
		},
		userContext: context,
	}

	// Bound the proxy in origin relative space then lift to a conservative world float box.
	localBox := MakeAABB(proxy.Points, proxy.Radius)
	treeInput := BoxCastInput{Box: OffsetAABB(localBox, origin), Translation: translation, MaxFraction: 1.0}

	for i := 0; i < int(BodyTypeCount); i++ {
		treeResult := DynamicTreeBoxCast(&world.broadPhase.trees[i], &treeInput, filter.MaskBits, false,
			b3ShapeCastCallback, &worldContext)
		treeStats.NodeVisits += treeResult.NodeVisits
		treeStats.LeafVisits += treeResult.LeafVisits

		if worldContext.fraction == 0.0 {
			break
		}

		treeInput.MaxFraction = worldContext.fraction
	}

	if world.recording != nil {
		b3RecPatchU32(&recWriter.buf, recWriter.countOffset, recWriter.hitCount)
		b3RecW_TREESTATS(&recWriter.buf, treeStats)
		b3RecQueryCommit(world.recording, b3RecOpQueryCastShape, &recWriter)
	}

	return treeStats
}

// WorldCastShapeStatic casts a shape proxy against static bodies only.
func WorldCastShapeStatic(worldId WorldId, origin Pos, proxy *ShapeProxy, translation Vec3,
	filter QueryFilter, fcn CastResultFcn, context any) TreeStats {
	if !IsValidPosition(origin) {
		b3Log("invalid input: IsValidPosition(origin) in WorldCastShapeStatic\n")
		b3Assert(false, "IsValidPosition(origin)")
		return TreeStats{}
	}
	if !IsValidVec3(translation) {
		b3Log("invalid input: IsValidVec3(translation) in WorldCastShapeStatic\n")
		b3Assert(false, "IsValidVec3(translation)")
		return TreeStats{}
	}

	world := b3GetWorldFromId(worldId)

	worldContext := b3WorldShapeCastContext{
		world:    world,
		fcn:      fcn,
		filter:   filter,
		fraction: 1.0,
		origin:   origin,
		input: ShapeCastInput{
			Proxy:       *proxy,
			Translation: translation,
			MaxFraction: 1.0,
			CanEncroach: false,
		},
		userContext: context,
	}

	localBox := MakeAABB(proxy.Points, proxy.Radius)
	treeInput := BoxCastInput{Box: OffsetAABB(localBox, origin), Translation: translation, MaxFraction: 1.0}

	return b3DynamicTreeBoxCastRelaxed(&world.broadPhase.trees[StaticBody], &treeInput, filter.MaskBits, false,
		b3ShapeCastCallback, &worldContext)
}

type b3WorldMoverCastContext struct {
	world       *b3World
	fcn         MoverFilterFcn
	filter      QueryFilter
	fraction    float32
	origin      Pos
	input       ShapeCastInput
	userContext any
}

func b3MoverCastCallback(input *BoxCastInput, proxyId int, userData uint64, context any) float32 {
	_ = proxyId

	shapeId := int(userData)
	worldContext := context.(*b3WorldMoverCastContext)
	world := worldContext.world

	shape := &world.shapes.data[shapeId]
	shapeFilter := shape.filter
	queryFilter := worldContext.filter

	if !b3ShouldQueryCollide(&shapeFilter, &queryFilter) {
		return worldContext.fraction
	}

	if worldContext.fcn != nil {
		id := ShapeId{Index1: int32(shapeId + 1), World0: world.worldId, Generation: shape.generation}
		shouldCollide := worldContext.fcn(id, worldContext.userContext)
		if !shouldCollide {
			return worldContext.fraction
		}
	}

	// Rebuild from the origin relative input, taking only the advancing fraction from the tree
	localInput := worldContext.input
	localInput.MaxFraction = input.MaxFraction

	// Re-center on the query origin so the per-shape cast stays in float precision far from the origin
	body := &world.bodies.data[shape.bodyId]
	transform := ToRelativeTransform(b3GetBodyTransformQuick(world, body), worldContext.origin)

	output := b3ShapeCastShape(shape, transform, &localInput)
	if output.Fraction == 0.0 {
		// Ignore overlapping shapes
		return worldContext.fraction
	}

	worldContext.fraction = output.Fraction
	return output.Fraction
}

// WorldCastMover casts a capsule mover through the world.
func WorldCastMover(worldId WorldId, origin Pos, mover *Capsule, translation Vec3, filter QueryFilter,
	fcn MoverFilterFcn, context any) float32 {
	if !IsValidPosition(origin) {
		b3Log("invalid input: IsValidPosition(origin) in WorldCastMover\n")
		b3Assert(false, "IsValidPosition(origin)")
		return 1.0
	}
	if !IsValidVec3(translation) {
		b3Log("invalid input: IsValidVec3(translation) in WorldCastMover\n")
		b3Assert(false, "IsValidVec3(translation)")
		return 1.0
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return 1.0
	}

	// The mover filter is a per-shape bool(shapeId, ctx) decision, the same shape as an overlap
	// callback, so the overlap trampoline captures it. Installing it even when the user passed no
	// filter records an accept-all stream that replays identically.
	var recWriter b3RecQueryWriter
	if world.recording != nil {
		b3RecQueryBegin(&recWriter, context, filter.Id, filter.Name)
		recWriter.moverFilterFcn = fcn
		b3RecW_WORLDID(&recWriter.buf, worldId)
		b3RecW_POSITION(&recWriter.buf, origin)
		b3RecW_CAPSULE(&recWriter.buf, *mover)
		b3RecW_VEC3(&recWriter.buf, translation)
		b3RecW_QUERYFILTER(&recWriter.buf, filter)
		recWriter.countOffset = b3RecReserveU32(&recWriter.buf)
		fcn = b3RecOverlapTrampoline
		context = &recWriter
	}

	centers := [2]Vec3{mover.Center1, mover.Center2}
	worldContext := b3WorldMoverCastContext{
		world:    world,
		fcn:      fcn,
		filter:   filter,
		fraction: 1.0,
		origin:   origin,
		input: ShapeCastInput{
			Proxy:       ShapeProxy{Points: centers[:], Radius: mover.Radius},
			Translation: translation,
			MaxFraction: 1.0,
			CanEncroach: mover.Radius > 0.0,
		},
		userContext: context,
	}

	// Bound the capsule in origin relative space then lift to a conservative world float box
	treeInput := BoxCastInput{
		Box:         OffsetAABB(MakeAABB(centers[:], mover.Radius), origin),
		Translation: translation,
		MaxFraction: 1.0,
	}

	for i := 0; i < int(BodyTypeCount); i++ {
		DynamicTreeBoxCast(&world.broadPhase.trees[i], &treeInput, filter.MaskBits, false, b3MoverCastCallback, &worldContext)

		if worldContext.fraction == 0.0 {
			break
		}

		treeInput.MaxFraction = worldContext.fraction
	}

	if world.recording != nil {
		b3RecPatchU32(&recWriter.buf, recWriter.countOffset, recWriter.hitCount)
		b3RecW_F32(&recWriter.buf, worldContext.fraction)
		b3RecQueryCommit(world.recording, b3RecOpQueryCastMover, &recWriter)
	}

	return worldContext.fraction
}

// WorldSetCustomFilterCallback registers the optional custom filter callback.
func WorldSetCustomFilterCallback(worldId WorldId, fcn CustomFilterFcn, context any) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}
	world.customFilterFcn = fcn
	world.customFilterContext = context
}

// WorldSetPreSolveCallback registers the optional pre-solve callback.
func WorldSetPreSolveCallback(worldId WorldId, fcn PreSolveFcn, context any) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}
	world.preSolveFcn = fcn
	world.preSolveContext = context
}

// WorldSetGravity sets the gravity vector for the entire world.
func WorldSetGravity(worldId WorldId, gravity Vec3) {
	if !IsValidVec3(gravity) {
		b3Log("invalid input: IsValidVec3(gravity) in WorldSetGravity\n")
		b3Assert(false, "IsValidVec3(gravity)")
		return
	}

	world := b3GetWorldFromId(worldId)

	if world.recording != nil {
		recArgs := b3RecArgs_WorldSetGravity{world: worldId, gravity: gravity}
		b3RecWrite_WorldSetGravity(world.recording, &recArgs)
	}

	world.gravity = gravity
}

// WorldGetGravity returns the gravity vector for the world.
func WorldGetGravity(worldId WorldId) Vec3 {
	world := b3GetWorldFromId(worldId)
	return world.gravity
}

type b3ExplosionContext struct {
	world          *b3World
	position       Pos
	radius         float32
	falloff        float32
	impulsePerArea float32
}

func b3ExplosionCallback(proxyId int, userData uint64, context any) bool {
	_ = proxyId

	shapeId := int(userData)
	explosionContext := context.(*b3ExplosionContext)
	world := explosionContext.world

	shape := &world.shapes.data[shapeId]
	if shape.explosionScale == 0.0 {
		return true
	}

	body := &world.bodies.data[shape.bodyId]
	b3Assert(body.bodyType == DynamicBody, "body.bodyType == DynamicBody")

	xf := b3GetBodyTransformQuick(world, body)

	// Re-center the explosion into the shape local frame so distance and direction stay precise
	// far from the origin. Everything below runs in that near-origin frame.
	localPosition := InvTransformWorldPoint(xf, explosionContext.position)
	localPoints := [1]Vec3{localPosition}

	input := DistanceInput{
		ProxyA:    b3MakeShapeProxy(shape),
		ProxyB:    ShapeProxy{Points: localPoints[:], Radius: 0.0},
		Transform: TransformIdentity,
		UseRadii:  true,
	}

	var cache SimplexCache
	output := ShapeDistance(&input, &cache, nil)

	radius := explosionContext.radius
	falloff := explosionContext.falloff
	if output.Distance > radius+falloff {
		return true
	}

	b3WakeBody(world, body)

	if body.setIndex != b3AwakeSet {
		return true
	}

	// Witness point is already in the body local query frame
	closestPoint := output.PointA
	if output.Distance == 0.0 {
		closestPoint = b3GetShapeCentroid(shape)
	}

	direction := Sub(closestPoint, localPosition)
	if LengthSquared(direction) > 100.0*fltEps*fltEps {
		direction = Normalize(direction)
	} else {
		direction = Vec3{X: 1.0, Y: 0.0, Z: 0.0}
	}

	area := b3GetShapeProjectedArea(shape, direction)
	scale := float32(1.0)
	if output.Distance > radius && falloff > 0.0 {
		scale = ClampFloat((radius+falloff-output.Distance)/falloff, 0.0, 1.0)
	}

	magnitude := explosionContext.impulsePerArea * area * scale * shape.explosionScale
	impulse := MulSV(magnitude, RotateVector(xf.Q, direction))

	localIndex := body.localIndex
	set := b3GetSolverSet(world, b3AwakeSet)
	state := &set.bodyStates.data[localIndex]
	bodySim := &set.bodySims.data[localIndex]
	state.linearVelocity = MulAdd(state.linearVelocity, bodySim.invMass, impulse)

	// Lever arm from the center of mass to the closest point, rotated to world
	r := RotateVector(xf.Q, Sub(closestPoint, bodySim.localCenter))
	state.angularVelocity = Add(state.angularVelocity, MulMV(bodySim.invInertiaWorld, Cross(r, impulse)))

	return true
}

// WorldExplode applies a radial explosion to dynamic bodies.
func WorldExplode(worldId WorldId, explosionDef *ExplosionDef) {
	maskBits := explosionDef.MaskBits
	position := explosionDef.Position
	radius := explosionDef.Radius
	falloff := explosionDef.Falloff
	impulsePerArea := explosionDef.ImpulsePerArea

	if !IsValidPosition(position) {
		b3Log("invalid input: IsValidPosition(position) in WorldExplode\n")
		b3Assert(false, "IsValidPosition(position)")
		return
	}
	if !(IsValidFloat(radius) && radius >= 0.0) {
		b3Log("invalid input: IsValidFloat(radius) && radius >= 0.0 in WorldExplode\n")
		b3Assert(false, "IsValidFloat(radius) && radius >= 0.0")
		return
	}
	if !(IsValidFloat(falloff) && falloff >= 0.0) {
		b3Log("invalid input: IsValidFloat(falloff) && falloff >= 0.0 in WorldExplode\n")
		b3Assert(false, "IsValidFloat(falloff) && falloff >= 0.0")
		return
	}
	if !IsValidFloat(impulsePerArea) {
		b3Log("invalid input: IsValidFloat(impulsePerArea) in WorldExplode\n")
		b3Assert(false, "IsValidFloat(impulsePerArea)")
		return
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldExplode{world: worldId, def: *explosionDef}
		b3RecWrite_WorldExplode(world.recording, &recArgs)
	}

	// Locked due to waking
	world.locked = true

	explosionContext := b3ExplosionContext{
		world:          world,
		position:       position,
		radius:         radius,
		falloff:        falloff,
		impulsePerArea: impulsePerArea,
	}

	// The broad-phase tree is float, so translate a local query box out to world with outward rounding
	extent := radius + falloff
	localBox := AABB{
		LowerBound: Vec3{X: -extent, Y: -extent, Z: -extent},
		UpperBound: Vec3{X: extent, Y: extent, Z: extent},
	}
	aabb := OffsetAABB(localBox, position)

	DynamicTreeQuery(&world.broadPhase.trees[DynamicBody], aabb, maskBits, false, b3ExplosionCallback, &explosionContext)

	world.locked = false
}

// WorldRebuildStaticTree performs a full rebuild of the static broad-phase tree.
func WorldRebuildStaticTree(worldId WorldId) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldRebuildStaticTree{world: worldId}
		b3RecWrite_WorldRebuildStaticTree(world.recording, &recArgs)
	}

	staticTree := &world.broadPhase.trees[StaticBody]
	DynamicTreeRebuild(staticTree, true)
}

// WorldEnableSpeculative enables or disables speculative collision for internal testing.
func WorldEnableSpeculative(worldId WorldId, flag bool) {
	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_WorldEnableSpeculative{world: worldId, flag: flag}
		b3RecWrite_WorldEnableSpeculative(world.recording, &recArgs)
	}

	world.enableSpeculative = flag
}

// b3ValidateConnectivity validates island graph connectivity for each body.
func b3ValidateConnectivity(world *b3World) {
	if !b3ValidationEnabled {
		return
	}

	bodies := world.bodies.data
	bodyCapacity := world.bodies.count()

	for bodyIndex := 0; bodyIndex < bodyCapacity; bodyIndex++ {
		body := &bodies[bodyIndex]
		if body.id == NullIndex {
			b3ValidateFreeId(&world.bodyIdPool, bodyIndex)
			continue
		}

		b3Assert(bodyIndex == body.id, "bodyIndex == body.id")

		bodyIslandId := body.islandId
		bodySetIndex := body.setIndex

		contactKey := body.headContactKey
		for contactKey != NullIndex {
			contactId := contactKey >> 1
			edgeIndex := contactKey & 1

			contact := &world.contacts.data[contactId]

			touching := (contact.flags & b3ContactTouchingFlag) != 0
			if touching {
				if bodySetIndex != b3StaticSet {
					contactIslandId := contact.islandId
					b3Assert(contactIslandId == bodyIslandId, "contactIslandId == bodyIslandId")
				}
			} else {
				b3Assert(contact.islandId == NullIndex, "contact.islandId == NullIndex")
			}

			contactKey = contact.edges[edgeIndex].nextKey
		}

		jointKey := body.headJointKey
		for jointKey != NullIndex {
			jointId := jointKey >> 1
			edgeIndex := jointKey & 1

			joint := &world.joints.data[jointId]

			otherEdgeIndex := edgeIndex ^ 1

			otherBody := &world.bodies.data[joint.edges[otherEdgeIndex].bodyId]

			if bodySetIndex == b3DisabledSet || otherBody.setIndex == b3DisabledSet {
				b3Assert(joint.islandId == NullIndex, "joint.islandId == NullIndex")
			} else if bodySetIndex == b3StaticSet {
				if otherBody.setIndex == b3StaticSet {
					b3Assert(joint.islandId == NullIndex, "joint.islandId == NullIndex")
				}
			} else if body.bodyType != DynamicBody && otherBody.bodyType != DynamicBody {
				b3Assert(joint.islandId == NullIndex, "joint.islandId == NullIndex")
			} else {
				jointIslandId := joint.islandId
				b3Assert(jointIslandId == bodyIslandId, "jointIslandId == bodyIslandId")
			}

			jointKey = joint.edges[edgeIndex].nextKey
		}
	}
}

// b3ValidateSolverSets validates solver sets, but not island connectivity.
func b3ValidateSolverSets(world *b3World) {
	if !b3ValidationEnabled {
		return
	}

	b3Assert(b3GetIdCapacity(&world.bodyIdPool) == world.bodies.count(), "bodyIdPool capacity")
	b3Assert(b3GetIdCapacity(&world.contactIdPool) == world.contacts.count(), "contactIdPool capacity")
	b3Assert(b3GetIdCapacity(&world.jointIdPool) == world.joints.count(), "jointIdPool capacity")
	b3Assert(b3GetIdCapacity(&world.islandIdPool) == world.islands.count(), "islandIdPool capacity")
	b3Assert(b3GetIdCapacity(&world.solverSetIdPool) == b3GetSolverSetCount(world), "solverSetIdPool capacity")

	// Ensure the encoded body sim indices are correct.
	for contactIndex := 0; contactIndex < world.contacts.count(); contactIndex++ {
		contact := &world.contacts.data[contactIndex]
		if contact.contactId == NullIndex {
			continue
		}

		bodyA := &world.bodies.data[contact.edges[0].bodyId]
		bodyB := &world.bodies.data[contact.edges[1].bodyId]
		b3Assert(contact.encodedBodySimA == b3EncodeBodySimIndex(bodyA), "encodedBodySimA")
		b3Assert(contact.encodedBodySimB == b3EncodeBodySimIndex(bodyB), "encodedBodySimB")
	}

	activeSetCount := 0
	totalBodyCount := 0
	totalJointCount := 0
	totalContactCount := 0
	totalIslandCount := 0

	// Validate all solver sets
	setCount := b3GetSolverSetCount(world)
	for setIndex := 0; setIndex < setCount; setIndex++ {
		set := b3GetSolverSet(world, setIndex)
		if set.setIndex != NullIndex {
			activeSetCount += 1

			if setIndex == b3StaticSet {
				b3Assert(set.contactIndices.count() == 0, "static set contacts == 0")
				b3Assert(set.islandSims.count() == 0, "static set islands == 0")
				b3Assert(set.bodyStates.count() == 0, "static set bodyStates == 0")
			} else if setIndex == b3DisabledSet {
				b3Assert(set.islandSims.count() == 0, "disabled set islands == 0")
				b3Assert(set.bodyStates.count() == 0, "disabled set bodyStates == 0")
			} else if setIndex == b3AwakeSet {
				b3Assert(set.bodySims.count() == set.bodyStates.count(), "awake bodySims == bodyStates")
				b3Assert(set.jointSims.count() == 0, "awake set jointSims == 0")
			} else {
				b3Assert(set.bodyStates.count() == 0, "sleeping set bodyStates == 0")
			}

			// Validate bodies
			{
				bodies := world.bodies.data
				b3Assert(set.bodySims.count() >= 0, "bodySims.count >= 0")
				totalBodyCount += set.bodySims.count()
				for i := 0; i < set.bodySims.count(); i++ {
					bodySim := &set.bodySims.data[i]

					bodyId := bodySim.bodyId
					b3Assert(0 <= bodyId && bodyId < world.bodies.count(), "valid bodyId")
					body := &bodies[bodyId]
					b3Assert(body.setIndex == setIndex, "body.setIndex == setIndex")
					b3Assert(body.localIndex == i, "body.localIndex == i")

					syncedFlags := body.flags &^ (b3IsFast | b3BodyTransientFlags)
					b3Assert((bodySim.flags&syncedFlags) == syncedFlags, "bodySim syncedFlags")

					bodyState := b3GetBodyState(world, body)
					if bodyState != nil {
						b3Assert((bodyState.flags&syncedFlags) == syncedFlags, "bodyState syncedFlags")
					}

					if body.bodyType == DynamicBody {
						b3Assert((body.flags&b3DynamicFlag) != 0, "dynamic body flag")
					}

					if setIndex == b3DisabledSet {
						b3Assert(body.headContactKey == NullIndex, "disabled body has no contacts")
					}

					// Validate body shapes
					prevShapeId := NullIndex
					shapeId := body.headShapeId
					for shapeId != NullIndex {
						shape := &world.shapes.data[shapeId]
						b3Assert(shape.id == shapeId, "shape.id == shapeId")
						b3Assert(shape.prevShapeId == prevShapeId, "shape.prevShapeId == prevShapeId")

						if setIndex == b3DisabledSet {
							b3Assert(shape.proxyKey == NullIndex, "disabled shape has null proxyKey")
						} else if setIndex == b3StaticSet {
							b3Assert(b3ProxyType(shape.proxyKey) == StaticBody, "static shape proxyType")
						} else {
							proxyType := b3ProxyType(shape.proxyKey)
							b3Assert(proxyType == KinematicBody || proxyType == DynamicBody, "non-static shape proxyType")
						}

						prevShapeId = shapeId
						shapeId = shape.nextShapeId
					}

					// Validate body contacts
					contactKey := body.headContactKey
					for contactKey != NullIndex {
						contactId := contactKey >> 1
						edgeIndex := contactKey & 1

						contact := &world.contacts.data[contactId]
						b3Assert(contact.setIndex != b3StaticSet, "contact not in static set")
						b3Assert(contact.edges[0].bodyId == bodyId || contact.edges[1].bodyId == bodyId, "contact references body")
						contactKey = contact.edges[edgeIndex].nextKey
					}

					// Validate body joints
					jointKey := body.headJointKey
					for jointKey != NullIndex {
						jointId := jointKey >> 1
						edgeIndex := jointKey & 1

						joint := &world.joints.data[jointId]

						otherEdgeIndex := edgeIndex ^ 1
						otherBody := &world.bodies.data[joint.edges[otherEdgeIndex].bodyId]

						if setIndex == b3DisabledSet || otherBody.setIndex == b3DisabledSet {
							b3Assert(joint.setIndex == b3DisabledSet, "joint in disabled set")
						} else if setIndex == b3StaticSet && otherBody.setIndex == b3StaticSet {
							b3Assert(joint.setIndex == b3StaticSet, "joint in static set")
						} else if body.bodyType != DynamicBody && otherBody.bodyType != DynamicBody {
							b3Assert(joint.setIndex == b3StaticSet, "non-dynamic joint in static set")
						} else if setIndex == b3AwakeSet {
							b3Assert(joint.setIndex == b3AwakeSet, "joint in awake set")
						} else if setIndex >= b3FirstSleepingSet {
							b3Assert(joint.setIndex == setIndex, "joint in sleeping set")
						}

						jointSim := b3GetJointSim(world, joint)
						b3Assert(jointSim.jointId == jointId, "jointSim.jointId == jointId")
						b3Assert(jointSim.bodyIdA == joint.edges[0].bodyId, "jointSim.bodyIdA")
						b3Assert(jointSim.bodyIdB == joint.edges[1].bodyId, "jointSim.bodyIdB")

						jointKey = joint.edges[edgeIndex].nextKey
					}
				}
			}

			// Validate contacts
			{
				b3Assert(set.contactIndices.count() >= 0, "contactIndices.count >= 0")
				totalContactCount += set.contactIndices.count()
				for i := 0; i < set.contactIndices.count(); i++ {
					contactIndex := set.contactIndices.data[i]
					contact := &world.contacts.data[contactIndex]
					if setIndex == b3AwakeSet {
						b3Assert(contact.manifoldCount == 0 || (contact.flags&b3SimStartedTouching) != 0, "awake non-touching contact")
					}
					b3Assert(contact.setIndex == setIndex, "contact.setIndex == setIndex")
					b3Assert(contact.colorIndex == NullIndex, "contact.colorIndex == NullIndex")
					b3Assert(contact.localIndex == i, "contact.localIndex == i")
				}
			}

			// Validate joints
			{
				b3Assert(set.jointSims.count() >= 0, "jointSims.count >= 0")
				totalJointCount += set.jointSims.count()
				for i := 0; i < set.jointSims.count(); i++ {
					jointSim := &set.jointSims.data[i]
					joint := &world.joints.data[jointSim.jointId]
					b3Assert(joint.setIndex == setIndex, "joint.setIndex == setIndex")
					b3Assert(joint.colorIndex == NullIndex, "joint.colorIndex == NullIndex")
					b3Assert(joint.localIndex == i, "joint.localIndex == i")
				}
			}

			// Validate islands
			{
				b3Assert(set.islandSims.count() >= 0, "islandSims.count >= 0")
				totalIslandCount += set.islandSims.count()
				for i := 0; i < set.islandSims.count(); i++ {
					islandSim := &set.islandSims.data[i]
					island := &world.islands.data[islandSim.islandId]
					b3Assert(island.setIndex == setIndex, "island.setIndex == setIndex")
					b3Assert(island.localIndex == i, "island.localIndex == i")
				}
			}
		} else {
			b3Assert(set.bodySims.count() == 0, "free set bodySims == 0")
			b3Assert(set.contactIndices.count() == 0, "free set contactIndices == 0")
			b3Assert(set.jointSims.count() == 0, "free set jointSims == 0")
			b3Assert(set.islandSims.count() == 0, "free set islandSims == 0")
			b3Assert(set.bodyStates.count() == 0, "free set bodyStates == 0")
		}
	}

	setIdCount := b3GetIdCount(&world.solverSetIdPool)
	b3Assert(activeSetCount == setIdCount, "activeSetCount == setIdCount")

	bodyIdCount := b3GetIdCount(&world.bodyIdPool)
	b3Assert(totalBodyCount == bodyIdCount, "totalBodyCount == bodyIdCount")

	islandIdCount := b3GetIdCount(&world.islandIdPool)
	b3Assert(totalIslandCount == islandIdCount, "totalIslandCount == islandIdCount")

	// Validate constraint graph
	for colorIndex := 0; colorIndex < GraphColorCount; colorIndex++ {
		color := &world.constraintGraph.colors[colorIndex]
		bitCount := 0

		b3Assert(color.convexContacts.count() >= 0, "convexContacts >= 0")
		totalContactCount += color.convexContacts.count()
		for i := 0; i < color.convexContacts.count(); i++ {
			contactId := color.convexContacts.data[i]
			contact := &world.contacts.data[contactId]
			b3Assert(contact.manifoldCount > 0 || (contact.flags&(b3SimStoppedTouching|b3SimDisjoint)) != 0, "graph convex contact touching")
			b3Assert(contact.setIndex == b3AwakeSet, "graph convex contact awake")
			b3Assert(contact.colorIndex == colorIndex, "graph convex contact colorIndex")
			b3Assert(contact.localIndex == i, "graph convex contact localIndex")

			bodyIdA := contact.edges[0].bodyId
			bodyIdB := contact.edges[1].bodyId

			if colorIndex < b3OverflowIndex {
				bodyA := &world.bodies.data[bodyIdA]
				bodyB := &world.bodies.data[bodyIdB]
				b3Assert(b3GetBit(&color.bodySet, uint32(bodyIdA)) == (bodyA.bodyType == DynamicBody), "color bodySet A")
				b3Assert(b3GetBit(&color.bodySet, uint32(bodyIdB)) == (bodyB.bodyType == DynamicBody), "color bodySet B")

				if bodyA.bodyType == DynamicBody {
					bitCount += 1
				}
				if bodyB.bodyType == DynamicBody {
					bitCount += 1
				}
			}
		}

		totalContactCount += color.contacts.count()
		for i := 0; i < color.contacts.count(); i++ {
			contactId := color.contacts.data[i].contactId
			contact := &world.contacts.data[contactId]
			b3Assert(contact.manifoldCount > 0 || (contact.flags&(b3SimStoppedTouching|b3SimDisjoint)) != 0, "graph contact touching")
			b3Assert(contact.setIndex == b3AwakeSet, "graph contact awake")
			b3Assert(contact.colorIndex == colorIndex, "graph contact colorIndex")
			b3Assert(contact.localIndex == i, "graph contact localIndex")

			bodyIdA := contact.edges[0].bodyId
			bodyIdB := contact.edges[1].bodyId

			if colorIndex < b3OverflowIndex {
				bodyA := &world.bodies.data[bodyIdA]
				bodyB := &world.bodies.data[bodyIdB]
				b3Assert(b3GetBit(&color.bodySet, uint32(bodyIdA)) == (bodyA.bodyType == DynamicBody), "color bodySet A")
				b3Assert(b3GetBit(&color.bodySet, uint32(bodyIdB)) == (bodyB.bodyType == DynamicBody), "color bodySet B")

				if bodyA.bodyType == DynamicBody {
					bitCount += 1
				}
				if bodyB.bodyType == DynamicBody {
					bitCount += 1
				}
			}
		}

		b3Assert(color.jointSims.count() >= 0, "jointSims >= 0")
		totalJointCount += color.jointSims.count()
		for i := 0; i < color.jointSims.count(); i++ {
			jointSim := &color.jointSims.data[i]
			joint := &world.joints.data[jointSim.jointId]
			b3Assert(joint.setIndex == b3AwakeSet, "graph joint awake")
			b3Assert(joint.colorIndex == colorIndex, "graph joint colorIndex")
			b3Assert(joint.localIndex == i, "graph joint localIndex")

			bodyIdA := joint.edges[0].bodyId
			bodyIdB := joint.edges[1].bodyId

			if colorIndex < b3OverflowIndex {
				bodyA := &world.bodies.data[bodyIdA]
				bodyB := &world.bodies.data[bodyIdB]
				b3Assert(b3GetBit(&color.bodySet, uint32(bodyIdA)) == (bodyA.bodyType == DynamicBody), "color bodySet A")
				b3Assert(b3GetBit(&color.bodySet, uint32(bodyIdB)) == (bodyB.bodyType == DynamicBody), "color bodySet B")

				if bodyA.bodyType == DynamicBody {
					bitCount += 1
				}
				if bodyB.bodyType == DynamicBody {
					bitCount += 1
				}
			}
		}

		// Validate the bit population for this graph color
		b3Assert(bitCount == b3CountSetBits(&color.bodySet), "bitCount == b3CountSetBits(&color.bodySet)")
	}

	contactIdCount := b3GetIdCount(&world.contactIdPool)
	b3Assert(totalContactCount == contactIdCount, "totalContactCount == contactIdCount")
	b3Assert(totalContactCount == int(world.broadPhase.pairSet.count), "totalContactCount == pairSet.count")

	jointIdCount := b3GetIdCount(&world.jointIdPool)
	b3Assert(totalJointCount == jointIdCount, "totalJointCount == jointIdCount")
}

// b3ValidateContacts validates contact touching status.
func b3ValidateContacts(world *b3World) {
	if !b3ValidationEnabled {
		return
	}

	graph := &world.constraintGraph
	contactCount := world.contacts.count()
	b3Assert(contactCount == b3GetIdCapacity(&world.contactIdPool), "contactCount == contactIdPool capacity")
	allocatedContactCount := 0

	for contactIndex := 0; contactIndex < contactCount; contactIndex++ {
		contact := &world.contacts.data[contactIndex]
		if contact.contactId == NullIndex {
			continue
		}

		b3Assert(contact.contactId == contactIndex, "contact.contactId == contactIndex")

		allocatedContactCount += 1

		touching := (contact.flags & b3ContactTouchingFlag) != 0

		setId := contact.setIndex
		set := b3GetSolverSet(world, setId)

		if setId == b3AwakeSet {
			if touching {
				b3Assert(0 <= contact.colorIndex && contact.colorIndex < GraphColorCount, "valid colorIndex")

				if (contact.flags&b3SimMeshContact) != 0 || contact.colorIndex == b3OverflowIndex {
					color := &graph.colors[contact.colorIndex]
					contactId := color.contacts.data[contact.localIndex].contactId
					b3Assert(contactId == contactIndex, "contactId == contactIndex")
				} else {
					color := &graph.colors[contact.colorIndex]
					contactId := color.convexContacts.data[contact.localIndex]
					b3Assert(contactId == contactIndex, "contactId == contactIndex")
				}
			} else {
				b3Assert(contact.colorIndex == NullIndex, "contact.colorIndex == NullIndex")
				b3Assert(contact.manifolds == nil, "contact.manifolds == nil")
				b3Assert(contact.manifoldCount == 0, "contact.manifoldCount == 0")

				index := set.contactIndices.data[contact.localIndex]
				b3Assert(index == contactIndex, "index == contactIndex")
			}
		} else if setId >= b3FirstSleepingSet {
			// Only touching contacts allowed in a sleeping set
			b3Assert(touching, "sleeping contact touching")
			b3Assert(contact.manifolds != nil, "sleeping contact manifolds != nil")
			b3Assert(contact.manifoldCount > 0, "sleeping contact manifoldCount > 0")
			index := set.contactIndices.data[contact.localIndex]
			b3Assert(index == contactIndex, "sleeping contact index")
		} else {
			// Sleeping and non-touching contacts belong in the disabled set
			b3Assert(!touching && setId == b3DisabledSet, "disabled contact not touching")
			b3Assert(contact.manifolds == nil, "disabled contact manifolds == nil")
			b3Assert(contact.manifoldCount == 0, "disabled contact manifoldCount == 0")
			index := set.contactIndices.data[contact.localIndex]
			b3Assert(index == contactIndex, "disabled contact index")
		}

		if (contact.flags & b3SimMeshContact) != 0 {
			cacheCount := contact.meshContact.triangleCache.count()
			if cacheCount > 0 {
				b3Assert(contact.meshContact.triangleCache.data != nil, "triangleCache.data != nil")
				b3Assert(contact.meshContact.triangleCache.capacity() >= cacheCount, "triangleCache capacity >= count")

				shapeA := &world.shapes.data[contact.shapeIdA]
				if shapeA.shapeType == MeshShape {
					triangleCount := int(shapeA.mesh.Data.TriangleCount)
					for i := 0; i < cacheCount; i++ {
						triangleIndex := contact.meshContact.triangleCache.data[i].triangleIndex
						b3Assert(0 <= triangleIndex && triangleIndex < triangleCount, "valid mesh triangleIndex")
					}
				} else if shapeA.shapeType == HeightShape {
					triangleCount := b3GetHeightFieldTriangleCount(shapeA.heightField)
					for i := 0; i < cacheCount; i++ {
						triangleIndex := contact.meshContact.triangleCache.data[i].triangleIndex
						b3Assert(0 <= triangleIndex && triangleIndex < triangleCount, "valid heightField triangleIndex")
					}
				} else {
					b3Assert(shapeA.shapeType == CompoundShape, "shapeA.shapeType == CompoundShape")
					child := GetCompoundChild(shapeA.compound, contact.childIndex)
					b3Assert(child.Type == MeshShape, "child.Type == MeshShape")

					triangleCount := int(child.Mesh.Data.TriangleCount)
					for i := 0; i < cacheCount; i++ {
						triangleIndex := contact.meshContact.triangleCache.data[i].triangleIndex
						b3Assert(0 <= triangleIndex && triangleIndex < triangleCount, "valid compound mesh triangleIndex")
					}
				}
			}
		}
	}

	contactIdCount := b3GetIdCount(&world.contactIdPool)
	b3Assert(allocatedContactCount == contactIdCount, "allocatedContactCount == contactIdCount")
}
