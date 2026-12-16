// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

// b3GetShapeMaterialPtr returns a mutable pointer to a shape's surface material at index.
// Avoids modifying a copied slice when the shape stores its single material inline.
func b3GetShapeMaterialPtr(shape *b3Shape, index int) *SurfaceMaterial {
	if shape.materials != nil {
		return &shape.materials[index]
	}
	b3Assert(index == 0, "index == 0")
	return &shape.material
}

// b3GetNeighborNormal returns false if the edge is isolated.
func b3GetNeighborNormal(shape *b3Shape, triangleIndex, edgeIndex int, normal *Vec3) bool {
	if shape.shapeType == MeshShape {
		return b3GetMeshNeighborNormal(&shape.mesh, triangleIndex, edgeIndex, normal)
	}

	b3Assert(shape.shapeType == HeightShape, "shape.shapeType == HeightShape")
	return b3GetHeightFieldNeighborNormal(shape.heightField, triangleIndex, edgeIndex, normal)
}

func b3IsConvexVertex(shape *b3Shape, triangleIndex, vertexIndex int) bool {
	if shape.shapeType == MeshShape {
		flags := MeshVertexFlags(b3GetMeshVertexFlag(&shape.mesh, triangleIndex, vertexIndex))
		return (flags & (FlatVertex | ConcaveVertex)) == 0
	}

	b3Assert(shape.shapeType == HeightShape, "shape.shapeType == HeightShape")
	return b3IsHeightFieldVertexConvex(shape.heightField, triangleIndex, vertexIndex)
}

func b3GetShape(world *b3World, shapeId ShapeId) *b3Shape {
	id := int(shapeId.Index1) - 1
	shape := &world.shapes.data[id]
	b3Assert(shape.id == id && shape.generation == shapeId.Generation, "valid shape id and generation")
	return shape
}

func b3ComputeShapeMargin(shape *b3Shape) float32 {
	var margin float32

	switch shape.shapeType {
	case SphereShape:
		margin = shape.sphere.Radius

	case CapsuleShape:
		margin = float32(0.5*Distance(shape.capsule.Center2, shape.capsule.Center1)) + shape.capsule.Radius

	case HullShape:
		hull := shape.hull
		points := GetHullPoints(hull)
		var maxExtentSqr float32
		count := int(hull.VertexCount)
		for i := 0; i < count; i++ {
			distSqr := DistanceSquared(points[i], hull.Center)
			maxExtentSqr = MaxFloat(maxExtentSqr, distSqr)
		}
		margin = b3Sqrtf(maxExtentSqr)

	case MeshShape, HeightShape, CompoundShape:
		// Static-only shapes: broadphase uses speculative distance for static
		// proxies, so the per-shape margin is never consumed in practice.
		// Return the cap so any incidental use is generous.
		return MaxAABBMargin()

	default:
		b3Validate(false, "invalid shape type")
		return MaxAABBMargin()
	}

	return MinFloat(MaxAABBMargin(), AABBMarginFraction*margin)
}

func b3UpdateShapeAABBs(shape *b3Shape, fatAABB *AABB, transform WorldTransform, proxyType BodyType) {
	// Compute a bounding box with a speculative margin
	speculativeDistance := SpeculativeDistance()
	aabbMargin := shape.aabbMargin

	aabb := b3ComputeFatShapeAABB(shape, transform, speculativeDistance)
	shape.aabb = aabb

	// Smaller margin for static bodies. Cannot be zero due to TOI tolerance.
	margin := aabbMargin
	if proxyType == StaticBody {
		margin = speculativeDistance
	}
	*fatAABB = AABBInflate(aabb, margin)
}

func b3CreateShapeInternal(world *b3World, body *b3Body, bodyTransform WorldTransform, def *ShapeDef, geometry any, shapeType ShapeType, shapeTransform Transform, scale Vec3, haveShapeTransform bool) *b3Shape {
	shapeId := b3AllocId(&world.shapeIdPool)

	if shapeId == world.shapes.count() {
		world.shapes.push(b3Shape{})
		world.fatAABBs.push(AABB{})
	} else {
		b3Assert(world.shapes.data[shapeId].id == NullIndex, "shape slot free")
	}

	b3Assert(world.fatAABBs.count() == world.shapes.count(), "fatAABBs matches shapes count")

	shape := &world.shapes.data[shapeId]

	switch shapeType {
	case CapsuleShape:
		shape.capsule = *(geometry.(*Capsule))

	case CompoundShape:
		// Compounds must be static and not a sensor
		b3Assert(body.bodyType == StaticBody, "compound must be static")
		b3Assert(!def.IsSensor, "compound cannot be sensor")
		shape.compound = geometry.(*CompoundData)

	case SphereShape:
		shape.sphere = *(geometry.(*Sphere))

	case HullShape:
		if haveShapeTransform {
			// The transform and non-uniform scale are baked into fresh data, then shared.
			baked := CloneAndTransformHull(geometry.(*HullData), shapeTransform, scale)
			if baked == nil {
				// This can fail to produce a valid hull in extreme cases
				b3FreeId(&world.shapeIdPool, shapeId)
				shape.id = NullIndex
				return nil
			}

			shape.hull = b3AddOwnedHullToDatabase(world, baked)
		} else {
			shape.hull = b3AddHullToDatabase(world, geometry.(*HullData))
		}

	case MeshShape:
		shape.mesh.Data = geometry.(*MeshData)
		shape.mesh.Scale = SafeScale(scale)

	case HeightShape:
		shape.heightField = geometry.(*HeightFieldData)

	default:
		b3Assert(false, "invalid shapeType")
	}

	shape.id = shapeId
	shape.bodyId = body.id
	shape.shapeType = shapeType
	shape.density = def.Density
	shape.explosionScale = def.ExplosionScale
	shape.filter = def.Filter
	shape.userData = def.UserData
	shape.userShape = nil
	shape.flags = 0
	if def.EnableSensorEvents {
		shape.flags |= b3EnableSensorEvents
	}
	if def.EnableContactEvents {
		shape.flags |= b3EnableContactEvents
	}
	if def.EnableCustomFiltering {
		shape.flags |= b3EnableCustomFiltering
	}
	if def.EnableHitEvents {
		shape.flags |= b3EnableHitEvents
	}
	if def.EnablePreSolveEvents {
		shape.flags |= b3EnablePreSolveEvents
	}
	if def.EnableSpeculativeContact {
		shape.flags |= b3EnableSpeculative
	}
	shape.proxyKey = NullIndex
	shape.localCentroid = b3GetShapeCentroid(shape)
	shape.aabbMargin = b3ComputeShapeMargin(shape)
	shape.aabb = AABB{LowerBound: Vec3Zero, UpperBound: Vec3Zero}
	world.fatAABBs.data[shapeId] = AABB{LowerBound: Vec3Zero, UpperBound: Vec3Zero}
	shape.nameId = b3AddName(&world.names, def.Name)
	shape.generation += 1

	if shape.shapeType == CompoundShape {
		world.compoundShapeCount += 1

		// Own a copy of the compound materials so every shape frees its array the same way.
		materialCount := shape.compound.MaterialCount
		shape.materialCount = materialCount
		shape.materials = make([]SurfaceMaterial, materialCount)
		copy(shape.materials, GetCompoundMaterials(shape.compound)[:materialCount])
	} else if len(def.Materials) > 1 {
		// Per triangle materials need a slice copy.
		shape.materialCount = len(def.Materials)
		shape.materials = make([]SurfaceMaterial, len(def.Materials))
		copy(shape.materials, def.Materials)
	} else {
		// The common case is one material, stored inline with no allocation.
		if len(def.Materials) == 1 {
			shape.material = def.Materials[0]
		} else {
			shape.material = def.BaseMaterial
		}
		shape.materialCount = 1
		shape.materials = nil
	}

	if body.setIndex != b3DisabledSet {
		proxyType := body.bodyType
		forcePairCreation := def.InvokeContactCreation && shape.shapeType != CompoundShape
		b3CreateShapeProxy(world, shape, proxyType, bodyTransform, forcePairCreation)
	}

	// Add to shape doubly linked list
	if body.headShapeId != NullIndex {
		headShape := &world.shapes.data[body.headShapeId]
		headShape.prevShapeId = shapeId
	}

	shape.prevShapeId = NullIndex
	shape.nextShapeId = body.headShapeId
	body.headShapeId = shapeId
	body.shapeCount += 1

	if def.IsSensor {
		shape.sensorIndex = world.sensors.count()
		sensor := world.sensors.emplace()
		sensor.hits.reserve(4)
		sensor.overlaps1.reserve(16)
		sensor.overlaps2.reserve(16)
		sensor.shapeId = shapeId
	} else {
		shape.sensorIndex = NullIndex
	}

	b3ValidateSolverSets(world)

	return shape
}

func b3IsValidMaterial(material *SurfaceMaterial) bool {
	return IsValidFloat(material.Friction) && material.Friction >= 0.0 &&
		IsValidFloat(material.Restitution) && material.Restitution >= 0.0 &&
		IsValidFloat(material.RollingResistance) && material.RollingResistance >= 0.0 &&
		IsValidVec3(material.TangentVelocity)
}

func b3IsValidSphere(sphere *Sphere) bool {
	return IsValidVec3(sphere.Center) && IsValidFloat(sphere.Radius) && sphere.Radius >= 0.0
}

func b3IsValidCapsule(capsule *Capsule) bool {
	return IsValidVec3(capsule.Center1) && IsValidVec3(capsule.Center2) &&
		IsValidFloat(capsule.Radius) && capsule.Radius >= 0.0
}

func b3CreateShape(bodyId BodyId, def *ShapeDef, geometry any, shapeType ShapeType, transform Transform, scale Vec3, haveTransform bool) ShapeId {
	b3Assert(def != nil && def.internalValue == b3SecretCookie, "def.internalValue == b3SecretCookie")
	if !(IsValidFloat(def.Density) && def.Density >= 0.0) {
		b3Log("invalid input: IsValidFloat(def.Density) && def.Density >= 0.0 in b3CreateShape\n")
		b3Assert(false, "IsValidFloat(def.Density) && def.Density >= 0.0")
		return NullShapeId
	}
	if !b3IsValidMaterial(&def.BaseMaterial) {
		b3Log("invalid input: b3IsValidMaterial(&def.BaseMaterial) in b3CreateShape\n")
		b3Assert(false, "b3IsValidMaterial(&def.BaseMaterial)")
		return NullShapeId
	}

	world := b3GetUnlockedWorld(int(bodyId.World0))
	if world == nil {
		return NullShapeId
	}

	if world.shapes.count() == MaxShapes && world.shapeIdPool.freeArray.count() == 0 {
		b3Assert(false, "MaxShapes exceeded")
		return NullShapeId
	}

	body := b3GetBodyFullId(world, bodyId)
	if body.bodyType != StaticBody && (shapeType == CompoundShape || shapeType == HeightShape) {
		// Compound and height shapes must be on static bodies.
		return NullShapeId
	}

	world.locked = true

	bodyTransform := b3GetBodyTransformQuick(world, body)

	shape := b3CreateShapeInternal(world, body, bodyTransform, def, geometry, shapeType, transform, scale, haveTransform)
	if shape == nil {
		world.locked = false
		return NullShapeId
	}

	if def.UpdateBodyMass {
		b3UpdateBodyMassData(world, body)
	} else if (body.flags & b3DirtyMass) == 0 {
		body.flags |= b3DirtyMass
		b3SyncBodyFlags(world, body)
	}

	b3ValidateSolverSets(world)

	id := ShapeId{
		Index1:     int32(shape.id + 1),
		World0:     bodyId.World0,
		Generation: shape.generation,
	}

	world.locked = false

	return id
}

func CreateSphereShape(bodyId BodyId, def *ShapeDef, sphere *Sphere) ShapeId {
	if !(sphere != nil && b3IsValidSphere(sphere)) {
		b3Log("invalid input: sphere != nil && b3IsValidSphere(sphere) in CreateSphereShape\n")
		b3Assert(false, "sphere != nil && b3IsValidSphere(sphere)")
		return NullShapeId
	}

	shapeId := b3CreateShape(bodyId, def, sphere, SphereShape, TransformIdentity, Vec3One, false)
	if shapeId.Index1 != 0 {
		world := b3GetUnlockedWorld(int(bodyId.World0))
		if world != nil && world.recording != nil {
			recArgs := b3RecArgs_CreateSphereShape{body: bodyId, def: *def, sphere: *sphere}
			b3RecWriteRet_CreateSphereShape(world.recording, &recArgs, shapeId)
		}
	}
	return shapeId
}

func CreateCapsuleShape(bodyId BodyId, def *ShapeDef, capsule *Capsule) ShapeId {
	if !(capsule != nil && b3IsValidCapsule(capsule)) {
		b3Log("invalid input: capsule != nil && b3IsValidCapsule(capsule) in CreateCapsuleShape\n")
		b3Assert(false, "capsule != nil && b3IsValidCapsule(capsule)")
		return NullShapeId
	}

	lengthSqr := DistanceSquared(capsule.Center1, capsule.Center2)
	linearSlop := LinearSlop()
	var shapeId ShapeId
	if lengthSqr <= linearSlop*linearSlop {
		sphere := Sphere{
			Center: Lerp(capsule.Center1, capsule.Center2, 0.5),
			Radius: capsule.Radius,
		}
		shapeId = b3CreateShape(bodyId, def, &sphere, SphereShape, TransformIdentity, Vec3One, false)
	} else {
		shapeId = b3CreateShape(bodyId, def, capsule, CapsuleShape, TransformIdentity, Vec3One, false)
	}
	if shapeId.Index1 != 0 {
		world := b3GetUnlockedWorld(int(bodyId.World0))
		if world != nil && world.recording != nil {
			recArgs := b3RecArgs_CreateCapsuleShape{body: bodyId, def: *def, capsule: *capsule}
			b3RecWriteRet_CreateCapsuleShape(world.recording, &recArgs, shapeId)
		}
	}
	return shapeId
}

func CreateHullShape(bodyId BodyId, def *ShapeDef, hull *HullData) ShapeId {
	if hull == nil {
		b3Log("invalid input: hull != nil in CreateHullShape\n")
		b3Assert(false, "hull != nil")
		return NullShapeId
	}
	b3Validate(b3IsValidHull(hull), "b3IsValidHull(hull)")
	if hull.Version != HullVersion {
		b3Log("invalid input: hull.Version == HullVersion in CreateHullShape\n")
		b3Assert(false, "hull.Version == HullVersion")
		return NullShapeId
	}
	if hull.Hash == 0 {
		b3Log("invalid input: hull.Hash != 0 in CreateHullShape\n")
		b3Assert(false, "hull.Hash != 0")
		return NullShapeId
	}

	shapeId := b3CreateShape(bodyId, def, hull, HullShape, TransformIdentity, Vec3One, false)
	if shapeId.Index1 != 0 {
		world := b3GetUnlockedWorld(int(bodyId.World0))
		if world != nil && world.recording != nil {
			geometryId := b3RecInternHull(world.recording, hull)
			createArgs := b3RecArgs_CreateHullShape{body: bodyId, def: *def, geometryId: geometryId}
			b3RecWriteRet_CreateHullShape(world.recording, &createArgs, shapeId)
		}
	}
	return shapeId
}

func CreateTransformedHullShape(bodyId BodyId, def *ShapeDef, hull *HullData, transform Transform, scale Vec3) ShapeId {
	if hull == nil {
		b3Log("invalid input: hull != nil in CreateTransformedHullShape\n")
		b3Assert(false, "hull != nil")
		return NullShapeId
	}
	b3Validate(b3IsValidHull(hull), "b3IsValidHull(hull)")
	if hull.Version != HullVersion {
		b3Log("invalid input: hull.Version == HullVersion in CreateTransformedHullShape\n")
		b3Assert(false, "hull.Version == HullVersion")
		return NullShapeId
	}
	if hull.Hash == 0 {
		b3Log("invalid input: hull.Hash != 0 in CreateTransformedHullShape\n")
		b3Assert(false, "hull.Hash != 0")
		return NullShapeId
	}
	if !IsValidTransform(transform) {
		b3Log("invalid input: IsValidTransform(transform) in CreateTransformedHullShape\n")
		b3Assert(false, "IsValidTransform(transform)")
		return NullShapeId
	}
	if !IsValidVec3(scale) {
		b3Log("invalid input: IsValidVec3(scale) in CreateTransformedHullShape\n")
		b3Assert(false, "IsValidVec3(scale)")
		return NullShapeId
	}

	shapeId := b3CreateShape(bodyId, def, hull, HullShape, transform, scale, true)
	if shapeId.Index1 != 0 {
		world := b3GetUnlockedWorld(int(bodyId.World0))
		if world != nil && world.recording != nil {
			// The transform and scale are baked into fresh hull data at create time. Record the baked hull
			// as a plain hull shape so replay rebuilds identical geometry with no rebake, and the keyframe
			// registry, which interns the live baked hull, stays seeded.
			shape := &world.shapes.data[shapeId.Index1-1]
			geometryId := b3RecInternHull(world.recording, shape.hull)
			createArgs := b3RecArgs_CreateHullShape{body: bodyId, def: *def, geometryId: geometryId}
			b3RecWriteRet_CreateHullShape(world.recording, &createArgs, shapeId)
		}
	}
	return shapeId
}

func CreateMeshShape(bodyId BodyId, def *ShapeDef, mesh *MeshData, scale Vec3) ShapeId {
	if mesh == nil {
		b3Log("invalid input: mesh != nil in CreateMeshShape\n")
		b3Assert(false, "mesh != nil")
		return NullShapeId
	}
	b3Validate(b3IsValidMesh(mesh), "b3IsValidMesh(mesh)")
	if mesh.Version != MeshVersion {
		b3Log("invalid input: mesh.Version == MeshVersion in CreateMeshShape\n")
		b3Assert(false, "mesh.Version == MeshVersion")
		return NullShapeId
	}
	if mesh.Hash == 0 {
		b3Log("invalid input: mesh.Hash != 0 in CreateMeshShape\n")
		b3Assert(false, "mesh.Hash != 0")
		return NullShapeId
	}
	if !IsValidVec3(scale) {
		b3Log("invalid input: IsValidVec3(scale) in CreateMeshShape\n")
		b3Assert(false, "IsValidVec3(scale)")
		return NullShapeId
	}

	shapeId := b3CreateShape(bodyId, def, mesh, MeshShape, TransformIdentity, scale, true)
	if shapeId.Index1 != 0 {
		world := b3GetUnlockedWorld(int(bodyId.World0))
		if world != nil && world.recording != nil {
			geometryId := b3RecInternMesh(world.recording, mesh)
			createArgs := b3RecArgs_CreateMeshShape{body: bodyId, def: *def, geometryId: geometryId, scale: scale}
			b3RecWriteRet_CreateMeshShape(world.recording, &createArgs, shapeId)
		}
	}
	return shapeId
}

func CreateHeightFieldShape(bodyId BodyId, def *ShapeDef, heightField *HeightFieldData) ShapeId {
	if heightField == nil {
		b3Log("invalid input: heightField != nil in CreateHeightFieldShape\n")
		b3Assert(false, "heightField != nil")
		return NullShapeId
	}
	if heightField.Version != HeightFieldVersion {
		b3Log("invalid input: heightField.Version == HeightFieldVersion in CreateHeightFieldShape\n")
		b3Assert(false, "heightField.Version == HeightFieldVersion")
		return NullShapeId
	}
	if heightField.Hash == 0 {
		b3Log("invalid input: heightField.Hash != 0 in CreateHeightFieldShape\n")
		b3Assert(false, "heightField.Hash != 0")
		return NullShapeId
	}

	shapeId := b3CreateShape(bodyId, def, heightField, HeightShape, TransformIdentity, Vec3One, false)
	if shapeId.Index1 != 0 {
		world := b3GetUnlockedWorld(int(bodyId.World0))
		if world != nil && world.recording != nil {
			geometryId := b3RecInternHeightField(world.recording, heightField)
			createArgs := b3RecArgs_CreateHeightFieldShape{body: bodyId, def: *def, geometryId: geometryId}
			b3RecWriteRet_CreateHeightFieldShape(world.recording, &createArgs, shapeId)
		}
	}
	return shapeId
}

func CreateBakedCompoundShape(bodyId BodyId, def *ShapeDef, compound *CompoundData) ShapeId {
	if compound == nil {
		b3Log("invalid input: compound != nil in CreateBakedCompoundShape\n")
		b3Assert(false, "compound != nil")
		return NullShapeId
	}
	if compound.Version != CompoundVersion {
		b3Log("invalid input: compound.Version == CompoundVersion in CreateBakedCompoundShape\n")
		b3Assert(false, "compound.Version == CompoundVersion")
		return NullShapeId
	}

	shapeId := b3CreateShape(bodyId, def, compound, CompoundShape, TransformIdentity, Vec3One, false)
	if shapeId.Index1 != 0 {
		world := b3GetUnlockedWorld(int(bodyId.World0))
		if world != nil && world.recording != nil {
			geometryId := b3RecInternCompound(world.recording, compound)
			createArgs := b3RecArgs_CreateCompoundShape{body: bodyId, def: *def, geometryId: geometryId}
			b3RecWriteRet_CreateCompoundShape(world.recording, &createArgs, shapeId)
		}
	}
	return shapeId
}

// Destroy a shape on a body. This doesn't need to be called when destroying a body.
func b3DestroyShapeInternal(world *b3World, shape *b3Shape, body *b3Body, wakeBodies bool) {
	shapeId := shape.id

	if shape.shapeType == CompoundShape {
		b3Assert(world.compoundShapeCount > 0, "world.compoundShapeCount > 0")
		world.compoundShapeCount -= 1
	}

	// Remove the shape from the body's doubly linked list.
	if shape.prevShapeId != NullIndex {
		prevShape := &world.shapes.data[shape.prevShapeId]
		prevShape.nextShapeId = shape.nextShapeId
	}

	if shape.nextShapeId != NullIndex {
		nextShape := &world.shapes.data[shape.nextShapeId]
		nextShape.prevShapeId = shape.prevShapeId
	}

	if shapeId == body.headShapeId {
		body.headShapeId = shape.nextShapeId
	}

	body.shapeCount -= 1

	// Remove from broad-phase.
	b3DestroyShapeProxy(shape, &world.broadPhase)

	// Destroy any contacts associated with the shape.
	contactKey := body.headContactKey
	for contactKey != NullIndex {
		contactId := contactKey >> 1
		edgeIndex := contactKey & 1

		contact := &world.contacts.data[contactId]
		contactKey = contact.edges[edgeIndex].nextKey

		if contact.shapeIdA == shapeId || contact.shapeIdB == shapeId {
			b3DestroyContact(world, contact, wakeBodies)
		}
	}

	if shape.sensorIndex != NullIndex {
		sensor := &world.sensors.data[shape.sensorIndex]
		for i := 0; i < sensor.overlaps2.count(); i++ {
			ref := &sensor.overlaps2.data[i]
			event := SensorEndTouchEvent{
				SensorShapeId: ShapeId{
					Index1:     int32(shapeId + 1),
					World0:     world.worldId,
					Generation: shape.generation,
				},
				VisitorShapeId: ShapeId{
					Index1:     int32(ref.shapeId + 1),
					World0:     world.worldId,
					Generation: ref.generation,
				},
			}

			world.sensorEndEvents[world.endEventArrayIndex].push(event)
		}

		// Destroy sensor
		sensor.hits.destroy()
		sensor.overlaps1.destroy()
		sensor.overlaps2.destroy()

		movedIndex := world.sensors.removeSwap(shape.sensorIndex)
		if movedIndex != NullIndex {
			// Fixup moved sensor
			movedSensor := &world.sensors.data[shape.sensorIndex]
			otherSensorShape := &world.shapes.data[movedSensor.shapeId]
			otherSensorShape.sensorIndex = shape.sensorIndex
		}
	}

	// Destroy every shape owned allocation
	b3DestroyShapeAllocations(world, shape)

	// Return shape to free list.
	b3FreeId(&world.shapeIdPool, shapeId)
	shape.id = NullIndex

	b3ValidateSolverSets(world)
}

func DestroyShape(shapeId ShapeId, updateBodyMass bool) {
	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_DestroyShape{shape: shapeId, updateBodyMass: updateBodyMass}
		b3RecWrite_DestroyShape(world.recording, &recArgs)
	}

	world.locked = true

	shape := b3GetShape(world, shapeId)

	// need to wake bodies because this might be a static body
	wakeBodies := true

	body := &world.bodies.data[shape.bodyId]
	b3DestroyShapeInternal(world, shape, body, wakeBodies)

	if updateBodyMass {
		b3UpdateBodyMassData(world, body)
	}

	world.locked = false
}

func b3ComputeShapeAABB(shape *b3Shape, transform Transform) AABB {
	switch shape.shapeType {
	case CapsuleShape:
		return ComputeCapsuleAABB(&shape.capsule, transform)

	case CompoundShape:
		return ComputeCompoundAABB(shape.compound, transform)

	case HeightShape:
		return ComputeHeightFieldAABB(shape.heightField, transform)

	case HullShape:
		return ComputeHullAABB(shape.hull, transform)

	case MeshShape:
		return ComputeMeshAABB(shape.mesh.Data, transform, shape.mesh.Scale)

	case SphereShape:
		return ComputeSphereAABB(&shape.sphere, transform)

	default:
		b3Assert(false, "invalid shapeType")
		return AABB{LowerBound: transform.P, UpperBound: transform.P}
	}
}

func b3ComputeFatShapeAABB(shape *b3Shape, transform WorldTransform, extra float32) AABB {
	r := Vec3{X: extra, Y: extra, Z: extra}
	aabb := b3ComputeShapeAABB(shape, transform)
	aabb.LowerBound = Sub(aabb.LowerBound, r)
	aabb.UpperBound = Add(aabb.UpperBound, r)
	return aabb
}

func b3ComputeSweptShapeAABB(shape *b3Shape, sweep *Sweep, time float32) AABB {
	b3Assert(0.0 <= time && time <= 1.0, "0.0 <= time && time <= 1.0")
	xf1 := Transform{
		P: Sub(sweep.C1, RotateVector(sweep.Q1, sweep.LocalCenter)),
		Q: sweep.Q1,
	}
	xf2 := GetSweepTransform(sweep, time)

	switch shape.shapeType {
	case CapsuleShape:
		return b3ComputeSweptCapsuleAABB(&shape.capsule, xf1, xf2)

	case HullShape:
		return b3ComputeSweptHullAABB(shape.hull, xf1, xf2)

	case SphereShape:
		return b3ComputeSweptSphereAABB(&shape.sphere, xf1, xf2)

	default:
		b3Assert(false, "invalid swept shapeType")
		return AABB{LowerBound: xf1.P, UpperBound: xf1.P}
	}
}

func b3GetShapeCentroid(shape *b3Shape) Vec3 {
	switch shape.shapeType {
	case CapsuleShape:
		return Lerp(shape.capsule.Center1, shape.capsule.Center2, 0.5)
	case CompoundShape:
		aabb := ComputeCompoundAABB(shape.compound, TransformIdentity)
		return AABBCenter(aabb)
	case SphereShape:
		return shape.sphere.Center
	case HullShape:
		return shape.hull.Center
	case MeshShape:
		aabb := ComputeMeshAABB(shape.mesh.Data, TransformIdentity, shape.mesh.Scale)
		return AABBCenter(aabb)
	case HeightShape:
		aabb := ComputeHeightFieldAABB(shape.heightField, TransformIdentity)
		return AABBCenter(aabb)
	default:
		return Vec3Zero
	}
}

func b3GetShapeArea(shape *b3Shape) float32 {
	switch shape.shapeType {
	case CapsuleShape:
		return 2.0*Length(Sub(shape.capsule.Center1, shape.capsule.Center2)) + float32(2.0*PI*shape.capsule.Radius)

	case HullShape:
		return shape.hull.SurfaceArea

	case SphereShape:
		return 2.0 * PI * shape.sphere.Radius

	default:
		return 0.0
	}
}

// b3GetShapeProjectedArea projects the shape surface area onto a plane.
func b3GetShapeProjectedArea(shape *b3Shape, planeNormal Vec3) float32 {
	switch shape.shapeType {
	case CapsuleShape:
		radius := shape.capsule.Radius
		axis := Sub(shape.capsule.Center2, shape.capsule.Center1)
		projectedLength := Length(Cross(axis, planeNormal))
		cylinderArea := float32(2.0 * radius * projectedLength)
		sphereArea := float32(PI * radius * radius)
		return sphereArea + cylinderArea

	case HullShape:
		return b3ComputeHullProjectedArea(shape.hull, planeNormal)

	case SphereShape:
		return PI * shape.sphere.Radius * shape.sphere.Radius

	default:
		return 0.0
	}
}

func b3ComputeShapeMass(shape *b3Shape) MassData {
	switch shape.shapeType {
	case CapsuleShape:
		return ComputeCapsuleMass(&shape.capsule, shape.density)

	case HullShape:
		return ComputeHullMass(shape.hull, shape.density)

	case SphereShape:
		return ComputeSphereMass(&shape.sphere, shape.density)

	default:
		return MassData{}
	}
}

func b3ComputeShapeExtent(shape *b3Shape, localCenter Vec3) b3ShapeExtent {
	var extent b3ShapeExtent

	switch shape.shapeType {
	case CapsuleShape:
		radius := shape.capsule.Radius
		extent.MinExtent = radius
		c1 := Sub(shape.capsule.Center1, localCenter)
		c2 := Sub(shape.capsule.Center2, localCenter)
		r := Vec3{X: radius, Y: radius, Z: radius}
		extent.MaxExtent = Add(Max(Abs(c1), Abs(c2)), r)

	case CompoundShape:
		// Shouldn't be needed but here for completeness
		aabb := ComputeCompoundAABB(shape.compound, TransformIdentity)
		r1 := Length(Sub(aabb.LowerBound, localCenter))
		r2 := Length(Sub(aabb.UpperBound, localCenter))
		extent.MinExtent = MinFloat(r1, r2)
		p := b3FarthestPointOnAABB(aabb, localCenter)
		extent.MaxExtent = Abs(Sub(p, localCenter))

	case SphereShape:
		radius := shape.sphere.Radius
		extent.MinExtent = radius
		h := Abs(Sub(shape.sphere.Center, localCenter))
		r := Vec3{X: radius, Y: radius, Z: radius}
		extent.MaxExtent = Add(h, r)

	case HullShape:
		extent = b3ComputeHullExtent(shape.hull, localCenter)

	case MeshShape:
		// Needed for kinematic mesh sleeping
		aabb := ComputeMeshAABB(shape.mesh.Data, TransformIdentity, shape.mesh.Scale)
		r1 := Length(Sub(aabb.LowerBound, localCenter))
		r2 := Length(Sub(aabb.UpperBound, localCenter))
		extent.MinExtent = MinFloat(r1, r2)
		p := b3FarthestPointOnAABB(aabb, localCenter)
		extent.MaxExtent = Abs(Sub(p, localCenter))

	default:
	}

	return extent
}

func b3ComputeShapeMinExtent(shape *b3Shape, localCenter Vec3) float32 {
	switch shape.shapeType {
	case CapsuleShape:
		return shape.capsule.Radius

	case SphereShape:
		return shape.sphere.Radius

	case HullShape:
		return shape.hull.InnerRadius

	default:
		return b3ComputeShapeExtent(shape, localCenter).MinExtent
	}
}

func b3RayCastShape(shape *b3Shape, transform Transform, input *RayCastInput) CastOutput {
	return b3RayCastShapeScratch(shape, transform, input, nil)
}

func b3RayCastShapeScratch(shape *b3Shape, transform Transform, input *RayCastInput, scratch *b3CompoundRayScratch) CastOutput {
	localInput := *input
	localInput.Origin = InvTransformPoint(transform, input.Origin)
	localInput.Translation = InvRotateVector(transform.Q, input.Translation)

	var output CastOutput
	switch shape.shapeType {
	case CapsuleShape:
		output = RayCastCapsule(&shape.capsule, &localInput)
	case CompoundShape:
		if scratch != nil {
			output = scratch.cast(shape.compound, &localInput)
		} else {
			output = RayCastCompound(shape.compound, &localInput)
		}
	case SphereShape:
		output = RayCastSphere(&shape.sphere, &localInput)
	case HullShape:
		output = RayCastHull(shape.hull, &localInput)
	case MeshShape:
		output = RayCastMesh(&shape.mesh, &localInput)
	case HeightShape:
		output = RayCastHeightField(shape.heightField, &localInput)
	default:
		return output
	}

	output.Point = TransformPoint(transform, output.Point)
	output.Normal = RotateVector(transform.Q, output.Normal)
	return output
}

func b3ShapeCastShape(shape *b3Shape, transform Transform, input *ShapeCastInput) CastOutput {
	localInput := *input
	var localPoints [MaxShapeCastPoints]Vec3

	count := MinInt(len(input.Proxy.Points), MaxShapeCastPoints)
	for i := 0; i < count; i++ {
		localPoints[i] = InvTransformPoint(transform, input.Proxy.Points[i])
	}

	localInput.Proxy.Points = localPoints[:count]
	localInput.Translation = InvRotateVector(transform.Q, input.Translation)

	var output CastOutput
	switch shape.shapeType {
	case CapsuleShape:
		output = ShapeCastCapsule(&shape.capsule, &localInput)

	case CompoundShape:
		output = ShapeCastCompound(shape.compound, &localInput)

	case HeightShape:
		output = ShapeCastHeightField(shape.heightField, &localInput)

	case HullShape:
		output = ShapeCastHull(shape.hull, &localInput)

	case MeshShape:
		output = ShapeCastMesh(&shape.mesh, &localInput)

	case SphereShape:
		output = ShapeCastSphere(&shape.sphere, &localInput)

	default:
		return output
	}

	output.Point = TransformPoint(transform, output.Point)
	output.Normal = RotateVector(transform.Q, output.Normal)
	return output
}

func b3OverlapShape(shape *b3Shape, transform Transform, proxy *ShapeProxy) bool {
	switch shape.shapeType {
	case CapsuleShape:
		return OverlapCapsule(&shape.capsule, transform, proxy)

	case CompoundShape:
		return OverlapCompound(shape.compound, transform, proxy)

	case HeightShape:
		return OverlapHeightField(shape.heightField, transform, proxy)

	case HullShape:
		return OverlapHull(shape.hull, transform, proxy)

	case MeshShape:
		return OverlapMesh(&shape.mesh, transform, proxy)

	case SphereShape:
		return OverlapSphere(&shape.sphere, transform, proxy)

	default:
		b3Assert(false, "invalid shapeType")
		return false
	}
}

func b3CollideMover(planes []PlaneResult, shape *b3Shape, transform Transform, mover *Capsule) int {
	planeCapacity := len(planes)
	if planeCapacity == 0 {
		return 0
	}

	localMover := Capsule{
		Center1: InvTransformPoint(transform, mover.Center1),
		Center2: InvTransformPoint(transform, mover.Center2),
		Radius:  mover.Radius,
	}

	planeCount := 0
	switch shape.shapeType {
	case CapsuleShape:
		planeCount = b3CollideMoverAndCapsule(&planes[0], &shape.capsule, &localMover)

	case CompoundShape:
		planeCount = b3CollideMoverAndCompound(planes, planeCapacity, shape.compound, &localMover)

	case SphereShape:
		planeCount = b3CollideMoverAndSphere(&planes[0], &shape.sphere, &localMover)

	case HullShape:
		planeCount = b3CollideMoverAndHull(&planes[0], shape.hull, &localMover)

	case MeshShape:
		planeCount = b3CollideMoverAndMesh(planes, &shape.mesh, &localMover)

	case HeightShape:
		planeCount = b3CollideMoverAndHeightField(planes, shape.heightField, &localMover)

	default:
		b3Assert(false, "invalid shapeType")
	}

	for i := 0; i < planeCount; i++ {
		planes[i].Plane.Normal = RotateVector(transform.Q, planes[i].Plane.Normal)
		planes[i].Point = TransformPoint(transform, planes[i].Point)
		planes[i].MaterialIndex = ClampInt(planes[i].MaterialIndex, 0, shape.materialCount-1)
	}

	return planeCount
}

func b3CreateShapeProxy(world *b3World, shape *b3Shape, bodyType BodyType, transform WorldTransform, forcePairCreation bool) {
	b3Assert(shape.proxyKey == NullIndex, "shape.proxyKey == NullIndex")

	fatAABB := &world.fatAABBs.data[shape.id]
	b3UpdateShapeAABBs(shape, fatAABB, transform, bodyType)

	// Create proxies in the broad-phase.
	shape.proxyKey = b3BroadPhaseCreateProxy(&world.broadPhase, bodyType, *fatAABB, shape.filter.CategoryBits, shape.id, forcePairCreation)
	b3Assert(b3ProxyType(shape.proxyKey) < BodyTypeCount, "valid proxy type")
}

func b3DestroyShapeProxy(shape *b3Shape, bp *b3BroadPhase) {
	if shape.proxyKey != NullIndex {
		b3BroadPhaseDestroyProxy(bp, shape.proxyKey)
		shape.proxyKey = NullIndex
	}
}

func b3DestroyShapeAllocationForShapeChange(world *b3World, shape *b3Shape) {
	switch shape.shapeType {
	case HullShape:
		b3RemoveHullFromDatabase(world, shape.hull)
		shape.hull = nil
	default:
	}

	if shape.userShape != nil {
		if world.destroyDebugShape != nil {
			world.destroyDebugShape(shape.userShape, world.userDebugShapeContext)
		}
		shape.userShape = nil
	}
}

func b3DestroyShapeAllocations(world *b3World, shape *b3Shape) {
	b3DestroyShapeAllocationForShapeChange(world, shape)

	if shape.materials != nil {
		b3Assert(shape.materialCount > 0, "shape.materialCount > 0")
		shape.materials = nil
		shape.materialCount = 0
	}

	// Name is stored in world name cache. Sensor data is destroyed elsewhere.
}

func b3MakeShapeProxy(shape *b3Shape) ShapeProxy {
	switch shape.shapeType {
	case CapsuleShape:
		return ShapeProxy{
			Points: []Vec3{shape.capsule.Center1, shape.capsule.Center2},
			Radius: shape.capsule.Radius,
		}

	case SphereShape:
		return ShapeProxy{
			Points: []Vec3{shape.sphere.Center},
			Radius: shape.sphere.Radius,
		}

	case HullShape:
		hull := shape.hull
		points := GetHullPoints(hull)
		return ShapeProxy{
			Points: points[:hull.VertexCount],
			Radius: 0.0,
		}

	default:
		b3Assert(false, "invalid shapeType for proxy")
		return ShapeProxy{}
	}
}

func b3MakeLocalProxy(proxy *ShapeProxy, transform Transform, buffer []Vec3) ShapeProxy {
	invTransform := InvertTransform(transform)
	r := MakeMatrixFromQuat(invTransform.Q)

	count := MinInt(len(proxy.Points), MaxShapeCastPoints)
	for i := 0; i < count; i++ {
		buffer[i] = Add(MulMV(r, proxy.Points[i]), invTransform.P)
	}

	return ShapeProxy{
		Points: buffer[:count],
		Radius: proxy.Radius,
	}
}

func b3ComputeProxyAABB(proxy *ShapeProxy) AABB {
	points := proxy.Points
	aabb := AABB{
		LowerBound: points[0],
		UpperBound: points[0],
	}

	for i := 1; i < len(points); i++ {
		aabb.LowerBound = Min(aabb.LowerBound, points[i])
		aabb.UpperBound = Max(aabb.UpperBound, points[i])
	}

	r := Vec3{X: proxy.Radius, Y: proxy.Radius, Z: proxy.Radius}
	aabb.LowerBound = Sub(aabb.LowerBound, r)
	aabb.UpperBound = Add(aabb.UpperBound, r)
	return aabb
}

func ShapeGetBody(shapeId ShapeId) BodyId {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return b3MakeBodyId(world, shape.bodyId)
}

func ShapeGetWorld(shapeId ShapeId) WorldId {
	world := b3GetWorld(int(shapeId.World0))
	return WorldId{
		Index1:     shapeId.World0 + 1,
		Generation: world.generation,
	}
}

func ShapeSetUserData(shapeId ShapeId, userData any) {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	shape.userData = userData
}

func ShapeGetUserData(shapeId ShapeId) any {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return shape.userData
}

func ShapeSetName(shapeId ShapeId, name string) {
	world := b3GetWorld(int(shapeId.World0))

	if world.recording != nil {
		recArgs := b3RecArgs_ShapeSetName{shape: shapeId, name: name}
		b3RecWrite_ShapeSetName(world.recording, &recArgs)
	}

	shape := b3GetShape(world, shapeId)
	shape.nameId = b3AddName(&world.names, name)
}

func ShapeGetName(shapeId ShapeId) string {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return b3FindNameWithDefault(&world.names, shape.nameId, "")
}

func ShapeIsSensor(shapeId ShapeId) bool {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return shape.sensorIndex != NullIndex
}

func ShapeRayCast(shapeId ShapeId, origin Pos, translation Vec3) WorldCastOutput {
	if !IsValidPosition(origin) {
		b3Log("invalid input: IsValidPosition(origin) in ShapeRayCast\n")
		b3Assert(false, "IsValidPosition(origin)")
		return WorldCastOutput{}
	}
	if !IsValidVec3(translation) {
		b3Log("invalid input: IsValidVec3(translation) in ShapeRayCast\n")
		b3Assert(false, "IsValidVec3(translation)")
		return WorldCastOutput{}
	}

	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)

	// Re-center on the origin so the cast runs in float precision far from the world origin
	transform := ToRelativeTransform(b3GetBodyTransform(world, shape.bodyId), origin)

	// The ray starts at the origin, so its origin in the re-centered frame is zero
	input := RayCastInput{
		Origin:      Vec3Zero,
		Translation: translation,
		MaxFraction: 1.0,
	}

	// Lift the re-centered float result back to a world position
	local := b3RayCastShape(shape, transform, &input)
	return WorldCastOutput{
		Normal:        local.Normal,
		Point:         OffsetPos(origin, local.Point),
		Fraction:      local.Fraction,
		Iterations:    local.Iterations,
		TriangleIndex: local.TriangleIndex,
		ChildIndex:    local.ChildIndex,
		MaterialIndex: local.MaterialIndex,
		Hit:           local.Hit,
	}
}

func ShapeSetDensity(shapeId ShapeId, density float32, updateBodyMass bool) {
	if !(IsValidFloat(density) && density >= 0.0) {
		b3Log("invalid input: IsValidFloat(density) && density >= 0.0 in ShapeSetDensity\n")
		b3Assert(false, "IsValidFloat(density) && density >= 0.0")
		return
	}

	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_ShapeSetDensity{shape: shapeId, density: density, updateBodyMass: updateBodyMass}
		b3RecWrite_ShapeSetDensity(world.recording, &recArgs)
	}

	shape := b3GetShape(world, shapeId)
	if density == shape.density {
		// early return to avoid expensive function
		return
	}

	shape.density = density

	if updateBodyMass {
		body := &world.bodies.data[shape.bodyId]
		b3UpdateBodyMassData(world, body)
	}
}

func ShapeGetDensity(shapeId ShapeId) float32 {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return shape.density
}

func b3InvalidateContactRecycling(world *b3World, shape *b3Shape) {
	body := &world.bodies.data[shape.bodyId]
	edgeKey := body.headContactKey
	for edgeKey != NullIndex {
		contactId := edgeKey >> 1
		edgeIndex := edgeKey & 1

		contact := &world.contacts.data[contactId]
		if contact.shapeIdA == shape.id || contact.shapeIdB == shape.id {
			contact.flags &^= b3RelativeTransformValid
		}

		edgeKey = contact.edges[edgeIndex].nextKey
	}
}

func ShapeSetFriction(shapeId ShapeId, friction float32) {
	if !(IsValidFloat(friction) && friction >= 0.0) {
		b3Log("invalid input: IsValidFloat(friction) && friction >= 0.0 in ShapeSetFriction\n")
		b3Assert(false, "IsValidFloat(friction) && friction >= 0.0")
		return
	}
	world := b3GetWorld(int(shapeId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_ShapeSetFriction{shape: shapeId, friction: friction}
		b3RecWrite_ShapeSetFriction(world.recording, &recArgs)
	}
	shape := b3GetShape(world, shapeId)
	b3Assert(shape.shapeType != CompoundShape, "shape.shapeType != CompoundShape")
	b3GetShapeMaterialPtr(shape, 0).Friction = friction
	b3InvalidateContactRecycling(world, shape)
}

func ShapeGetFriction(shapeId ShapeId) float32 {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return b3GetShapeMaterialPtr(shape, 0).Friction
}

func ShapeSetRestitution(shapeId ShapeId, restitution float32) {
	if !(IsValidFloat(restitution) && restitution >= 0.0) {
		b3Log("invalid input: IsValidFloat(restitution) && restitution >= 0.0 in ShapeSetRestitution\n")
		b3Assert(false, "IsValidFloat(restitution) && restitution >= 0.0")
		return
	}
	world := b3GetWorld(int(shapeId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_ShapeSetRestitution{shape: shapeId, restitution: restitution}
		b3RecWrite_ShapeSetRestitution(world.recording, &recArgs)
	}
	shape := b3GetShape(world, shapeId)
	b3Assert(shape.shapeType != CompoundShape, "shape.shapeType != CompoundShape")
	b3GetShapeMaterialPtr(shape, 0).Restitution = restitution
	b3InvalidateContactRecycling(world, shape)
}

func ShapeGetRestitution(shapeId ShapeId) float32 {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return b3GetShapeMaterialPtr(shape, 0).Restitution
}

func ShapeSetSurfaceMaterial(shapeId ShapeId, surfaceMaterial SurfaceMaterial) {
	if !b3IsValidMaterial(&surfaceMaterial) {
		b3Log("invalid input: b3IsValidMaterial(&surfaceMaterial) in ShapeSetSurfaceMaterial\n")
		b3Assert(false, "b3IsValidMaterial(&surfaceMaterial)")
		return
	}

	world := b3GetWorld(int(shapeId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_ShapeSetSurfaceMaterial{shape: shapeId, material: surfaceMaterial}
		b3RecWrite_ShapeSetSurfaceMaterial(world.recording, &recArgs)
	}
	shape := b3GetShape(world, shapeId)
	b3Assert(shape.shapeType != CompoundShape, "shape.shapeType != CompoundShape")
	*b3GetShapeMaterialPtr(shape, 0) = surfaceMaterial
	b3InvalidateContactRecycling(world, shape)
}

func ShapeGetSurfaceMaterial(shapeId ShapeId) SurfaceMaterial {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return *b3GetShapeMaterialPtr(shape, 0)
}

func ShapeGetMeshMaterialCount(shapeId ShapeId) int {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return shape.materialCount
}

func ShapeSetMeshMaterial(shapeId ShapeId, surfaceMaterial SurfaceMaterial, index int) {
	if !b3IsValidMaterial(&surfaceMaterial) {
		b3Log("invalid input: b3IsValidMaterial(&surfaceMaterial) in ShapeSetMeshMaterial\n")
		b3Assert(false, "b3IsValidMaterial(&surfaceMaterial)")
		return
	}

	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)

	b3Assert(0 <= index && index < shape.materialCount, "0 <= index && index < shape.materialCount")
	b3Assert(shape.shapeType != CompoundShape, "shape.shapeType != CompoundShape")

	if world.recording != nil {
		recArgs := b3RecArgs_ShapeSetMeshMaterial{shape: shapeId, material: surfaceMaterial, index: int32(index)}
		b3RecWrite_ShapeSetMeshMaterial(world.recording, &recArgs)
	}
	*b3GetShapeMaterialPtr(shape, index) = surfaceMaterial
	b3InvalidateContactRecycling(world, shape)
}

func ShapeGetMeshSurfaceMaterial(shapeId ShapeId, index int) SurfaceMaterial {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	b3Assert(0 <= index && index < shape.materialCount, "0 <= index && index < shape.materialCount")
	return *b3GetShapeMaterialPtr(shape, index)
}

func ShapeGetFilter(shapeId ShapeId) Filter {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return shape.filter
}

func b3ResetProxy(world *b3World, shape *b3Shape, wakeBodies bool, destroyProxy bool) {
	body := &world.bodies.data[shape.bodyId]

	shapeId := shape.id

	// destroy all contacts associated with this shape
	contactKey := body.headContactKey
	for contactKey != NullIndex {
		contactId := contactKey >> 1
		edgeIndex := contactKey & 1

		contact := &world.contacts.data[contactId]
		contactKey = contact.edges[edgeIndex].nextKey

		if contact.shapeIdA == shapeId || contact.shapeIdB == shapeId {
			b3DestroyContact(world, contact, wakeBodies)
		}
	}

	transform := b3GetBodyTransformQuick(world, body)
	if shape.proxyKey != NullIndex {
		proxyType := b3ProxyType(shape.proxyKey)
		fatAABB := &world.fatAABBs.data[shapeId]
		b3UpdateShapeAABBs(shape, fatAABB, transform, proxyType)

		if destroyProxy {
			b3BroadPhaseDestroyProxy(&world.broadPhase, shape.proxyKey)

			forcePairCreation := true
			shape.proxyKey = b3BroadPhaseCreateProxy(&world.broadPhase, proxyType, *fatAABB, shape.filter.CategoryBits, shapeId, forcePairCreation)
		} else {
			b3BroadPhaseMoveProxy(&world.broadPhase, shape.proxyKey, *fatAABB)
		}
	} else {
		proxyType := body.bodyType
		b3UpdateShapeAABBs(shape, &world.fatAABBs.data[shapeId], transform, proxyType)
	}

	b3ValidateSolverSets(world)
}

func ShapeSetFilter(shapeId ShapeId, filter Filter, invokeContacts bool) {
	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_ShapeSetFilter{shape: shapeId, filter: filter, invokeContacts: invokeContacts}
		b3RecWrite_ShapeSetFilter(world.recording, &recArgs)
	}

	shape := b3GetShape(world, shapeId)
	if filter.MaskBits == shape.filter.MaskBits && filter.CategoryBits == shape.filter.CategoryBits && filter.GroupIndex == shape.filter.GroupIndex {
		return
	}

	shape.filter = filter

	if invokeContacts {
		world.locked = true
		wakeBodies := true

		// Matches upstream shape.c: always destroys & recreates proxy so tree category bits stay consistent.
		destroyProxy := filter.CategoryBits == shape.filter.CategoryBits

		// need to wake bodies because a filter change may destroy contacts
		b3ResetProxy(world, shape, wakeBodies, destroyProxy)
		world.locked = false
	}

	// note: this does not immediately update sensor overlaps. Instead sensor
	// overlaps are updated the next time step
}

func ShapeEnableSensorEvents(shapeId ShapeId, flag bool) {
	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_ShapeEnableSensorEvents{shape: shapeId, flag: flag}
		b3RecWrite_ShapeEnableSensorEvents(world.recording, &recArgs)
	}

	shape := b3GetShape(world, shapeId)
	if flag {
		shape.flags |= b3EnableSensorEvents
	} else {
		shape.flags &^= b3EnableSensorEvents
	}
}

func ShapeAreSensorEventsEnabled(shapeId ShapeId) bool {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return (shape.flags & b3EnableSensorEvents) != 0
}

func ShapeEnableContactEvents(shapeId ShapeId, flag bool) {
	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_ShapeEnableContactEvents{shape: shapeId, flag: flag}
		b3RecWrite_ShapeEnableContactEvents(world.recording, &recArgs)
	}

	shape := b3GetShape(world, shapeId)
	if flag {
		shape.flags |= b3EnableContactEvents
	} else {
		shape.flags &^= b3EnableContactEvents
	}
}

func ShapeAreContactEventsEnabled(shapeId ShapeId) bool {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return (shape.flags & b3EnableContactEvents) != 0
}

func ShapeEnablePreSolveEvents(shapeId ShapeId, flag bool) {
	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_ShapeEnablePreSolveEvents{shape: shapeId, flag: flag}
		b3RecWrite_ShapeEnablePreSolveEvents(world.recording, &recArgs)
	}

	shape := b3GetShape(world, shapeId)
	if flag {
		shape.flags |= b3EnablePreSolveEvents
	} else {
		shape.flags &^= b3EnablePreSolveEvents
	}
}

func ShapeArePreSolveEventsEnabled(shapeId ShapeId) bool {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return (shape.flags & b3EnablePreSolveEvents) != 0
}

func ShapeEnableHitEvents(shapeId ShapeId, flag bool) {
	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_ShapeEnableHitEvents{shape: shapeId, flag: flag}
		b3RecWrite_ShapeEnableHitEvents(world.recording, &recArgs)
	}

	shape := b3GetShape(world, shapeId)
	if flag {
		shape.flags |= b3EnableHitEvents
	} else {
		shape.flags &^= b3EnableHitEvents
	}
	b3InvalidateContactRecycling(world, shape)
}

func ShapeAreHitEventsEnabled(shapeId ShapeId) bool {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return (shape.flags & b3EnableHitEvents) != 0
}

func ShapeGetType(shapeId ShapeId) ShapeType {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	return shape.shapeType
}

func ShapeGetSphere(shapeId ShapeId) Sphere {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	b3Assert(shape.shapeType == SphereShape, "shape.shapeType == SphereShape")
	return shape.sphere
}

func ShapeGetCapsule(shapeId ShapeId) Capsule {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	b3Assert(shape.shapeType == CapsuleShape, "shape.shapeType == CapsuleShape")
	return shape.capsule
}

func ShapeGetHull(shapeId ShapeId) *HullData {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	b3Assert(shape.shapeType == HullShape, "shape.shapeType == HullShape")
	return shape.hull
}

func ShapeGetMesh(shapeId ShapeId) Mesh {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	b3Assert(shape.shapeType == MeshShape, "shape.shapeType == MeshShape")
	return shape.mesh
}

func ShapeGetHeightField(shapeId ShapeId) *HeightFieldData {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	b3Assert(shape.shapeType == HeightShape, "shape.shapeType == HeightShape")
	return shape.heightField
}

func ShapeGetCompound(shapeId ShapeId) *CompoundData {
	world := b3GetWorld(int(shapeId.World0))
	shape := b3GetShape(world, shapeId)
	b3Assert(shape.shapeType == CompoundShape, "shape.shapeType == CompoundShape")
	return shape.compound
}

func ShapeSetSphere(shapeId ShapeId, sphere *Sphere) {
	if !(sphere != nil && b3IsValidSphere(sphere)) {
		b3Log("invalid input: sphere != nil && b3IsValidSphere(sphere) in ShapeSetSphere\n")
		b3Assert(false, "sphere != nil && b3IsValidSphere(sphere)")
		return
	}

	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_ShapeSetSphere{shape: shapeId, sphere: *sphere}
		b3RecWrite_ShapeSetSphere(world.recording, &recArgs)
	}

	world.locked = true

	shape := b3GetShape(world, shapeId)

	b3DestroyShapeAllocationForShapeChange(world, shape)

	shape.sphere = *sphere
	shape.shapeType = SphereShape
	shape.localCentroid = b3GetShapeCentroid(shape)
	shape.aabbMargin = b3ComputeShapeMargin(shape)

	// need to wake bodies so they can react to the shape change
	wakeBodies := true
	destroyProxy := true
	b3ResetProxy(world, shape, wakeBodies, destroyProxy)

	world.locked = false
}

func ShapeSetCapsule(shapeId ShapeId, capsule *Capsule) {
	if !(capsule != nil && b3IsValidCapsule(capsule)) {
		b3Log("invalid input: capsule != nil && b3IsValidCapsule(capsule) in ShapeSetCapsule\n")
		b3Assert(false, "capsule != nil && b3IsValidCapsule(capsule)")
		return
	}

	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_ShapeSetCapsule{shape: shapeId, capsule: *capsule}
		b3RecWrite_ShapeSetCapsule(world.recording, &recArgs)
	}

	world.locked = true

	shape := b3GetShape(world, shapeId)

	b3DestroyShapeAllocationForShapeChange(world, shape)

	shape.capsule = *capsule
	shape.shapeType = CapsuleShape
	shape.localCentroid = b3GetShapeCentroid(shape)
	shape.aabbMargin = b3ComputeShapeMargin(shape)

	// need to wake bodies so they can react to the shape change
	wakeBodies := true
	destroyProxy := true
	b3ResetProxy(world, shape, wakeBodies, destroyProxy)

	world.locked = false
}

func ShapeSetHull(shapeId ShapeId, hull *HullData) {
	if hull == nil {
		b3Log("invalid input: hull != nil in ShapeSetHull\n")
		b3Assert(false, "hull != nil")
		return
	}
	b3Validate(b3IsValidHull(hull), "b3IsValidHull(hull)")
	if hull.Hash == 0 {
		b3Log("invalid input: hull.Hash != 0 in ShapeSetHull\n")
		b3Assert(false, "hull.Hash != 0")
		return
	}

	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return
	}

	world.locked = true

	shape := b3GetShape(world, shapeId)

	// Acquire the new hull before releasing the old so the input may safely alias
	// the shape's current shared data.
	data := b3AddHullToDatabase(world, hull)

	// Same shared hull, avoid destroying contacts and recreating the proxy
	if shape.shapeType == HullShape && data == shape.hull {
		b3RemoveHullFromDatabase(world, data)
		world.locked = false
		return
	}

	if world.recording != nil {
		// Intern the shared hull.
		geometryId := b3RecInternHull(world.recording, data)
		setArgs := b3RecArgs_ShapeSetHull{shape: shapeId, geometryId: geometryId}
		b3RecWrite_ShapeSetHull(world.recording, &setArgs)
	}

	b3DestroyShapeAllocationForShapeChange(world, shape)

	shape.hull = data
	shape.shapeType = HullShape
	shape.localCentroid = b3GetShapeCentroid(shape)
	shape.aabbMargin = b3ComputeShapeMargin(shape)

	// need to wake bodies so they can react to the shape change
	wakeBodies := true
	destroyProxy := true
	b3ResetProxy(world, shape, wakeBodies, destroyProxy)

	world.locked = false
}

func ShapeSetMesh(shapeId ShapeId, meshData *MeshData, scale Vec3) {
	if !IsValidVec3(scale) {
		b3Log("invalid input: IsValidVec3(scale) in ShapeSetMesh\n")
		b3Assert(false, "IsValidVec3(scale)")
		return
	}
	if !(meshData != nil && b3IsValidMesh(meshData)) {
		b3Log("invalid input: meshData != nil && b3IsValidMesh(meshData) in ShapeSetMesh\n")
		b3Assert(false, "meshData != nil && b3IsValidMesh(meshData)")
		return
	}

	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return
	}

	world.locked = true

	if world.recording != nil {
		geometryId := b3RecInternMesh(world.recording, meshData)
		setArgs := b3RecArgs_ShapeSetMesh{shape: shapeId, geometryId: geometryId, scale: scale}
		b3RecWrite_ShapeSetMesh(world.recording, &setArgs)
	}

	shape := b3GetShape(world, shapeId)

	b3DestroyShapeAllocationForShapeChange(world, shape)

	shape.mesh.Data = meshData
	shape.mesh.Scale = SafeScale(scale)
	shape.shapeType = MeshShape
	shape.localCentroid = b3GetShapeCentroid(shape)
	shape.aabbMargin = b3ComputeShapeMargin(shape)

	// need to wake bodies so they can react to the shape change
	wakeBodies := true
	destroyProxy := true
	b3ResetProxy(world, shape, wakeBodies, destroyProxy)

	world.locked = false
}

func ShapeGetContactCapacity(shapeId ShapeId) int {
	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return 0
	}

	shape := b3GetShape(world, shapeId)
	if shape.sensorIndex != NullIndex {
		return 0
	}

	body := &world.bodies.data[shape.bodyId]

	// Conservative and fast
	return body.contactCount
}

func ShapeGetContactData(shapeId ShapeId, contactData []ContactData) int {
	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return 0
	}

	shape := b3GetShape(world, shapeId)
	if shape.sensorIndex != NullIndex {
		return 0
	}

	capacity := len(contactData)
	body := &world.bodies.data[shape.bodyId]
	contactKey := body.headContactKey
	index := 0
	rawShapeId := int(shapeId.Index1) - 1
	for contactKey != NullIndex && index < capacity {
		contactId := contactKey >> 1
		edgeIndex := contactKey & 1

		contact := &world.contacts.data[contactId]

		// Does contact involve this shape and is it touching?
		if (contact.shapeIdA == rawShapeId || contact.shapeIdB == rawShapeId) &&
			(contact.flags&b3ContactTouchingFlag) != 0 {
			shapeA := &world.shapes.data[contact.shapeIdA]
			shapeB := &world.shapes.data[contact.shapeIdB]

			contactData[index].ContactId = ContactId{
				Index1:     int32(contact.contactId + 1),
				World0:     shapeId.World0,
				Padding:    0,
				Generation: contact.generation,
			}
			contactData[index].ShapeIdA = ShapeId{
				Index1:     int32(shapeA.id + 1),
				World0:     shapeId.World0,
				Generation: shapeA.generation,
			}
			contactData[index].ShapeIdB = ShapeId{
				Index1:     int32(shapeB.id + 1),
				World0:     shapeId.World0,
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

func ShapeGetSensorCapacity(shapeId ShapeId) int {
	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return 0
	}

	shape := b3GetShape(world, shapeId)
	if shape.sensorIndex == NullIndex {
		return 0
	}

	sensor := &world.sensors.data[shape.sensorIndex]
	return sensor.overlaps2.count()
}

func ShapeGetSensorData(shapeId ShapeId, visitorIds []ShapeId) int {
	world := b3GetUnlockedWorld(int(shapeId.World0))
	if world == nil {
		return 0
	}

	shape := b3GetShape(world, shapeId)
	if shape.sensorIndex == NullIndex {
		return 0
	}

	sensor := &world.sensors.data[shape.sensorIndex]

	count := MinInt(sensor.overlaps2.count(), len(visitorIds))
	refs := sensor.overlaps2.data
	for i := 0; i < count; i++ {
		visitorIds[i] = ShapeId{
			Index1:     int32(refs[i].shapeId + 1),
			World0:     shapeId.World0,
			Generation: refs[i].generation,
		}
	}

	return count
}

func ShapeGetAABB(shapeId ShapeId) AABB {
	world := b3GetWorld(int(shapeId.World0))
	if world == nil {
		return AABB{}
	}

	shape := b3GetShape(world, shapeId)
	return shape.aabb
}

func ShapeComputeMassData(shapeId ShapeId) MassData {
	world := b3GetWorld(int(shapeId.World0))
	if world == nil {
		return MassData{}
	}

	shape := b3GetShape(world, shapeId)
	return b3ComputeShapeMass(shape)
}

func ShapeGetClosestPoint(shapeId ShapeId, target Vec3) Vec3 {
	world := b3GetWorld(int(shapeId.World0))
	if world == nil {
		return Vec3Zero
	}

	shape := b3GetShape(world, shapeId)
	body := &world.bodies.data[shape.bodyId]
	// Low level closest point query is a documented float carve-out far from the origin
	transform := ToRelativeTransform(b3GetBodyTransformQuick(world, body), PosZero)

	targetPoints := [1]Vec3{target}
	input := DistanceInput{
		ProxyA:    b3MakeShapeProxy(shape),
		ProxyB:    ShapeProxy{Points: targetPoints[:], Radius: 0.0},
		Transform: InvMulTransforms(transform, TransformIdentity),
		UseRadii:  true,
	}

	var cache SimplexCache
	output := ShapeDistance(&input, &cache, nil)

	// Witness point comes back in frame A, lift it back to the query frame
	return TransformPoint(transform, output.PointA)
}

// https://en.wikipedia.org/wiki/Density_of_air
// https://www.engineeringtoolbox.com/wind-load-d_1775.html
// force = 0.5 * air_density * velocity^2 * area
// https://en.wikipedia.org/wiki/Lift_(force)
func ShapeApplyWind(shapeId ShapeId, wind Vec3, drag, lift, maxSpeed float32, wake bool) {
	if !IsValidVec3(wind) {
		b3Log("invalid input: IsValidVec3(wind) in ShapeApplyWind\n")
		b3Assert(false, "IsValidVec3(wind)")
		return
	}
	if !IsValidFloat(drag) {
		b3Log("invalid input: IsValidFloat(drag) in ShapeApplyWind\n")
		b3Assert(false, "IsValidFloat(drag)")
		return
	}
	if !IsValidFloat(lift) {
		b3Log("invalid input: IsValidFloat(lift) in ShapeApplyWind\n")
		b3Assert(false, "IsValidFloat(lift)")
		return
	}
	if !IsValidFloat(maxSpeed) {
		b3Log("invalid input: IsValidFloat(maxSpeed) in ShapeApplyWind\n")
		b3Assert(false, "IsValidFloat(maxSpeed)")
		return
	}

	world := b3GetWorld(int(shapeId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_ShapeApplyWind{shape: shapeId, wind: wind, drag: drag, lift: lift, maxSpeed: maxSpeed, wake: wake}
		b3RecWrite_ShapeApplyWind(world.recording, &recArgs)
	}

	shape := b3GetShape(world, shapeId)

	shapeType := shape.shapeType
	if shapeType != SphereShape && shapeType != CapsuleShape && shapeType != HullShape {
		return
	}

	body := &world.bodies.data[shape.bodyId]

	if body.bodyType != DynamicBody {
		return
	}

	if body.setIndex == b3DisabledSet {
		return
	}

	if body.setIndex >= b3FirstSleepingSet && !wake {
		return
	}

	if body.setIndex != b3AwakeSet {
		// Must wake for state to exist
		b3WakeBodyWithLock(world, body)
	}

	b3Assert(body.setIndex == b3AwakeSet, "body.setIndex == b3AwakeSet")

	sim := b3GetBodySim(world, body)
	state := b3GetBodyState(world, body)
	// Only the rotation is used below, so the demoted world transform is exact
	transform := ToRelativeTransform(sim.transform, PosZero)

	lengthUnits := GetLengthUnitsPerMeter()
	volumeUnits := lengthUnits * lengthUnits * lengthUnits

	airDensity := 1.2250 / volumeUnits

	force := Vec3Zero
	torque := Vec3Zero

	switch shape.shapeType {
	case SphereShape:
		radius := shape.sphere.Radius
		centroid := shape.localCentroid
		lever := RotateVector(transform.Q, Sub(centroid, sim.localCenter))
		shapeVelocity := Add(state.linearVelocity, Cross(state.angularVelocity, lever))
		relativeVelocity := MulSub(wind, drag, shapeVelocity)
		var speed float32
		direction := GetLengthAndNormalize(&speed, relativeVelocity)
		speed = MinFloat(speed, maxSpeed)
		projectedArea := PI * radius * radius
		force = MulSV(0.5*airDensity*projectedArea*speed*speed, direction)
		torque = Cross(lever, force)

	case CapsuleShape:
		centroid := shape.localCentroid
		lever := RotateVector(transform.Q, Sub(centroid, sim.localCenter))
		shapeVelocity := Add(state.linearVelocity, Cross(state.angularVelocity, lever))
		relativeVelocity := MulSub(wind, drag, shapeVelocity)
		var speed float32
		direction := GetLengthAndNormalize(&speed, relativeVelocity)
		speed = MinFloat(speed, maxSpeed)

		d := Sub(shape.capsule.Center2, shape.capsule.Center1)
		d = RotateVector(transform.Q, d)

		radius := shape.capsule.Radius
		projectedArea := float32(PI*radius*radius) + float32(2.0*radius*Length(Cross(d, direction)))

		// Normal that opposes the wind
		e := Normalize(d)
		normal := Sub(MulSV(Dot(direction, e), e), direction)

		// portion of wind that is perpendicular to surface
		liftDirection := Cross(Cross(normal, direction), direction)

		forceMagnitude := 0.5 * airDensity * projectedArea * speed * speed
		force = MulSV(forceMagnitude, MulAdd(direction, lift, liftDirection))

		edgeLever := MulAdd(lever, radius, normal)
		torque = Cross(edgeLever, force)

	case HullShape:
		matrix := MakeMatrixFromQuat(transform.Q)

		faceCount := int(shape.hull.FaceCount)
		points := GetHullPoints(shape.hull)
		faces := GetHullFaces(shape.hull)
		edges := GetHullEdges(shape.hull)
		planes := GetHullPlanes(shape.hull)

		linearVelocity := state.linearVelocity
		angularVelocity := state.angularVelocity
		localCenterOfMass := sim.localCenter

		for i := 0; i < faceCount; i++ {
			face := &faces[i]
			edge1 := &edges[face.Edge]
			edge2 := &edges[edge1.Next]
			edge3 := &edges[edge2.Next]

			b3Assert(edge1 != edge3, "edge1 != edge3")
			b3Assert(int32(edge1.Origin) < shape.hull.VertexCount, "edge1.Origin < vertexCount")
			b3Assert(int32(edge2.Origin) < shape.hull.VertexCount, "edge2.Origin < vertexCount")

			localPoint1 := points[edge1.Origin]
			localPoint2 := points[edge2.Origin]
			v1 := MulMV(matrix, localPoint1)
			v2 := MulMV(matrix, localPoint2)
			normal := MulMV(matrix, planes[i].Normal)

			for {
				b3Assert(int32(edge3.Origin) < shape.hull.VertexCount, "edge3.Origin < vertexCount")
				localPoint3 := points[edge3.Origin]
				v3 := MulMV(matrix, localPoint3)

				// Triangle center
				localCenter := MulSV(0.333333, Add(localPoint1, Add(localPoint2, localPoint3)))

				// Lever arm from center of mass to triangle center in world space
				lever := MulMV(matrix, Sub(localCenter, localCenterOfMass))

				// Velocity of the triangle center in world space
				centerVelocity := Add(linearVelocity, Cross(angularVelocity, lever))

				relativeVelocity := MulSub(wind, drag, centerVelocity)
				var speed float32
				direction := GetLengthAndNormalize(&speed, relativeVelocity)

				// Check for back-side
				if Dot(normal, direction) < -fltEps {
					projectedArea := -0.5 * Dot(Cross(Sub(v2, v1), Sub(v3, v1)), direction)
					b3Validate(projectedArea >= -fltEps, "projectedArea >= -fltEps")

					liftDirection := Cross(Cross(normal, direction), direction)

					speed = MinFloat(speed, maxSpeed)

					forceMagnitude := 0.5 * airDensity * projectedArea * speed * speed
					deltaForce := MulSV(forceMagnitude, MulAdd(direction, lift, liftDirection))
					deltaTorque := Cross(lever, deltaForce)

					force = Add(force, deltaForce)
					torque = Add(torque, deltaTorque)
				}

				edge2 = edge3
				edge3 = &edges[edge3.Next]
				v2 = v3
				localPoint2 = localPoint3
				if edge1 == edge3 {
					break
				}
			}
		}

	default:
	}

	sim.force = Add(sim.force, force)
	sim.torque = Add(sim.torque, torque)
}

// b3MeshTimeOfImpactFcn implements MeshQueryFcn using b3MeshImpactContext (defined in mesh.go).
func b3MeshTimeOfImpactFcn(a, b, c Vec3, _ int, context any) bool {
	toiContext := context.(*b3MeshImpactContext)

	// Early out for parallel movement
	c1 := toiContext.meshLocalCentroidB1
	c2 := toiContext.meshLocalCentroidB2

	n := Normalize(Cross(Sub(b, a), Sub(c, a)))
	offset1 := Dot(n, Sub(c1, a))
	offset2 := Dot(n, Sub(c2, a))

	if offset1 < 0.0 {
		// Started behind or finished in front
		return true
	}

	if !toiContext.isSensor && offset1-offset2 < toiContext.fallbackRadius && offset2 > toiContext.fallbackRadius {
		// Finished in front
		return true
	}

	triangle := [3]Vec3{a, b, c}
	toiContext.toiInput.ProxyA.Points = triangle[:]

	output := TimeOfImpact(&toiContext.toiInput)

	// It is possible for a hit at fraction == 0
	if 0.0 < output.Fraction && output.Fraction < toiContext.toiInput.MaxFraction {
		toiContext.toiOutput = output
		toiContext.toiInput.MaxFraction = output.Fraction
	} else if 0.0 == output.Fraction {
		// fallback to TOI of a small sphere around the fast shape centroid
		fallbackInput := toiContext.toiInput
		centroidPts := [1]Vec3{toiContext.localCentroidB}
		fallbackInput.ProxyB = ShapeProxy{
			Points: centroidPts[:],
			Radius: toiContext.fallbackRadius + LinearSlop(),
		}
		output = TimeOfImpact(&fallbackInput)

		if 0.0 < output.Fraction && output.Fraction < toiContext.toiInput.MaxFraction {
			toiContext.toiOutput = output
			toiContext.toiInput.MaxFraction = output.Fraction
			toiContext.toiOutput.UsedFallback = true
		}
	}

	// Continue the query
	return true
}

type b3CompoundImpactContext struct {
	toiInput          TOIInput
	toiOutput         TOIOutput
	compoundTransform Transform

	// Bounds local to compound
	localSweepBoundsB AABB

	// Centroid of shape in body B local space
	localCentroidB Vec3
	fallbackRadius float32
}

// Implements CompoundQueryFcn
func b3CompoundTimeOfImpactFcn(compound *CompoundData, childIndex int, context any) bool {
	toiContext := context.(*b3CompoundImpactContext)

	child := GetCompoundChild(compound, childIndex)

	var output TOIOutput
	toiContext.toiInput.SweepA = b3MakeCompoundChildSweep(toiContext.compoundTransform, child.Transform)

	switch child.Type {
	case CapsuleShape:
		pts := [2]Vec3{child.Capsule.Center1, child.Capsule.Center2}
		toiContext.toiInput.ProxyA = ShapeProxy{
			Points: pts[:],
			Radius: child.Capsule.Radius,
		}
		output = TimeOfImpact(&toiContext.toiInput)

	case HullShape:
		toiContext.toiInput.ProxyA = ShapeProxy{
			Points: GetHullPoints(child.Hull)[:child.Hull.VertexCount],
			Radius: 0.0,
		}
		output = TimeOfImpact(&toiContext.toiInput)

	case MeshShape:
		meshContext := b3MeshImpactContext{
			toiInput:       toiContext.toiInput,
			isSensor:       false,
			localCentroidB: toiContext.localCentroidB,
			fallbackRadius: toiContext.fallbackRadius,
		}

		meshWorldTransform := MulTransforms(toiContext.compoundTransform, child.Transform)

		sweepB := &toiContext.toiInput.SweepB
		xfB1 := Transform{
			P: Sub(sweepB.C1, RotateVector(sweepB.Q1, sweepB.LocalCenter)),
			Q: sweepB.Q1,
		}
		xfB2 := Transform{
			P: Sub(sweepB.C2, RotateVector(sweepB.Q2, sweepB.LocalCenter)),
			Q: sweepB.Q2,
		}

		meshContext.meshLocalCentroidB1 = InvTransformPoint(meshWorldTransform, TransformPoint(xfB1, meshContext.localCentroidB))
		meshContext.meshLocalCentroidB2 = InvTransformPoint(meshWorldTransform, TransformPoint(xfB2, meshContext.localCentroidB))

		// Bounds local to mesh
		localBounds := AABBTransform(InvertTransform(child.Transform), toiContext.localSweepBoundsB)

		QueryMesh(&child.Mesh, localBounds, b3MeshTimeOfImpactFcn, &meshContext)

		output = meshContext.toiOutput

	case SphereShape:
		pts := [1]Vec3{child.Sphere.Center}
		toiContext.toiInput.ProxyA = ShapeProxy{
			Points: pts[:],
			Radius: child.Sphere.Radius,
		}
		output = TimeOfImpact(&toiContext.toiInput)

	default:
		b3Assert(false, "invalid compound child type")
	}

	if 0.0 < output.Fraction && output.Fraction < toiContext.toiInput.MaxFraction {
		toiContext.toiOutput = output
		toiContext.toiInput.MaxFraction = output.Fraction
	}

	// Clear this to be safe
	toiContext.toiInput.ProxyA = ShapeProxy{}

	// Continue the query
	return true
}

func b3ShapeTimeOfImpact(shapeA, shapeB *b3Shape, sweepA, sweepB *Sweep, maxFraction float32) TOIOutput {
	isSensor := shapeA.sensorIndex != NullIndex

	typeA := shapeA.shapeType
	if typeA == CompoundShape {
		var context b3CompoundImpactContext
		context.toiInput.ProxyB = b3MakeShapeProxy(shapeB)
		context.toiInput.SweepB = *sweepB
		context.toiInput.MaxFraction = maxFraction

		context.compoundTransform = Transform{
			P: sweepA.C1,
			Q: sweepA.Q1,
		}

		localCentroidB := b3GetShapeCentroid(shapeB)
		context.localCentroidB = localCentroidB

		minExtent := b3ComputeShapeMinExtent(shapeB, context.localCentroidB)
		context.fallbackRadius = MaxFloat(0.75*minExtent, SpeculativeDistance())

		// Swept bounds of shapeB
		bounds := b3ComputeSweptShapeAABB(shapeB, sweepB, maxFraction)

		// Bounds local to compound
		localBounds := AABBTransform(InvertTransform(context.compoundTransform), bounds)
		context.localSweepBoundsB = localBounds

		QueryCompound(shapeA.compound, localBounds, b3CompoundTimeOfImpactFcn, &context)

		return context.toiOutput
	}

	if typeA == HeightShape || typeA == MeshShape {
		// Note: assuming mesh/heightfield is static
		var context b3MeshImpactContext
		context.toiInput.SweepA = *sweepA
		context.toiInput.ProxyB = b3MakeShapeProxy(shapeB)
		context.toiInput.SweepB = *sweepB
		context.toiInput.MaxFraction = maxFraction
		context.isSensor = isSensor

		localCentroidB := b3GetShapeCentroid(shapeB)
		context.localCentroidB = localCentroidB

		// Assume mesh is static
		xfA := Transform{
			P: Sub(sweepA.C1, RotateVector(sweepA.Q1, sweepA.LocalCenter)),
			Q: sweepA.Q1,
		}

		xfB1 := Transform{
			P: Sub(sweepB.C1, RotateVector(sweepB.Q1, sweepB.LocalCenter)),
			Q: sweepB.Q1,
		}

		xfB2 := Transform{
			P: Sub(sweepB.C2, RotateVector(sweepB.Q2, sweepB.LocalCenter)),
			Q: sweepB.Q2,
		}

		context.meshLocalCentroidB1 = InvTransformPoint(xfA, TransformPoint(xfB1, localCentroidB))
		context.meshLocalCentroidB2 = InvTransformPoint(xfA, TransformPoint(xfB2, localCentroidB))

		minExtent := b3ComputeShapeMinExtent(shapeB, context.localCentroidB)
		context.fallbackRadius = MaxFloat(0.5*minExtent, LinearSlop())

		// Swept bounds of shapeB
		bounds := b3ComputeSweptShapeAABB(shapeB, sweepB, maxFraction)

		// Bounds local to mesh
		localBounds := AABBTransform(InvertTransform(xfA), bounds)

		if typeA == MeshShape {
			QueryMesh(&shapeA.mesh, localBounds, b3MeshTimeOfImpactFcn, &context)
		} else if typeA == HeightShape {
			QueryHeightField(shapeA.heightField, localBounds, b3MeshTimeOfImpactFcn, &context)
		}

		return context.toiOutput
	}

	b3Assert(shapeB.shapeType != CompoundShape && shapeB.shapeType != MeshShape && shapeB.shapeType != HeightShape,
		"shapeB must be convex")

	input := TOIInput{
		ProxyA:      b3MakeShapeProxy(shapeA),
		ProxyB:      b3MakeShapeProxy(shapeB),
		SweepA:      *sweepA,
		SweepB:      *sweepB,
		MaxFraction: maxFraction,
	}

	return TimeOfImpact(&input)
}

// b3GetShapeUserMaterialId resolves the user material id for a hit point on the given shape.
// Mesh/heightfield shapes use the manifold-point triangleIndex to pick a per-triangle material.
// Compound shapes use the contact's childIndex to find the participating child, then for a mesh
// child apply the child's materialIndices indirection on top of the per-triangle index. Convex
// shapes fall back to materials[0]. childIndex is unused for non-compound shapes.
func b3GetShapeUserMaterialId(shape *b3Shape, childIndex, triangleIndex int) uint64 {
	if shape.materialCount == 0 {
		return 0
	}

	materialIndex := 0
	if shape.shapeType == MeshShape {
		indices := GetMeshMaterialIndices(shape.mesh.Data)
		if len(indices) > 0 {
			materialIndex = int(indices[triangleIndex])
		}
	} else if shape.shapeType == HeightShape {
		materialIndex = b3GetHeightFieldMaterial(shape.heightField, triangleIndex)
	} else if shape.shapeType == CompoundShape {
		child := GetCompoundChild(shape.compound, childIndex)
		if child.Type == MeshShape {
			indices := GetMeshMaterialIndices(child.Mesh.Data)
			meshMaterialIndex := 0
			if len(indices) > 0 {
				meshMaterialIndex = int(indices[triangleIndex])
			}
			b3Assert(0 <= meshMaterialIndex && meshMaterialIndex < len(child.MaterialIndices),
				"0 <= meshMaterialIndex && meshMaterialIndex < len(child.MaterialIndices)")
			materialIndex = int(child.MaterialIndices[meshMaterialIndex])
		} else {
			materialIndex = int(child.MaterialIndices[0])
		}
	}

	materialIndex = ClampInt(materialIndex, 0, shape.materialCount-1)
	return b3GetShapeMaterialPtr(shape, materialIndex).UserMaterialId
}
