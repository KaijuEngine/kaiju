// Code generated from Box3D src/recording_ops.inl. DO NOT EDIT.
package box3d

const (
	b3RecOpDestroyWorld uint8 = 0x01
	b3RecOpStep uint8 = 0x80
	b3RecOpWorldEnableSleeping uint8 = 0x02
	b3RecOpWorldEnableContinuous uint8 = 0x03
	b3RecOpWorldSetRestitutionThreshold uint8 = 0x04
	b3RecOpWorldSetHitEventThreshold uint8 = 0x05
	b3RecOpWorldSetGravity uint8 = 0x06
	b3RecOpWorldExplode uint8 = 0x07
	b3RecOpWorldSetContactTuning uint8 = 0x08
	b3RecOpWorldSetContactRecycleDistance uint8 = 0x09
	b3RecOpWorldSetMaximumLinearSpeed uint8 = 0x0A
	b3RecOpWorldEnableWarmStarting uint8 = 0x0B
	b3RecOpWorldRebuildStaticTree uint8 = 0x0C
	b3RecOpWorldEnableSpeculative uint8 = 0x0D
	b3RecOpWorldSetRestitutionIterations uint8 = 0x0E
	b3RecOpWorldEnableRestitutionPropagation uint8 = 0x0F
	b3RecOpWorldSetIsotropicInertiaTolerance uint8 = 0x70
	b3RecOpCreateBody uint8 = 0x10
	b3RecOpDestroyBody uint8 = 0x11
	b3RecOpBodySetTransform uint8 = 0x20
	b3RecOpBodySetLinearVelocity uint8 = 0x21
	b3RecOpBodySetType uint8 = 0x22
	b3RecOpBodySetName uint8 = 0x23
	b3RecOpBodySetAngularVelocity uint8 = 0x24
	b3RecOpBodySetTargetTransform uint8 = 0x25
	b3RecOpBodyApplyForce uint8 = 0x26
	b3RecOpBodyApplyForceToCenter uint8 = 0x27
	b3RecOpBodyApplyTorque uint8 = 0x28
	b3RecOpBodyApplyLinearImpulse uint8 = 0x29
	b3RecOpBodyApplyLinearImpulseToCenter uint8 = 0x2A
	b3RecOpBodyApplyAngularImpulse uint8 = 0x2B
	b3RecOpBodySetMassData uint8 = 0x2C
	b3RecOpBodyApplyMassFromShapes uint8 = 0x2D
	b3RecOpBodySetLinearDamping uint8 = 0x2E
	b3RecOpBodySetAngularDamping uint8 = 0x2F
	b3RecOpBodySetGravityScale uint8 = 0x30
	b3RecOpBodySetAwake uint8 = 0x31
	b3RecOpBodyEnableSleep uint8 = 0x32
	b3RecOpBodySetSleepThreshold uint8 = 0x33
	b3RecOpBodyDisable uint8 = 0x34
	b3RecOpBodyEnable uint8 = 0x35
	b3RecOpBodySetFixedRotation uint8 = 0x36
	b3RecOpBodySetBullet uint8 = 0x37
	b3RecOpBodyEnableContactRecycling uint8 = 0x38
	b3RecOpBodyEnableHitEvents uint8 = 0x39
	b3RecOpBodyAllowFastRotation uint8 = 0x3A
	b3RecOpBodySetSafetyFactor uint8 = 0x3B
	b3RecOpCreateSphereShape uint8 = 0x40
	b3RecOpCreateCapsuleShape uint8 = 0x41
	b3RecOpCreateHullShape uint8 = 0x42
	b3RecOpCreateMeshShape uint8 = 0x43
	b3RecOpCreateHeightFieldShape uint8 = 0x44
	b3RecOpCreateCompoundShape uint8 = 0x45
	b3RecOpDestroyShape uint8 = 0x46
	b3RecOpShapeSetDensity uint8 = 0x50
	b3RecOpShapeSetFriction uint8 = 0x51
	b3RecOpShapeSetRestitution uint8 = 0x52
	b3RecOpShapeSetSurfaceMaterial uint8 = 0x53
	b3RecOpShapeSetFilter uint8 = 0x54
	b3RecOpShapeEnableSensorEvents uint8 = 0x55
	b3RecOpShapeEnableContactEvents uint8 = 0x56
	b3RecOpShapeEnablePreSolveEvents uint8 = 0x57
	b3RecOpShapeEnableHitEvents uint8 = 0x58
	b3RecOpShapeSetSphere uint8 = 0x59
	b3RecOpShapeSetCapsule uint8 = 0x5A
	b3RecOpShapeApplyWind uint8 = 0x5B
	b3RecOpShapeSetName uint8 = 0x5C
	b3RecOpShapeSetMeshMaterial uint8 = 0x5D
	b3RecOpShapeSetHull uint8 = 0x5E
	b3RecOpShapeSetMesh uint8 = 0x5F
	b3RecOpCreateParallelJoint uint8 = 0x90
	b3RecOpCreateDistanceJoint uint8 = 0x91
	b3RecOpCreateFilterJoint uint8 = 0x92
	b3RecOpCreateMotorJoint uint8 = 0x93
	b3RecOpCreatePrismaticJoint uint8 = 0x94
	b3RecOpCreateRevoluteJoint uint8 = 0x95
	b3RecOpCreateSphericalJoint uint8 = 0x96
	b3RecOpCreateWeldJoint uint8 = 0x97
	b3RecOpCreateWheelJoint uint8 = 0x98
	b3RecOpDestroyJoint uint8 = 0x99
	b3RecOpJointSetLocalFrameA uint8 = 0x9A
	b3RecOpJointSetLocalFrameB uint8 = 0x9B
	b3RecOpJointSetCollideConnected uint8 = 0x9C
	b3RecOpJointWakeBodies uint8 = 0x9D
	b3RecOpJointSetConstraintTuning uint8 = 0x9E
	b3RecOpJointSetForceThreshold uint8 = 0x9F
	b3RecOpJointSetTorqueThreshold uint8 = 0xA0
	b3RecOpParallelJointSetSpringHertz uint8 = 0xA1
	b3RecOpParallelJointSetSpringDampingRatio uint8 = 0xA2
	b3RecOpParallelJointSetMaxTorque uint8 = 0xA3
	b3RecOpDistanceJointSetLength uint8 = 0xA4
	b3RecOpDistanceJointEnableSpring uint8 = 0xA5
	b3RecOpDistanceJointSetSpringForceRange uint8 = 0xA6
	b3RecOpDistanceJointSetSpringHertz uint8 = 0xA7
	b3RecOpDistanceJointSetSpringDampingRatio uint8 = 0xA8
	b3RecOpDistanceJointEnableLimit uint8 = 0xA9
	b3RecOpDistanceJointSetLengthRange uint8 = 0xAA
	b3RecOpDistanceJointEnableMotor uint8 = 0xAB
	b3RecOpDistanceJointSetMotorSpeed uint8 = 0xAC
	b3RecOpDistanceJointSetMaxMotorForce uint8 = 0xAD
	b3RecOpMotorJointSetLinearVelocity uint8 = 0xAE
	b3RecOpMotorJointSetAngularVelocity uint8 = 0xAF
	b3RecOpMotorJointSetMaxVelocityForce uint8 = 0xB0
	b3RecOpMotorJointSetMaxVelocityTorque uint8 = 0xB1
	b3RecOpMotorJointSetLinearHertz uint8 = 0xB2
	b3RecOpMotorJointSetLinearDampingRatio uint8 = 0xB3
	b3RecOpMotorJointSetAngularHertz uint8 = 0xB4
	b3RecOpMotorJointSetAngularDampingRatio uint8 = 0xB5
	b3RecOpMotorJointSetMaxSpringForce uint8 = 0xB6
	b3RecOpMotorJointSetMaxSpringTorque uint8 = 0xB7
	b3RecOpPrismaticJointEnableSpring uint8 = 0xB8
	b3RecOpPrismaticJointSetSpringHertz uint8 = 0xB9
	b3RecOpPrismaticJointSetSpringDampingRatio uint8 = 0xBA
	b3RecOpPrismaticJointSetTargetTranslation uint8 = 0xBB
	b3RecOpPrismaticJointEnableLimit uint8 = 0xBC
	b3RecOpPrismaticJointSetLimits uint8 = 0xBD
	b3RecOpPrismaticJointEnableMotor uint8 = 0xBE
	b3RecOpPrismaticJointSetMotorSpeed uint8 = 0xBF
	b3RecOpPrismaticJointSetMaxMotorForce uint8 = 0xC0
	b3RecOpRevoluteJointEnableSpring uint8 = 0xC1
	b3RecOpRevoluteJointSetSpringHertz uint8 = 0xC2
	b3RecOpRevoluteJointSetSpringDampingRatio uint8 = 0xC3
	b3RecOpRevoluteJointSetTargetAngle uint8 = 0xC4
	b3RecOpRevoluteJointEnableLimit uint8 = 0xC5
	b3RecOpRevoluteJointSetLimits uint8 = 0xC6
	b3RecOpRevoluteJointEnableMotor uint8 = 0xC7
	b3RecOpRevoluteJointSetMotorSpeed uint8 = 0xC8
	b3RecOpRevoluteJointSetMaxMotorTorque uint8 = 0xC9
	b3RecOpSphericalJointEnableConeLimit uint8 = 0xCA
	b3RecOpSphericalJointSetConeLimit uint8 = 0xCB
	b3RecOpSphericalJointEnableTwistLimit uint8 = 0xCC
	b3RecOpSphericalJointSetTwistLimits uint8 = 0xCD
	b3RecOpSphericalJointEnableSpring uint8 = 0xCE
	b3RecOpSphericalJointSetSpringHertz uint8 = 0xCF
	b3RecOpSphericalJointSetSpringDampingRatio uint8 = 0xD0
	b3RecOpSphericalJointSetTargetRotation uint8 = 0xD1
	b3RecOpSphericalJointEnableMotor uint8 = 0xD2
	b3RecOpSphericalJointSetMotorVelocity uint8 = 0xD3
	b3RecOpSphericalJointSetMaxMotorTorque uint8 = 0xD4
	b3RecOpWeldJointSetLinearHertz uint8 = 0xD5
	b3RecOpWeldJointSetLinearDampingRatio uint8 = 0xD6
	b3RecOpWeldJointSetAngularHertz uint8 = 0xD7
	b3RecOpWeldJointSetAngularDampingRatio uint8 = 0xD8
	b3RecOpWheelJointEnableSuspension uint8 = 0xD9
	b3RecOpWheelJointSetSuspensionHertz uint8 = 0xDA
	b3RecOpWheelJointSetSuspensionDampingRatio uint8 = 0xDB
	b3RecOpWheelJointEnableSuspensionLimit uint8 = 0xDC
	b3RecOpWheelJointSetSuspensionLimits uint8 = 0xDD
	b3RecOpWheelJointEnableSpinMotor uint8 = 0xDE
	b3RecOpWheelJointSetSpinMotorSpeed uint8 = 0xDF
	b3RecOpWheelJointSetMaxSpinTorque uint8 = 0xE0
	b3RecOpWheelJointEnableSteering uint8 = 0xE1
	b3RecOpWheelJointSetSteeringHertz uint8 = 0xE2
	b3RecOpWheelJointSetSteeringDampingRatio uint8 = 0xE3
	b3RecOpWheelJointSetMaxSteeringTorque uint8 = 0xE4
	b3RecOpWheelJointEnableSteeringLimit uint8 = 0xE5
	b3RecOpWheelJointSetSteeringLimits uint8 = 0xE6
	b3RecOpWheelJointSetTargetSteeringAngle uint8 = 0xE7
	b3RecOpCreateMoverJoint uint8 = 0x81
	b3RecOpMoverJointSetLinearVelocity uint8 = 0x82
	b3RecOpMoverJointSetMaxVelocityForce uint8 = 0x83
	b3RecOpCreatePogoJoint uint8 = 0x84
	b3RecOpPogoJointSetRestLength uint8 = 0x85
	b3RecOpPogoJointSetSpringHertz uint8 = 0x86
	b3RecOpPogoJointSetSpringDampingRatio uint8 = 0x87
	b3RecOpPogoJointSetMaxTensionForce uint8 = 0x88
	b3RecOpPogoJointSetMaxCompressionForce uint8 = 0x89
	b3RecOpPogoJointSetNormal uint8 = 0x8A
	b3RecOpCreateMotionLockJoint uint8 = 0x8B
	b3RecOpMotionLockJointEnableLinearLock uint8 = 0x8C
	b3RecOpMotionLockJointEnableAngularLock uint8 = 0x8D
	b3RecOpCreateTireJoint uint8 = 0x8E
	b3RecOpTireJointSetContact uint8 = 0x8F
	b3RecOpTireJointSetBrakeForce uint8 = 0x71
	b3RecOpQueryOverlapAABB uint8 = 0xE8
	b3RecOpQueryOverlapShape uint8 = 0xE9
	b3RecOpQueryCastRay uint8 = 0xEA
	b3RecOpQueryCastShape uint8 = 0xEB
	b3RecOpQueryCastRayClosest uint8 = 0xEC
	b3RecOpQueryCastMover uint8 = 0xED
	b3RecOpQueryCollideMover uint8 = 0xEE
	b3RecOpQueryTag uint8 = 0xEF
	b3RecOpStateHash uint8 = 0xF1
	b3RecOpRecordingBounds uint8 = 0xF2
)

type b3RecArgs_DestroyWorld struct {
	world WorldId
}
func b3RecWriteArgs_DestroyWorld(rec *Recording, a *b3RecArgs_DestroyWorld) {
	b3RecW_WORLDID(&rec.buffer, a.world)
}
func b3RecWrite_DestroyWorld(rec *Recording, a *b3RecArgs_DestroyWorld) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDestroyWorld)
	b3RecWriteArgs_DestroyWorld(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_Step struct {
	world WorldId
	dt float32
	subStepCount int32
}
func b3RecWriteArgs_Step(rec *Recording, a *b3RecArgs_Step) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_F32(&rec.buffer, a.dt)
	b3RecW_I32(&rec.buffer, a.subStepCount)
}
func b3RecWrite_Step(rec *Recording, a *b3RecArgs_Step) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpStep)
	b3RecWriteArgs_Step(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldEnableSleeping struct {
	world WorldId
	flag bool
}
func b3RecWriteArgs_WorldEnableSleeping(rec *Recording, a *b3RecArgs_WorldEnableSleeping) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_WorldEnableSleeping(rec *Recording, a *b3RecArgs_WorldEnableSleeping) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldEnableSleeping)
	b3RecWriteArgs_WorldEnableSleeping(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldEnableContinuous struct {
	world WorldId
	flag bool
}
func b3RecWriteArgs_WorldEnableContinuous(rec *Recording, a *b3RecArgs_WorldEnableContinuous) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_WorldEnableContinuous(rec *Recording, a *b3RecArgs_WorldEnableContinuous) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldEnableContinuous)
	b3RecWriteArgs_WorldEnableContinuous(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldSetRestitutionThreshold struct {
	world WorldId
	value float32
}
func b3RecWriteArgs_WorldSetRestitutionThreshold(rec *Recording, a *b3RecArgs_WorldSetRestitutionThreshold) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_F32(&rec.buffer, a.value)
}
func b3RecWrite_WorldSetRestitutionThreshold(rec *Recording, a *b3RecArgs_WorldSetRestitutionThreshold) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldSetRestitutionThreshold)
	b3RecWriteArgs_WorldSetRestitutionThreshold(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldSetHitEventThreshold struct {
	world WorldId
	value float32
}
func b3RecWriteArgs_WorldSetHitEventThreshold(rec *Recording, a *b3RecArgs_WorldSetHitEventThreshold) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_F32(&rec.buffer, a.value)
}
func b3RecWrite_WorldSetHitEventThreshold(rec *Recording, a *b3RecArgs_WorldSetHitEventThreshold) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldSetHitEventThreshold)
	b3RecWriteArgs_WorldSetHitEventThreshold(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldSetGravity struct {
	world WorldId
	gravity Vec3
}
func b3RecWriteArgs_WorldSetGravity(rec *Recording, a *b3RecArgs_WorldSetGravity) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_VEC3(&rec.buffer, a.gravity)
}
func b3RecWrite_WorldSetGravity(rec *Recording, a *b3RecArgs_WorldSetGravity) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldSetGravity)
	b3RecWriteArgs_WorldSetGravity(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldExplode struct {
	world WorldId
	def ExplosionDef
}
func b3RecWriteArgs_WorldExplode(rec *Recording, a *b3RecArgs_WorldExplode) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_EXPLOSIONDEF(&rec.buffer, a.def)
}
func b3RecWrite_WorldExplode(rec *Recording, a *b3RecArgs_WorldExplode) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldExplode)
	b3RecWriteArgs_WorldExplode(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldSetContactTuning struct {
	world WorldId
	hertz float32
	dampingRatio float32
	contactSpeed float32
}
func b3RecWriteArgs_WorldSetContactTuning(rec *Recording, a *b3RecArgs_WorldSetContactTuning) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_F32(&rec.buffer, a.hertz)
	b3RecW_F32(&rec.buffer, a.dampingRatio)
	b3RecW_F32(&rec.buffer, a.contactSpeed)
}
func b3RecWrite_WorldSetContactTuning(rec *Recording, a *b3RecArgs_WorldSetContactTuning) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldSetContactTuning)
	b3RecWriteArgs_WorldSetContactTuning(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldSetContactRecycleDistance struct {
	world WorldId
	recycleDistance float32
}
func b3RecWriteArgs_WorldSetContactRecycleDistance(rec *Recording, a *b3RecArgs_WorldSetContactRecycleDistance) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_F32(&rec.buffer, a.recycleDistance)
}
func b3RecWrite_WorldSetContactRecycleDistance(rec *Recording, a *b3RecArgs_WorldSetContactRecycleDistance) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldSetContactRecycleDistance)
	b3RecWriteArgs_WorldSetContactRecycleDistance(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldSetMaximumLinearSpeed struct {
	world WorldId
	maximumLinearSpeed float32
}
func b3RecWriteArgs_WorldSetMaximumLinearSpeed(rec *Recording, a *b3RecArgs_WorldSetMaximumLinearSpeed) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_F32(&rec.buffer, a.maximumLinearSpeed)
}
func b3RecWrite_WorldSetMaximumLinearSpeed(rec *Recording, a *b3RecArgs_WorldSetMaximumLinearSpeed) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldSetMaximumLinearSpeed)
	b3RecWriteArgs_WorldSetMaximumLinearSpeed(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldEnableWarmStarting struct {
	world WorldId
	flag bool
}
func b3RecWriteArgs_WorldEnableWarmStarting(rec *Recording, a *b3RecArgs_WorldEnableWarmStarting) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_WorldEnableWarmStarting(rec *Recording, a *b3RecArgs_WorldEnableWarmStarting) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldEnableWarmStarting)
	b3RecWriteArgs_WorldEnableWarmStarting(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldRebuildStaticTree struct {
	world WorldId
}
func b3RecWriteArgs_WorldRebuildStaticTree(rec *Recording, a *b3RecArgs_WorldRebuildStaticTree) {
	b3RecW_WORLDID(&rec.buffer, a.world)
}
func b3RecWrite_WorldRebuildStaticTree(rec *Recording, a *b3RecArgs_WorldRebuildStaticTree) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldRebuildStaticTree)
	b3RecWriteArgs_WorldRebuildStaticTree(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldEnableSpeculative struct {
	world WorldId
	flag bool
}
func b3RecWriteArgs_WorldEnableSpeculative(rec *Recording, a *b3RecArgs_WorldEnableSpeculative) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_WorldEnableSpeculative(rec *Recording, a *b3RecArgs_WorldEnableSpeculative) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldEnableSpeculative)
	b3RecWriteArgs_WorldEnableSpeculative(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldSetRestitutionIterations struct {
	world WorldId
	iterations int32
}
func b3RecWriteArgs_WorldSetRestitutionIterations(rec *Recording, a *b3RecArgs_WorldSetRestitutionIterations) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_I32(&rec.buffer, a.iterations)
}
func b3RecWrite_WorldSetRestitutionIterations(rec *Recording, a *b3RecArgs_WorldSetRestitutionIterations) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldSetRestitutionIterations)
	b3RecWriteArgs_WorldSetRestitutionIterations(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldEnableRestitutionPropagation struct {
	world WorldId
	flag bool
}
func b3RecWriteArgs_WorldEnableRestitutionPropagation(rec *Recording, a *b3RecArgs_WorldEnableRestitutionPropagation) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_WorldEnableRestitutionPropagation(rec *Recording, a *b3RecArgs_WorldEnableRestitutionPropagation) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldEnableRestitutionPropagation)
	b3RecWriteArgs_WorldEnableRestitutionPropagation(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WorldSetIsotropicInertiaTolerance struct {
	world WorldId
	tolerance float32
}
func b3RecWriteArgs_WorldSetIsotropicInertiaTolerance(rec *Recording, a *b3RecArgs_WorldSetIsotropicInertiaTolerance) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_F32(&rec.buffer, a.tolerance)
}
func b3RecWrite_WorldSetIsotropicInertiaTolerance(rec *Recording, a *b3RecArgs_WorldSetIsotropicInertiaTolerance) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWorldSetIsotropicInertiaTolerance)
	b3RecWriteArgs_WorldSetIsotropicInertiaTolerance(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateBody struct {
	world WorldId
	def BodyDef
}
func b3RecWriteArgs_CreateBody(rec *Recording, a *b3RecArgs_CreateBody) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_BODYDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreateBody(rec *Recording, a *b3RecArgs_CreateBody) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateBody)
	b3RecWriteArgs_CreateBody(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateBody(rec *Recording, a *b3RecArgs_CreateBody, id BodyId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateBody)
	b3RecWriteArgs_CreateBody(rec, a)
	b3RecW_BODYID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_DestroyBody struct {
	body BodyId
}
func b3RecWriteArgs_DestroyBody(rec *Recording, a *b3RecArgs_DestroyBody) {
	b3RecW_BODYID(&rec.buffer, a.body)
}
func b3RecWrite_DestroyBody(rec *Recording, a *b3RecArgs_DestroyBody) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDestroyBody)
	b3RecWriteArgs_DestroyBody(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetTransform struct {
	body BodyId
	position Pos
	rotation Quat
}
func b3RecWriteArgs_BodySetTransform(rec *Recording, a *b3RecArgs_BodySetTransform) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_POSITION(&rec.buffer, a.position)
	b3RecW_QUAT(&rec.buffer, a.rotation)
}
func b3RecWrite_BodySetTransform(rec *Recording, a *b3RecArgs_BodySetTransform) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetTransform)
	b3RecWriteArgs_BodySetTransform(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetLinearVelocity struct {
	body BodyId
	v Vec3
}
func b3RecWriteArgs_BodySetLinearVelocity(rec *Recording, a *b3RecArgs_BodySetLinearVelocity) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_VEC3(&rec.buffer, a.v)
}
func b3RecWrite_BodySetLinearVelocity(rec *Recording, a *b3RecArgs_BodySetLinearVelocity) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetLinearVelocity)
	b3RecWriteArgs_BodySetLinearVelocity(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetType struct {
	body     BodyId
	bodyType int32
}
func b3RecWriteArgs_BodySetType(rec *Recording, a *b3RecArgs_BodySetType) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_I32(&rec.buffer, a.bodyType)
}
func b3RecWrite_BodySetType(rec *Recording, a *b3RecArgs_BodySetType) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetType)
	b3RecWriteArgs_BodySetType(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetName struct {
	body BodyId
	name string
}
func b3RecWriteArgs_BodySetName(rec *Recording, a *b3RecArgs_BodySetName) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_STR(&rec.buffer, a.name)
}
func b3RecWrite_BodySetName(rec *Recording, a *b3RecArgs_BodySetName) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetName)
	b3RecWriteArgs_BodySetName(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetAngularVelocity struct {
	body BodyId
	w Vec3
}
func b3RecWriteArgs_BodySetAngularVelocity(rec *Recording, a *b3RecArgs_BodySetAngularVelocity) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_VEC3(&rec.buffer, a.w)
}
func b3RecWrite_BodySetAngularVelocity(rec *Recording, a *b3RecArgs_BodySetAngularVelocity) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetAngularVelocity)
	b3RecWriteArgs_BodySetAngularVelocity(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetTargetTransform struct {
	body BodyId
	target WorldTransform
	timeStep float32
	wake bool
}
func b3RecWriteArgs_BodySetTargetTransform(rec *Recording, a *b3RecArgs_BodySetTargetTransform) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_WORLDXF(&rec.buffer, a.target)
	b3RecW_F32(&rec.buffer, a.timeStep)
	b3RecW_BOOL(&rec.buffer, a.wake)
}
func b3RecWrite_BodySetTargetTransform(rec *Recording, a *b3RecArgs_BodySetTargetTransform) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetTargetTransform)
	b3RecWriteArgs_BodySetTargetTransform(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodyApplyForce struct {
	body BodyId
	force Vec3
	point Pos
	wake bool
}
func b3RecWriteArgs_BodyApplyForce(rec *Recording, a *b3RecArgs_BodyApplyForce) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_VEC3(&rec.buffer, a.force)
	b3RecW_POSITION(&rec.buffer, a.point)
	b3RecW_BOOL(&rec.buffer, a.wake)
}
func b3RecWrite_BodyApplyForce(rec *Recording, a *b3RecArgs_BodyApplyForce) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodyApplyForce)
	b3RecWriteArgs_BodyApplyForce(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodyApplyForceToCenter struct {
	body BodyId
	force Vec3
	wake bool
}
func b3RecWriteArgs_BodyApplyForceToCenter(rec *Recording, a *b3RecArgs_BodyApplyForceToCenter) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_VEC3(&rec.buffer, a.force)
	b3RecW_BOOL(&rec.buffer, a.wake)
}
func b3RecWrite_BodyApplyForceToCenter(rec *Recording, a *b3RecArgs_BodyApplyForceToCenter) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodyApplyForceToCenter)
	b3RecWriteArgs_BodyApplyForceToCenter(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodyApplyTorque struct {
	body BodyId
	torque Vec3
	wake bool
}
func b3RecWriteArgs_BodyApplyTorque(rec *Recording, a *b3RecArgs_BodyApplyTorque) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_VEC3(&rec.buffer, a.torque)
	b3RecW_BOOL(&rec.buffer, a.wake)
}
func b3RecWrite_BodyApplyTorque(rec *Recording, a *b3RecArgs_BodyApplyTorque) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodyApplyTorque)
	b3RecWriteArgs_BodyApplyTorque(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodyApplyLinearImpulse struct {
	body BodyId
	impulse Vec3
	point Pos
	wake bool
}
func b3RecWriteArgs_BodyApplyLinearImpulse(rec *Recording, a *b3RecArgs_BodyApplyLinearImpulse) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_VEC3(&rec.buffer, a.impulse)
	b3RecW_POSITION(&rec.buffer, a.point)
	b3RecW_BOOL(&rec.buffer, a.wake)
}
func b3RecWrite_BodyApplyLinearImpulse(rec *Recording, a *b3RecArgs_BodyApplyLinearImpulse) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodyApplyLinearImpulse)
	b3RecWriteArgs_BodyApplyLinearImpulse(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodyApplyLinearImpulseToCenter struct {
	body BodyId
	impulse Vec3
	wake bool
}
func b3RecWriteArgs_BodyApplyLinearImpulseToCenter(rec *Recording, a *b3RecArgs_BodyApplyLinearImpulseToCenter) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_VEC3(&rec.buffer, a.impulse)
	b3RecW_BOOL(&rec.buffer, a.wake)
}
func b3RecWrite_BodyApplyLinearImpulseToCenter(rec *Recording, a *b3RecArgs_BodyApplyLinearImpulseToCenter) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodyApplyLinearImpulseToCenter)
	b3RecWriteArgs_BodyApplyLinearImpulseToCenter(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodyApplyAngularImpulse struct {
	body BodyId
	impulse Vec3
	wake bool
}
func b3RecWriteArgs_BodyApplyAngularImpulse(rec *Recording, a *b3RecArgs_BodyApplyAngularImpulse) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_VEC3(&rec.buffer, a.impulse)
	b3RecW_BOOL(&rec.buffer, a.wake)
}
func b3RecWrite_BodyApplyAngularImpulse(rec *Recording, a *b3RecArgs_BodyApplyAngularImpulse) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodyApplyAngularImpulse)
	b3RecWriteArgs_BodyApplyAngularImpulse(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetMassData struct {
	body BodyId
	massData MassData
}
func b3RecWriteArgs_BodySetMassData(rec *Recording, a *b3RecArgs_BodySetMassData) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_MASSDATA(&rec.buffer, a.massData)
}
func b3RecWrite_BodySetMassData(rec *Recording, a *b3RecArgs_BodySetMassData) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetMassData)
	b3RecWriteArgs_BodySetMassData(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodyApplyMassFromShapes struct {
	body BodyId
}
func b3RecWriteArgs_BodyApplyMassFromShapes(rec *Recording, a *b3RecArgs_BodyApplyMassFromShapes) {
	b3RecW_BODYID(&rec.buffer, a.body)
}
func b3RecWrite_BodyApplyMassFromShapes(rec *Recording, a *b3RecArgs_BodyApplyMassFromShapes) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodyApplyMassFromShapes)
	b3RecWriteArgs_BodyApplyMassFromShapes(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetLinearDamping struct {
	body BodyId
	damping float32
}
func b3RecWriteArgs_BodySetLinearDamping(rec *Recording, a *b3RecArgs_BodySetLinearDamping) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_F32(&rec.buffer, a.damping)
}
func b3RecWrite_BodySetLinearDamping(rec *Recording, a *b3RecArgs_BodySetLinearDamping) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetLinearDamping)
	b3RecWriteArgs_BodySetLinearDamping(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetAngularDamping struct {
	body BodyId
	damping float32
}
func b3RecWriteArgs_BodySetAngularDamping(rec *Recording, a *b3RecArgs_BodySetAngularDamping) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_F32(&rec.buffer, a.damping)
}
func b3RecWrite_BodySetAngularDamping(rec *Recording, a *b3RecArgs_BodySetAngularDamping) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetAngularDamping)
	b3RecWriteArgs_BodySetAngularDamping(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetGravityScale struct {
	body BodyId
	scale float32
}
func b3RecWriteArgs_BodySetGravityScale(rec *Recording, a *b3RecArgs_BodySetGravityScale) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_F32(&rec.buffer, a.scale)
}
func b3RecWrite_BodySetGravityScale(rec *Recording, a *b3RecArgs_BodySetGravityScale) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetGravityScale)
	b3RecWriteArgs_BodySetGravityScale(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetAwake struct {
	body BodyId
	awake bool
}
func b3RecWriteArgs_BodySetAwake(rec *Recording, a *b3RecArgs_BodySetAwake) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_BOOL(&rec.buffer, a.awake)
}
func b3RecWrite_BodySetAwake(rec *Recording, a *b3RecArgs_BodySetAwake) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetAwake)
	b3RecWriteArgs_BodySetAwake(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodyEnableSleep struct {
	body BodyId
	flag bool
}
func b3RecWriteArgs_BodyEnableSleep(rec *Recording, a *b3RecArgs_BodyEnableSleep) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_BodyEnableSleep(rec *Recording, a *b3RecArgs_BodyEnableSleep) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodyEnableSleep)
	b3RecWriteArgs_BodyEnableSleep(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetSleepThreshold struct {
	body BodyId
	threshold float32
}
func b3RecWriteArgs_BodySetSleepThreshold(rec *Recording, a *b3RecArgs_BodySetSleepThreshold) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_F32(&rec.buffer, a.threshold)
}
func b3RecWrite_BodySetSleepThreshold(rec *Recording, a *b3RecArgs_BodySetSleepThreshold) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetSleepThreshold)
	b3RecWriteArgs_BodySetSleepThreshold(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodyDisable struct {
	body BodyId
}
func b3RecWriteArgs_BodyDisable(rec *Recording, a *b3RecArgs_BodyDisable) {
	b3RecW_BODYID(&rec.buffer, a.body)
}
func b3RecWrite_BodyDisable(rec *Recording, a *b3RecArgs_BodyDisable) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodyDisable)
	b3RecWriteArgs_BodyDisable(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodyEnable struct {
	body BodyId
}
func b3RecWriteArgs_BodyEnable(rec *Recording, a *b3RecArgs_BodyEnable) {
	b3RecW_BODYID(&rec.buffer, a.body)
}
func b3RecWrite_BodyEnable(rec *Recording, a *b3RecArgs_BodyEnable) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodyEnable)
	b3RecWriteArgs_BodyEnable(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetFixedRotation struct {
	body BodyId
	flag bool
}
func b3RecWriteArgs_BodySetFixedRotation(rec *Recording, a *b3RecArgs_BodySetFixedRotation) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_BodySetFixedRotation(rec *Recording, a *b3RecArgs_BodySetFixedRotation) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetFixedRotation)
	b3RecWriteArgs_BodySetFixedRotation(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetBullet struct {
	body BodyId
	flag bool
}
func b3RecWriteArgs_BodySetBullet(rec *Recording, a *b3RecArgs_BodySetBullet) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_BodySetBullet(rec *Recording, a *b3RecArgs_BodySetBullet) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetBullet)
	b3RecWriteArgs_BodySetBullet(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodyEnableContactRecycling struct {
	body BodyId
	flag bool
}
func b3RecWriteArgs_BodyEnableContactRecycling(rec *Recording, a *b3RecArgs_BodyEnableContactRecycling) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_BodyEnableContactRecycling(rec *Recording, a *b3RecArgs_BodyEnableContactRecycling) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodyEnableContactRecycling)
	b3RecWriteArgs_BodyEnableContactRecycling(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodyEnableHitEvents struct {
	body BodyId
	flag bool
}
func b3RecWriteArgs_BodyEnableHitEvents(rec *Recording, a *b3RecArgs_BodyEnableHitEvents) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_BodyEnableHitEvents(rec *Recording, a *b3RecArgs_BodyEnableHitEvents) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodyEnableHitEvents)
	b3RecWriteArgs_BodyEnableHitEvents(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodyAllowFastRotation struct {
	body BodyId
	flag bool
}
func b3RecWriteArgs_BodyAllowFastRotation(rec *Recording, a *b3RecArgs_BodyAllowFastRotation) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_BodyAllowFastRotation(rec *Recording, a *b3RecArgs_BodyAllowFastRotation) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodyAllowFastRotation)
	b3RecWriteArgs_BodyAllowFastRotation(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_BodySetSafetyFactor struct {
	body BodyId
	value float32
}
func b3RecWriteArgs_BodySetSafetyFactor(rec *Recording, a *b3RecArgs_BodySetSafetyFactor) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_F32(&rec.buffer, a.value)
}
func b3RecWrite_BodySetSafetyFactor(rec *Recording, a *b3RecArgs_BodySetSafetyFactor) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpBodySetSafetyFactor)
	b3RecWriteArgs_BodySetSafetyFactor(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateSphereShape struct {
	body BodyId
	def ShapeDef
	sphere Sphere
}
func b3RecWriteArgs_CreateSphereShape(rec *Recording, a *b3RecArgs_CreateSphereShape) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_SHAPEDEF(&rec.buffer, a.def)
	b3RecW_SPHERE(&rec.buffer, a.sphere)
}
func b3RecWrite_CreateSphereShape(rec *Recording, a *b3RecArgs_CreateSphereShape) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateSphereShape)
	b3RecWriteArgs_CreateSphereShape(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateSphereShape(rec *Recording, a *b3RecArgs_CreateSphereShape, id ShapeId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateSphereShape)
	b3RecWriteArgs_CreateSphereShape(rec, a)
	b3RecW_SHAPEID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateCapsuleShape struct {
	body BodyId
	def ShapeDef
	capsule Capsule
}
func b3RecWriteArgs_CreateCapsuleShape(rec *Recording, a *b3RecArgs_CreateCapsuleShape) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_SHAPEDEF(&rec.buffer, a.def)
	b3RecW_CAPSULE(&rec.buffer, a.capsule)
}
func b3RecWrite_CreateCapsuleShape(rec *Recording, a *b3RecArgs_CreateCapsuleShape) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateCapsuleShape)
	b3RecWriteArgs_CreateCapsuleShape(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateCapsuleShape(rec *Recording, a *b3RecArgs_CreateCapsuleShape, id ShapeId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateCapsuleShape)
	b3RecWriteArgs_CreateCapsuleShape(rec, a)
	b3RecW_SHAPEID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateHullShape struct {
	body BodyId
	def ShapeDef
	geometryId uint32
}
func b3RecWriteArgs_CreateHullShape(rec *Recording, a *b3RecArgs_CreateHullShape) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_SHAPEDEF(&rec.buffer, a.def)
	b3RecW_GEOMID(&rec.buffer, a.geometryId)
}
func b3RecWrite_CreateHullShape(rec *Recording, a *b3RecArgs_CreateHullShape) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateHullShape)
	b3RecWriteArgs_CreateHullShape(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateHullShape(rec *Recording, a *b3RecArgs_CreateHullShape, id ShapeId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateHullShape)
	b3RecWriteArgs_CreateHullShape(rec, a)
	b3RecW_SHAPEID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateMeshShape struct {
	body BodyId
	def ShapeDef
	geometryId uint32
	scale Vec3
}
func b3RecWriteArgs_CreateMeshShape(rec *Recording, a *b3RecArgs_CreateMeshShape) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_SHAPEDEF(&rec.buffer, a.def)
	b3RecW_GEOMID(&rec.buffer, a.geometryId)
	b3RecW_VEC3(&rec.buffer, a.scale)
}
func b3RecWrite_CreateMeshShape(rec *Recording, a *b3RecArgs_CreateMeshShape) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateMeshShape)
	b3RecWriteArgs_CreateMeshShape(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateMeshShape(rec *Recording, a *b3RecArgs_CreateMeshShape, id ShapeId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateMeshShape)
	b3RecWriteArgs_CreateMeshShape(rec, a)
	b3RecW_SHAPEID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateHeightFieldShape struct {
	body BodyId
	def ShapeDef
	geometryId uint32
}
func b3RecWriteArgs_CreateHeightFieldShape(rec *Recording, a *b3RecArgs_CreateHeightFieldShape) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_SHAPEDEF(&rec.buffer, a.def)
	b3RecW_GEOMID(&rec.buffer, a.geometryId)
}
func b3RecWrite_CreateHeightFieldShape(rec *Recording, a *b3RecArgs_CreateHeightFieldShape) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateHeightFieldShape)
	b3RecWriteArgs_CreateHeightFieldShape(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateHeightFieldShape(rec *Recording, a *b3RecArgs_CreateHeightFieldShape, id ShapeId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateHeightFieldShape)
	b3RecWriteArgs_CreateHeightFieldShape(rec, a)
	b3RecW_SHAPEID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateCompoundShape struct {
	body BodyId
	def ShapeDef
	geometryId uint32
}
func b3RecWriteArgs_CreateCompoundShape(rec *Recording, a *b3RecArgs_CreateCompoundShape) {
	b3RecW_BODYID(&rec.buffer, a.body)
	b3RecW_SHAPEDEF(&rec.buffer, a.def)
	b3RecW_GEOMID(&rec.buffer, a.geometryId)
}
func b3RecWrite_CreateCompoundShape(rec *Recording, a *b3RecArgs_CreateCompoundShape) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateCompoundShape)
	b3RecWriteArgs_CreateCompoundShape(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateCompoundShape(rec *Recording, a *b3RecArgs_CreateCompoundShape, id ShapeId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateCompoundShape)
	b3RecWriteArgs_CreateCompoundShape(rec, a)
	b3RecW_SHAPEID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_DestroyShape struct {
	shape ShapeId
	updateBodyMass bool
}
func b3RecWriteArgs_DestroyShape(rec *Recording, a *b3RecArgs_DestroyShape) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_BOOL(&rec.buffer, a.updateBodyMass)
}
func b3RecWrite_DestroyShape(rec *Recording, a *b3RecArgs_DestroyShape) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDestroyShape)
	b3RecWriteArgs_DestroyShape(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeSetDensity struct {
	shape ShapeId
	density float32
	updateBodyMass bool
}
func b3RecWriteArgs_ShapeSetDensity(rec *Recording, a *b3RecArgs_ShapeSetDensity) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_F32(&rec.buffer, a.density)
	b3RecW_BOOL(&rec.buffer, a.updateBodyMass)
}
func b3RecWrite_ShapeSetDensity(rec *Recording, a *b3RecArgs_ShapeSetDensity) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeSetDensity)
	b3RecWriteArgs_ShapeSetDensity(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeSetFriction struct {
	shape ShapeId
	friction float32
}
func b3RecWriteArgs_ShapeSetFriction(rec *Recording, a *b3RecArgs_ShapeSetFriction) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_F32(&rec.buffer, a.friction)
}
func b3RecWrite_ShapeSetFriction(rec *Recording, a *b3RecArgs_ShapeSetFriction) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeSetFriction)
	b3RecWriteArgs_ShapeSetFriction(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeSetRestitution struct {
	shape ShapeId
	restitution float32
}
func b3RecWriteArgs_ShapeSetRestitution(rec *Recording, a *b3RecArgs_ShapeSetRestitution) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_F32(&rec.buffer, a.restitution)
}
func b3RecWrite_ShapeSetRestitution(rec *Recording, a *b3RecArgs_ShapeSetRestitution) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeSetRestitution)
	b3RecWriteArgs_ShapeSetRestitution(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeSetSurfaceMaterial struct {
	shape ShapeId
	material SurfaceMaterial
}
func b3RecWriteArgs_ShapeSetSurfaceMaterial(rec *Recording, a *b3RecArgs_ShapeSetSurfaceMaterial) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_MATERIAL(&rec.buffer, a.material)
}
func b3RecWrite_ShapeSetSurfaceMaterial(rec *Recording, a *b3RecArgs_ShapeSetSurfaceMaterial) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeSetSurfaceMaterial)
	b3RecWriteArgs_ShapeSetSurfaceMaterial(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeSetFilter struct {
	shape ShapeId
	filter Filter
	invokeContacts bool
}
func b3RecWriteArgs_ShapeSetFilter(rec *Recording, a *b3RecArgs_ShapeSetFilter) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_FILTER(&rec.buffer, a.filter)
	b3RecW_BOOL(&rec.buffer, a.invokeContacts)
}
func b3RecWrite_ShapeSetFilter(rec *Recording, a *b3RecArgs_ShapeSetFilter) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeSetFilter)
	b3RecWriteArgs_ShapeSetFilter(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeEnableSensorEvents struct {
	shape ShapeId
	flag bool
}
func b3RecWriteArgs_ShapeEnableSensorEvents(rec *Recording, a *b3RecArgs_ShapeEnableSensorEvents) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_ShapeEnableSensorEvents(rec *Recording, a *b3RecArgs_ShapeEnableSensorEvents) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeEnableSensorEvents)
	b3RecWriteArgs_ShapeEnableSensorEvents(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeEnableContactEvents struct {
	shape ShapeId
	flag bool
}
func b3RecWriteArgs_ShapeEnableContactEvents(rec *Recording, a *b3RecArgs_ShapeEnableContactEvents) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_ShapeEnableContactEvents(rec *Recording, a *b3RecArgs_ShapeEnableContactEvents) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeEnableContactEvents)
	b3RecWriteArgs_ShapeEnableContactEvents(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeEnablePreSolveEvents struct {
	shape ShapeId
	flag bool
}
func b3RecWriteArgs_ShapeEnablePreSolveEvents(rec *Recording, a *b3RecArgs_ShapeEnablePreSolveEvents) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_ShapeEnablePreSolveEvents(rec *Recording, a *b3RecArgs_ShapeEnablePreSolveEvents) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeEnablePreSolveEvents)
	b3RecWriteArgs_ShapeEnablePreSolveEvents(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeEnableHitEvents struct {
	shape ShapeId
	flag bool
}
func b3RecWriteArgs_ShapeEnableHitEvents(rec *Recording, a *b3RecArgs_ShapeEnableHitEvents) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_ShapeEnableHitEvents(rec *Recording, a *b3RecArgs_ShapeEnableHitEvents) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeEnableHitEvents)
	b3RecWriteArgs_ShapeEnableHitEvents(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeSetSphere struct {
	shape ShapeId
	sphere Sphere
}
func b3RecWriteArgs_ShapeSetSphere(rec *Recording, a *b3RecArgs_ShapeSetSphere) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_SPHERE(&rec.buffer, a.sphere)
}
func b3RecWrite_ShapeSetSphere(rec *Recording, a *b3RecArgs_ShapeSetSphere) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeSetSphere)
	b3RecWriteArgs_ShapeSetSphere(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeSetCapsule struct {
	shape ShapeId
	capsule Capsule
}
func b3RecWriteArgs_ShapeSetCapsule(rec *Recording, a *b3RecArgs_ShapeSetCapsule) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_CAPSULE(&rec.buffer, a.capsule)
}
func b3RecWrite_ShapeSetCapsule(rec *Recording, a *b3RecArgs_ShapeSetCapsule) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeSetCapsule)
	b3RecWriteArgs_ShapeSetCapsule(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeApplyWind struct {
	shape ShapeId
	wind Vec3
	drag float32
	lift float32
	maxSpeed float32
	wake bool
}
func b3RecWriteArgs_ShapeApplyWind(rec *Recording, a *b3RecArgs_ShapeApplyWind) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_VEC3(&rec.buffer, a.wind)
	b3RecW_F32(&rec.buffer, a.drag)
	b3RecW_F32(&rec.buffer, a.lift)
	b3RecW_F32(&rec.buffer, a.maxSpeed)
	b3RecW_BOOL(&rec.buffer, a.wake)
}
func b3RecWrite_ShapeApplyWind(rec *Recording, a *b3RecArgs_ShapeApplyWind) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeApplyWind)
	b3RecWriteArgs_ShapeApplyWind(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeSetName struct {
	shape ShapeId
	name string
}
func b3RecWriteArgs_ShapeSetName(rec *Recording, a *b3RecArgs_ShapeSetName) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_STR(&rec.buffer, a.name)
}
func b3RecWrite_ShapeSetName(rec *Recording, a *b3RecArgs_ShapeSetName) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeSetName)
	b3RecWriteArgs_ShapeSetName(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeSetMeshMaterial struct {
	shape ShapeId
	material SurfaceMaterial
	index int32
}
func b3RecWriteArgs_ShapeSetMeshMaterial(rec *Recording, a *b3RecArgs_ShapeSetMeshMaterial) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_MATERIAL(&rec.buffer, a.material)
	b3RecW_I32(&rec.buffer, a.index)
}
func b3RecWrite_ShapeSetMeshMaterial(rec *Recording, a *b3RecArgs_ShapeSetMeshMaterial) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeSetMeshMaterial)
	b3RecWriteArgs_ShapeSetMeshMaterial(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeSetHull struct {
	shape ShapeId
	geometryId uint32
}
func b3RecWriteArgs_ShapeSetHull(rec *Recording, a *b3RecArgs_ShapeSetHull) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_GEOMID(&rec.buffer, a.geometryId)
}
func b3RecWrite_ShapeSetHull(rec *Recording, a *b3RecArgs_ShapeSetHull) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeSetHull)
	b3RecWriteArgs_ShapeSetHull(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ShapeSetMesh struct {
	shape ShapeId
	geometryId uint32
	scale Vec3
}
func b3RecWriteArgs_ShapeSetMesh(rec *Recording, a *b3RecArgs_ShapeSetMesh) {
	b3RecW_SHAPEID(&rec.buffer, a.shape)
	b3RecW_GEOMID(&rec.buffer, a.geometryId)
	b3RecW_VEC3(&rec.buffer, a.scale)
}
func b3RecWrite_ShapeSetMesh(rec *Recording, a *b3RecArgs_ShapeSetMesh) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpShapeSetMesh)
	b3RecWriteArgs_ShapeSetMesh(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateParallelJoint struct {
	world WorldId
	def ParallelJointDef
}
func b3RecWriteArgs_CreateParallelJoint(rec *Recording, a *b3RecArgs_CreateParallelJoint) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_PARALLELJOINTDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreateParallelJoint(rec *Recording, a *b3RecArgs_CreateParallelJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateParallelJoint)
	b3RecWriteArgs_CreateParallelJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateParallelJoint(rec *Recording, a *b3RecArgs_CreateParallelJoint, id JointId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateParallelJoint)
	b3RecWriteArgs_CreateParallelJoint(rec, a)
	b3RecW_JOINTID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateDistanceJoint struct {
	world WorldId
	def DistanceJointDef
}
func b3RecWriteArgs_CreateDistanceJoint(rec *Recording, a *b3RecArgs_CreateDistanceJoint) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_DISTANCEJOINTDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreateDistanceJoint(rec *Recording, a *b3RecArgs_CreateDistanceJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateDistanceJoint)
	b3RecWriteArgs_CreateDistanceJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateDistanceJoint(rec *Recording, a *b3RecArgs_CreateDistanceJoint, id JointId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateDistanceJoint)
	b3RecWriteArgs_CreateDistanceJoint(rec, a)
	b3RecW_JOINTID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateFilterJoint struct {
	world WorldId
	def FilterJointDef
}
func b3RecWriteArgs_CreateFilterJoint(rec *Recording, a *b3RecArgs_CreateFilterJoint) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_FILTERJOINTDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreateFilterJoint(rec *Recording, a *b3RecArgs_CreateFilterJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateFilterJoint)
	b3RecWriteArgs_CreateFilterJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateFilterJoint(rec *Recording, a *b3RecArgs_CreateFilterJoint, id JointId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateFilterJoint)
	b3RecWriteArgs_CreateFilterJoint(rec, a)
	b3RecW_JOINTID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateMotorJoint struct {
	world WorldId
	def MotorJointDef
}
func b3RecWriteArgs_CreateMotorJoint(rec *Recording, a *b3RecArgs_CreateMotorJoint) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_MOTORJOINTDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreateMotorJoint(rec *Recording, a *b3RecArgs_CreateMotorJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateMotorJoint)
	b3RecWriteArgs_CreateMotorJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateMotorJoint(rec *Recording, a *b3RecArgs_CreateMotorJoint, id JointId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateMotorJoint)
	b3RecWriteArgs_CreateMotorJoint(rec, a)
	b3RecW_JOINTID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreatePrismaticJoint struct {
	world WorldId
	def PrismaticJointDef
}
func b3RecWriteArgs_CreatePrismaticJoint(rec *Recording, a *b3RecArgs_CreatePrismaticJoint) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_PRISMATICJOINTDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreatePrismaticJoint(rec *Recording, a *b3RecArgs_CreatePrismaticJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreatePrismaticJoint)
	b3RecWriteArgs_CreatePrismaticJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreatePrismaticJoint(rec *Recording, a *b3RecArgs_CreatePrismaticJoint, id JointId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreatePrismaticJoint)
	b3RecWriteArgs_CreatePrismaticJoint(rec, a)
	b3RecW_JOINTID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateRevoluteJoint struct {
	world WorldId
	def RevoluteJointDef
}
func b3RecWriteArgs_CreateRevoluteJoint(rec *Recording, a *b3RecArgs_CreateRevoluteJoint) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_REVOLUTEJOINTDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreateRevoluteJoint(rec *Recording, a *b3RecArgs_CreateRevoluteJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateRevoluteJoint)
	b3RecWriteArgs_CreateRevoluteJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateRevoluteJoint(rec *Recording, a *b3RecArgs_CreateRevoluteJoint, id JointId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateRevoluteJoint)
	b3RecWriteArgs_CreateRevoluteJoint(rec, a)
	b3RecW_JOINTID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateSphericalJoint struct {
	world WorldId
	def SphericalJointDef
}
func b3RecWriteArgs_CreateSphericalJoint(rec *Recording, a *b3RecArgs_CreateSphericalJoint) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_SPHERICALJOINTDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreateSphericalJoint(rec *Recording, a *b3RecArgs_CreateSphericalJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateSphericalJoint)
	b3RecWriteArgs_CreateSphericalJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateSphericalJoint(rec *Recording, a *b3RecArgs_CreateSphericalJoint, id JointId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateSphericalJoint)
	b3RecWriteArgs_CreateSphericalJoint(rec, a)
	b3RecW_JOINTID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateWeldJoint struct {
	world WorldId
	def WeldJointDef
}
func b3RecWriteArgs_CreateWeldJoint(rec *Recording, a *b3RecArgs_CreateWeldJoint) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_WELDJOINTDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreateWeldJoint(rec *Recording, a *b3RecArgs_CreateWeldJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateWeldJoint)
	b3RecWriteArgs_CreateWeldJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateWeldJoint(rec *Recording, a *b3RecArgs_CreateWeldJoint, id JointId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateWeldJoint)
	b3RecWriteArgs_CreateWeldJoint(rec, a)
	b3RecW_JOINTID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateWheelJoint struct {
	world WorldId
	def WheelJointDef
}
func b3RecWriteArgs_CreateWheelJoint(rec *Recording, a *b3RecArgs_CreateWheelJoint) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_WHEELJOINTDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreateWheelJoint(rec *Recording, a *b3RecArgs_CreateWheelJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateWheelJoint)
	b3RecWriteArgs_CreateWheelJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateWheelJoint(rec *Recording, a *b3RecArgs_CreateWheelJoint, id JointId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateWheelJoint)
	b3RecWriteArgs_CreateWheelJoint(rec, a)
	b3RecW_JOINTID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_DestroyJoint struct {
	joint JointId
	wakeAttached bool
}
func b3RecWriteArgs_DestroyJoint(rec *Recording, a *b3RecArgs_DestroyJoint) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.wakeAttached)
}
func b3RecWrite_DestroyJoint(rec *Recording, a *b3RecArgs_DestroyJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDestroyJoint)
	b3RecWriteArgs_DestroyJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_JointSetLocalFrameA struct {
	joint JointId
	localFrame Transform
}
func b3RecWriteArgs_JointSetLocalFrameA(rec *Recording, a *b3RecArgs_JointSetLocalFrameA) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_TRANSFORM(&rec.buffer, a.localFrame)
}
func b3RecWrite_JointSetLocalFrameA(rec *Recording, a *b3RecArgs_JointSetLocalFrameA) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpJointSetLocalFrameA)
	b3RecWriteArgs_JointSetLocalFrameA(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_JointSetLocalFrameB struct {
	joint JointId
	localFrame Transform
}
func b3RecWriteArgs_JointSetLocalFrameB(rec *Recording, a *b3RecArgs_JointSetLocalFrameB) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_TRANSFORM(&rec.buffer, a.localFrame)
}
func b3RecWrite_JointSetLocalFrameB(rec *Recording, a *b3RecArgs_JointSetLocalFrameB) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpJointSetLocalFrameB)
	b3RecWriteArgs_JointSetLocalFrameB(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_JointSetCollideConnected struct {
	joint JointId
	shouldCollide bool
}
func b3RecWriteArgs_JointSetCollideConnected(rec *Recording, a *b3RecArgs_JointSetCollideConnected) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.shouldCollide)
}
func b3RecWrite_JointSetCollideConnected(rec *Recording, a *b3RecArgs_JointSetCollideConnected) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpJointSetCollideConnected)
	b3RecWriteArgs_JointSetCollideConnected(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_JointWakeBodies struct {
	joint JointId
}
func b3RecWriteArgs_JointWakeBodies(rec *Recording, a *b3RecArgs_JointWakeBodies) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
}
func b3RecWrite_JointWakeBodies(rec *Recording, a *b3RecArgs_JointWakeBodies) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpJointWakeBodies)
	b3RecWriteArgs_JointWakeBodies(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_JointSetConstraintTuning struct {
	joint JointId
	hertz float32
	dampingRatio float32
}
func b3RecWriteArgs_JointSetConstraintTuning(rec *Recording, a *b3RecArgs_JointSetConstraintTuning) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.hertz)
	b3RecW_F32(&rec.buffer, a.dampingRatio)
}
func b3RecWrite_JointSetConstraintTuning(rec *Recording, a *b3RecArgs_JointSetConstraintTuning) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpJointSetConstraintTuning)
	b3RecWriteArgs_JointSetConstraintTuning(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_JointSetForceThreshold struct {
	joint JointId
	threshold float32
}
func b3RecWriteArgs_JointSetForceThreshold(rec *Recording, a *b3RecArgs_JointSetForceThreshold) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.threshold)
}
func b3RecWrite_JointSetForceThreshold(rec *Recording, a *b3RecArgs_JointSetForceThreshold) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpJointSetForceThreshold)
	b3RecWriteArgs_JointSetForceThreshold(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_JointSetTorqueThreshold struct {
	joint JointId
	threshold float32
}
func b3RecWriteArgs_JointSetTorqueThreshold(rec *Recording, a *b3RecArgs_JointSetTorqueThreshold) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.threshold)
}
func b3RecWrite_JointSetTorqueThreshold(rec *Recording, a *b3RecArgs_JointSetTorqueThreshold) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpJointSetTorqueThreshold)
	b3RecWriteArgs_JointSetTorqueThreshold(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ParallelJointSetSpringHertz struct {
	joint JointId
	hertz float32
}
func b3RecWriteArgs_ParallelJointSetSpringHertz(rec *Recording, a *b3RecArgs_ParallelJointSetSpringHertz) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.hertz)
}
func b3RecWrite_ParallelJointSetSpringHertz(rec *Recording, a *b3RecArgs_ParallelJointSetSpringHertz) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpParallelJointSetSpringHertz)
	b3RecWriteArgs_ParallelJointSetSpringHertz(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ParallelJointSetSpringDampingRatio struct {
	joint JointId
	dampingRatio float32
}
func b3RecWriteArgs_ParallelJointSetSpringDampingRatio(rec *Recording, a *b3RecArgs_ParallelJointSetSpringDampingRatio) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.dampingRatio)
}
func b3RecWrite_ParallelJointSetSpringDampingRatio(rec *Recording, a *b3RecArgs_ParallelJointSetSpringDampingRatio) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpParallelJointSetSpringDampingRatio)
	b3RecWriteArgs_ParallelJointSetSpringDampingRatio(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_ParallelJointSetMaxTorque struct {
	joint JointId
	maxTorque float32
}
func b3RecWriteArgs_ParallelJointSetMaxTorque(rec *Recording, a *b3RecArgs_ParallelJointSetMaxTorque) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.maxTorque)
}
func b3RecWrite_ParallelJointSetMaxTorque(rec *Recording, a *b3RecArgs_ParallelJointSetMaxTorque) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpParallelJointSetMaxTorque)
	b3RecWriteArgs_ParallelJointSetMaxTorque(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_DistanceJointSetLength struct {
	joint JointId
	length float32
}
func b3RecWriteArgs_DistanceJointSetLength(rec *Recording, a *b3RecArgs_DistanceJointSetLength) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.length)
}
func b3RecWrite_DistanceJointSetLength(rec *Recording, a *b3RecArgs_DistanceJointSetLength) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDistanceJointSetLength)
	b3RecWriteArgs_DistanceJointSetLength(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_DistanceJointEnableSpring struct {
	joint JointId
	enableSpring bool
}
func b3RecWriteArgs_DistanceJointEnableSpring(rec *Recording, a *b3RecArgs_DistanceJointEnableSpring) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.enableSpring)
}
func b3RecWrite_DistanceJointEnableSpring(rec *Recording, a *b3RecArgs_DistanceJointEnableSpring) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDistanceJointEnableSpring)
	b3RecWriteArgs_DistanceJointEnableSpring(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_DistanceJointSetSpringForceRange struct {
	joint JointId
	lowerForce float32
	upperForce float32
}
func b3RecWriteArgs_DistanceJointSetSpringForceRange(rec *Recording, a *b3RecArgs_DistanceJointSetSpringForceRange) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.lowerForce)
	b3RecW_F32(&rec.buffer, a.upperForce)
}
func b3RecWrite_DistanceJointSetSpringForceRange(rec *Recording, a *b3RecArgs_DistanceJointSetSpringForceRange) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDistanceJointSetSpringForceRange)
	b3RecWriteArgs_DistanceJointSetSpringForceRange(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_DistanceJointSetSpringHertz struct {
	joint JointId
	hertz float32
}
func b3RecWriteArgs_DistanceJointSetSpringHertz(rec *Recording, a *b3RecArgs_DistanceJointSetSpringHertz) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.hertz)
}
func b3RecWrite_DistanceJointSetSpringHertz(rec *Recording, a *b3RecArgs_DistanceJointSetSpringHertz) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDistanceJointSetSpringHertz)
	b3RecWriteArgs_DistanceJointSetSpringHertz(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_DistanceJointSetSpringDampingRatio struct {
	joint JointId
	dampingRatio float32
}
func b3RecWriteArgs_DistanceJointSetSpringDampingRatio(rec *Recording, a *b3RecArgs_DistanceJointSetSpringDampingRatio) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.dampingRatio)
}
func b3RecWrite_DistanceJointSetSpringDampingRatio(rec *Recording, a *b3RecArgs_DistanceJointSetSpringDampingRatio) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDistanceJointSetSpringDampingRatio)
	b3RecWriteArgs_DistanceJointSetSpringDampingRatio(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_DistanceJointEnableLimit struct {
	joint JointId
	enableLimit bool
}
func b3RecWriteArgs_DistanceJointEnableLimit(rec *Recording, a *b3RecArgs_DistanceJointEnableLimit) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.enableLimit)
}
func b3RecWrite_DistanceJointEnableLimit(rec *Recording, a *b3RecArgs_DistanceJointEnableLimit) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDistanceJointEnableLimit)
	b3RecWriteArgs_DistanceJointEnableLimit(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_DistanceJointSetLengthRange struct {
	joint JointId
	minLength float32
	maxLength float32
}
func b3RecWriteArgs_DistanceJointSetLengthRange(rec *Recording, a *b3RecArgs_DistanceJointSetLengthRange) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.minLength)
	b3RecW_F32(&rec.buffer, a.maxLength)
}
func b3RecWrite_DistanceJointSetLengthRange(rec *Recording, a *b3RecArgs_DistanceJointSetLengthRange) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDistanceJointSetLengthRange)
	b3RecWriteArgs_DistanceJointSetLengthRange(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_DistanceJointEnableMotor struct {
	joint JointId
	enableMotor bool
}
func b3RecWriteArgs_DistanceJointEnableMotor(rec *Recording, a *b3RecArgs_DistanceJointEnableMotor) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.enableMotor)
}
func b3RecWrite_DistanceJointEnableMotor(rec *Recording, a *b3RecArgs_DistanceJointEnableMotor) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDistanceJointEnableMotor)
	b3RecWriteArgs_DistanceJointEnableMotor(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_DistanceJointSetMotorSpeed struct {
	joint JointId
	motorSpeed float32
}
func b3RecWriteArgs_DistanceJointSetMotorSpeed(rec *Recording, a *b3RecArgs_DistanceJointSetMotorSpeed) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.motorSpeed)
}
func b3RecWrite_DistanceJointSetMotorSpeed(rec *Recording, a *b3RecArgs_DistanceJointSetMotorSpeed) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDistanceJointSetMotorSpeed)
	b3RecWriteArgs_DistanceJointSetMotorSpeed(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_DistanceJointSetMaxMotorForce struct {
	joint JointId
	force float32
}
func b3RecWriteArgs_DistanceJointSetMaxMotorForce(rec *Recording, a *b3RecArgs_DistanceJointSetMaxMotorForce) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.force)
}
func b3RecWrite_DistanceJointSetMaxMotorForce(rec *Recording, a *b3RecArgs_DistanceJointSetMaxMotorForce) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpDistanceJointSetMaxMotorForce)
	b3RecWriteArgs_DistanceJointSetMaxMotorForce(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MotorJointSetLinearVelocity struct {
	joint JointId
	velocity Vec3
}
func b3RecWriteArgs_MotorJointSetLinearVelocity(rec *Recording, a *b3RecArgs_MotorJointSetLinearVelocity) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_VEC3(&rec.buffer, a.velocity)
}
func b3RecWrite_MotorJointSetLinearVelocity(rec *Recording, a *b3RecArgs_MotorJointSetLinearVelocity) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMotorJointSetLinearVelocity)
	b3RecWriteArgs_MotorJointSetLinearVelocity(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MotorJointSetAngularVelocity struct {
	joint JointId
	velocity Vec3
}
func b3RecWriteArgs_MotorJointSetAngularVelocity(rec *Recording, a *b3RecArgs_MotorJointSetAngularVelocity) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_VEC3(&rec.buffer, a.velocity)
}
func b3RecWrite_MotorJointSetAngularVelocity(rec *Recording, a *b3RecArgs_MotorJointSetAngularVelocity) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMotorJointSetAngularVelocity)
	b3RecWriteArgs_MotorJointSetAngularVelocity(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MotorJointSetMaxVelocityForce struct {
	joint JointId
	maxForce float32
}
func b3RecWriteArgs_MotorJointSetMaxVelocityForce(rec *Recording, a *b3RecArgs_MotorJointSetMaxVelocityForce) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.maxForce)
}
func b3RecWrite_MotorJointSetMaxVelocityForce(rec *Recording, a *b3RecArgs_MotorJointSetMaxVelocityForce) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMotorJointSetMaxVelocityForce)
	b3RecWriteArgs_MotorJointSetMaxVelocityForce(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MotorJointSetMaxVelocityTorque struct {
	joint JointId
	maxTorque float32
}
func b3RecWriteArgs_MotorJointSetMaxVelocityTorque(rec *Recording, a *b3RecArgs_MotorJointSetMaxVelocityTorque) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.maxTorque)
}
func b3RecWrite_MotorJointSetMaxVelocityTorque(rec *Recording, a *b3RecArgs_MotorJointSetMaxVelocityTorque) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMotorJointSetMaxVelocityTorque)
	b3RecWriteArgs_MotorJointSetMaxVelocityTorque(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MotorJointSetLinearHertz struct {
	joint JointId
	hertz float32
}
func b3RecWriteArgs_MotorJointSetLinearHertz(rec *Recording, a *b3RecArgs_MotorJointSetLinearHertz) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.hertz)
}
func b3RecWrite_MotorJointSetLinearHertz(rec *Recording, a *b3RecArgs_MotorJointSetLinearHertz) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMotorJointSetLinearHertz)
	b3RecWriteArgs_MotorJointSetLinearHertz(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MotorJointSetLinearDampingRatio struct {
	joint JointId
	damping float32
}
func b3RecWriteArgs_MotorJointSetLinearDampingRatio(rec *Recording, a *b3RecArgs_MotorJointSetLinearDampingRatio) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.damping)
}
func b3RecWrite_MotorJointSetLinearDampingRatio(rec *Recording, a *b3RecArgs_MotorJointSetLinearDampingRatio) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMotorJointSetLinearDampingRatio)
	b3RecWriteArgs_MotorJointSetLinearDampingRatio(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MotorJointSetAngularHertz struct {
	joint JointId
	hertz float32
}
func b3RecWriteArgs_MotorJointSetAngularHertz(rec *Recording, a *b3RecArgs_MotorJointSetAngularHertz) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.hertz)
}
func b3RecWrite_MotorJointSetAngularHertz(rec *Recording, a *b3RecArgs_MotorJointSetAngularHertz) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMotorJointSetAngularHertz)
	b3RecWriteArgs_MotorJointSetAngularHertz(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MotorJointSetAngularDampingRatio struct {
	joint JointId
	damping float32
}
func b3RecWriteArgs_MotorJointSetAngularDampingRatio(rec *Recording, a *b3RecArgs_MotorJointSetAngularDampingRatio) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.damping)
}
func b3RecWrite_MotorJointSetAngularDampingRatio(rec *Recording, a *b3RecArgs_MotorJointSetAngularDampingRatio) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMotorJointSetAngularDampingRatio)
	b3RecWriteArgs_MotorJointSetAngularDampingRatio(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MotorJointSetMaxSpringForce struct {
	joint JointId
	maxForce float32
}
func b3RecWriteArgs_MotorJointSetMaxSpringForce(rec *Recording, a *b3RecArgs_MotorJointSetMaxSpringForce) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.maxForce)
}
func b3RecWrite_MotorJointSetMaxSpringForce(rec *Recording, a *b3RecArgs_MotorJointSetMaxSpringForce) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMotorJointSetMaxSpringForce)
	b3RecWriteArgs_MotorJointSetMaxSpringForce(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MotorJointSetMaxSpringTorque struct {
	joint JointId
	maxTorque float32
}
func b3RecWriteArgs_MotorJointSetMaxSpringTorque(rec *Recording, a *b3RecArgs_MotorJointSetMaxSpringTorque) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.maxTorque)
}
func b3RecWrite_MotorJointSetMaxSpringTorque(rec *Recording, a *b3RecArgs_MotorJointSetMaxSpringTorque) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMotorJointSetMaxSpringTorque)
	b3RecWriteArgs_MotorJointSetMaxSpringTorque(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PrismaticJointEnableSpring struct {
	joint JointId
	enableSpring bool
}
func b3RecWriteArgs_PrismaticJointEnableSpring(rec *Recording, a *b3RecArgs_PrismaticJointEnableSpring) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.enableSpring)
}
func b3RecWrite_PrismaticJointEnableSpring(rec *Recording, a *b3RecArgs_PrismaticJointEnableSpring) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPrismaticJointEnableSpring)
	b3RecWriteArgs_PrismaticJointEnableSpring(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PrismaticJointSetSpringHertz struct {
	joint JointId
	hertz float32
}
func b3RecWriteArgs_PrismaticJointSetSpringHertz(rec *Recording, a *b3RecArgs_PrismaticJointSetSpringHertz) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.hertz)
}
func b3RecWrite_PrismaticJointSetSpringHertz(rec *Recording, a *b3RecArgs_PrismaticJointSetSpringHertz) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPrismaticJointSetSpringHertz)
	b3RecWriteArgs_PrismaticJointSetSpringHertz(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PrismaticJointSetSpringDampingRatio struct {
	joint JointId
	dampingRatio float32
}
func b3RecWriteArgs_PrismaticJointSetSpringDampingRatio(rec *Recording, a *b3RecArgs_PrismaticJointSetSpringDampingRatio) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.dampingRatio)
}
func b3RecWrite_PrismaticJointSetSpringDampingRatio(rec *Recording, a *b3RecArgs_PrismaticJointSetSpringDampingRatio) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPrismaticJointSetSpringDampingRatio)
	b3RecWriteArgs_PrismaticJointSetSpringDampingRatio(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PrismaticJointSetTargetTranslation struct {
	joint JointId
	translation float32
}
func b3RecWriteArgs_PrismaticJointSetTargetTranslation(rec *Recording, a *b3RecArgs_PrismaticJointSetTargetTranslation) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.translation)
}
func b3RecWrite_PrismaticJointSetTargetTranslation(rec *Recording, a *b3RecArgs_PrismaticJointSetTargetTranslation) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPrismaticJointSetTargetTranslation)
	b3RecWriteArgs_PrismaticJointSetTargetTranslation(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PrismaticJointEnableLimit struct {
	joint JointId
	enableLimit bool
}
func b3RecWriteArgs_PrismaticJointEnableLimit(rec *Recording, a *b3RecArgs_PrismaticJointEnableLimit) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.enableLimit)
}
func b3RecWrite_PrismaticJointEnableLimit(rec *Recording, a *b3RecArgs_PrismaticJointEnableLimit) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPrismaticJointEnableLimit)
	b3RecWriteArgs_PrismaticJointEnableLimit(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PrismaticJointSetLimits struct {
	joint JointId
	lower float32
	upper float32
}
func b3RecWriteArgs_PrismaticJointSetLimits(rec *Recording, a *b3RecArgs_PrismaticJointSetLimits) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.lower)
	b3RecW_F32(&rec.buffer, a.upper)
}
func b3RecWrite_PrismaticJointSetLimits(rec *Recording, a *b3RecArgs_PrismaticJointSetLimits) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPrismaticJointSetLimits)
	b3RecWriteArgs_PrismaticJointSetLimits(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PrismaticJointEnableMotor struct {
	joint JointId
	enableMotor bool
}
func b3RecWriteArgs_PrismaticJointEnableMotor(rec *Recording, a *b3RecArgs_PrismaticJointEnableMotor) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.enableMotor)
}
func b3RecWrite_PrismaticJointEnableMotor(rec *Recording, a *b3RecArgs_PrismaticJointEnableMotor) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPrismaticJointEnableMotor)
	b3RecWriteArgs_PrismaticJointEnableMotor(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PrismaticJointSetMotorSpeed struct {
	joint JointId
	motorSpeed float32
}
func b3RecWriteArgs_PrismaticJointSetMotorSpeed(rec *Recording, a *b3RecArgs_PrismaticJointSetMotorSpeed) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.motorSpeed)
}
func b3RecWrite_PrismaticJointSetMotorSpeed(rec *Recording, a *b3RecArgs_PrismaticJointSetMotorSpeed) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPrismaticJointSetMotorSpeed)
	b3RecWriteArgs_PrismaticJointSetMotorSpeed(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PrismaticJointSetMaxMotorForce struct {
	joint JointId
	force float32
}
func b3RecWriteArgs_PrismaticJointSetMaxMotorForce(rec *Recording, a *b3RecArgs_PrismaticJointSetMaxMotorForce) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.force)
}
func b3RecWrite_PrismaticJointSetMaxMotorForce(rec *Recording, a *b3RecArgs_PrismaticJointSetMaxMotorForce) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPrismaticJointSetMaxMotorForce)
	b3RecWriteArgs_PrismaticJointSetMaxMotorForce(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_RevoluteJointEnableSpring struct {
	joint JointId
	enableSpring bool
}
func b3RecWriteArgs_RevoluteJointEnableSpring(rec *Recording, a *b3RecArgs_RevoluteJointEnableSpring) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.enableSpring)
}
func b3RecWrite_RevoluteJointEnableSpring(rec *Recording, a *b3RecArgs_RevoluteJointEnableSpring) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpRevoluteJointEnableSpring)
	b3RecWriteArgs_RevoluteJointEnableSpring(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_RevoluteJointSetSpringHertz struct {
	joint JointId
	hertz float32
}
func b3RecWriteArgs_RevoluteJointSetSpringHertz(rec *Recording, a *b3RecArgs_RevoluteJointSetSpringHertz) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.hertz)
}
func b3RecWrite_RevoluteJointSetSpringHertz(rec *Recording, a *b3RecArgs_RevoluteJointSetSpringHertz) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpRevoluteJointSetSpringHertz)
	b3RecWriteArgs_RevoluteJointSetSpringHertz(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_RevoluteJointSetSpringDampingRatio struct {
	joint JointId
	dampingRatio float32
}
func b3RecWriteArgs_RevoluteJointSetSpringDampingRatio(rec *Recording, a *b3RecArgs_RevoluteJointSetSpringDampingRatio) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.dampingRatio)
}
func b3RecWrite_RevoluteJointSetSpringDampingRatio(rec *Recording, a *b3RecArgs_RevoluteJointSetSpringDampingRatio) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpRevoluteJointSetSpringDampingRatio)
	b3RecWriteArgs_RevoluteJointSetSpringDampingRatio(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_RevoluteJointSetTargetAngle struct {
	joint JointId
	angle float32
}
func b3RecWriteArgs_RevoluteJointSetTargetAngle(rec *Recording, a *b3RecArgs_RevoluteJointSetTargetAngle) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.angle)
}
func b3RecWrite_RevoluteJointSetTargetAngle(rec *Recording, a *b3RecArgs_RevoluteJointSetTargetAngle) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpRevoluteJointSetTargetAngle)
	b3RecWriteArgs_RevoluteJointSetTargetAngle(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_RevoluteJointEnableLimit struct {
	joint JointId
	enableLimit bool
}
func b3RecWriteArgs_RevoluteJointEnableLimit(rec *Recording, a *b3RecArgs_RevoluteJointEnableLimit) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.enableLimit)
}
func b3RecWrite_RevoluteJointEnableLimit(rec *Recording, a *b3RecArgs_RevoluteJointEnableLimit) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpRevoluteJointEnableLimit)
	b3RecWriteArgs_RevoluteJointEnableLimit(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_RevoluteJointSetLimits struct {
	joint JointId
	lower float32
	upper float32
}
func b3RecWriteArgs_RevoluteJointSetLimits(rec *Recording, a *b3RecArgs_RevoluteJointSetLimits) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.lower)
	b3RecW_F32(&rec.buffer, a.upper)
}
func b3RecWrite_RevoluteJointSetLimits(rec *Recording, a *b3RecArgs_RevoluteJointSetLimits) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpRevoluteJointSetLimits)
	b3RecWriteArgs_RevoluteJointSetLimits(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_RevoluteJointEnableMotor struct {
	joint JointId
	enableMotor bool
}
func b3RecWriteArgs_RevoluteJointEnableMotor(rec *Recording, a *b3RecArgs_RevoluteJointEnableMotor) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.enableMotor)
}
func b3RecWrite_RevoluteJointEnableMotor(rec *Recording, a *b3RecArgs_RevoluteJointEnableMotor) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpRevoluteJointEnableMotor)
	b3RecWriteArgs_RevoluteJointEnableMotor(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_RevoluteJointSetMotorSpeed struct {
	joint JointId
	motorSpeed float32
}
func b3RecWriteArgs_RevoluteJointSetMotorSpeed(rec *Recording, a *b3RecArgs_RevoluteJointSetMotorSpeed) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.motorSpeed)
}
func b3RecWrite_RevoluteJointSetMotorSpeed(rec *Recording, a *b3RecArgs_RevoluteJointSetMotorSpeed) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpRevoluteJointSetMotorSpeed)
	b3RecWriteArgs_RevoluteJointSetMotorSpeed(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_RevoluteJointSetMaxMotorTorque struct {
	joint JointId
	torque float32
}
func b3RecWriteArgs_RevoluteJointSetMaxMotorTorque(rec *Recording, a *b3RecArgs_RevoluteJointSetMaxMotorTorque) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.torque)
}
func b3RecWrite_RevoluteJointSetMaxMotorTorque(rec *Recording, a *b3RecArgs_RevoluteJointSetMaxMotorTorque) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpRevoluteJointSetMaxMotorTorque)
	b3RecWriteArgs_RevoluteJointSetMaxMotorTorque(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_SphericalJointEnableConeLimit struct {
	joint JointId
	enableLimit bool
}
func b3RecWriteArgs_SphericalJointEnableConeLimit(rec *Recording, a *b3RecArgs_SphericalJointEnableConeLimit) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.enableLimit)
}
func b3RecWrite_SphericalJointEnableConeLimit(rec *Recording, a *b3RecArgs_SphericalJointEnableConeLimit) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpSphericalJointEnableConeLimit)
	b3RecWriteArgs_SphericalJointEnableConeLimit(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_SphericalJointSetConeLimit struct {
	joint JointId
	angleRadians float32
}
func b3RecWriteArgs_SphericalJointSetConeLimit(rec *Recording, a *b3RecArgs_SphericalJointSetConeLimit) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.angleRadians)
}
func b3RecWrite_SphericalJointSetConeLimit(rec *Recording, a *b3RecArgs_SphericalJointSetConeLimit) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpSphericalJointSetConeLimit)
	b3RecWriteArgs_SphericalJointSetConeLimit(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_SphericalJointEnableTwistLimit struct {
	joint JointId
	enableLimit bool
}
func b3RecWriteArgs_SphericalJointEnableTwistLimit(rec *Recording, a *b3RecArgs_SphericalJointEnableTwistLimit) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.enableLimit)
}
func b3RecWrite_SphericalJointEnableTwistLimit(rec *Recording, a *b3RecArgs_SphericalJointEnableTwistLimit) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpSphericalJointEnableTwistLimit)
	b3RecWriteArgs_SphericalJointEnableTwistLimit(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_SphericalJointSetTwistLimits struct {
	joint JointId
	lower float32
	upper float32
}
func b3RecWriteArgs_SphericalJointSetTwistLimits(rec *Recording, a *b3RecArgs_SphericalJointSetTwistLimits) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.lower)
	b3RecW_F32(&rec.buffer, a.upper)
}
func b3RecWrite_SphericalJointSetTwistLimits(rec *Recording, a *b3RecArgs_SphericalJointSetTwistLimits) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpSphericalJointSetTwistLimits)
	b3RecWriteArgs_SphericalJointSetTwistLimits(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_SphericalJointEnableSpring struct {
	joint JointId
	enableSpring bool
}
func b3RecWriteArgs_SphericalJointEnableSpring(rec *Recording, a *b3RecArgs_SphericalJointEnableSpring) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.enableSpring)
}
func b3RecWrite_SphericalJointEnableSpring(rec *Recording, a *b3RecArgs_SphericalJointEnableSpring) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpSphericalJointEnableSpring)
	b3RecWriteArgs_SphericalJointEnableSpring(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_SphericalJointSetSpringHertz struct {
	joint JointId
	hertz float32
}
func b3RecWriteArgs_SphericalJointSetSpringHertz(rec *Recording, a *b3RecArgs_SphericalJointSetSpringHertz) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.hertz)
}
func b3RecWrite_SphericalJointSetSpringHertz(rec *Recording, a *b3RecArgs_SphericalJointSetSpringHertz) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpSphericalJointSetSpringHertz)
	b3RecWriteArgs_SphericalJointSetSpringHertz(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_SphericalJointSetSpringDampingRatio struct {
	joint JointId
	dampingRatio float32
}
func b3RecWriteArgs_SphericalJointSetSpringDampingRatio(rec *Recording, a *b3RecArgs_SphericalJointSetSpringDampingRatio) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.dampingRatio)
}
func b3RecWrite_SphericalJointSetSpringDampingRatio(rec *Recording, a *b3RecArgs_SphericalJointSetSpringDampingRatio) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpSphericalJointSetSpringDampingRatio)
	b3RecWriteArgs_SphericalJointSetSpringDampingRatio(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_SphericalJointSetTargetRotation struct {
	joint JointId
	targetRotation Quat
}
func b3RecWriteArgs_SphericalJointSetTargetRotation(rec *Recording, a *b3RecArgs_SphericalJointSetTargetRotation) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_QUAT(&rec.buffer, a.targetRotation)
}
func b3RecWrite_SphericalJointSetTargetRotation(rec *Recording, a *b3RecArgs_SphericalJointSetTargetRotation) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpSphericalJointSetTargetRotation)
	b3RecWriteArgs_SphericalJointSetTargetRotation(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_SphericalJointEnableMotor struct {
	joint JointId
	enableMotor bool
}
func b3RecWriteArgs_SphericalJointEnableMotor(rec *Recording, a *b3RecArgs_SphericalJointEnableMotor) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.enableMotor)
}
func b3RecWrite_SphericalJointEnableMotor(rec *Recording, a *b3RecArgs_SphericalJointEnableMotor) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpSphericalJointEnableMotor)
	b3RecWriteArgs_SphericalJointEnableMotor(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_SphericalJointSetMotorVelocity struct {
	joint JointId
	motorVelocity Vec3
}
func b3RecWriteArgs_SphericalJointSetMotorVelocity(rec *Recording, a *b3RecArgs_SphericalJointSetMotorVelocity) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_VEC3(&rec.buffer, a.motorVelocity)
}
func b3RecWrite_SphericalJointSetMotorVelocity(rec *Recording, a *b3RecArgs_SphericalJointSetMotorVelocity) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpSphericalJointSetMotorVelocity)
	b3RecWriteArgs_SphericalJointSetMotorVelocity(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_SphericalJointSetMaxMotorTorque struct {
	joint JointId
	torque float32
}
func b3RecWriteArgs_SphericalJointSetMaxMotorTorque(rec *Recording, a *b3RecArgs_SphericalJointSetMaxMotorTorque) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.torque)
}
func b3RecWrite_SphericalJointSetMaxMotorTorque(rec *Recording, a *b3RecArgs_SphericalJointSetMaxMotorTorque) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpSphericalJointSetMaxMotorTorque)
	b3RecWriteArgs_SphericalJointSetMaxMotorTorque(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WeldJointSetLinearHertz struct {
	joint JointId
	hertz float32
}
func b3RecWriteArgs_WeldJointSetLinearHertz(rec *Recording, a *b3RecArgs_WeldJointSetLinearHertz) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.hertz)
}
func b3RecWrite_WeldJointSetLinearHertz(rec *Recording, a *b3RecArgs_WeldJointSetLinearHertz) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWeldJointSetLinearHertz)
	b3RecWriteArgs_WeldJointSetLinearHertz(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WeldJointSetLinearDampingRatio struct {
	joint JointId
	dampingRatio float32
}
func b3RecWriteArgs_WeldJointSetLinearDampingRatio(rec *Recording, a *b3RecArgs_WeldJointSetLinearDampingRatio) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.dampingRatio)
}
func b3RecWrite_WeldJointSetLinearDampingRatio(rec *Recording, a *b3RecArgs_WeldJointSetLinearDampingRatio) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWeldJointSetLinearDampingRatio)
	b3RecWriteArgs_WeldJointSetLinearDampingRatio(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WeldJointSetAngularHertz struct {
	joint JointId
	hertz float32
}
func b3RecWriteArgs_WeldJointSetAngularHertz(rec *Recording, a *b3RecArgs_WeldJointSetAngularHertz) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.hertz)
}
func b3RecWrite_WeldJointSetAngularHertz(rec *Recording, a *b3RecArgs_WeldJointSetAngularHertz) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWeldJointSetAngularHertz)
	b3RecWriteArgs_WeldJointSetAngularHertz(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WeldJointSetAngularDampingRatio struct {
	joint JointId
	dampingRatio float32
}
func b3RecWriteArgs_WeldJointSetAngularDampingRatio(rec *Recording, a *b3RecArgs_WeldJointSetAngularDampingRatio) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.dampingRatio)
}
func b3RecWrite_WeldJointSetAngularDampingRatio(rec *Recording, a *b3RecArgs_WeldJointSetAngularDampingRatio) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWeldJointSetAngularDampingRatio)
	b3RecWriteArgs_WeldJointSetAngularDampingRatio(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointEnableSuspension struct {
	joint JointId
	flag bool
}
func b3RecWriteArgs_WheelJointEnableSuspension(rec *Recording, a *b3RecArgs_WheelJointEnableSuspension) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_WheelJointEnableSuspension(rec *Recording, a *b3RecArgs_WheelJointEnableSuspension) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointEnableSuspension)
	b3RecWriteArgs_WheelJointEnableSuspension(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointSetSuspensionHertz struct {
	joint JointId
	hertz float32
}
func b3RecWriteArgs_WheelJointSetSuspensionHertz(rec *Recording, a *b3RecArgs_WheelJointSetSuspensionHertz) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.hertz)
}
func b3RecWrite_WheelJointSetSuspensionHertz(rec *Recording, a *b3RecArgs_WheelJointSetSuspensionHertz) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointSetSuspensionHertz)
	b3RecWriteArgs_WheelJointSetSuspensionHertz(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointSetSuspensionDampingRatio struct {
	joint JointId
	dampingRatio float32
}
func b3RecWriteArgs_WheelJointSetSuspensionDampingRatio(rec *Recording, a *b3RecArgs_WheelJointSetSuspensionDampingRatio) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.dampingRatio)
}
func b3RecWrite_WheelJointSetSuspensionDampingRatio(rec *Recording, a *b3RecArgs_WheelJointSetSuspensionDampingRatio) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointSetSuspensionDampingRatio)
	b3RecWriteArgs_WheelJointSetSuspensionDampingRatio(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointEnableSuspensionLimit struct {
	joint JointId
	flag bool
}
func b3RecWriteArgs_WheelJointEnableSuspensionLimit(rec *Recording, a *b3RecArgs_WheelJointEnableSuspensionLimit) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_WheelJointEnableSuspensionLimit(rec *Recording, a *b3RecArgs_WheelJointEnableSuspensionLimit) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointEnableSuspensionLimit)
	b3RecWriteArgs_WheelJointEnableSuspensionLimit(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointSetSuspensionLimits struct {
	joint JointId
	lower float32
	upper float32
}
func b3RecWriteArgs_WheelJointSetSuspensionLimits(rec *Recording, a *b3RecArgs_WheelJointSetSuspensionLimits) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.lower)
	b3RecW_F32(&rec.buffer, a.upper)
}
func b3RecWrite_WheelJointSetSuspensionLimits(rec *Recording, a *b3RecArgs_WheelJointSetSuspensionLimits) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointSetSuspensionLimits)
	b3RecWriteArgs_WheelJointSetSuspensionLimits(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointEnableSpinMotor struct {
	joint JointId
	flag bool
}
func b3RecWriteArgs_WheelJointEnableSpinMotor(rec *Recording, a *b3RecArgs_WheelJointEnableSpinMotor) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_WheelJointEnableSpinMotor(rec *Recording, a *b3RecArgs_WheelJointEnableSpinMotor) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointEnableSpinMotor)
	b3RecWriteArgs_WheelJointEnableSpinMotor(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointSetSpinMotorSpeed struct {
	joint JointId
	speed float32
}
func b3RecWriteArgs_WheelJointSetSpinMotorSpeed(rec *Recording, a *b3RecArgs_WheelJointSetSpinMotorSpeed) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.speed)
}
func b3RecWrite_WheelJointSetSpinMotorSpeed(rec *Recording, a *b3RecArgs_WheelJointSetSpinMotorSpeed) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointSetSpinMotorSpeed)
	b3RecWriteArgs_WheelJointSetSpinMotorSpeed(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointSetMaxSpinTorque struct {
	joint JointId
	torque float32
}
func b3RecWriteArgs_WheelJointSetMaxSpinTorque(rec *Recording, a *b3RecArgs_WheelJointSetMaxSpinTorque) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.torque)
}
func b3RecWrite_WheelJointSetMaxSpinTorque(rec *Recording, a *b3RecArgs_WheelJointSetMaxSpinTorque) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointSetMaxSpinTorque)
	b3RecWriteArgs_WheelJointSetMaxSpinTorque(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointEnableSteering struct {
	joint JointId
	flag bool
}
func b3RecWriteArgs_WheelJointEnableSteering(rec *Recording, a *b3RecArgs_WheelJointEnableSteering) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_WheelJointEnableSteering(rec *Recording, a *b3RecArgs_WheelJointEnableSteering) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointEnableSteering)
	b3RecWriteArgs_WheelJointEnableSteering(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointSetSteeringHertz struct {
	joint JointId
	hertz float32
}
func b3RecWriteArgs_WheelJointSetSteeringHertz(rec *Recording, a *b3RecArgs_WheelJointSetSteeringHertz) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.hertz)
}
func b3RecWrite_WheelJointSetSteeringHertz(rec *Recording, a *b3RecArgs_WheelJointSetSteeringHertz) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointSetSteeringHertz)
	b3RecWriteArgs_WheelJointSetSteeringHertz(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointSetSteeringDampingRatio struct {
	joint JointId
	dampingRatio float32
}
func b3RecWriteArgs_WheelJointSetSteeringDampingRatio(rec *Recording, a *b3RecArgs_WheelJointSetSteeringDampingRatio) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.dampingRatio)
}
func b3RecWrite_WheelJointSetSteeringDampingRatio(rec *Recording, a *b3RecArgs_WheelJointSetSteeringDampingRatio) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointSetSteeringDampingRatio)
	b3RecWriteArgs_WheelJointSetSteeringDampingRatio(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointSetMaxSteeringTorque struct {
	joint JointId
	torque float32
}
func b3RecWriteArgs_WheelJointSetMaxSteeringTorque(rec *Recording, a *b3RecArgs_WheelJointSetMaxSteeringTorque) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.torque)
}
func b3RecWrite_WheelJointSetMaxSteeringTorque(rec *Recording, a *b3RecArgs_WheelJointSetMaxSteeringTorque) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointSetMaxSteeringTorque)
	b3RecWriteArgs_WheelJointSetMaxSteeringTorque(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointEnableSteeringLimit struct {
	joint JointId
	flag bool
}
func b3RecWriteArgs_WheelJointEnableSteeringLimit(rec *Recording, a *b3RecArgs_WheelJointEnableSteeringLimit) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_WheelJointEnableSteeringLimit(rec *Recording, a *b3RecArgs_WheelJointEnableSteeringLimit) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointEnableSteeringLimit)
	b3RecWriteArgs_WheelJointEnableSteeringLimit(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointSetSteeringLimits struct {
	joint JointId
	lower float32
	upper float32
}
func b3RecWriteArgs_WheelJointSetSteeringLimits(rec *Recording, a *b3RecArgs_WheelJointSetSteeringLimits) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.lower)
	b3RecW_F32(&rec.buffer, a.upper)
}
func b3RecWrite_WheelJointSetSteeringLimits(rec *Recording, a *b3RecArgs_WheelJointSetSteeringLimits) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointSetSteeringLimits)
	b3RecWriteArgs_WheelJointSetSteeringLimits(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_WheelJointSetTargetSteeringAngle struct {
	joint JointId
	radians float32
}
func b3RecWriteArgs_WheelJointSetTargetSteeringAngle(rec *Recording, a *b3RecArgs_WheelJointSetTargetSteeringAngle) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.radians)
}
func b3RecWrite_WheelJointSetTargetSteeringAngle(rec *Recording, a *b3RecArgs_WheelJointSetTargetSteeringAngle) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpWheelJointSetTargetSteeringAngle)
	b3RecWriteArgs_WheelJointSetTargetSteeringAngle(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateMoverJoint struct {
	world WorldId
	def MoverJointDef
}
func b3RecWriteArgs_CreateMoverJoint(rec *Recording, a *b3RecArgs_CreateMoverJoint) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_MOVERJOINTDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreateMoverJoint(rec *Recording, a *b3RecArgs_CreateMoverJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateMoverJoint)
	b3RecWriteArgs_CreateMoverJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateMoverJoint(rec *Recording, a *b3RecArgs_CreateMoverJoint, id JointId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateMoverJoint)
	b3RecWriteArgs_CreateMoverJoint(rec, a)
	b3RecW_JOINTID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MoverJointSetLinearVelocity struct {
	joint JointId
	velocity Vec3
}
func b3RecWriteArgs_MoverJointSetLinearVelocity(rec *Recording, a *b3RecArgs_MoverJointSetLinearVelocity) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_VEC3(&rec.buffer, a.velocity)
}
func b3RecWrite_MoverJointSetLinearVelocity(rec *Recording, a *b3RecArgs_MoverJointSetLinearVelocity) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMoverJointSetLinearVelocity)
	b3RecWriteArgs_MoverJointSetLinearVelocity(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MoverJointSetMaxVelocityForce struct {
	joint JointId
	maxForce float32
}
func b3RecWriteArgs_MoverJointSetMaxVelocityForce(rec *Recording, a *b3RecArgs_MoverJointSetMaxVelocityForce) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.maxForce)
}
func b3RecWrite_MoverJointSetMaxVelocityForce(rec *Recording, a *b3RecArgs_MoverJointSetMaxVelocityForce) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMoverJointSetMaxVelocityForce)
	b3RecWriteArgs_MoverJointSetMaxVelocityForce(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreatePogoJoint struct {
	world WorldId
	def PogoJointDef
}
func b3RecWriteArgs_CreatePogoJoint(rec *Recording, a *b3RecArgs_CreatePogoJoint) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_POGOJOINTDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreatePogoJoint(rec *Recording, a *b3RecArgs_CreatePogoJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreatePogoJoint)
	b3RecWriteArgs_CreatePogoJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreatePogoJoint(rec *Recording, a *b3RecArgs_CreatePogoJoint, id JointId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreatePogoJoint)
	b3RecWriteArgs_CreatePogoJoint(rec, a)
	b3RecW_JOINTID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PogoJointSetRestLength struct {
	joint JointId
	length float32
}
func b3RecWriteArgs_PogoJointSetRestLength(rec *Recording, a *b3RecArgs_PogoJointSetRestLength) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.length)
}
func b3RecWrite_PogoJointSetRestLength(rec *Recording, a *b3RecArgs_PogoJointSetRestLength) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPogoJointSetRestLength)
	b3RecWriteArgs_PogoJointSetRestLength(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PogoJointSetSpringHertz struct {
	joint JointId
	hertz float32
}
func b3RecWriteArgs_PogoJointSetSpringHertz(rec *Recording, a *b3RecArgs_PogoJointSetSpringHertz) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.hertz)
}
func b3RecWrite_PogoJointSetSpringHertz(rec *Recording, a *b3RecArgs_PogoJointSetSpringHertz) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPogoJointSetSpringHertz)
	b3RecWriteArgs_PogoJointSetSpringHertz(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PogoJointSetSpringDampingRatio struct {
	joint JointId
	dampingRatio float32
}
func b3RecWriteArgs_PogoJointSetSpringDampingRatio(rec *Recording, a *b3RecArgs_PogoJointSetSpringDampingRatio) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.dampingRatio)
}
func b3RecWrite_PogoJointSetSpringDampingRatio(rec *Recording, a *b3RecArgs_PogoJointSetSpringDampingRatio) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPogoJointSetSpringDampingRatio)
	b3RecWriteArgs_PogoJointSetSpringDampingRatio(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PogoJointSetMaxTensionForce struct {
	joint JointId
	force float32
}
func b3RecWriteArgs_PogoJointSetMaxTensionForce(rec *Recording, a *b3RecArgs_PogoJointSetMaxTensionForce) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.force)
}
func b3RecWrite_PogoJointSetMaxTensionForce(rec *Recording, a *b3RecArgs_PogoJointSetMaxTensionForce) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPogoJointSetMaxTensionForce)
	b3RecWriteArgs_PogoJointSetMaxTensionForce(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PogoJointSetMaxCompressionForce struct {
	joint JointId
	force float32
}
func b3RecWriteArgs_PogoJointSetMaxCompressionForce(rec *Recording, a *b3RecArgs_PogoJointSetMaxCompressionForce) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.force)
}
func b3RecWrite_PogoJointSetMaxCompressionForce(rec *Recording, a *b3RecArgs_PogoJointSetMaxCompressionForce) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPogoJointSetMaxCompressionForce)
	b3RecWriteArgs_PogoJointSetMaxCompressionForce(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_PogoJointSetNormal struct {
	joint JointId
	normal Vec3
}
func b3RecWriteArgs_PogoJointSetNormal(rec *Recording, a *b3RecArgs_PogoJointSetNormal) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_VEC3(&rec.buffer, a.normal)
}
func b3RecWrite_PogoJointSetNormal(rec *Recording, a *b3RecArgs_PogoJointSetNormal) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpPogoJointSetNormal)
	b3RecWriteArgs_PogoJointSetNormal(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateMotionLockJoint struct {
	world WorldId
	def MotionLockJointDef
}
func b3RecWriteArgs_CreateMotionLockJoint(rec *Recording, a *b3RecArgs_CreateMotionLockJoint) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_MOTIONLOCKJOINTDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreateMotionLockJoint(rec *Recording, a *b3RecArgs_CreateMotionLockJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateMotionLockJoint)
	b3RecWriteArgs_CreateMotionLockJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateMotionLockJoint(rec *Recording, a *b3RecArgs_CreateMotionLockJoint, id JointId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateMotionLockJoint)
	b3RecWriteArgs_CreateMotionLockJoint(rec, a)
	b3RecW_JOINTID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MotionLockJointEnableLinearLock struct {
	joint JointId
	axis int32
	flag bool
}
func b3RecWriteArgs_MotionLockJointEnableLinearLock(rec *Recording, a *b3RecArgs_MotionLockJointEnableLinearLock) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_I32(&rec.buffer, a.axis)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_MotionLockJointEnableLinearLock(rec *Recording, a *b3RecArgs_MotionLockJointEnableLinearLock) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMotionLockJointEnableLinearLock)
	b3RecWriteArgs_MotionLockJointEnableLinearLock(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_MotionLockJointEnableAngularLock struct {
	joint JointId
	flag bool
}
func b3RecWriteArgs_MotionLockJointEnableAngularLock(rec *Recording, a *b3RecArgs_MotionLockJointEnableAngularLock) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_BOOL(&rec.buffer, a.flag)
}
func b3RecWrite_MotionLockJointEnableAngularLock(rec *Recording, a *b3RecArgs_MotionLockJointEnableAngularLock) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpMotionLockJointEnableAngularLock)
	b3RecWriteArgs_MotionLockJointEnableAngularLock(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_CreateTireJoint struct {
	world WorldId
	def TireJointDef
}
func b3RecWriteArgs_CreateTireJoint(rec *Recording, a *b3RecArgs_CreateTireJoint) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_TIREJOINTDEF(&rec.buffer, a.def)
}
func b3RecWrite_CreateTireJoint(rec *Recording, a *b3RecArgs_CreateTireJoint) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateTireJoint)
	b3RecWriteArgs_CreateTireJoint(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
func b3RecWriteRet_CreateTireJoint(rec *Recording, a *b3RecArgs_CreateTireJoint, id JointId) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpCreateTireJoint)
	b3RecWriteArgs_CreateTireJoint(rec, a)
	b3RecW_JOINTID(&rec.buffer, id)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_TireJointSetContact struct {
	joint JointId
	localPoint Vec3
	normal Vec3
}
func b3RecWriteArgs_TireJointSetContact(rec *Recording, a *b3RecArgs_TireJointSetContact) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_VEC3(&rec.buffer, a.localPoint)
	b3RecW_VEC3(&rec.buffer, a.normal)
}
func b3RecWrite_TireJointSetContact(rec *Recording, a *b3RecArgs_TireJointSetContact) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpTireJointSetContact)
	b3RecWriteArgs_TireJointSetContact(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_TireJointSetBrakeForce struct {
	joint JointId
	force float32
}
func b3RecWriteArgs_TireJointSetBrakeForce(rec *Recording, a *b3RecArgs_TireJointSetBrakeForce) {
	b3RecW_JOINTID(&rec.buffer, a.joint)
	b3RecW_F32(&rec.buffer, a.force)
}
func b3RecWrite_TireJointSetBrakeForce(rec *Recording, a *b3RecArgs_TireJointSetBrakeForce) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpTireJointSetBrakeForce)
	b3RecWriteArgs_TireJointSetBrakeForce(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_QueryOverlapAABB struct {
	world WorldId
	aabb AABB
	filter QueryFilter
}
func b3RecWriteArgs_QueryOverlapAABB(rec *Recording, a *b3RecArgs_QueryOverlapAABB) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_AABB(&rec.buffer, a.aabb)
	b3RecW_QUERYFILTER(&rec.buffer, a.filter)
}
func b3RecWrite_QueryOverlapAABB(rec *Recording, a *b3RecArgs_QueryOverlapAABB) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpQueryOverlapAABB)
	b3RecWriteArgs_QueryOverlapAABB(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_QueryOverlapShape struct {
	world WorldId
	origin Pos
	proxy ShapeProxy
	filter QueryFilter
}
func b3RecWriteArgs_QueryOverlapShape(rec *Recording, a *b3RecArgs_QueryOverlapShape) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_POSITION(&rec.buffer, a.origin)
	b3RecW_SHAPEPROXY(&rec.buffer, a.proxy)
	b3RecW_QUERYFILTER(&rec.buffer, a.filter)
}
func b3RecWrite_QueryOverlapShape(rec *Recording, a *b3RecArgs_QueryOverlapShape) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpQueryOverlapShape)
	b3RecWriteArgs_QueryOverlapShape(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_QueryCastRay struct {
	world WorldId
	origin Pos
	translation Vec3
	filter QueryFilter
}
func b3RecWriteArgs_QueryCastRay(rec *Recording, a *b3RecArgs_QueryCastRay) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_POSITION(&rec.buffer, a.origin)
	b3RecW_VEC3(&rec.buffer, a.translation)
	b3RecW_QUERYFILTER(&rec.buffer, a.filter)
}
func b3RecWrite_QueryCastRay(rec *Recording, a *b3RecArgs_QueryCastRay) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpQueryCastRay)
	b3RecWriteArgs_QueryCastRay(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_QueryCastShape struct {
	world       WorldId
	origin      Pos
	proxy       ShapeProxy
	translation Vec3
	filter      QueryFilter
}
func b3RecWriteArgs_QueryCastShape(rec *Recording, a *b3RecArgs_QueryCastShape) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_POSITION(&rec.buffer, a.origin)
	b3RecW_SHAPEPROXY(&rec.buffer, a.proxy)
	b3RecW_VEC3(&rec.buffer, a.translation)
	b3RecW_QUERYFILTER(&rec.buffer, a.filter)
}
func b3RecWrite_QueryCastShape(rec *Recording, a *b3RecArgs_QueryCastShape) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpQueryCastShape)
	b3RecWriteArgs_QueryCastShape(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_QueryCastRayClosest struct {
	world WorldId
	origin Pos
	translation Vec3
	filter QueryFilter
}
func b3RecWriteArgs_QueryCastRayClosest(rec *Recording, a *b3RecArgs_QueryCastRayClosest) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_POSITION(&rec.buffer, a.origin)
	b3RecW_VEC3(&rec.buffer, a.translation)
	b3RecW_QUERYFILTER(&rec.buffer, a.filter)
}
func b3RecWrite_QueryCastRayClosest(rec *Recording, a *b3RecArgs_QueryCastRayClosest) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpQueryCastRayClosest)
	b3RecWriteArgs_QueryCastRayClosest(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_QueryCastMover struct {
	world WorldId
	origin Pos
	mover Capsule
	translation Vec3
	filter QueryFilter
}
func b3RecWriteArgs_QueryCastMover(rec *Recording, a *b3RecArgs_QueryCastMover) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_POSITION(&rec.buffer, a.origin)
	b3RecW_CAPSULE(&rec.buffer, a.mover)
	b3RecW_VEC3(&rec.buffer, a.translation)
	b3RecW_QUERYFILTER(&rec.buffer, a.filter)
}
func b3RecWrite_QueryCastMover(rec *Recording, a *b3RecArgs_QueryCastMover) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpQueryCastMover)
	b3RecWriteArgs_QueryCastMover(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_QueryCollideMover struct {
	world WorldId
	origin Pos
	mover Capsule
	filter QueryFilter
}
func b3RecWriteArgs_QueryCollideMover(rec *Recording, a *b3RecArgs_QueryCollideMover) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_POSITION(&rec.buffer, a.origin)
	b3RecW_CAPSULE(&rec.buffer, a.mover)
	b3RecW_QUERYFILTER(&rec.buffer, a.filter)
}
func b3RecWrite_QueryCollideMover(rec *Recording, a *b3RecArgs_QueryCollideMover) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpQueryCollideMover)
	b3RecWriteArgs_QueryCollideMover(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_QueryTag struct {
	key uint64
}
func b3RecWriteArgs_QueryTag(rec *Recording, a *b3RecArgs_QueryTag) {
	b3RecW_U64(&rec.buffer, a.key)
}
func b3RecWrite_QueryTag(rec *Recording, a *b3RecArgs_QueryTag) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpQueryTag)
	b3RecWriteArgs_QueryTag(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_StateHash struct {
	world WorldId
	hash uint64
}
func b3RecWriteArgs_StateHash(rec *Recording, a *b3RecArgs_StateHash) {
	b3RecW_WORLDID(&rec.buffer, a.world)
	b3RecW_U64(&rec.buffer, a.hash)
}
func b3RecWrite_StateHash(rec *Recording, a *b3RecArgs_StateHash) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpStateHash)
	b3RecWriteArgs_StateHash(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
type b3RecArgs_RecordingBounds struct {
	bounds AABB
}
func b3RecWriteArgs_RecordingBounds(rec *Recording, a *b3RecArgs_RecordingBounds) {
	b3RecW_AABB(&rec.buffer, a.bounds)
}
func b3RecWrite_RecordingBounds(rec *Recording, a *b3RecArgs_RecordingBounds) {
	b3LockMutex(rec.lock)
	b3RecBeginRecord(rec, b3RecOpRecordingBounds)
	b3RecWriteArgs_RecordingBounds(rec, a)
	b3RecEndRecord(rec)
	b3UnlockMutex(rec.lock)
}
