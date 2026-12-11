// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

// b3GetBodyFullId gets a validated body from a world using an id.
func b3GetBodyFullId(world *b3World, bodyId BodyId) *b3Body {
	b3Assert(BodyIsValid(bodyId), "BodyIsValid(bodyId)")

	// id index starts at one so that zero can represent null
	return &world.bodies.data[bodyId.Index1-1]
}

func b3GetBodyTransformQuick(world *b3World, body *b3Body) WorldTransform {
	set := b3GetSolverSet(world, body.setIndex)
	bodySim := &set.bodySims.data[body.localIndex]
	return bodySim.transform
}

func b3GetBodyTransform(world *b3World, bodyId int) WorldTransform {
	body := &world.bodies.data[bodyId]
	return b3GetBodyTransformQuick(world, body)
}

// b3MakeBodyId creates a BodyId from a raw id.
func b3MakeBodyId(world *b3World, bodyId int) BodyId {
	body := &world.bodies.data[bodyId]
	return BodyId{
		Index1:     int32(bodyId + 1),
		World0:     world.worldId,
		Generation: body.generation,
	}
}

func b3GetBodySim(world *b3World, body *b3Body) *b3BodySim {
	set := b3GetSolverSet(world, body.setIndex)
	return &set.bodySims.data[body.localIndex]
}

func b3GetBodyState(world *b3World, body *b3Body) *b3BodyState {
	if body.setIndex == b3AwakeSet {
		set := b3GetSolverSet(world, b3AwakeSet)
		return &set.bodyStates.data[body.localIndex]
	}

	return nil
}

func b3RefreshBodyContactIndices(world *b3World, body *b3Body) {
	encodedBodySimIndex := b3EncodeBodySimIndex(body)

	contactKey := body.headContactKey
	for contactKey != NullIndex {
		edgeIndex := contactKey & 1
		contactId := contactKey >> 1

		contact := &world.contacts.data[contactId]
		contactKey = contact.edges[edgeIndex].nextKey

		if edgeIndex == 0 {
			contact.encodedBodySimA = encodedBodySimIndex
		} else {
			contact.encodedBodySimB = encodedBodySimIndex
		}
	}
}

func b3SyncBodyFlags(world *b3World, body *b3Body) {
	bodySim := b3GetBodySim(world, body)

	// Preserve the sim only flags: fast for contact recycling, time of impact for debug draw.
	bodySim.flags = (bodySim.flags & (b3IsFast | b3HadTimeOfImpact)) | (body.flags &^ b3BodyTransientFlags)

	bodyState := b3GetBodyState(world, body)
	if bodyState != nil {
		bodyState.flags = body.flags &^ b3BodyTransientFlags
	}
}

func b3CreateIslandForBody(world *b3World, setIndex int, body *b3Body) {
	b3Assert(body.islandId == NullIndex, "body.islandId == NullIndex")
	b3Assert(setIndex != b3DisabledSet, "setIndex != b3DisabledSet")

	island := b3CreateIsland(world, setIndex)
	island.bodies.push(body.id)
	body.islandId = island.islandId
	body.islandIndex = 0

	b3ValidateIsland(world, island.islandId)
}

func b3RemoveBodyFromIsland(world *b3World, body *b3Body) {
	if body.islandId == NullIndex {
		b3Assert(body.islandIndex == NullIndex, "body.islandIndex == NullIndex")
		return
	}

	islandId := body.islandId
	island := &world.islands.data[islandId]
	{
		localIndex := body.islandIndex
		lastIndex := island.bodies.count() - 1
		movedBodyId := island.bodies.data[lastIndex]
		island.bodies.data[localIndex] = movedBodyId
		b3Validate(world.bodies.data[movedBodyId].islandIndex == lastIndex, "movedBody.islandIndex == lastIndex")
		world.bodies.data[movedBodyId].islandIndex = localIndex
		island.bodies.data = island.bodies.data[:lastIndex]
	}

	if island.bodies.count() == 0 {
		// Destroy empty island
		b3Assert(island.contacts.count() == 0, "island.contacts.count() == 0")
		b3Assert(island.joints.count() == 0, "island.joints.count() == 0")

		// Free the island
		b3DestroyIsland(world, island.islandId)
	} else {
		b3ValidateIsland(world, islandId)
	}

	body.islandId = NullIndex
	body.islandIndex = NullIndex
}

func b3DestroyBodyContacts(world *b3World, body *b3Body, wakeBodies bool) {
	// Destroy the attached contacts
	edgeKey := body.headContactKey
	for edgeKey != NullIndex {
		contactId := edgeKey >> 1
		edgeIndex := edgeKey & 1

		contact := &world.contacts.data[contactId]
		edgeKey = contact.edges[edgeIndex].nextKey
		b3DestroyContact(world, contact, wakeBodies)
	}

	b3ValidateSolverSets(world)
}

func CreateBody(worldId WorldId, def *BodyDef) BodyId {
	b3Assert(def != nil && def.internalValue == b3SecretCookie, "def.internalValue == b3SecretCookie")
	if !IsValidPosition(def.Position) {
		b3Log("invalid input: IsValidPosition(def.Position) in CreateBody\n")
		b3Assert(false, "IsValidPosition(def.Position)")
		return NullBodyId
	}
	if !IsValidQuat(def.Rotation) {
		b3Log("invalid input: IsValidQuat(def.Rotation) in CreateBody\n")
		b3Assert(false, "IsValidQuat(def.Rotation)")
		return NullBodyId
	}
	if !IsValidVec3(def.LinearVelocity) {
		b3Log("invalid input: IsValidVec3(def.LinearVelocity) in CreateBody\n")
		b3Assert(false, "IsValidVec3(def.LinearVelocity)")
		return NullBodyId
	}
	if !IsValidVec3(def.AngularVelocity) {
		b3Log("invalid input: IsValidVec3(def.AngularVelocity) in CreateBody\n")
		b3Assert(false, "IsValidVec3(def.AngularVelocity)")
		return NullBodyId
	}
	if !(IsValidFloat(def.LinearDamping) && def.LinearDamping >= 0.0) {
		b3Log("invalid input: IsValidFloat(def.LinearDamping) && def.LinearDamping >= 0.0 in CreateBody\n")
		b3Assert(false, "IsValidFloat(def.LinearDamping) && def.LinearDamping >= 0.0")
		return NullBodyId
	}
	if !(IsValidFloat(def.AngularDamping) && def.AngularDamping >= 0.0) {
		b3Log("invalid input: IsValidFloat(def.AngularDamping) && def.AngularDamping >= 0.0 in CreateBody\n")
		b3Assert(false, "IsValidFloat(def.AngularDamping) && def.AngularDamping >= 0.0")
		return NullBodyId
	}
	if !(IsValidFloat(def.SleepThreshold) && def.SleepThreshold >= 0.0) {
		b3Log("invalid input: IsValidFloat(def.SleepThreshold) && def.SleepThreshold >= 0.0 in CreateBody\n")
		b3Assert(false, "IsValidFloat(def.SleepThreshold) && def.SleepThreshold >= 0.0")
		return NullBodyId
	}
	if !(IsValidFloat(def.SafetyFactor) && def.SafetyFactor >= 0.0) {
		b3Log("invalid input: IsValidFloat(def.SafetyFactor) && def.SafetyFactor >= 0.0 in CreateBody\n")
		b3Assert(false, "IsValidFloat(def.SafetyFactor) && def.SafetyFactor >= 0.0")
		return NullBodyId
	}
	if !IsValidFloat(def.GravityScale) {
		b3Log("invalid input: IsValidFloat(def.GravityScale) in CreateBody\n")
		b3Assert(false, "IsValidFloat(def.GravityScale)")
		return NullBodyId
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return NullBodyId
	}

	world.locked = true

	isAwake := (def.IsAwake || !def.EnableSleep) && def.IsEnabled

	// determine the solver set
	var setId int
	if !def.IsEnabled {
		// any body type can be disabled
		setId = b3DisabledSet
	} else if def.Type == StaticBody {
		setId = b3StaticSet
	} else if isAwake {
		setId = b3AwakeSet
	} else {
		// new set for a sleeping body in its own island
		setId = b3AllocId(&world.solverSetIdPool)
		if setId == b3GetSolverSetCount(world) {
			// Create a zero initialized solver set. All sub-arrays are also zero initialized.
			world.sleepingSets.push(b3SolverSet{})
		} else {
			b3Assert(b3GetSolverSet(world, setId).setIndex == NullIndex, "sleeping set unused")
		}

		b3GetSolverSet(world, setId).setIndex = setId
	}

	b3Assert(0 <= setId && setId < b3GetSolverSetCount(world), "0 <= setId < solverSetCount")

	bodyId := b3AllocId(&world.bodyIdPool)

	set := b3GetSolverSet(world, setId)
	bodySim := set.bodySims.emplace()
	*bodySim = b3BodySim{}
	bodySim.transform.P = def.Position
	bodySim.transform.Q = def.Rotation
	bodySim.center = def.Position
	bodySim.rotation0 = bodySim.transform.Q
	bodySim.center0 = bodySim.center
	bodySim.localCenter = Vec3Zero
	bodySim.force = Vec3Zero
	bodySim.torque = Vec3Zero
	bodySim.invMass = 0.0
	bodySim.inertia = Mat3Zero
	bodySim.invInertiaLocal = Mat3Zero
	bodySim.minExtent = Huge()
	bodySim.maxExtent = Vec3Zero
	bodySim.linearDamping = def.LinearDamping
	bodySim.angularDamping = def.AngularDamping
	bodySim.gravityScale = def.GravityScale
	bodySim.bodyId = bodyId
	if def.FixedRotation {
		bodySim.flags |= b3FixedRotation
	}
	if def.IsBullet {
		bodySim.flags |= b3IsBullet
	}
	if def.AllowFastRotation {
		bodySim.flags |= b3AllowFastRotation
	}
	if def.Type == DynamicBody {
		bodySim.flags |= b3DynamicFlag
	}
	if def.EnableSleep {
		bodySim.flags |= b3EnableSleep
	}
	if def.EnableContactRecycling {
		bodySim.flags |= b3EnableContactRecycling
	}

	if setId == b3AwakeSet {
		bodyState := set.bodyStates.emplace()

		*bodyState = b3BodyState{}
		bodyState.linearVelocity = def.LinearVelocity
		if def.FixedRotation {
			bodyState.angularVelocity = Vec3Zero
		} else {
			bodyState.angularVelocity = def.AngularVelocity
		}
		bodyState.deltaRotation = QuatIdentity
		bodyState.flags = bodySim.flags
	}

	if bodyId == world.bodies.count() {
		world.bodies.push(b3Body{})
	} else {
		b3Assert(world.bodies.data[bodyId].id == NullIndex, "body slot free")
	}

	body := &world.bodies.data[bodyId]
	body.userData = def.UserData
	body.setIndex = setId
	body.localIndex = set.bodySims.count() - 1
	body.generation += 1
	body.headShapeId = NullIndex
	body.shapeCount = 0
	body.headChainId = NullIndex
	body.headContactKey = NullIndex
	body.contactCount = 0
	body.headJointKey = NullIndex
	body.jointCount = 0
	body.islandId = NullIndex
	body.islandIndex = NullIndex
	body.bodyMoveIndex = NullIndex
	body.id = bodyId
	body.sleepThreshold = def.SleepThreshold
	body.sleepTime = 0.0
	body.sleepVelocity = 0.0
	body.safetyFactor = def.SafetyFactor
	body.mass = 0.0
	body.nameId = b3AddName(&world.names, def.Name)
	body.bodyType = def.Type
	body.flags = bodySim.flags

	// dynamic and kinematic bodies that are enabled need an island
	if setId >= b3AwakeSet {
		b3CreateIslandForBody(world, setId, body)
	}

	b3ValidateSolverSets(world)

	id := BodyId{
		Index1:     int32(bodyId + 1),
		World0:     world.worldId,
		Generation: body.generation,
	}

	world.locked = false

	if world.recording != nil {
		recArgs := b3RecArgs_CreateBody{world: worldId, def: *def}
		b3RecWriteRet_CreateBody(world.recording, &recArgs, id)
	}

	return id
}

func b3IsBodyAwake(_ *b3World, body *b3Body) bool {
	return body.setIndex == b3AwakeSet
}

func b3WakeBody(world *b3World, body *b3Body) bool {
	if body.setIndex >= b3FirstSleepingSet {
		b3WakeSolverSet(world, body.setIndex)
		b3ValidateSolverSets(world)
		return true
	}

	return false
}

func b3WakeBodyWithLock(world *b3World, body *b3Body) bool {
	b3Assert(!world.locked, "!world.locked")
	world.locked = true
	woke := b3WakeBody(world, body)
	world.locked = false
	return woke
}

func DestroyBody(bodyId BodyId) {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_DestroyBody{body: bodyId}
		b3RecWrite_DestroyBody(world.recording, &recArgs)
	}

	world.locked = true

	body := b3GetBodyFullId(world, bodyId)

	// Wake bodies attached to this body, even if this body is static.
	wakeBodies := true

	// Destroy the attached joints
	edgeKey := body.headJointKey
	for edgeKey != NullIndex {
		jointId := edgeKey >> 1
		edgeIndex := edgeKey & 1

		joint := &world.joints.data[jointId]
		edgeKey = joint.edges[edgeIndex].nextKey

		// Careful because this modifies the list being traversed
		b3DestroyJointInternal(world, joint, wakeBodies)
	}

	// Destroy all contacts attached to this body.
	b3DestroyBodyContacts(world, body, wakeBodies)

	// Destroy the attached shapes and their broad-phase proxies.
	shapeId := body.headShapeId
	for shapeId != NullIndex {
		shape := &world.shapes.data[shapeId]

		if shape.shapeType == CompoundShape {
			b3Assert(world.compoundShapeCount > 0, "world.compoundShapeCount > 0")
			world.compoundShapeCount -= 1
		}

		if shape.sensorIndex != NullIndex {
			b3DestroySensor(world, shape)
		}

		b3DestroyShapeProxy(shape, &world.broadPhase)

		b3DestroyShapeAllocations(world, shape)

		// Return shape to free list.
		b3FreeId(&world.shapeIdPool, shapeId)
		shape.id = NullIndex

		shapeId = shape.nextShapeId
	}

	b3RemoveBodyFromIsland(world, body)

	// Remove body sim from solver set that owns it
	set := b3GetSolverSet(world, body.setIndex)
	movedIndex := set.bodySims.removeSwap(body.localIndex)
	if movedIndex != NullIndex {
		// Fix moved body index
		movedSim := &set.bodySims.data[body.localIndex]
		movedId := movedSim.bodyId
		movedBody := &world.bodies.data[movedId]
		b3Assert(movedBody.localIndex == movedIndex, "movedBody.localIndex == movedIndex")
		movedBody.localIndex = body.localIndex
		b3RefreshBodyContactIndices(world, movedBody)
	}

	// Remove body state from awake set
	if body.setIndex == b3AwakeSet {
		result := set.bodyStates.removeSwap(body.localIndex)
		b3Assert(result == movedIndex, "bodyStates removeSwap matches bodySims")
	} else if set.setIndex >= b3FirstSleepingSet && set.bodySims.count() == 0 {
		// Remove solver set if it's now an orphan.
		b3DestroySolverSet(world, set.setIndex)
	}

	// Free body and id (preserve body revision)
	b3FreeId(&world.bodyIdPool, body.id)

	body.setIndex = NullIndex
	body.localIndex = NullIndex
	body.id = NullIndex

	b3ValidateSolverSets(world)

	world.locked = false
}

func BodyGetContactCapacity(bodyId BodyId) int {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return 0
	}

	body := b3GetBodyFullId(world, bodyId)

	// Conservative and fast
	return body.contactCount
}

func BodyGetContactData(bodyId BodyId, contactData []ContactData) int {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return 0
	}

	body := b3GetBodyFullId(world, bodyId)
	capacity := len(contactData)

	contactKey := body.headContactKey
	index := 0
	for contactKey != NullIndex && index < capacity {
		contactId := contactKey >> 1
		edgeIndex := contactKey & 1

		contact := &world.contacts.data[contactId]

		// Is contact touching?
		if (contact.flags & b3ContactTouchingFlag) != 0 {
			shapeA := &world.shapes.data[contact.shapeIdA]
			shapeB := &world.shapes.data[contact.shapeIdB]

			contactData[index].ContactId = ContactId{
				Index1:     int32(contact.contactId + 1),
				World0:     bodyId.World0,
				Padding:    0,
				Generation: contact.generation,
			}
			contactData[index].ShapeIdA = ShapeId{
				Index1:     int32(shapeA.id + 1),
				World0:     bodyId.World0,
				Generation: shapeA.generation,
			}
			contactData[index].ShapeIdB = ShapeId{
				Index1:     int32(shapeB.id + 1),
				World0:     bodyId.World0,
				Generation: shapeB.generation,
			}
			contactData[index].Manifolds = contact.manifolds[:contact.manifoldCount]
			index += 1
		}

		contactKey = contact.edges[edgeIndex].nextKey
	}

	b3Assert(index <= capacity, "index <= capacity")

	return index
}

func BodyComputeAABB(bodyId BodyId) AABB {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return AABB{}
	}

	body := b3GetBodyFullId(world, bodyId)
	if body.headShapeId == NullIndex {
		transform := b3GetBodyTransform(world, body.id)
		p := ToVec3(transform.P)
		return AABB{LowerBound: p, UpperBound: p}
	}

	shape := &world.shapes.data[body.headShapeId]
	aabb := shape.aabb
	for shape.nextShapeId != NullIndex {
		shape = &world.shapes.data[shape.nextShapeId]
		aabb = AABBUnion(aabb, shape.aabb)
	}

	return aabb
}

func BodyGetClosestPoint(bodyId BodyId, result *Vec3, target Vec3) float32 {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		if result != nil {
			*result = Vec3Zero
		}
		return 0.0
	}

	body := b3GetBodyFullId(world, bodyId)
	worldTransform := b3GetBodyTransform(world, body.id)
	transform := ToRelativeTransform(worldTransform, PosZero)

	closestDistance := fltMax
	closestPoint := transform.P

	targetPoints := [1]Vec3{target}
	input := DistanceInput{
		ProxyA: ShapeProxy{Points: targetPoints[:], Radius: 0.0},
		// Target rides in frame A at the origin, so the relative pose of the shape in A is the body transform
		Transform: transform,
		UseRadii:  false,
	}

	shapeId := body.headShapeId
	for shapeId != NullIndex {
		shape := &world.shapes.data[shapeId]
		shapeId = shape.nextShapeId

		shapeType := shape.shapeType
		if shapeType != SphereShape && shapeType != CapsuleShape && shapeType != HullShape {
			continue
		}

		input.ProxyB = b3MakeShapeProxy(shape)

		var cache SimplexCache
		output := ShapeDistance(&input, &cache, nil)
		if output.Distance < closestDistance {
			closestDistance = output.Distance
			closestPoint = output.PointB
		}
	}

	if result != nil {
		*result = closestPoint
	}
	return closestDistance
}

func BodyCastRay(bodyId BodyId, origin Pos, translation Vec3, filter QueryFilter, maxFraction float32, bodyTransform WorldTransform) BodyCastResult {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return BodyCastResult{}
	}

	var result BodyCastResult
	body := b3GetBodyFullId(world, bodyId)

	// The consistent framing is to center on the ray origin.
	shapeInput := RayCastInput{
		Origin:      Vec3Zero,
		Translation: translation,
		MaxFraction: maxFraction,
	}

	transform := ToRelativeTransform(bodyTransform, origin)

	shapeId := body.headShapeId
	for shapeId != NullIndex {
		shape := &world.shapes.data[shapeId]
		shapeId = shape.nextShapeId

		if !b3ShouldQueryCollide(&shape.filter, &filter) {
			continue
		}

		shapeOutput := b3RayCastShape(shape, transform, &shapeInput)
		if !shapeOutput.Hit {
			continue
		}

		if shapeOutput.Fraction > shapeInput.MaxFraction {
			continue
		}

		// Careful with id, shapeId is the next shape.
		id := ShapeId{
			Index1:     int32(shape.id + 1),
			World0:     bodyId.World0,
			Generation: shape.generation,
		}

		materialIndex := ClampInt(shapeOutput.MaterialIndex, 0, shape.materialCount-1)
		userMaterialId := b3GetShapeMaterialPtr(shape, materialIndex).UserMaterialId

		result = BodyCastResult{
			ShapeId:        id,
			Point:          OffsetPos(origin, shapeOutput.Point),
			Normal:         shapeOutput.Normal,
			Fraction:       shapeOutput.Fraction,
			TriangleIndex:  shapeOutput.TriangleIndex,
			UserMaterialId: userMaterialId,
			Iterations:     shapeOutput.Iterations,
			Hit:            true,
		}

		shapeInput.MaxFraction = shapeOutput.Fraction
	}

	return result
}

func BodyCastShape(bodyId BodyId, origin Pos, proxy *ShapeProxy, translation Vec3, filter QueryFilter, maxFraction float32, canEncroach bool, bodyTransform WorldTransform) BodyCastResult {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return BodyCastResult{}
	}

	var result BodyCastResult
	body := b3GetBodyFullId(world, bodyId)

	transform := ToRelativeTransform(bodyTransform, origin)

	shapeInput := ShapeCastInput{
		Proxy:       *proxy,
		Translation: translation,
		MaxFraction: maxFraction,
		CanEncroach: canEncroach,
	}

	shapeId := body.headShapeId
	for shapeId != NullIndex {
		shape := &world.shapes.data[shapeId]
		shapeId = shape.nextShapeId

		if !b3ShouldQueryCollide(&shape.filter, &filter) {
			continue
		}

		shapeOutput := b3ShapeCastShape(shape, transform, &shapeInput)
		if !shapeOutput.Hit {
			continue
		}

		if shapeOutput.Fraction > shapeInput.MaxFraction {
			continue
		}

		// Careful with id, shapeId is the next shape.
		id := ShapeId{
			Index1:     int32(shape.id + 1),
			World0:     bodyId.World0,
			Generation: shape.generation,
		}

		materialIndex := ClampInt(shapeOutput.MaterialIndex, 0, shape.materialCount-1)
		userMaterialId := b3GetShapeMaterialPtr(shape, materialIndex).UserMaterialId

		result = BodyCastResult{
			ShapeId:        id,
			Point:          OffsetPos(origin, shapeOutput.Point),
			Normal:         shapeOutput.Normal,
			Fraction:       shapeOutput.Fraction,
			TriangleIndex:  shapeOutput.TriangleIndex,
			UserMaterialId: userMaterialId,
			Iterations:     shapeOutput.Iterations,
			Hit:            true,
		}

		shapeInput.MaxFraction = shapeOutput.Fraction
	}

	return result
}

func BodyOverlapShape(bodyId BodyId, origin Pos, proxy *ShapeProxy, filter QueryFilter, bodyTransform WorldTransform) bool {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return false
	}

	body := b3GetBodyFullId(world, bodyId)
	transform := ToRelativeTransform(bodyTransform, origin)

	shapeId := body.headShapeId
	for shapeId != NullIndex {
		shape := &world.shapes.data[shapeId]
		shapeId = shape.nextShapeId

		if !b3ShouldQueryCollide(&shape.filter, &filter) {
			continue
		}

		if b3OverlapShape(shape, transform, proxy) {
			return true
		}
	}

	return false
}

func BodyCollideMover(bodyId BodyId, bodyPlanes []BodyPlaneResult, origin Pos, mover *Capsule, filter QueryFilter, bodyTransform WorldTransform) int {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return 0
	}

	planeCapacity := len(bodyPlanes)
	if planeCapacity == 0 {
		return 0
	}

	resultCount := 0
	body := b3GetBodyFullId(world, bodyId)

	transform := ToRelativeTransform(bodyTransform, origin)

	var planeBuf [1]PlaneResult
	shapeId := body.headShapeId
	for shapeId != NullIndex {
		shape := &world.shapes.data[shapeId]
		shapeId = shape.nextShapeId

		if !b3ShouldQueryCollide(&shape.filter, &filter) {
			continue
		}

		shapeType := shape.shapeType
		if shapeType != SphereShape && shapeType != CapsuleShape && shapeType != HullShape {
			continue
		}

		planeBuf[0] = PlaneResult{}
		count := b3CollideMover(planeBuf[:], shape, transform, mover)
		if count > 0 {
			id := ShapeId{
				Index1:     int32(shape.id + 1),
				World0:     bodyId.World0,
				Generation: shape.generation,
			}
			bodyPlanes[resultCount] = BodyPlaneResult{
				ShapeId: id,
				Result:  planeBuf[0],
			}
			resultCount += 1
			if resultCount == planeCapacity {
				return resultCount
			}
		}
	}

	return resultCount
}

func BodyTimeOfImpactMover(bodyId BodyId, origin Pos, mover *Capsule, moverTranslation Vec3, filter QueryFilter, bodyTransform1 WorldTransform, bodyTransform2 WorldTransform) BodyTOIResult {
	result := BodyTOIResult{
		Fraction: 1.0,
	}

	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return result
	}

	xf1 := ToRelativeTransform(bodyTransform1, origin)
	xf2 := ToRelativeTransform(bodyTransform2, origin)

	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	localCenter := bodySim.localCenter

	capsulePoints := [2]Vec3{mover.Center1, mover.Center2}
	input := TOIInput{
		ProxyB: ShapeProxy{
			Points: capsulePoints[:],
			Radius: mover.Radius,
		},
		SweepA: Sweep{
			C1:          TransformPoint(xf1, localCenter),
			C2:          TransformPoint(xf2, localCenter),
			Q1:          bodyTransform1.Q,
			Q2:          bodyTransform2.Q,
			LocalCenter: localCenter,
		},
		SweepB: Sweep{
			C1:          Vec3Zero,
			C2:          moverTranslation,
			Q1:          QuatIdentity,
			Q2:          QuatIdentity,
			LocalCenter: Vec3Zero,
		},
		MaxFraction: 1.0,
	}

	shapeId := body.headShapeId
	for shapeId != NullIndex {
		shape := &world.shapes.data[shapeId]
		shapeId = shape.nextShapeId

		if !b3ShouldQueryCollide(&shape.filter, &filter) {
			continue
		}

		shapeType := shape.shapeType
		if shapeType != SphereShape && shapeType != CapsuleShape && shapeType != HullShape {
			continue
		}

		input.ProxyA = b3MakeShapeProxy(shape)

		output := TimeOfImpact(&input)
		b3Validate(output.State != TOIStateUnknown, "output.State != TOIStateUnknown")

		// Mimic behavior in b3ContinuousQueryCallback. Ignore shapes that initially overlap.
		if 0.0 < output.Fraction && output.Fraction < result.Fraction {
			input.MaxFraction = output.Fraction

			result.Point = OffsetPos(origin, output.Point)
			result.Normal = output.Normal
			result.Fraction = output.Fraction
			result.ShapeId = ShapeId{
				Index1:     int32(shape.id + 1),
				World0:     world.worldId,
				Generation: shape.generation,
			}
		}
	}

	return result
}

// This computes the deviation of the principal inertia values without computing eigenvalues.
// It computes:
// ((I1 - I2)^2 + (I1 - I3)^2 + (I2 - I3)^2) / (I1^2 + I2^2 + I3^2)
// https://en.wikipedia.org/wiki/Cauchy_stress_tensor#Stress_deviator_tensor
func b3UpdateIsotropicInertia(world *b3World, body *b3Body, bodySim *b3BodySim) {
	inertia := bodySim.inertia
	mean := (inertia.CX.X + inertia.CY.Y + inertia.CZ.Z) / 3.0
	dx := inertia.CX.X - mean
	dy := inertia.CY.Y - mean
	dz := inertia.CZ.Z - mean
	offDiagonal := float32(inertia.CY.X*inertia.CY.X) + float32(inertia.CZ.X*inertia.CZ.X) + float32(inertia.CZ.Y*inertia.CZ.Y)

	// This is the square of the Frobenius matrix norm.
	// https://en.wikipedia.org/wiki/Matrix_norm
	deviation := float32(dx*dx) + float32(dy*dy) + float32(dz*dz) + 2.0*offDiagonal

	tolerance := world.isotropicInertiaTolerance

	fixedRotation := (body.flags & b3FixedRotation) != 0
	if !fixedRotation && 2.0*deviation > 3.0*tolerance*tolerance*mean*mean {
		body.flags |= b3EnableGyroscopicTorque
	} else {
		body.flags &^= b3EnableGyroscopicTorque
	}

	b3SyncBodyFlags(world, body)
}

func b3UpdateInverseInertia(bodySim *b3BodySim) {
	det := Det(bodySim.inertia)
	b3Assert(det >= 0.0, "det >= 0.0")

	if det > 0.0 && (bodySim.flags&b3FixedRotation) == 0 {
		// This call is faster than InvertMatrix
		bodySim.invInertiaLocal = InvertT(bodySim.inertia)

		rotationMatrix := MakeMatrixFromQuat(bodySim.transform.Q)
		bodySim.invInertiaWorld = MulMM(MulMM(rotationMatrix, bodySim.invInertiaLocal), Transpose(rotationMatrix))
	} else {
		bodySim.invInertiaLocal = Mat3Zero
		bodySim.invInertiaWorld = Mat3Zero
	}
}

func b3UpdateBodyMassData(world *b3World, body *b3Body) {
	bodySim := b3GetBodySim(world, body)

	// Mass is no longer dirty
	body.flags &^= b3DirtyMass
	body.flags &^= b3EnableGyroscopicTorque
	b3SyncBodyFlags(world, body)

	// Compute mass data from shapes. Each shape has its own density.
	body.mass = 0.0
	bodySim.inertia = Mat3Zero
	bodySim.invMass = 0.0
	bodySim.invInertiaLocal = Mat3Zero
	bodySim.invInertiaWorld = Mat3Zero
	bodySim.localCenter = Vec3Zero
	bodySim.minExtent = Huge()
	bodySim.maxExtent = Vec3Zero

	if body.headShapeId == NullIndex {
		return
	}

	// Static and kinematic sims have zero mass.
	if body.bodyType != DynamicBody {
		bodySim.center = bodySim.transform.P
		bodySim.center0 = bodySim.center

		// Need extents for kinematic bodies for sleeping to work correctly.
		if body.bodyType == KinematicBody {
			shapeId := body.headShapeId
			for shapeId != NullIndex {
				s := &world.shapes.data[shapeId]

				extent := b3ComputeShapeExtent(s, Vec3Zero)
				bodySim.minExtent = MinFloat(bodySim.minExtent, extent.MinExtent)
				bodySim.maxExtent = Max(bodySim.maxExtent, extent.MaxExtent)

				shapeId = s.nextShapeId
			}
		}

		return
	}

	shapeCount := body.shapeCount
	var massBuf [8]MassData
	var masses []MassData
	if shapeCount <= len(massBuf) {
		masses = massBuf[:shapeCount]
	} else {
		masses = make([]MassData, shapeCount)
	}

	// Accumulate mass over all shapes.
	localCenter := Vec3Zero
	shapeId := body.headShapeId
	shapeIndex := 0
	for shapeId != NullIndex {
		s := &world.shapes.data[shapeId]
		shapeId = s.nextShapeId

		if s.density == 0.0 {
			masses[shapeIndex] = MassData{}
			shapeIndex += 1
			continue
		}

		massData := b3ComputeShapeMass(s)
		body.mass += massData.Mass
		localCenter = MulAdd(localCenter, massData.Mass, massData.Center)

		masses[shapeIndex] = massData
		shapeIndex += 1
	}

	// Compute center of mass.
	if body.mass > 0.0 {
		bodySim.invMass = 1.0 / body.mass
		localCenter = MulSV(bodySim.invMass, localCenter)
	}

	// Second loop to accumulate the rotational inertia about the center of mass
	for shapeIndex = 0; shapeIndex < shapeCount; shapeIndex++ {
		massData := masses[shapeIndex]
		if massData.Mass == 0.0 {
			continue
		}

		// Shift to center of mass. This is safe because it can only increase.
		offset := Sub(localCenter, massData.Center)
		inertia := AddMM(massData.Inertia, Steiner(massData.Mass, offset))
		bodySim.inertia = AddMM(bodySim.inertia, inertia)
	}

	b3UpdateInverseInertia(bodySim)

	// Move center of mass.
	oldCenter := bodySim.center
	bodySim.localCenter = localCenter
	bodySim.center = TransformWorldPoint(bodySim.transform, bodySim.localCenter)
	bodySim.center0 = bodySim.center

	// Update center of mass velocity
	state := b3GetBodyState(world, body)
	if state != nil {
		deltaLinear := Cross(state.angularVelocity, SubPos(bodySim.center, oldCenter))
		state.linearVelocity = Add(state.linearVelocity, deltaLinear)
	}

	// Compute body extents relative to center of mass
	shapeId = body.headShapeId
	for shapeId != NullIndex {
		s := &world.shapes.data[shapeId]

		extent := b3ComputeShapeExtent(s, localCenter)
		bodySim.minExtent = MinFloat(bodySim.minExtent, extent.MinExtent)
		bodySim.maxExtent = Max(bodySim.maxExtent, extent.MaxExtent)

		shapeId = s.nextShapeId
	}

	// When the center of mass changes, any cached contact manifold becomes invalid.
	edgeKey := body.headContactKey
	for edgeKey != NullIndex {
		contactId := edgeKey >> 1
		edgeIndex := edgeKey & 1

		contact := &world.contacts.data[contactId]
		contact.flags &^= b3RelativeTransformValid

		edgeKey = contact.edges[edgeIndex].nextKey
	}

	b3UpdateIsotropicInertia(world, body, bodySim)
}

func BodyGetPosition(bodyId BodyId) Pos {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	transform := b3GetBodyTransformQuick(world, body)
	return transform.P
}

func BodyGetRotation(bodyId BodyId) Quat {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	transform := b3GetBodyTransformQuick(world, body)
	return transform.Q
}

func BodyGetTransform(bodyId BodyId) WorldTransform {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return b3GetBodyTransformQuick(world, body)
}

func BodyGetLocalPoint(bodyId BodyId, worldPoint Pos) Vec3 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	transform := b3GetBodyTransformQuick(world, body)
	return InvTransformWorldPoint(transform, worldPoint)
}

func BodyGetWorldPoint(bodyId BodyId, localPoint Vec3) Pos {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	transform := b3GetBodyTransformQuick(world, body)
	return TransformWorldPoint(transform, localPoint)
}

func BodyGetLocalVector(bodyId BodyId, worldVector Vec3) Vec3 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	transform := b3GetBodyTransformQuick(world, body)
	return InvRotateVector(transform.Q, worldVector)
}

func BodyGetWorldVector(bodyId BodyId, localVector Vec3) Vec3 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	transform := b3GetBodyTransformQuick(world, body)
	return RotateVector(transform.Q, localVector)
}

func BodySetTransform(bodyId BodyId, position Pos, rotation Quat) {
	if !IsValidPosition(position) {
		b3Log("invalid input: IsValidPosition(position) in BodySetTransform\n")
		b3Assert(false, "IsValidPosition(position)")
		return
	}
	if !IsValidQuat(rotation) {
		b3Log("invalid input: IsValidQuat(rotation) in BodySetTransform\n")
		b3Assert(false, "IsValidQuat(rotation)")
		return
	}
	b3Assert(BodyIsValid(bodyId), "BodyIsValid(bodyId)")
	world := b3GetWorld(int(bodyId.World0))
	b3Assert(!world.locked, "!world.locked")

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetTransform{body: bodyId, position: position, rotation: rotation}
		b3RecWrite_BodySetTransform(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)

	bodySim.transform.P = position
	bodySim.transform.Q = rotation
	bodySim.center = TransformWorldPoint(bodySim.transform, bodySim.localCenter)

	rotationMatrix := MakeMatrixFromQuat(bodySim.transform.Q)
	bodySim.invInertiaWorld = MulMM(MulMM(rotationMatrix, bodySim.invInertiaLocal), Transpose(rotationMatrix))

	bodySim.rotation0 = bodySim.transform.Q
	bodySim.center0 = bodySim.center

	broadPhase := &world.broadPhase

	transform := bodySim.transform
	speculativeDistance := SpeculativeDistance()

	shapeId := body.headShapeId
	for shapeId != NullIndex {
		shape := &world.shapes.data[shapeId]
		aabb := b3ComputeFatShapeAABB(shape, transform, speculativeDistance)
		shape.aabb = aabb

		shapeFatAABB := &world.fatAABBs.data[shapeId]
		if !AABBContains(*shapeFatAABB, aabb) {
			fatAABB := AABBInflate(aabb, shape.aabbMargin)
			*shapeFatAABB = fatAABB

			// The body could be disabled
			if shape.proxyKey != NullIndex {
				b3BroadPhaseMoveProxy(broadPhase, shape.proxyKey, fatAABB)
			}
		}

		shapeId = shape.nextShapeId
	}
}

func BodyGetLinearVelocity(bodyId BodyId) Vec3 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	state := b3GetBodyState(world, body)
	if state != nil {
		return state.linearVelocity
	}
	return Vec3Zero
}

func BodyGetAngularVelocity(bodyId BodyId) Vec3 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	state := b3GetBodyState(world, body)
	if state != nil {
		return state.angularVelocity
	}
	return Vec3Zero
}

func BodySetLinearVelocity(bodyId BodyId, linearVelocity Vec3) {
	if !IsValidVec3(linearVelocity) {
		b3Log("invalid input: IsValidVec3(linearVelocity) in BodySetLinearVelocity\n")
		b3Assert(false, "IsValidVec3(linearVelocity)")
		return
	}

	world := b3GetWorld(int(bodyId.World0))

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetLinearVelocity{body: bodyId, v: linearVelocity}
		b3RecWrite_BodySetLinearVelocity(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)

	if body.bodyType == StaticBody {
		return
	}

	if LengthSquared(linearVelocity) > 0.0 {
		b3WakeBodyWithLock(world, body)
	}

	state := b3GetBodyState(world, body)
	if state == nil {
		return
	}

	state.linearVelocity = linearVelocity
}

func BodySetAngularVelocity(bodyId BodyId, angularVelocity Vec3) {
	if !IsValidVec3(angularVelocity) {
		b3Log("invalid input: IsValidVec3(angularVelocity) in BodySetAngularVelocity\n")
		b3Assert(false, "IsValidVec3(angularVelocity)")
		return
	}

	world := b3GetWorld(int(bodyId.World0))

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetAngularVelocity{body: bodyId, w: angularVelocity}
		b3RecWrite_BodySetAngularVelocity(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)

	if body.bodyType == StaticBody {
		return
	}

	w := angularVelocity
	if (body.flags & b3FixedRotation) != 0 {
		w = Vec3Zero
	}

	if LengthSquared(w) != 0.0 {
		b3WakeBodyWithLock(world, body)
	}

	state := b3GetBodyState(world, body)
	if state == nil {
		return
	}

	state.angularVelocity = w
}

func BodySetTargetTransform(bodyId BodyId, target WorldTransform, timeStep float32, wake bool) {
	if !IsValidWorldTransform(target) {
		b3Log("invalid input: IsValidWorldTransform(target) in BodySetTargetTransform\n")
		b3Assert(false, "IsValidWorldTransform(target)")
		return
	}
	if !IsValidFloat(timeStep) {
		b3Log("invalid input: IsValidFloat(timeStep) in BodySetTargetTransform\n")
		b3Assert(false, "IsValidFloat(timeStep)")
		return
	}

	world := b3GetWorld(int(bodyId.World0))

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetTargetTransform{body: bodyId, target: target, timeStep: timeStep, wake: wake}
		b3RecWrite_BodySetTargetTransform(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)

	if body.setIndex == b3DisabledSet {
		return
	}

	if body.bodyType == StaticBody || timeStep <= 0.0 {
		return
	}

	if body.setIndex != b3AwakeSet && !wake {
		return
	}

	sim := b3GetBodySim(world, body)

	// Compute linear velocity.
	center1 := sim.center
	center2 := TransformWorldPoint(target, sim.localCenter)
	invTimeStep := 1.0 / timeStep
	linearVelocity := MulSV(invTimeStep, SubPos(center2, center1))

	// Compute angular velocity:
	// q' = 0.5 * w * q
	// <~> ( q2 - q1 ) / dt =  0.5 * w * q1
	// <=> w = 2 * ( q2 - q1 ) * Conjugate( q1 ) / dt
	q1 := sim.transform.Q
	q2 := target.Q

	// Use the shortest arc quaternion
	if DotQuat(q1, q2) < 0.0 {
		q2 = NegateQuat(q2)
	}

	dq := Quat{V: Sub(q2.V, q1.V), S: q2.S - q1.S}
	omega := MulQuat(dq, Conjugate(q1))
	angularVelocity := MulSV(2.0*invTimeStep, omega.V)

	if (body.flags & b3FixedRotation) != 0 {
		angularVelocity = Vec3Zero
	}

	// Early out if the body is asleep already and the desired movement is small
	if body.setIndex != b3AwakeSet {
		maxVelocity := Length(linearVelocity) + Length(Mul(angularVelocity, sim.maxExtent))

		// Return if velocity would be sleepy
		if maxVelocity < body.sleepThreshold {
			return
		}

		// Must wake for state to exist
		b3WakeBodyWithLock(world, body)
	}

	b3Assert(body.setIndex == b3AwakeSet, "body.setIndex == b3AwakeSet")

	state := b3GetBodyState(world, body)
	state.linearVelocity = linearVelocity
	state.angularVelocity = angularVelocity
}

func BodyGetLocalPointVelocity(bodyId BodyId, localPoint Vec3) Vec3 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	state := b3GetBodyState(world, body)
	if state == nil {
		return Vec3Zero
	}

	set := b3GetSolverSet(world, body.setIndex)
	bodySim := &set.bodySims.data[body.localIndex]

	r := RotateVector(bodySim.transform.Q, Sub(localPoint, bodySim.localCenter))
	return Add(state.linearVelocity, Cross(state.angularVelocity, r))
}

func BodyGetWorldPointVelocity(bodyId BodyId, worldPoint Pos) Vec3 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	state := b3GetBodyState(world, body)
	if state == nil {
		return Vec3Zero
	}

	set := b3GetSolverSet(world, body.setIndex)
	bodySim := &set.bodySims.data[body.localIndex]

	r := SubPos(worldPoint, bodySim.center)
	return Add(state.linearVelocity, Cross(state.angularVelocity, r))
}

func BodyApplyForce(bodyId BodyId, force Vec3, point Pos, wake bool) {
	if !IsValidVec3(force) {
		b3Log("invalid input: IsValidVec3(force) in BodyApplyForce\n")
		b3Assert(false, "IsValidVec3(force)")
		return
	}
	if !IsValidPosition(point) {
		b3Log("invalid input: IsValidPosition(point) in BodyApplyForce\n")
		b3Assert(false, "IsValidPosition(point)")
		return
	}

	world := b3GetWorld(int(bodyId.World0))

	if world.recording != nil {
		recArgs := b3RecArgs_BodyApplyForce{body: bodyId, force: force, point: point, wake: wake}
		b3RecWrite_BodyApplyForce(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)

	if wake && body.setIndex >= b3FirstSleepingSet {
		b3WakeBodyWithLock(world, body)
	}

	if body.setIndex == b3AwakeSet {
		bodySim := b3GetBodySim(world, body)
		bodySim.force = Add(bodySim.force, force)
		bodySim.torque = Add(bodySim.torque, Cross(SubPos(point, bodySim.center), force))
	}
}

func BodyApplyForceToCenter(bodyId BodyId, force Vec3, wake bool) {
	if !IsValidVec3(force) {
		b3Log("invalid input: IsValidVec3(force) in BodyApplyForceToCenter\n")
		b3Assert(false, "IsValidVec3(force)")
		return
	}

	world := b3GetWorld(int(bodyId.World0))

	if world.recording != nil {
		recArgs := b3RecArgs_BodyApplyForceToCenter{body: bodyId, force: force, wake: wake}
		b3RecWrite_BodyApplyForceToCenter(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)

	if wake && body.setIndex >= b3FirstSleepingSet {
		b3WakeBodyWithLock(world, body)
	}

	if body.setIndex == b3AwakeSet {
		bodySim := b3GetBodySim(world, body)
		bodySim.force = Add(bodySim.force, force)
	}
}

func BodyApplyTorque(bodyId BodyId, torque Vec3, wake bool) {
	if !IsValidVec3(torque) {
		b3Log("invalid input: IsValidVec3(torque) in BodyApplyTorque\n")
		b3Assert(false, "IsValidVec3(torque)")
		return
	}

	world := b3GetWorld(int(bodyId.World0))

	if world.recording != nil {
		recArgs := b3RecArgs_BodyApplyTorque{body: bodyId, torque: torque, wake: wake}
		b3RecWrite_BodyApplyTorque(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)

	if wake && body.setIndex >= b3FirstSleepingSet {
		b3WakeBodyWithLock(world, body)
	}

	if body.setIndex == b3AwakeSet {
		bodySim := b3GetBodySim(world, body)
		bodySim.torque = Add(bodySim.torque, torque)
	}
}

func BodyApplyLinearImpulse(bodyId BodyId, impulse Vec3, point Pos, wake bool) {
	if !IsValidVec3(impulse) {
		b3Log("invalid input: IsValidVec3(impulse) in BodyApplyLinearImpulse\n")
		b3Assert(false, "IsValidVec3(impulse)")
		return
	}
	if !IsValidPosition(point) {
		b3Log("invalid input: IsValidPosition(point) in BodyApplyLinearImpulse\n")
		b3Assert(false, "IsValidPosition(point)")
		return
	}

	world := b3GetWorld(int(bodyId.World0))

	if world.recording != nil {
		recArgs := b3RecArgs_BodyApplyLinearImpulse{body: bodyId, impulse: impulse, point: point, wake: wake}
		b3RecWrite_BodyApplyLinearImpulse(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)

	if wake && body.setIndex >= b3FirstSleepingSet {
		b3WakeBodyWithLock(world, body)
	}

	if body.setIndex == b3AwakeSet {
		localIndex := body.localIndex
		set := b3GetSolverSet(world, b3AwakeSet)
		state := &set.bodyStates.data[localIndex]
		bodySim := &set.bodySims.data[localIndex]

		state.linearVelocity = MulAdd(state.linearVelocity, bodySim.invMass, impulse)

		maxLinearSpeed := world.maxLinearSpeed
		if LengthSquared(state.linearVelocity) > maxLinearSpeed*maxLinearSpeed {
			state.linearVelocity = MulSV(maxLinearSpeed, Normalize(state.linearVelocity))
		}

		delta := MulMV(bodySim.invInertiaWorld, Cross(SubPos(point, bodySim.center), impulse))
		state.angularVelocity = Add(state.angularVelocity, delta)
	}
}

func BodyApplyLinearImpulseToCenter(bodyId BodyId, impulse Vec3, wake bool) {
	if !IsValidVec3(impulse) {
		b3Log("invalid input: IsValidVec3(impulse) in BodyApplyLinearImpulseToCenter\n")
		b3Assert(false, "IsValidVec3(impulse)")
		return
	}

	world := b3GetWorld(int(bodyId.World0))

	if world.recording != nil {
		recArgs := b3RecArgs_BodyApplyLinearImpulseToCenter{body: bodyId, impulse: impulse, wake: wake}
		b3RecWrite_BodyApplyLinearImpulseToCenter(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)

	if wake && body.setIndex >= b3FirstSleepingSet {
		b3WakeBodyWithLock(world, body)
	}

	if body.setIndex == b3AwakeSet {
		localIndex := body.localIndex
		set := b3GetSolverSet(world, b3AwakeSet)
		state := &set.bodyStates.data[localIndex]
		bodySim := &set.bodySims.data[localIndex]
		state.linearVelocity = MulAdd(state.linearVelocity, bodySim.invMass, impulse)

		maxLinearSpeed := world.maxLinearSpeed
		if LengthSquared(state.linearVelocity) > maxLinearSpeed*maxLinearSpeed {
			state.linearVelocity = MulSV(maxLinearSpeed, Normalize(state.linearVelocity))
		}
	}
}

func BodyApplyAngularImpulse(bodyId BodyId, impulse Vec3, wake bool) {
	if !IsValidVec3(impulse) {
		b3Log("invalid input: IsValidVec3(impulse) in BodyApplyAngularImpulse\n")
		b3Assert(false, "IsValidVec3(impulse)")
		return
	}
	b3Assert(BodyIsValid(bodyId), "BodyIsValid(bodyId)")

	world := b3GetWorld(int(bodyId.World0))

	if world.recording != nil {
		recArgs := b3RecArgs_BodyApplyAngularImpulse{body: bodyId, impulse: impulse, wake: wake}
		b3RecWrite_BodyApplyAngularImpulse(world.recording, &recArgs)
	}

	id := bodyId.Index1 - 1
	body := &world.bodies.data[id]
	b3Assert(body.generation == bodyId.Generation, "body.generation == bodyId.Generation")

	if wake && body.setIndex >= b3FirstSleepingSet {
		// this will not invalidate body pointer
		b3WakeBodyWithLock(world, body)
	}

	if body.setIndex == b3AwakeSet {
		localIndex := body.localIndex
		set := b3GetSolverSet(world, b3AwakeSet)
		state := &set.bodyStates.data[localIndex]
		bodySim := &set.bodySims.data[localIndex]

		localImpulse := InvRotateVector(bodySim.transform.Q, impulse)
		localAngularVelocityDelta := MulMV(bodySim.invInertiaLocal, localImpulse)
		state.angularVelocity = Add(state.angularVelocity, RotateVector(bodySim.transform.Q, localAngularVelocityDelta))
	}
}

func BodyGetType(bodyId BodyId) BodyType {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return body.bodyType
}

// This should follow similar steps as you would get destroying and recreating the body, shapes, and joints.
// Contacts are difficult to preserve because the broad-phase pairs change, so we destroy them.
func BodySetType(bodyId BodyId, bodyType BodyType) {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetType{bodyId, int32(bodyType)}
		b3RecWrite_BodySetType(world.recording, &recArgs)
	}

	world.locked = true
	body := b3GetBodyFullId(world, bodyId)

	originalType := body.bodyType
	if originalType == bodyType {
		world.locked = false
		return
	}

	if bodyType != StaticBody {
		shapeId := body.headShapeId
		for shapeId != NullIndex {
			shape := &world.shapes.data[shapeId]
			if shape.shapeType == CompoundShape || shape.shapeType == HeightShape {
				// Setting the body type is not supported for bodies with compound or height-field shapes
				world.locked = false
				return
			}

			shapeId = shape.nextShapeId
		}
	}

	// Stage 1: skip disabled bodies
	if body.setIndex == b3DisabledSet {
		// Disabled bodies don't change solver sets or islands when they change type.
		body.bodyType = bodyType

		if bodyType == DynamicBody {
			body.flags |= b3DynamicFlag
		} else {
			body.flags &^= b3DynamicFlag
		}

		b3SyncBodyFlags(world, body)

		// Body type affects the mass properties
		b3UpdateBodyMassData(world, body)
		world.locked = false
		return
	}

	// Stage 2: destroy all contacts but don't wake bodies (because we don't need to)
	wakeBodies := false
	b3DestroyBodyContacts(world, body, wakeBodies)

	// Stage 3: wake this body (does nothing if body is static), otherwise it will also wake
	// all bodies in the same sleeping solver set.
	b3WakeBody(world, body)

	// Stage 4: move joints to temporary storage
	staticSet := b3GetSolverSet(world, b3StaticSet)

	jointKey := body.headJointKey
	for jointKey != NullIndex {
		jointId := jointKey >> 1
		edgeIndex := jointKey & 1

		joint := &world.joints.data[jointId]
		jointKey = joint.edges[edgeIndex].nextKey

		// Joint may be disabled by other body
		if joint.setIndex == b3DisabledSet {
			continue
		}

		// Wake attached bodies. The b3WakeBody call above does not wake bodies
		// attached to a static body. But it is necessary because the body may have
		// no joints.
		bodyA := &world.bodies.data[joint.edges[0].bodyId]
		bodyB := &world.bodies.data[joint.edges[1].bodyId]
		b3WakeBody(world, bodyA)
		b3WakeBody(world, bodyB)

		// Remove joint from island
		b3UnlinkJoint(world, joint)

		// It is necessary to transfer all joints to the static set
		// so they can be added to the constraint graph below and acquire consistent colors.
		jointSourceSet := b3GetSolverSet(world, joint.setIndex)
		b3TransferJoint(world, staticSet, jointSourceSet, joint)
	}

	// Stage 5: change the body type and transfer body
	body.bodyType = bodyType

	if bodyType == DynamicBody {
		body.flags |= b3DynamicFlag
	} else {
		body.flags &^= b3DynamicFlag
	}

	awakeSet := b3GetSolverSet(world, b3AwakeSet)
	sourceSet := b3GetSolverSet(world, body.setIndex)
	targetSet := awakeSet
	if bodyType == StaticBody {
		targetSet = staticSet
	}

	// Transfer body
	b3TransferBody(world, targetSet, sourceSet, body)

	// Stage 6: update island participation for the body
	if originalType == StaticBody {
		// Create island for body
		b3CreateIslandForBody(world, b3AwakeSet, body)
	} else if bodyType == StaticBody {
		// Remove body from island.
		b3RemoveBodyFromIsland(world, body)
	}

	// Stage 7: Transfer joints to the target set
	jointKey = body.headJointKey
	for jointKey != NullIndex {
		jointId := jointKey >> 1
		edgeIndex := jointKey & 1

		joint := &world.joints.data[jointId]
		jointKey = joint.edges[edgeIndex].nextKey

		// Joint may be disabled by other body
		if joint.setIndex == b3DisabledSet {
			continue
		}

		// All joints were transferred to the static set in an earlier stage
		b3Assert(joint.setIndex == b3StaticSet, "joint.setIndex == b3StaticSet")

		bodyA := &world.bodies.data[joint.edges[0].bodyId]
		bodyB := &world.bodies.data[joint.edges[1].bodyId]
		b3Assert(bodyA.setIndex == b3StaticSet || bodyA.setIndex == b3AwakeSet, "bodyA static or awake")
		b3Assert(bodyB.setIndex == b3StaticSet || bodyB.setIndex == b3AwakeSet, "bodyB static or awake")

		if bodyA.bodyType == DynamicBody || bodyB.bodyType == DynamicBody {
			b3TransferJoint(world, awakeSet, staticSet, joint)
		}
	}

	// Recreate shape proxies in broadphase
	transform := b3GetBodyTransformQuick(world, body)
	shapeId := body.headShapeId
	for shapeId != NullIndex {
		shape := &world.shapes.data[shapeId]

		// Setting the body type is not supported for bodies with compound shapes
		b3Assert(shape.shapeType != CompoundShape, "shape.shapeType != CompoundShape")

		shapeId = shape.nextShapeId
		b3DestroyShapeProxy(shape, &world.broadPhase)
		forcePairCreation := true
		b3CreateShapeProxy(world, shape, bodyType, transform, forcePairCreation)
	}

	// Relink all joints
	jointKey = body.headJointKey
	for jointKey != NullIndex {
		jointId := jointKey >> 1
		edgeIndex := jointKey & 1

		joint := &world.joints.data[jointId]
		jointKey = joint.edges[edgeIndex].nextKey

		otherEdgeIndex := edgeIndex ^ 1
		otherBodyId := joint.edges[otherEdgeIndex].bodyId
		otherBody := &world.bodies.data[otherBodyId]

		if otherBody.setIndex == b3DisabledSet {
			continue
		}

		if body.bodyType != DynamicBody && otherBody.bodyType != DynamicBody {
			continue
		}

		b3LinkJoint(world, joint)
	}

	b3SyncBodyFlags(world, body)

	// Body type affects the mass
	b3UpdateBodyMassData(world, body)

	b3ValidateSolverSets(world)
	b3ValidateIsland(world, body.islandId)

	world.locked = false
}

func BodySetName(bodyId BodyId, name string) {
	world := b3GetWorld(int(bodyId.World0))

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetName{body: bodyId, name: name}
		b3RecWrite_BodySetName(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)
	body.nameId = b3AddName(&world.names, name)
}

func BodyGetName(bodyId BodyId) string {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return b3FindNameWithDefault(&world.names, body.nameId, "")
}

func BodySetUserData(bodyId BodyId, userData any) {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	body.userData = userData
}

func BodyGetUserData(bodyId BodyId) any {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return body.userData
}

func BodyGetMass(bodyId BodyId) float32 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return body.mass
}

func BodyGetLocalRotationalInertia(bodyId BodyId) Matrix3 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	return bodySim.inertia
}

func BodyGetInverseMass(bodyId BodyId) float32 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	sim := b3GetBodySim(world, body)
	return sim.invMass
}

func BodyGetWorldInverseRotationalInertia(bodyId BodyId) Matrix3 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	sim := b3GetBodySim(world, body)
	return sim.invInertiaWorld
}

func BodyGetLocalCenter(bodyId BodyId) Vec3 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	return bodySim.localCenter
}

func BodyGetWorldCenter(bodyId BodyId) Pos {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	return bodySim.center
}

func BodySetMassData(bodyId BodyId, massData MassData) {
	if !(IsValidFloat(massData.Mass) && massData.Mass >= 0.0) {
		b3Log("invalid input: IsValidFloat(massData.Mass) && massData.Mass >= 0.0 in BodySetMassData\n")
		b3Assert(false, "IsValidFloat(massData.Mass) && massData.Mass >= 0.0")
		return
	}
	if !IsValidMatrix3(massData.Inertia) {
		b3Log("invalid input: IsValidMatrix3(massData.Inertia) in BodySetMassData\n")
		b3Assert(false, "IsValidMatrix3(massData.Inertia)")
		return
	}
	if !IsValidVec3(massData.Center) {
		b3Log("invalid input: IsValidVec3(massData.Center) in BodySetMassData\n")
		b3Assert(false, "IsValidVec3(massData.Center)")
		return
	}

	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetMassData{body: bodyId, massData: massData}
		b3RecWrite_BodySetMassData(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)

	// Mass is no longer dirty
	body.flags &^= b3DirtyMass
	b3SyncBodyFlags(world, body)

	body.mass = massData.Mass
	bodySim.localCenter = massData.Center

	oldCenter := bodySim.center
	center := TransformWorldPoint(bodySim.transform, massData.Center)
	bodySim.center = center
	bodySim.center0 = center
	if body.mass > 0.0 {
		bodySim.invMass = 1.0 / body.mass
	} else {
		bodySim.invMass = 0.0
	}
	bodySim.inertia = massData.Inertia

	// Update center of mass velocity
	state := b3GetBodyState(world, body)
	if state != nil {
		deltaLinear := Cross(state.angularVelocity, SubPos(bodySim.center, oldCenter))
		state.linearVelocity = Add(state.linearVelocity, deltaLinear)
	}

	b3UpdateInverseInertia(bodySim)
	b3UpdateIsotropicInertia(world, body, bodySim)

	// Update extents using supplied mass center.
	bodySim.minExtent = Huge()
	bodySim.maxExtent = Vec3Zero
	shapeId := body.headShapeId
	for shapeId != NullIndex {
		s := &world.shapes.data[shapeId]
		extent := b3ComputeShapeExtent(s, massData.Center)
		bodySim.minExtent = MinFloat(bodySim.minExtent, extent.MinExtent)
		bodySim.maxExtent = Max(bodySim.maxExtent, extent.MaxExtent)
		shapeId = s.nextShapeId
	}

	// When the center of mass changes, any cached contact manifold becomes invalid.
	edgeKey := body.headContactKey
	for edgeKey != NullIndex {
		contactId := edgeKey >> 1
		edgeIndex := edgeKey & 1

		contact := &world.contacts.data[contactId]
		contact.flags &^= b3RelativeTransformValid

		edgeKey = contact.edges[edgeIndex].nextKey
	}
}

func BodyGetMassData(bodyId BodyId) MassData {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	return MassData{
		Mass:    body.mass,
		Center:  bodySim.localCenter,
		Inertia: bodySim.inertia,
	}
}

func BodyApplyMassFromShapes(bodyId BodyId) {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodyApplyMassFromShapes{body: bodyId}
		b3RecWrite_BodyApplyMassFromShapes(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)
	b3UpdateBodyMassData(world, body)
}

func BodySetLinearDamping(bodyId BodyId, linearDamping float32) {
	if !(IsValidFloat(linearDamping) && linearDamping >= 0.0) {
		b3Log("invalid input: IsValidFloat(linearDamping) && linearDamping >= 0.0 in BodySetLinearDamping\n")
		b3Assert(false, "IsValidFloat(linearDamping) && linearDamping >= 0.0")
		return
	}

	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetLinearDamping{body: bodyId, damping: linearDamping}
		b3RecWrite_BodySetLinearDamping(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	bodySim.linearDamping = linearDamping
}

func BodyGetLinearDamping(bodyId BodyId) float32 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	return bodySim.linearDamping
}

func BodySetAngularDamping(bodyId BodyId, angularDamping float32) {
	if !(IsValidFloat(angularDamping) && angularDamping >= 0.0) {
		b3Log("invalid input: IsValidFloat(angularDamping) && angularDamping >= 0.0 in BodySetAngularDamping\n")
		b3Assert(false, "IsValidFloat(angularDamping) && angularDamping >= 0.0")
		return
	}

	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetAngularDamping{body: bodyId, damping: angularDamping}
		b3RecWrite_BodySetAngularDamping(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	bodySim.angularDamping = angularDamping
}

func BodyGetAngularDamping(bodyId BodyId) float32 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	return bodySim.angularDamping
}

func BodySetGravityScale(bodyId BodyId, gravityScale float32) {
	b3Assert(BodyIsValid(bodyId), "BodyIsValid(bodyId)")
	if !IsValidFloat(gravityScale) {
		b3Log("invalid input: IsValidFloat(gravityScale) in BodySetGravityScale\n")
		b3Assert(false, "IsValidFloat(gravityScale)")
		return
	}

	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetGravityScale{body: bodyId, scale: gravityScale}
		b3RecWrite_BodySetGravityScale(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	bodySim.gravityScale = gravityScale
}

func BodyGetGravityScale(bodyId BodyId) float32 {
	b3Assert(BodyIsValid(bodyId), "BodyIsValid(bodyId)")
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	return bodySim.gravityScale
}

func BodyIsAwake(bodyId BodyId) bool {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return body.setIndex == b3AwakeSet
}

func BodySetAwake(bodyId BodyId, awake bool) {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetAwake{body: bodyId, awake: awake}
		b3RecWrite_BodySetAwake(world.recording, &recArgs)
	}

	world.locked = true

	body := b3GetBodyFullId(world, bodyId)

	if awake && body.setIndex >= b3FirstSleepingSet {
		b3WakeBody(world, body)
	} else if !awake && body.setIndex == b3AwakeSet {
		island := &world.islands.data[body.islandId]
		if island.constraintRemoveCount > 0 {
			// Must split the island before sleeping. This is expensive.
			b3SplitIsland(world, body.islandId)
		}

		b3TrySleepIsland(world, body.islandId)
	}

	world.locked = false
}

func BodyIsEnabled(bodyId BodyId) bool {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return body.setIndex != b3DisabledSet
}

func BodyIsSleepEnabled(bodyId BodyId) bool {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return (body.flags & b3EnableSleep) == b3EnableSleep
}

func BodySetSleepThreshold(bodyId BodyId, sleepThreshold float32) {
	if !(IsValidFloat(sleepThreshold) && sleepThreshold >= 0.0) {
		b3Log("invalid input: IsValidFloat(sleepThreshold) && sleepThreshold >= 0.0 in BodySetSleepThreshold\n")
		b3Assert(false, "IsValidFloat(sleepThreshold) && sleepThreshold >= 0.0")
		return
	}

	world := b3GetWorld(int(bodyId.World0))

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetSleepThreshold{body: bodyId, threshold: sleepThreshold}
		b3RecWrite_BodySetSleepThreshold(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)
	body.sleepThreshold = sleepThreshold
}

func BodyGetSleepThreshold(bodyId BodyId) float32 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return body.sleepThreshold
}

func BodySetSafetyFactor(bodyId BodyId, safetyFactor float32) {
	if !(IsValidFloat(safetyFactor) && safetyFactor >= 0.0) {
		b3Log("invalid input: IsValidFloat(safetyFactor) && safetyFactor >= 0.0 in BodySetSafetyFactor\n")
		b3Assert(false, "IsValidFloat(safetyFactor) && safetyFactor >= 0.0")
		return
	}

	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetSafetyFactor{body: bodyId, value: safetyFactor}
		b3RecWrite_BodySetSafetyFactor(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)
	body.safetyFactor = safetyFactor
}

func BodyGetSafetyFactor(bodyId BodyId) float32 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return body.safetyFactor
}

func BodyEnableSleep(bodyId BodyId, enableSleep bool) {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodyEnableSleep{body: bodyId, flag: enableSleep}
		b3RecWrite_BodyEnableSleep(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)

	flag := (body.flags & b3EnableSleep) == b3EnableSleep
	if enableSleep == flag {
		return
	}

	world.locked = true

	if enableSleep {
		body.flags |= b3EnableSleep
	} else {
		body.flags &^= b3EnableSleep
	}
	b3SyncBodyFlags(world, body)

	if !enableSleep {
		b3WakeBody(world, body)
	}

	world.locked = false
}

// Disabling a body requires a lot of detailed bookkeeping, but it is a valuable feature.
// The most challenging aspect is that joints may connect to bodies that are not disabled.
func BodyDisable(bodyId BodyId) {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodyDisable{body: bodyId}
		b3RecWrite_BodyDisable(world.recording, &recArgs)
	}

	world.locked = true

	body := b3GetBodyFullId(world, bodyId)
	if body.setIndex == b3DisabledSet {
		world.locked = false
		return
	}

	// Destroy contacts and wake bodies touching this body. This avoids floating bodies.
	// This is necessary even for static bodies.
	wakeBodies := true
	b3DestroyBodyContacts(world, body, wakeBodies)

	// The current solver set of the body
	set := b3GetSolverSet(world, body.setIndex)

	// Disabled bodies and connected joints are moved to the disabled set
	disabledSet := b3GetSolverSet(world, b3DisabledSet)

	// Unlink joints and transfer them to the disabled set
	jointKey := body.headJointKey
	for jointKey != NullIndex {
		jointId := jointKey >> 1
		edgeIndex := jointKey & 1

		joint := &world.joints.data[jointId]
		jointKey = joint.edges[edgeIndex].nextKey

		// joint may already be disabled by other body
		if joint.setIndex == b3DisabledSet {
			continue
		}

		b3Assert(joint.setIndex == set.setIndex || set.setIndex == b3StaticSet || joint.setIndex == b3StaticSet,
			"valid joint setIndex before disable")

		// Remove joint from island
		b3UnlinkJoint(world, joint)

		// Transfer joint to disabled set
		jointSet := b3GetSolverSet(world, joint.setIndex)
		b3TransferJoint(world, disabledSet, jointSet, joint)
	}

	// Remove shapes from broad-phase
	shapeId := body.headShapeId
	for shapeId != NullIndex {
		shape := &world.shapes.data[shapeId]
		shapeId = shape.nextShapeId
		b3DestroyShapeProxy(shape, &world.broadPhase)
	}

	// Disabled bodies are not in an island. If the island becomes empty it will be destroyed.
	b3RemoveBodyFromIsland(world, body)

	// Transfer body sim
	b3TransferBody(world, disabledSet, set, body)

	b3ValidateConnectivity(world)
	b3ValidateSolverSets(world)

	world.locked = false
}

func BodyEnable(bodyId BodyId) {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodyEnable{body: bodyId}
		b3RecWrite_BodyEnable(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)
	if body.setIndex != b3DisabledSet {
		return
	}

	disabledSet := b3GetSolverSet(world, b3DisabledSet)
	setId := b3AwakeSet
	if body.bodyType == StaticBody {
		setId = b3StaticSet
	}
	targetSet := b3GetSolverSet(world, setId)

	b3TransferBody(world, targetSet, disabledSet, body)

	transform := b3GetBodyTransformQuick(world, body)

	// Add shapes to broad-phase
	proxyType := body.bodyType
	forcePairCreation := true
	shapeId := body.headShapeId
	for shapeId != NullIndex {
		shape := &world.shapes.data[shapeId]
		shapeId = shape.nextShapeId

		b3CreateShapeProxy(world, shape, proxyType, transform, forcePairCreation)
	}

	if setId != b3StaticSet {
		b3CreateIslandForBody(world, setId, body)
	}

	// Transfer joints. If the other body is disabled, don't transfer.
	// If the other body is sleeping, wake it.
	jointKey := body.headJointKey
	for jointKey != NullIndex {
		jointId := jointKey >> 1
		edgeIndex := jointKey & 1

		joint := &world.joints.data[jointId]
		b3Assert(joint.setIndex == b3DisabledSet, "joint.setIndex == b3DisabledSet")
		b3Assert(joint.islandId == NullIndex, "joint.islandId == NullIndex")

		jointKey = joint.edges[edgeIndex].nextKey

		bodyA := &world.bodies.data[joint.edges[0].bodyId]
		bodyB := &world.bodies.data[joint.edges[1].bodyId]

		if bodyA.setIndex == b3DisabledSet || bodyB.setIndex == b3DisabledSet {
			// one body is still disabled
			continue
		}

		// Transfer joint first
		var jointSetId int
		if bodyA.bodyType != DynamicBody && bodyB.bodyType != DynamicBody {
			jointSetId = b3StaticSet
		} else if bodyA.setIndex == b3StaticSet {
			jointSetId = bodyB.setIndex
		} else {
			jointSetId = bodyA.setIndex
		}

		jointSet := b3GetSolverSet(world, jointSetId)
		b3TransferJoint(world, jointSet, disabledSet, joint)

		// Now that the joint is in the correct set, we can link the joint in the island.
		if jointSetId != b3StaticSet {
			b3LinkJoint(world, joint)
		}
	}

	b3ValidateSolverSets(world)
}

func BodySetFixedRotation(bodyId BodyId, flag bool) {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetFixedRotation{body: bodyId, flag: flag}
		b3RecWrite_BodySetFixedRotation(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)
	fixedRotation := (body.flags & b3FixedRotation) != 0
	if fixedRotation == flag {
		return
	}

	if flag {
		body.flags |= b3FixedRotation
	} else {
		body.flags &^= b3FixedRotation
	}

	b3SyncBodyFlags(world, body)

	state := b3GetBodyState(world, body)
	if state != nil && flag {
		state.angularVelocity = Vec3Zero
	}

	bodySim := b3GetBodySim(world, body)
	b3UpdateInverseInertia(bodySim)
	b3UpdateIsotropicInertia(world, body, bodySim)
}

func BodyIsFixedRotation(bodyId BodyId) bool {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return (body.flags & b3FixedRotation) != 0
}

func BodySetBullet(bodyId BodyId, flag bool) {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodySetBullet{body: bodyId, flag: flag}
		b3RecWrite_BodySetBullet(world.recording, &recArgs)
	}

	var newFlag uint32
	if flag {
		newFlag = b3IsBullet
	}

	body := b3GetBodyFullId(world, bodyId)
	if (body.flags & b3IsBullet) == newFlag {
		return
	}

	body.flags &^= b3IsBullet
	body.flags |= newFlag

	b3SyncBodyFlags(world, body)
}

func BodyIsBullet(bodyId BodyId) bool {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return (body.flags & b3IsBullet) != 0
}

func BodyAllowFastRotation(bodyId BodyId, flag bool) {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodyAllowFastRotation{body: bodyId, flag: flag}
		b3RecWrite_BodyAllowFastRotation(world.recording, &recArgs)
	}

	var newFlag uint32
	if flag {
		newFlag = b3AllowFastRotation
	}

	body := b3GetBodyFullId(world, bodyId)
	if (body.flags & b3AllowFastRotation) == newFlag {
		return
	}

	body.flags &^= b3AllowFastRotation
	body.flags |= newFlag

	b3SyncBodyFlags(world, body)
}

func BodyIsFastRotationAllowed(bodyId BodyId) bool {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return (body.flags & b3AllowFastRotation) != 0
}

func BodyEnableContactRecycling(bodyId BodyId, flag bool) {
	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_BodyEnableContactRecycling{body: bodyId, flag: flag}
		b3RecWrite_BodyEnableContactRecycling(world.recording, &recArgs)
	}

	var newFlag uint32
	if flag {
		newFlag = b3EnableContactRecycling
	}

	body := b3GetBodyFullId(world, bodyId)
	if (body.flags & b3EnableContactRecycling) == newFlag {
		return
	}

	body.flags &^= b3EnableContactRecycling
	body.flags |= newFlag

	b3SyncBodyFlags(world, body)
}

func BodyIsContactRecyclingEnabled(bodyId BodyId) bool {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return (body.flags & b3EnableContactRecycling) != 0
}

func BodyEnableHitEvents(bodyId BodyId, flag bool) {
	world := b3GetWorld(int(bodyId.World0))

	if world.recording != nil {
		recArgs := b3RecArgs_BodyEnableHitEvents{body: bodyId, flag: flag}
		b3RecWrite_BodyEnableHitEvents(world.recording, &recArgs)
	}

	body := b3GetBodyFullId(world, bodyId)
	shapeId := body.headShapeId
	for shapeId != NullIndex {
		shape := &world.shapes.data[shapeId]
		if flag {
			shape.flags |= b3EnableHitEvents
		} else {
			shape.flags &^= b3EnableHitEvents
		}
		shapeId = shape.nextShapeId
	}
}

func BodyGetWorld(bodyId BodyId) WorldId {
	world := b3GetWorld(int(bodyId.World0))
	return WorldId{
		Index1:     bodyId.World0 + 1,
		Generation: world.generation,
	}
}

func BodyGetShapeCount(bodyId BodyId) int {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return body.shapeCount
}

func BodyGetShapes(bodyId BodyId, shapeArray []ShapeId) int {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	capacity := len(shapeArray)
	shapeId := body.headShapeId
	shapeCount := 0
	for shapeId != NullIndex && shapeCount < capacity {
		shape := &world.shapes.data[shapeId]
		shapeArray[shapeCount] = ShapeId{
			Index1:     int32(shape.id + 1),
			World0:     bodyId.World0,
			Generation: shape.generation,
		}
		shapeCount += 1

		shapeId = shape.nextShapeId
	}

	return shapeCount
}

func BodyGetJointCount(bodyId BodyId) int {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return body.jointCount
}

func BodyGetJoints(bodyId BodyId, jointArray []JointId) int {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	capacity := len(jointArray)
	jointKey := body.headJointKey

	jointCount := 0
	for jointKey != NullIndex && jointCount < capacity {
		jointId := jointKey >> 1
		edgeIndex := jointKey & 1

		joint := &world.joints.data[jointId]

		jointArray[jointCount] = JointId{
			Index1:     int32(jointId + 1),
			World0:     bodyId.World0,
			Generation: joint.generation,
		}
		jointCount += 1

		jointKey = joint.edges[edgeIndex].nextKey
	}

	return jointCount
}

func b3ShouldBodiesCollide(world *b3World, bodyA, bodyB *b3Body) bool {
	if bodyA.bodyType != DynamicBody && bodyB.bodyType != DynamicBody {
		return false
	}

	var jointKey int
	var otherBodyId int
	if bodyA.jointCount < bodyB.jointCount {
		jointKey = bodyA.headJointKey
		otherBodyId = bodyB.id
	} else {
		jointKey = bodyB.headJointKey
		otherBodyId = bodyA.id
	}

	for jointKey != NullIndex {
		jointId := jointKey >> 1
		edgeIndex := jointKey & 1
		otherEdgeIndex := edgeIndex ^ 1

		joint := &world.joints.data[jointId]
		if !joint.collideConnected && joint.edges[otherEdgeIndex].bodyId == otherBodyId {
			return false
		}

		jointKey = joint.edges[edgeIndex].nextKey
	}

	return true
}

func BodyGetMinExtent(bodyId BodyId) float32 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	return bodySim.minExtent
}

func BodyGetMaxExtent(bodyId BodyId) Vec3 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	return bodySim.maxExtent
}

func BodyGetMaxExtentOrigin(bodyId BodyId) Vec3 {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	bodySim := b3GetBodySim(world, body)
	return Add(bodySim.maxExtent, Abs(bodySim.localCenter))
}
