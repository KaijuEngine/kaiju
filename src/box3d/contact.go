// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "math"

// Contacts and determinism
// A deterministic simulation requires contacts to exist in the same order in b3Island no matter the thread count.
// The order must reproduce from run to run. This is necessary because the Gauss-Seidel constraint solver is order dependent.
//
// Creation:
// - Contacts are created using results from the broad-phase pair update
// - These results are ordered according to the order of the broad-phase move array
// - The move array is ordered according to the shape creation order using a bitset.
// - The island/shape/body order is determined by creation order
// - Logically contacts are only created for awake bodies, so they are immediately added to the awake contact array (serially)
//
// Island linking:
// - The awake contact array is built from the body-contact graph for all awake bodies in awake islands.
// - Awake contacts are solved in parallel and they generate contact state changes.
// - These state changes may link islands together using union find.
// - The state changes are ordered using a bit array that encompasses all contacts
// - As long as contacts are created in deterministic order, island link order is deterministic.
// - This keeps the order of contacts in islands deterministic

func b3GetContactFullId(world *b3World, contactId ContactId) *b3Contact {
	id := int(contactId.Index1) - 1
	contact := &world.contacts.data[id]
	b3Assert(contact.contactId == id && contact.generation == contactId.Generation, "valid contactId")
	return contact
}

// ContactGetData returns the manifolds for a contact. The manifold may have no points if the contact is not touching.
func ContactGetData(contactId ContactId) ContactData {
	world := b3GetWorld(int(contactId.World0))
	contact := b3GetContactFullId(world, contactId)

	shapeA := &world.shapes.data[contact.shapeIdA]
	shapeB := &world.shapes.data[contact.shapeIdB]

	var data ContactData
	data.ContactId = contactId
	data.ShapeIdA = ShapeId{
		Index1:     int32(shapeA.id + 1),
		World0:     contactId.World0,
		Generation: shapeA.generation,
	}
	data.ShapeIdB = ShapeId{
		Index1:     int32(shapeB.id + 1),
		World0:     contactId.World0,
		Generation: shapeB.generation,
	}

	if contact.manifoldCount > 0 {
		data.Manifolds = contact.manifolds[:contact.manifoldCount]
	} else {
		data.Manifolds = nil
	}

	return data
}

type b3ContactRegister struct {
	supported bool
	primary   bool
}

var b3ContactRegisters [ShapeTypeCount][ShapeTypeCount]b3ContactRegister
var b3ContactRegistersInitialized bool

func init() {
	b3InitializeContactRegisters()
}

func b3AddContactType(type1, type2 ShapeType) {
	b3Assert(0 <= type1 && type1 < ShapeTypeCount, "0 <= type1 < ShapeTypeCount")
	b3Assert(0 <= type2 && type2 < ShapeTypeCount, "0 <= type2 < ShapeTypeCount")

	b3ContactRegisters[type1][type2].supported = true
	b3ContactRegisters[type1][type2].primary = true

	if type1 != type2 {
		b3ContactRegisters[type2][type1].supported = true
		b3ContactRegisters[type2][type1].primary = false
	}
}

func b3InitializeContactRegisters() {
	if !b3ContactRegistersInitialized {
		b3AddContactType(SphereShape, SphereShape)
		b3AddContactType(CapsuleShape, SphereShape)
		b3AddContactType(CapsuleShape, CapsuleShape)
		b3AddContactType(CompoundShape, SphereShape)
		b3AddContactType(CompoundShape, CapsuleShape)
		b3AddContactType(CompoundShape, HullShape)
		b3AddContactType(HullShape, SphereShape)
		b3AddContactType(HullShape, CapsuleShape)
		b3AddContactType(HullShape, HullShape)
		b3AddContactType(MeshShape, SphereShape)
		b3AddContactType(MeshShape, CapsuleShape)
		b3AddContactType(MeshShape, HullShape)
		b3AddContactType(HeightShape, SphereShape)
		b3AddContactType(HeightShape, CapsuleShape)
		b3AddContactType(HeightShape, HullShape)
		b3ContactRegistersInitialized = true
	}
}

func b3CreateContact(world *b3World, shapeA, shapeB *b3Shape, childIndex int) {
	typeA := shapeA.shapeType
	typeB := shapeB.shapeType

	b3Assert(0 <= typeA && typeA < ShapeTypeCount, "0 <= typeA < ShapeTypeCount")
	b3Assert(0 <= typeB && typeB < ShapeTypeCount, "0 <= typeB < ShapeTypeCount")

	if !b3ContactRegisters[typeA][typeB].supported {
		// For example, no mesh vs mesh collision
		return
	}

	if !b3ContactRegisters[typeA][typeB].primary {
		// flip order
		b3CreateContact(world, shapeB, shapeA, childIndex)
		return
	}

	bodyA := &world.bodies.data[shapeA.bodyId]
	bodyB := &world.bodies.data[shapeB.bodyId]

	b3Assert(bodyA.setIndex != b3DisabledSet && bodyB.setIndex != b3DisabledSet, "bodies not disabled")
	b3Assert(bodyA.setIndex != b3StaticSet || bodyB.setIndex != b3StaticSet, "not static-static")

	var setIndex int
	if bodyA.setIndex == b3AwakeSet || bodyB.setIndex == b3AwakeSet {
		setIndex = b3AwakeSet
	} else {
		// sleeping and non-touching contacts live in the disabled set
		// later if this set is found to be touching then the sleeping
		// islands will be linked and the contact moved to the merged island
		//
		// This is possible if a shape moves slightly then falls asleep
		setIndex = b3DisabledSet
	}

	set := b3GetFixedSolverSet(world, setIndex)

	// Create contact key and contact
	contactId := b3AllocId(&world.contactIdPool)
	if contactId == world.contacts.count() {
		world.contacts.push(b3Contact{})
	}

	shapeIdA := shapeA.id
	shapeIdB := shapeB.id

	contact := &world.contacts.data[contactId]
	generation := contact.generation
	*contact = b3Contact{}
	contact.contactId = contactId
	contact.generation = generation + 1
	contact.setIndex = setIndex
	contact.colorIndex = NullIndex
	contact.localIndex = set.contactIndices.count()
	contact.islandId = NullIndex
	contact.islandIndex = NullIndex
	contact.shapeIdA = shapeIdA
	contact.shapeIdB = shapeIdB
	contact.childIndex = childIndex
	contact.encodedBodySimA = b3EncodeBodySimIndex(bodyA)
	contact.encodedBodySimB = b3EncodeBodySimIndex(bodyB)

	if shapeA.shapeType == MeshShape || shapeA.shapeType == HeightShape {
		contact.flags |= b3SimMeshContact
	} else if shapeA.shapeType == CompoundShape {
		child := GetCompoundChild(shapeA.compound, childIndex)
		if child.Type == MeshShape {
			contact.flags |= b3SimMeshContact
		}
	}

	b3Assert(shapeB.shapeType == SphereShape || shapeB.shapeType == CapsuleShape || shapeB.shapeType == HullShape, "shapeB is convex")

	// Is either body static?
	if bodyA.bodyType == StaticBody || bodyB.bodyType == StaticBody {
		contact.flags |= b3ContactStaticFlag
	}

	b3Assert(shapeA.sensorIndex == NullIndex && shapeB.sensorIndex == NullIndex, "shapes are not sensors")

	if (shapeA.flags&b3EnableContactEvents) != 0 || (shapeB.flags&b3EnableContactEvents) != 0 {
		contact.flags |= b3ContactEnableContactEvents
	}

	if (shapeA.flags&b3EnableSpeculative) != 0 && (shapeB.flags&b3EnableSpeculative) != 0 {
		contact.flags |= b3EnableSpeculativePoints
	}

	// Disabling speculative collision also disables recycling.
	if (bodyA.flags&b3EnableContactRecycling) != 0 && (bodyB.flags&b3EnableContactRecycling) != 0 &&
		(contact.flags&b3EnableSpeculativePoints) != 0 {
		contact.flags |= b3ContactRecycleFlag
	}

	// Connect to body A
	{
		contact.edges[0].bodyId = shapeA.bodyId
		contact.edges[0].prevKey = NullIndex
		contact.edges[0].nextKey = bodyA.headContactKey

		keyA := (contactId << 1) | 0
		headContactKey := bodyA.headContactKey
		if headContactKey != NullIndex {
			headContact := &world.contacts.data[headContactKey>>1]
			headContact.edges[headContactKey&1].prevKey = keyA
		}
		bodyA.headContactKey = keyA
		bodyA.contactCount += 1
	}

	// Connect to body B
	{
		contact.edges[1].bodyId = shapeB.bodyId
		contact.edges[1].prevKey = NullIndex
		contact.edges[1].nextKey = bodyB.headContactKey

		keyB := (contactId << 1) | 1
		headContactKey := bodyB.headContactKey
		if bodyB.headContactKey != NullIndex {
			headContact := &world.contacts.data[headContactKey>>1]
			headContact.edges[headContactKey&1].prevKey = keyB
		}
		bodyB.headContactKey = keyB
		bodyB.contactCount += 1
	}

	// Add to pair set for fast lookup
	pairKey := b3ShapePairKey(shapeIdA, shapeIdB, childIndex)
	b3AddKey(&world.broadPhase.pairSet, pairKey)

	// Contacts are created as non-touching. Later if they are found to be touching
	// they will link islands and be moved into the constraint graph.
	set.contactIndices.push(contactId)

	radiusA := float32(0.0)
	if typeA == SphereShape {
		radiusA = shapeA.sphere.Radius
	} else if typeA == CapsuleShape {
		radiusA = shapeA.capsule.Radius
	}

	radiusB := float32(0.0)
	if typeB == SphereShape {
		radiusB = shapeB.sphere.Radius
	} else if typeB == CapsuleShape {
		radiusB = shapeB.capsule.Radius
	}

	maxRadius := MaxFloat(radiusA, radiusB)

	// Assuming the rolling resistance doesn't change
	contact.rollingResistance = MaxFloat(b3GetShapeMaterials(shapeA)[0].RollingResistance, b3GetShapeMaterials(shapeB)[0].RollingResistance) * maxRadius

	if (shapeA.flags&b3EnablePreSolveEvents) != 0 || (shapeB.flags&b3EnablePreSolveEvents) != 0 {
		contact.flags |= b3SimEnablePreSolveEvents
	}
}

// A contact is destroyed when:
// - broad-phase proxies stop overlapping
// - a body is destroyed
// - a body is disabled
// - a body changes type from dynamic to kinematic or static
// - a shape is destroyed
// - contact filtering is modified
func b3DestroyContact(world *b3World, contact *b3Contact, wakeBodies bool) {
	// Remove pair from set
	pairKey := b3ShapePairKey(contact.shapeIdA, contact.shapeIdB, contact.childIndex)
	b3RemoveKey(&world.broadPhase.pairSet, pairKey)

	b3FreeManifolds(world, contact.manifolds, contact.manifoldCount)
	contact.manifolds = nil
	contact.manifoldCount = 0

	edgeA := &contact.edges[0]
	edgeB := &contact.edges[1]

	bodyIdA := edgeA.bodyId
	bodyIdB := edgeB.bodyId
	bodyA := &world.bodies.data[bodyIdA]
	bodyB := &world.bodies.data[bodyIdB]

	flags := contact.flags
	touching := (flags & b3ContactTouchingFlag) != 0

	// End touch event
	if touching && (flags&b3ContactEnableContactEvents) != 0 {
		worldId := world.worldId
		shapeA := &world.shapes.data[contact.shapeIdA]
		shapeB := &world.shapes.data[contact.shapeIdB]
		shapeIdA := ShapeId{Index1: int32(shapeA.id + 1), World0: worldId, Generation: shapeA.generation}
		shapeIdB := ShapeId{Index1: int32(shapeB.id + 1), World0: worldId, Generation: shapeB.generation}

		contactId := ContactId{
			Index1:     int32(contact.contactId + 1),
			World0:     world.worldId,
			Padding:    0,
			Generation: contact.generation,
		}

		event := ContactEndTouchEvent{
			ShapeIdA:  shapeIdA,
			ShapeIdB:  shapeIdB,
			ContactId: contactId,
		}

		world.contactEndEvents[world.endEventArrayIndex].push(event)
	}

	// Remove from body A
	if edgeA.prevKey != NullIndex {
		prevContact := &world.contacts.data[edgeA.prevKey>>1]
		prevEdge := &prevContact.edges[edgeA.prevKey&1]
		prevEdge.nextKey = edgeA.nextKey
	}

	if edgeA.nextKey != NullIndex {
		nextContact := &world.contacts.data[edgeA.nextKey>>1]
		nextEdge := &nextContact.edges[edgeA.nextKey&1]
		nextEdge.prevKey = edgeA.prevKey
	}

	contactId := contact.contactId

	edgeKeyA := (contactId << 1) | 0
	if bodyA.headContactKey == edgeKeyA {
		bodyA.headContactKey = edgeA.nextKey
	}

	bodyA.contactCount -= 1

	// Remove from body B
	if edgeB.prevKey != NullIndex {
		prevContact := &world.contacts.data[edgeB.prevKey>>1]
		prevEdge := &prevContact.edges[edgeB.prevKey&1]
		prevEdge.nextKey = edgeB.nextKey
	}

	if edgeB.nextKey != NullIndex {
		nextContact := &world.contacts.data[edgeB.nextKey>>1]
		nextEdge := &nextContact.edges[edgeB.nextKey&1]
		nextEdge.prevKey = edgeB.prevKey
	}

	edgeKeyB := (contactId << 1) | 1
	if bodyB.headContactKey == edgeKeyB {
		bodyB.headContactKey = edgeB.nextKey
	}

	bodyB.contactCount -= 1

	if (contact.flags & b3SimMeshContact) != 0 {
		contact.meshContact.triangleCache.destroy()
	}

	// Remove contact from the array that owns it
	if contact.islandId != NullIndex {
		b3UnlinkContact(world, contact)
	}

	if contact.colorIndex != NullIndex {
		// contact is an active constraint
		b3Assert(contact.setIndex == b3AwakeSet, "contact.setIndex == b3AwakeSet")
		meshContact := (contact.flags & b3SimMeshContact) != 0
		b3RemoveContactFromGraph(world, bodyIdA, bodyIdB, contact.colorIndex, contact.localIndex, meshContact)
	} else {
		// contact is non-touching or is sleeping or is a sensor
		b3Assert(contact.setIndex != b3AwakeSet || (contact.flags&b3ContactTouchingFlag) == 0, "contact not active in awake set")
		set := b3GetSolverSet(world, contact.setIndex)

		localIndex := contact.localIndex
		movedIndex := set.contactIndices.removeSwap(localIndex)
		if movedIndex != NullIndex {
			movedContactIndex := set.contactIndices.data[localIndex]
			movedContact := &world.contacts.data[movedContactIndex]
			movedContact.localIndex = localIndex
		}
	}

	// Free contact and id (preserve generation)
	contact.contactId = NullIndex
	contact.setIndex = NullIndex
	contact.colorIndex = NullIndex
	contact.localIndex = NullIndex
	b3FreeId(&world.contactIdPool, contactId)

	if wakeBodies && touching {
		b3WakeBody(world, bodyA)
		b3WakeBody(world, bodyB)
	}
}

func b3ComputeConvexManifold(world *b3World, workerIndex int, contact *b3Contact, shapeA *b3Shape,
	xfA WorldTransform, shapeB *b3Shape, xfB WorldTransform) bool {
	typeA := shapeA.shapeType
	typeB := shapeB.shapeType

	cache := &contact.convexContact.cache

	pointCapacity := MaxManifoldPoints
	var pointBuffer [MaxManifoldPoints]LocalManifoldPoint

	geomManifold := LocalManifold{
		Points: pointBuffer[:],
	}

	transformBtoA := InvMulWorldTransforms(xfA, xfB)

	if typeA == SphereShape {
		b3Assert(typeB == SphereShape, "typeB == SphereShape")
		CollideSpheres(&geomManifold, pointCapacity, &shapeA.sphere, &shapeB.sphere, transformBtoA)
	} else if typeA == CapsuleShape {
		if typeB == SphereShape {
			CollideCapsuleAndSphere(&geomManifold, pointCapacity, &shapeA.capsule, &shapeB.sphere, transformBtoA)
		} else {
			b3Assert(typeB == CapsuleShape, "typeB == CapsuleShape")
			CollideCapsules(&geomManifold, pointCapacity, &shapeA.capsule, &shapeB.capsule, transformBtoA)
		}
	} else {
		b3Assert(typeA == HullShape, "typeA == HullShape")

		if typeB == SphereShape {
			CollideHullAndSphere(&geomManifold, pointCapacity, shapeA.hull, &shapeB.sphere, transformBtoA, &cache.simplexCache)
		} else if typeB == CapsuleShape {
			CollideHullAndCapsule(&geomManifold, pointCapacity, shapeA.hull, &shapeB.capsule, transformBtoA, &cache.simplexCache)
		} else {
			b3Assert(typeB == HullShape, "typeB == HullShape")
			b3CollideHullsAtWidth(&geomManifold, pointCapacity, shapeA.hull, shapeB.hull, transformBtoA, &cache.satCache, world.simdWidth)
			world.taskContexts.data[workerIndex].satCallCount += 1
			world.taskContexts.data[workerIndex].satCacheHitCount += int(cache.satCache.Hit)
		}
	}

	if geomManifold.PointCount == 0 {
		if contact.manifoldCount > 0 {
			b3FreeManifolds(world, contact.manifolds, contact.manifoldCount)
			contact.manifolds = nil
			contact.manifoldCount = 0
		}

		return false
	}

	var oldPoints [MaxManifoldPoints]ManifoldPoint
	oldCount := 0

	if contact.manifoldCount == 0 {
		contact.manifolds = b3AllocateManifolds(world, 1)
		contact.manifoldCount = 1
	} else {
		oldCount = contact.manifolds[0].PointCount
		copy(oldPoints[:oldCount], contact.manifolds[0].Points[:oldCount])
	}

	manifold := &contact.manifolds[0]
	b3Assert(0 < geomManifold.PointCount && geomManifold.PointCount <= MaxManifoldPoints, "valid geomManifold.PointCount")
	manifold.PointCount = geomManifold.PointCount

	matrixA := MakeMatrixFromQuat(xfA.Q)
	manifold.Normal = MulMV(matrixA, geomManifold.Normal)

	// Store point data in contact
	for i := 0; i < geomManifold.PointCount; i++ {
		source := &geomManifold.Points[i]
		target := &manifold.Points[i]

		// Contact points are computed in frame A
		target.AnchorA = MulMV(matrixA, source.Point)
		target.AnchorB = Add(target.AnchorA, SubPos(xfA.P, xfB.P))
		target.Separation = source.Separation
		target.FeatureId = b3MakeFeatureId(source.Pair)
		target.TriangleIndex = NullIndex
		target.TriangleFeature = uint8(FeatureNone)
		target.MeshFlags = 0
		target.NormalVelocity = 0.0
	}

	// Copy impulses from old points
	for i := 0; i < geomManifold.PointCount; i++ {
		pt2 := &manifold.Points[i]
		pt2.TotalNormalImpulse = 0.0
		pt2.Persisted = false

		for j := 0; j < oldCount; j++ {
			pt1 := &oldPoints[j]

			if pt2.FeatureId == pt1.FeatureId {
				pt2.NormalImpulse = pt1.NormalImpulse
				pt2.Persisted = true

				// claimed
				pt1.FeatureId = math.MaxUint32

				break
			}
		}

		if !pt2.Persisted {
			pt2.NormalImpulse = 0.0
		}
	}

	return true
}

func b3UpdateConvexContact(world *b3World, workerIndex int, contact *b3Contact, shapeA *b3Shape, xfA WorldTransform,
	shapeB *b3Shape, xfB WorldTransform, flip bool) bool {
	// Compute new manifold
	touching := b3ComputeConvexManifold(world, workerIndex, contact, shapeA, xfA, shapeB, xfB)

	if !touching {
		b3Assert(contact.manifolds == nil && contact.manifoldCount == 0, "no manifolds when not touching")
		return false
	}

	b3Assert(contact.manifoldCount == 1, "contact.manifoldCount == 1")

	if flip {
		// Not flipping the feature ids because they just need to match and flipping is consistent.
		manifold := &contact.manifolds[0]
		manifold.Normal = Neg(manifold.Normal)
		pointCount := manifold.PointCount
		for i := 0; i < pointCount; i++ {
			mp := &manifold.Points[i]
			mp.AnchorA, mp.AnchorB = mp.AnchorB, mp.AnchorA
		}
	}

	materialA := &b3GetShapeMaterials(shapeA)[0]
	materialB := &b3GetShapeMaterials(shapeB)[0]

	// Keep these updated in case the values on the shapes are modified
	contact.friction = world.frictionCallback(materialA.Friction, materialA.UserMaterialId, materialB.Friction, materialB.UserMaterialId)
	contact.restitution = world.restitutionCallback(materialA.Restitution, materialA.UserMaterialId, materialB.Restitution, materialB.UserMaterialId)

	if materialA.RollingResistance > 0.0 || materialB.RollingResistance > 0.0 {
		typeA := shapeA.shapeType
		typeB := shapeB.shapeType

		radiusA := float32(0.0)
		if typeA == SphereShape {
			radiusA = shapeA.sphere.Radius
		} else if typeA == CapsuleShape {
			radiusA = shapeA.capsule.Radius
		} else if typeA == HullShape {
			radiusA = 0.25 * shapeA.hull.InnerRadius
		}

		radiusB := float32(0.0)
		if typeB == SphereShape {
			radiusB = shapeB.sphere.Radius
		} else if typeB == CapsuleShape {
			radiusB = shapeB.capsule.Radius
		} else if typeB == HullShape {
			radiusB = 0.25 * shapeB.hull.InnerRadius
		}

		maxRadius := MaxFloat(radiusA, radiusB)
		contact.rollingResistance = MaxFloat(materialA.RollingResistance, materialB.RollingResistance) * maxRadius
	} else {
		contact.rollingResistance = 0.0
	}

	tangentVelocityA := RotateVector(xfA.Q, materialA.TangentVelocity)
	tangentVelocityB := RotateVector(xfB.Q, materialB.TangentVelocity)
	contact.tangentVelocity = Sub(tangentVelocityA, tangentVelocityB)

	if world.preSolveFcn != nil && (contact.flags&b3SimEnablePreSolveEvents) != 0 {
		shapeIdA := ShapeId{Index1: int32(shapeA.id + 1), World0: world.worldId, Generation: shapeA.generation}
		shapeIdB := ShapeId{Index1: int32(shapeB.id + 1), World0: world.worldId, Generation: shapeB.generation}

		// this call assumes thread safety
		point := OffsetPos(xfA.P, contact.manifolds[0].Points[0].AnchorA)
		normal := contact.manifolds[0].Normal
		touching = world.preSolveFcn(shapeIdA, shapeIdB, point, normal, world.preSolveContext)
		if !touching {
			// disable contact
			b3FreeManifolds(world, contact.manifolds, contact.manifoldCount)
			contact.manifolds = nil
			contact.manifoldCount = 0

			// Invalidate recycling cache.
			contact.flags &^= b3RelativeTransformValid
			return false
		}
	}

	if (shapeA.flags&b3EnableHitEvents) != 0 || (shapeB.flags&b3EnableHitEvents) != 0 {
		contact.flags |= b3SimEnableHitEvent
	} else {
		contact.flags &^= b3SimEnableHitEvent
	}

	return true
}

// b3ComputeMeshManifolds computes mesh or height-field contact manifolds (bridge from src/mesh_contact.c).
func b3ComputeMeshManifolds(world *b3World, workerIndex int, contact *b3Contact, shapeA *b3Shape,
	materialMap []uint16, xfA WorldTransform, shapeB *b3Shape, xfB WorldTransform, isFast bool) bool {
	b3Assert(shapeA.shapeType == MeshShape || shapeA.shapeType == HeightShape, "shapeA is mesh or height field")
	context := &world.taskContexts.data[workerIndex]

	colliderA := b3MeshColliderA{
		shapeType:   shapeA.shapeType,
		mesh:        shapeA.mesh,
		heightField: shapeA.heightField,
	}
	colliderB := b3MeshColliderB{
		shapeType: shapeB.shapeType,
		capsule:   shapeB.capsule,
		hull:      shapeB.hull,
		sphere:    shapeB.sphere,
	}

	b3RefreshMeshCache(&contact.meshContact, &colliderA, xfA, &shapeB.aabb)

	meshContact := &contact.meshContact
	transformAtoB := InvMulWorldTransforms(xfB, xfA)
	enableSpeculative := (contact.flags & b3EnableSpeculativePoints) != 0
	handleGhosts := !b3ForceGhostCollisions

	var satCounters b3MeshSATCounters
	clusters := b3CollideMeshTriangles(&colliderA, &colliderB, transformAtoB,
		meshContact.triangleCache.data, enableSpeculative, handleGhosts, isFast, MaxManifolds, &satCounters)
	context.satCallCount += satCounters.satCallCount
	context.satCacheHitCount += satCounters.satCacheHitCount

	clusterCount := len(clusters)
	if clusterCount == 0 {
		if contact.manifoldCount > 0 {
			b3FreeManifolds(world, contact.manifolds, contact.manifoldCount)
			contact.manifolds = nil
			contact.manifoldCount = 0
		}
		return false
	}

	restOffset := MeshRestOffset()

	// Make a temporary copy of previous manifolds
	oldManifoldCount := contact.manifoldCount
	b3Assert(oldManifoldCount <= MaxManifolds, "oldManifoldCount <= MaxManifolds")
	var oldManifolds [MaxManifolds]Manifold
	if oldManifoldCount > 0 {
		copy(oldManifolds[:oldManifoldCount], contact.manifolds[:oldManifoldCount])
	}

	// Resize manifolds if needed
	if oldManifoldCount != clusterCount {
		b3FreeManifolds(world, contact.manifolds, contact.manifoldCount)
		contact.manifolds = b3AllocateManifolds(world, clusterCount)
		contact.manifoldCount = clusterCount
	} else {
		// Mem zero manifolds
		clear(contact.manifolds[:contact.manifoldCount])
	}

	var consumed [MaxManifolds]bool

	matrixB := MakeMatrixFromQuat(xfB.Q)
	offsetA := SubPos(xfB.P, xfA.P)

	const normalMatchTolerance = float32(0.995)
	for i := 0; i < clusterCount; i++ {
		cm := &clusters[i]
		pointCount := cm.pointCount
		b3Assert(0 < pointCount && pointCount <= MaxManifoldPoints, "valid cluster pointCount")

		manifold := &contact.manifolds[i]
		manifold.PointCount = pointCount
		manifold.Normal = MulMV(matrixB, cm.manifoldNormal)

		clusterNormal := MulMV(matrixB, cm.manifoldNormal)
		bestDot := normalMatchTolerance
		bestIndex := NullIndex

		for j := 0; j < oldManifoldCount; j++ {
			if consumed[j] {
				continue
			}

			dot := Dot(oldManifolds[j].Normal, clusterNormal)
			if dot > bestDot {
				bestIndex = j
				bestDot = dot
			}
		}

		var matchedManifold *Manifold
		if bestIndex != NullIndex {
			matchedManifold = &oldManifolds[bestIndex]
			manifold.FrictionImpulse = matchedManifold.FrictionImpulse
			manifold.RollingImpulse = matchedManifold.RollingImpulse
			manifold.TwistImpulse = matchedManifold.TwistImpulse
			consumed[bestIndex] = true
		}

		for j := 0; j < pointCount; j++ {
			source := &cm.points[j]
			target := &manifold.Points[j]

			// Contact points are computed in frame B
			target.AnchorB = MulMV(matrixB, source.Point)
			target.AnchorA = Add(target.AnchorB, offsetA)
			target.Separation = source.Separation - restOffset
			target.FeatureId = b3MakeFeatureId(source.Pair)
			target.TriangleIndex = source.TriangleIndex
			target.TriangleFeature = source.TriangleFeature
			target.MeshFlags = source.MeshFlags

			// Preserve normal impulse if possible
			if matchedManifold != nil {
				oldPointCount := matchedManifold.PointCount
				for k := 0; k < oldPointCount; k++ {
					oldPt := &matchedManifold.Points[k]

					if target.FeatureId == oldPt.FeatureId && target.TriangleIndex == oldPt.TriangleIndex {
						target.NormalImpulse = oldPt.NormalImpulse
						target.Persisted = true

						// claimed
						oldPt.TriangleIndex = NullIndex
						break
					}
				}
			}
		}
	}

	materialsA := b3GetShapeMaterials(shapeA)
	materialB := &b3GetShapeMaterials(shapeB)[0]
	tangentVelocityA := Vec3Zero

	// Update friction and restitution if the mesh has per triangle material
	if shapeA.materialCount > 0 {
		friction := float32(0.0)
		restitution := float32(0.0)
		sampleCount := float32(0.0)

		var materialIndices []uint8
		if shapeA.shapeType == MeshShape {
			materialIndices = GetMeshMaterialIndices(shapeA.mesh.Data)
		} else {
			materialIndices = GetHeightFieldMaterialIndices(shapeA.heightField)
		}

		for i := 0; i < clusterCount; i++ {
			manifold := &contact.manifolds[i]
			pointCount := manifold.PointCount
			for j := 0; j < pointCount; j++ {
				triangleIndex := manifold.Points[j].TriangleIndex
				var materialIndex int
				if shapeA.shapeType == MeshShape {
					materialIndex = int(materialIndices[triangleIndex])

					if materialMap != nil {
						materialIndex = int(materialMap[materialIndex])
					}
				} else {
					materialIndex = int(materialIndices[triangleIndex>>1])
				}

				materialIndex = ClampInt(materialIndex, 0, shapeA.materialCount-1)
				material := materialsA[materialIndex]
				friction += world.frictionCallback(material.Friction, material.UserMaterialId, materialB.Friction, materialB.UserMaterialId)
				restitution += world.restitutionCallback(material.Restitution, material.UserMaterialId, materialB.Restitution, materialB.UserMaterialId)

				tangentVelocityA = Add(tangentVelocityA, material.TangentVelocity)

				sampleCount += 1.0
			}
		}

		if sampleCount > 0.0 {
			invCount := float32(1.0) / sampleCount
			contact.friction = invCount * friction
			contact.restitution = invCount * restitution
			tangentVelocityA = MulSV(invCount, tangentVelocityA)
		}

		b3Assert(IsValidFloat(contact.friction) && contact.friction >= 0.0, "valid contact.friction")
		b3Assert(IsValidFloat(contact.restitution) && contact.restitution >= 0.0, "valid contact.restitution")
	} else {
		// Keep these updated in case the values on the shapes are modified
		contact.friction = world.frictionCallback(materialsA[0].Friction, materialsA[0].UserMaterialId, materialB.Friction, materialB.UserMaterialId)
		contact.restitution = world.restitutionCallback(materialsA[0].Restitution, materialsA[0].UserMaterialId, materialB.Restitution, materialB.UserMaterialId)
		tangentVelocityA = materialsA[0].TangentVelocity
	}

	tangentVelocityA = RotateVector(xfA.Q, tangentVelocityA)

	radiusB := float32(0.0)
	if shapeB.shapeType == SphereShape {
		radiusB = shapeB.sphere.Radius
	} else if shapeB.shapeType == CapsuleShape {
		radiusB = shapeB.capsule.Radius
	} else if shapeB.shapeType == HullShape {
		radiusB = shapeB.hull.InnerRadius
	}

	contact.rollingResistance = materialB.RollingResistance * radiusB

	tangentVelocityB := RotateVector(xfB.Q, materialB.TangentVelocity)
	contact.tangentVelocity = Sub(tangentVelocityA, tangentVelocityB)
	return true
}

// Update the contact manifold and touching status.
// Note: do not assume the shape AABBs are overlapping or are valid.
func b3UpdateContact(world *b3World, workerIndex int, contact *b3Contact, shapeA *b3Shape, localCenterA Vec3,
	xfA WorldTransform, shapeB *b3Shape, localCenterB Vec3, xfB WorldTransform, isFast bool) bool {
	var touching bool

	b3Assert(shapeB.shapeType != CompoundShape, "shapeB.shapeType != CompoundShape")

	if shapeA.shapeType == CompoundShape {
		childIndex := contact.childIndex
		child := GetCompoundChild(shapeA.compound, childIndex)

		// Temporary child shape to match existing function signatures
		childShapeA := *shapeA
		childShapeA.shapeType = child.Type

		// Handle child material for non-meshes.
		if child.Type != MeshShape {
			b3Assert(0 <= int(child.MaterialIndices[0]) && int(child.MaterialIndices[0]) < shapeA.materialCount, "valid child material index")
			parentMaterials := b3GetShapeMaterials(shapeA)
			childShapeA.material = parentMaterials[child.MaterialIndices[0]]
			childShapeA.materials = nil
			childShapeA.materialCount = 1
		}

		if child.Type == CapsuleShape {
			childShapeA.capsule = child.Capsule
			if shapeB.shapeType == HullShape {
				// Flip
				touching = b3UpdateConvexContact(world, workerIndex, contact, shapeB, xfB, &childShapeA, xfA, true)
			} else {
				touching = b3UpdateConvexContact(world, workerIndex, contact, &childShapeA, xfA, shapeB, xfB, false)
			}
		} else if child.Type == HullShape {
			childShapeA.hull = child.Hull
			xfChild := MulWorldTransforms(xfA, child.Transform)
			touching = b3UpdateConvexContact(world, workerIndex, contact, &childShapeA, xfChild, shapeB, xfB, false)
		} else if child.Type == MeshShape {
			childShapeA.mesh = child.Mesh
			xfChild := MulWorldTransforms(xfA, child.Transform)

			touching = b3ComputeMeshManifolds(world, workerIndex, contact, &childShapeA, child.MaterialIndices, xfChild, shapeB, xfB, isFast)

			if touching && ((shapeA.flags&b3EnableHitEvents) != 0 || (shapeB.flags&b3EnableHitEvents) != 0) {
				contact.flags |= b3SimEnableHitEvent
			} else {
				contact.flags &^= b3SimEnableHitEvent
			}

			b3Assert((touching && contact.manifoldCount > 0) || (!touching && contact.manifoldCount == 0), "touching matches manifoldCount")
		} else {
			b3Assert(child.Type == SphereShape, "child.Type == SphereShape")

			childShapeA.sphere = child.Sphere
			if shapeB.shapeType == CapsuleShape || shapeB.shapeType == HullShape {
				// Flip
				touching = b3UpdateConvexContact(world, workerIndex, contact, shapeB, xfB, &childShapeA, xfA, true)
			} else {
				touching = b3UpdateConvexContact(world, workerIndex, contact, &childShapeA, xfA, shapeB, xfB, false)
			}
		}

		// The anchor is relative to the child origin but oriented in world space.
		// Offset the anchor to be relative to the compound origin.
		manifoldCount := contact.manifoldCount
		offset := RotateVector(xfA.Q, child.Transform.P)
		for i := 0; i < manifoldCount; i++ {
			manifold := &contact.manifolds[i]
			pointCount := manifold.PointCount
			for j := 0; j < pointCount; j++ {
				mp := &manifold.Points[j]
				mp.AnchorA = Add(mp.AnchorA, offset)
			}
		}
	} else if shapeA.shapeType == MeshShape || shapeA.shapeType == HeightShape {
		// Does this contact touch a mesh or height-field?

		// Compute mesh manifolds
		touching = b3ComputeMeshManifolds(world, workerIndex, contact, shapeA, nil, xfA, shapeB, xfB, isFast)

		if touching && ((shapeA.flags&b3EnableHitEvents) != 0 || (shapeB.flags&b3EnableHitEvents) != 0) {
			contact.flags |= b3SimEnableHitEvent
		} else {
			contact.flags &^= b3SimEnableHitEvent
		}

		b3Assert((touching && contact.manifoldCount > 0) || (!touching && contact.manifoldCount == 0), "touching matches manifoldCount")
	} else {
		// Convex-vs-convex
		touching = b3UpdateConvexContact(world, workerIndex, contact, shapeA, xfA, shapeB, xfB, false)
	}

	if touching {
		centerA := RotateVector(xfA.Q, localCenterA)
		centerB := RotateVector(xfB.Q, localCenterB)

		// Adjust anchors to be relative to center of mass
		for i := 0; i < contact.manifoldCount; i++ {
			manifold := &contact.manifolds[i]
			for j := 0; j < manifold.PointCount; j++ {
				mp := &manifold.Points[j]
				mp.AnchorA = Sub(mp.AnchorA, centerA)
				mp.AnchorB = Sub(mp.AnchorB, centerB)
			}
		}

		contact.flags |= b3SimTouchingFlag
	} else {
		contact.flags &^= b3SimTouchingFlag
	}

	return touching
}
