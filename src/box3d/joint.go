// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "fmt"

func b3DefaultJointDef() JointDef {
	return JointDef{
		LocalFrameA:            TransformIdentity,
		LocalFrameB:            TransformIdentity,
		ForceThreshold:         fltMax,
		TorqueThreshold:        fltMax,
		ConstraintHertz:        60.0,
		ConstraintDampingRatio: 2.0,
		DrawScale:              GetLengthUnitsPerMeter(),
		internalValue:          b3SecretCookie,
	}
}

func DefaultMotionLockJointDef() MotionLockJointDef {
	return MotionLockJointDef{Base: b3DefaultJointDef()}
}

func DefaultParallelJointDef() ParallelJointDef {
	return ParallelJointDef{
		Base:         b3DefaultJointDef(),
		Hertz:        1.0,
		DampingRatio: 1.0,
		MaxTorque:    fltMax,
	}
}

func DefaultDistanceJointDef() DistanceJointDef {
	return DistanceJointDef{
		Base:             b3DefaultJointDef(),
		LowerSpringForce: -fltMax,
		UpperSpringForce: fltMax,
		Length:           1.0,
		MaxLength:        Huge(),
	}
}

func DefaultMotorJointDef() MotorJointDef {
	return MotorJointDef{Base: b3DefaultJointDef()}
}

func DefaultMoverJointDef() MoverJointDef {
	return MoverJointDef{Base: b3DefaultJointDef()}
}

func DefaultPogoJointDef() PogoJointDef {
	return PogoJointDef{
		Base:   b3DefaultJointDef(),
		Normal: Vec3AxisY,
	}
}

func DefaultTireJointDef() TireJointDef {
	lu := GetLengthUnitsPerMeter()
	maxSusp := 0.1 * lu
	return TireJointDef{
		Base:                   b3DefaultJointDef(),
		Normal:                 Vec3AxisY,
		Radius:                 0.5 * lu,
		MaxSuspensionLength:    maxSusp,
		RestLength:             maxSusp,
		SuspensionHertz:        2.0,
		SuspensionDampingRatio: 0.5,
		BumpDampingRatio:       0.5,
		MaxSuspensionForce:     fltMax,
		BumpStopDampingRatio:   1.0,
		LateralFriction:        0.8,
		RollingFriction:        0.8,
		RollingResistance:      0.02,
	}
}

func DefaultFilterJointDef() FilterJointDef {
	return FilterJointDef{Base: b3DefaultJointDef()}
}

func DefaultPrismaticJointDef() PrismaticJointDef {
	return PrismaticJointDef{Base: b3DefaultJointDef()}
}

func DefaultRevoluteJointDef() RevoluteJointDef {
	return RevoluteJointDef{Base: b3DefaultJointDef()}
}

func DefaultSphericalJointDef() SphericalJointDef {
	return SphericalJointDef{
		Base:           b3DefaultJointDef(),
		TargetRotation: QuatIdentity,
	}
}

func DefaultWeldJointDef() WeldJointDef {
	return WeldJointDef{Base: b3DefaultJointDef()}
}

func DefaultWheelJointDef() WheelJointDef {
	return WheelJointDef{
		Base:                   b3DefaultJointDef(),
		EnableSuspensionSpring: true,
		SuspensionHertz:        1.0,
		SuspensionDampingRatio: 0.7,
		SteeringHertz:          1.0,
		SteeringDampingRatio:   0.7,
	}
}

func DefaultExplosionDef() ExplosionDef {
	return ExplosionDef{MaskBits: DefaultMaskBits}
}

func b3GetJointFullId(world *b3World, jointId JointId) *b3Joint {
	id := int(jointId.Index1) - 1
	joint := &world.joints.data[id]
	b3Assert(joint.jointId == id && joint.generation == jointId.Generation, "valid joint id")
	return joint
}

func b3GetJointSim(world *b3World, joint *b3Joint) *b3JointSim {
	if joint.setIndex == b3AwakeSet {
		b3Assert(0 <= joint.colorIndex && joint.colorIndex < GraphColorCount, "valid colorIndex")
		color := &world.constraintGraph.colors[joint.colorIndex]
		return &color.jointSims.data[joint.localIndex]
	}

	set := b3GetSolverSet(world, joint.setIndex)
	return &set.jointSims.data[joint.localIndex]
}

func b3GetJointSimCheckType(jointId JointId, jointType JointType) *b3JointSim {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	b3Assert(joint.jointType == jointType, "joint.jointType == jointType")
	jointSim := b3GetJointSim(world, joint)
	b3Assert(jointSim.jointType == jointType, "jointSim.jointType == jointType")
	return jointSim
}

func b3DestroyContactsBetweenBodies(world *b3World, bodyA, bodyB *b3Body) {
	var contactKey int
	var otherBodyId int

	if bodyA.contactCount < bodyB.contactCount {
		contactKey = bodyA.headContactKey
		otherBodyId = bodyB.id
	} else {
		contactKey = bodyB.headContactKey
		otherBodyId = bodyA.id
	}

	wakeBodies := false

	for contactKey != NullIndex {
		contactId := contactKey >> 1
		edgeIndex := contactKey & 1

		contact := &world.contacts.data[contactId]
		contactKey = contact.edges[edgeIndex].nextKey

		otherEdgeIndex := edgeIndex ^ 1
		if contact.edges[otherEdgeIndex].bodyId == otherBodyId {
			b3DestroyContact(world, contact, wakeBodies)
		}
	}

	b3ValidateSolverSets(world)
}

func b3IsValidJointDef(def *JointDef) bool {
	return IsValidTransform(def.LocalFrameA) && IsValidTransform(def.LocalFrameB) &&
		IsValidFloat(def.ForceThreshold) && def.ForceThreshold >= 0.0 &&
		IsValidFloat(def.TorqueThreshold) && def.TorqueThreshold >= 0.0 &&
		IsValidFloat(def.ConstraintHertz) && def.ConstraintHertz >= 0.0 &&
		IsValidFloat(def.ConstraintDampingRatio) && def.ConstraintDampingRatio >= 0.0 &&
		IsValidFloat(def.DrawScale)
}

type b3JointPair struct {
	joint    *b3Joint
	jointSim *b3JointSim
}

func b3CreateJoint(world *b3World, def *JointDef, jointType JointType) b3JointPair {
	b3Assert(IsValidTransform(def.LocalFrameA), "IsValidTransform(def.LocalFrameA)")
	b3Assert(IsValidTransform(def.LocalFrameB), "IsValidTransform(def.LocalFrameB)")
	b3Assert(world.worldId == def.BodyIdA.World0, "worldId == def.BodyIdA.World0")
	b3Assert(world.worldId == def.BodyIdB.World0, "worldId == def.BodyIdB.World0")
	b3Assert(def.BodyIdA != def.BodyIdB, "bodyIdA != bodyIdB")

	bodyA := b3GetBodyFullId(world, def.BodyIdA)
	bodyB := b3GetBodyFullId(world, def.BodyIdB)

	if !def.CollideConnected {
		b3DestroyContactsBetweenBodies(world, bodyA, bodyB)
	}

	bodyIdA := bodyA.id
	bodyIdB := bodyB.id
	maxSetIndex := MaxInt(bodyA.setIndex, bodyB.setIndex)

	jointId := b3AllocId(&world.jointIdPool)
	if jointId == world.joints.count() {
		world.joints.push(b3Joint{})
	}

	joint := &world.joints.data[jointId]
	joint.jointId = jointId
	joint.userData = def.UserData
	joint.generation += 1
	joint.setIndex = NullIndex
	joint.colorIndex = NullIndex
	joint.localIndex = NullIndex
	joint.islandId = NullIndex
	joint.islandIndex = NullIndex
	joint.drawScale = def.DrawScale
	joint.jointType = jointType
	joint.collideConnected = def.CollideConnected

	// Doubly linked list on bodyA.
	joint.edges[0].bodyId = bodyIdA
	joint.edges[0].prevKey = NullIndex
	joint.edges[0].nextKey = bodyA.headJointKey

	keyA := (jointId << 1) | 0
	if bodyA.headJointKey != NullIndex {
		jointA := &world.joints.data[bodyA.headJointKey>>1]
		edgeA := &jointA.edges[bodyA.headJointKey&1]
		edgeA.prevKey = keyA
	}
	bodyA.headJointKey = keyA
	bodyA.jointCount += 1

	// Doubly linked list on bodyB.
	joint.edges[1].bodyId = bodyIdB
	joint.edges[1].prevKey = NullIndex
	joint.edges[1].nextKey = bodyB.headJointKey

	keyB := (jointId << 1) | 1
	if bodyB.headJointKey != NullIndex {
		jointB := &world.joints.data[bodyB.headJointKey>>1]
		edgeB := &jointB.edges[bodyB.headJointKey&1]
		edgeB.prevKey = keyB
	}
	bodyB.headJointKey = keyB
	bodyB.jointCount += 1

	var jointSim *b3JointSim

	if bodyA.setIndex == b3DisabledSet || bodyB.setIndex == b3DisabledSet {
		set := b3GetSolverSet(world, b3DisabledSet)
		joint.setIndex = b3DisabledSet
		joint.localIndex = set.jointSims.count()

		jointSim = set.jointSims.emplace()
		*jointSim = b3JointSim{
			jointId: jointId,
			bodyIdA: bodyIdA,
			bodyIdB: bodyIdB,
		}
	} else if bodyA.bodyType != DynamicBody && bodyB.bodyType != DynamicBody {
		set := b3GetSolverSet(world, b3StaticSet)
		joint.setIndex = b3StaticSet
		joint.localIndex = set.jointSims.count()

		jointSim = set.jointSims.emplace()
		*jointSim = b3JointSim{
			jointId: jointId,
			bodyIdA: bodyIdA,
			bodyIdB: bodyIdB,
		}
	} else if bodyA.setIndex == b3AwakeSet || bodyB.setIndex == b3AwakeSet {
		if maxSetIndex >= b3FirstSleepingSet {
			b3WakeSolverSet(world, maxSetIndex)
		}

		joint.setIndex = b3AwakeSet

		jointSim = b3CreateJointInGraph(world, joint)
		jointSim.jointId = jointId
		jointSim.bodyIdA = bodyIdA
		jointSim.bodyIdB = bodyIdB
	} else {
		b3Assert(bodyA.setIndex >= b3FirstSleepingSet || bodyB.setIndex >= b3FirstSleepingSet, "at least one sleeping")
		b3Assert(bodyA.setIndex != b3StaticSet || bodyB.setIndex != b3StaticSet, "not both static")

		setIndex := maxSetIndex

		set := b3GetSolverSet(world, setIndex)
		joint.setIndex = setIndex
		joint.localIndex = set.jointSims.count()

		jointSim = set.jointSims.emplace()
		*jointSim = b3JointSim{
			jointId: jointId,
			bodyIdA: bodyIdA,
			bodyIdB: bodyIdB,
		}

		if bodyA.setIndex != bodyB.setIndex && bodyA.setIndex >= b3FirstSleepingSet && bodyB.setIndex >= b3FirstSleepingSet {
			b3MergeSolverSets(world, bodyA.setIndex, bodyB.setIndex)
			b3Assert(bodyA.setIndex == bodyB.setIndex, "bodyA.setIndex == bodyB.setIndex")

			setIndex = bodyA.setIndex
			mergedSet := b3GetSolverSet(world, setIndex)
			jointSim = &mergedSet.jointSims.data[joint.localIndex]
		}

		b3Assert(joint.setIndex == setIndex, "joint.setIndex == setIndex")
	}

	jointSim.localFrameA = def.LocalFrameA
	jointSim.localFrameB = def.LocalFrameB
	jointSim.jointType = jointType
	jointSim.constraintHertz = def.ConstraintHertz
	jointSim.constraintDampingRatio = def.ConstraintDampingRatio
	jointSim.constraintSoftness = b3Softness{
		biasRate:     0.0,
		massScale:    1.0,
		impulseScale: 0.0,
	}

	b3Assert(IsValidFloat(def.ForceThreshold) && def.ForceThreshold >= 0.0, "valid ForceThreshold")
	b3Assert(IsValidFloat(def.TorqueThreshold) && def.TorqueThreshold >= 0.0, "valid TorqueThreshold")

	jointSim.forceThreshold = def.ForceThreshold
	jointSim.torqueThreshold = def.TorqueThreshold

	b3Assert(jointSim.jointId == jointId, "jointSim.jointId == jointId")
	b3Assert(jointSim.bodyIdA == bodyIdA, "jointSim.bodyIdA == bodyIdA")
	b3Assert(jointSim.bodyIdB == bodyIdB, "jointSim.bodyIdB == bodyIdB")

	if joint.setIndex > b3DisabledSet {
		b3LinkJoint(world, joint)
	}

	b3ValidateSolverSets(world)

	return b3JointPair{joint: joint, jointSim: jointSim}
}

func JointSetConstraintTuning(jointId JointId, hertz, dampingRatio float32) {
	if !(IsValidFloat(hertz) && hertz >= 0.0) || !(IsValidFloat(dampingRatio) && dampingRatio >= 0.0) {
		b3Log("invalid input in JointSetConstraintTuning\n")
		b3Assert(false, "valid constraint tuning")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_JointSetConstraintTuning{joint: jointId, hertz: hertz, dampingRatio: dampingRatio}
		b3RecWrite_JointSetConstraintTuning(world.recording, &recArgs)
	}
	joint := b3GetJointFullId(world, jointId)
	base := b3GetJointSim(world, joint)
	base.constraintHertz = hertz
	base.constraintDampingRatio = dampingRatio
}

func JointGetConstraintTuning(jointId JointId) (hertz, dampingRatio float32) {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	base := b3GetJointSim(world, joint)
	return base.constraintHertz, base.constraintDampingRatio
}

func JointSetForceThreshold(jointId JointId, threshold float32) {
	if !(IsValidFloat(threshold) && threshold >= 0.0) {
		b3Log("invalid input in JointSetForceThreshold\n")
		b3Assert(false, "valid threshold")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_JointSetForceThreshold{joint: jointId, threshold: threshold}
		b3RecWrite_JointSetForceThreshold(world.recording, &recArgs)
	}
	joint := b3GetJointFullId(world, jointId)
	base := b3GetJointSim(world, joint)
	base.forceThreshold = threshold
}

func JointGetForceThreshold(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	base := b3GetJointSim(world, joint)
	return base.forceThreshold
}

func JointSetTorqueThreshold(jointId JointId, threshold float32) {
	if !(IsValidFloat(threshold) && threshold >= 0.0) {
		b3Log("invalid input in JointSetTorqueThreshold\n")
		b3Assert(false, "valid threshold")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_JointSetTorqueThreshold{joint: jointId, threshold: threshold}
		b3RecWrite_JointSetTorqueThreshold(world.recording, &recArgs)
	}
	joint := b3GetJointFullId(world, jointId)
	base := b3GetJointSim(world, joint)
	base.torqueThreshold = threshold
}

func JointGetTorqueThreshold(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	base := b3GetJointSim(world, joint)
	return base.torqueThreshold
}

func b3CheckJointDef(base *JointDef) bool {
	if base.internalValue != b3SecretCookie {
		b3Log("invalid joint def: must be initialized with Default*JointDef\n")
		b3Assert(false, "joint def internalValue == b3SecretCookie")
		return false
	}
	return true
}

// IsValid checks the joint settings before creating a native joint.
func (def *DistanceJointDef) IsValid() bool {
	return b3IsValidJointDef(&def.Base) &&
		(IsValidFloat(def.Length) && def.Length > 0.0) &&
		IsValidFloat(def.Hertz) &&
		IsValidFloat(def.DampingRatio) &&
		IsValidFloat(def.MinLength) &&
		IsValidFloat(def.MaxLength) &&
		IsValidFloat(def.MaxMotorForce) &&
		IsValidFloat(def.MotorSpeed) &&
		IsValidFloat(def.LowerSpringForce) &&
		IsValidFloat(def.UpperSpringForce) &&
		(def.LowerSpringForce <= def.UpperSpringForce)
}

func CreateDistanceJoint(worldId WorldId, def *DistanceJointDef) JointId {
	if !b3CheckJointDef(&def.Base) || !def.IsValid() {
		b3Assert(false, "valid DistanceJointDef")
		return JointId{}
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointId{}
	}

	pair := b3CreateJoint(world, &def.Base, DistanceJoint)
	joint := pair.jointSim

	joint.distanceJoint = b3DistanceJoint{
		length:           MaxFloat(def.Length, LinearSlop()),
		hertz:            def.Hertz,
		dampingRatio:     def.DampingRatio,
		lowerSpringForce: def.LowerSpringForce,
		upperSpringForce: def.UpperSpringForce,
		minLength:        MaxFloat(def.MinLength, LinearSlop()),
		maxLength:        MaxFloat(def.MinLength, def.MaxLength),
		maxMotorForce:    def.MaxMotorForce,
		motorSpeed:       def.MotorSpeed,
		enableSpring:     def.EnableSpring,
		enableLimit:      def.EnableLimit,
		enableMotor:      def.EnableMotor,
	}

	jointId := JointId{Index1: int32(joint.jointId + 1), World0: world.worldId, Generation: pair.joint.generation}
	if world.recording != nil {
		recArgs := b3RecArgs_CreateDistanceJoint{world: worldId, def: *def}
		b3RecWriteRet_CreateDistanceJoint(world.recording, &recArgs, jointId)
	}
	return jointId
}

// IsValid checks the joint settings before creating a native joint.
func (def *MotorJointDef) IsValid() bool {
	return b3IsValidJointDef(&def.Base) &&
		IsValidVec3(def.LinearVelocity) &&
		IsValidFloat(def.MaxVelocityForce) &&
		IsValidVec3(def.AngularVelocity) &&
		IsValidFloat(def.MaxVelocityTorque) &&
		IsValidFloat(def.LinearHertz) &&
		IsValidFloat(def.LinearDampingRatio) &&
		IsValidFloat(def.MaxSpringForce) &&
		IsValidFloat(def.AngularHertz) &&
		IsValidFloat(def.AngularDampingRatio) &&
		IsValidFloat(def.MaxSpringTorque)
}

func CreateMotorJoint(worldId WorldId, def *MotorJointDef) JointId {
	if !b3CheckJointDef(&def.Base) || !def.IsValid() {
		b3Assert(false, "valid MotorJointDef")
		return JointId{}
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointId{}
	}

	pair := b3CreateJoint(world, &def.Base, MotorJoint)
	joint := pair.jointSim

	joint.motorJoint = b3MotorJoint{
		linearVelocity:      def.LinearVelocity,
		maxVelocityForce:    def.MaxVelocityForce,
		angularVelocity:     def.AngularVelocity,
		maxVelocityTorque:   def.MaxVelocityTorque,
		linearHertz:         def.LinearHertz,
		linearDampingRatio:  def.LinearDampingRatio,
		maxSpringForce:      def.MaxSpringForce,
		angularHertz:        def.AngularHertz,
		angularDampingRatio: def.AngularDampingRatio,
		maxSpringTorque:     def.MaxSpringTorque,
	}

	jointId := JointId{Index1: int32(joint.jointId + 1), World0: world.worldId, Generation: pair.joint.generation}
	if world.recording != nil {
		recArgs := b3RecArgs_CreateMotorJoint{world: worldId, def: *def}
		b3RecWriteRet_CreateMotorJoint(world.recording, &recArgs, jointId)
	}
	return jointId
}

// IsValid checks the joint settings before creating a native joint.
func (def *MoverJointDef) IsValid() bool {
	return b3IsValidJointDef(&def.Base) &&
		IsValidVec3(def.LinearVelocity) &&
		(IsValidFloat(def.MaxForce) && def.MaxForce >= 0.0)
}

func CreateMoverJoint(worldId WorldId, def *MoverJointDef) JointId {
	if !b3CheckJointDef(&def.Base) || !def.IsValid() {
		b3Assert(false, "valid MoverJointDef")
		return JointId{}
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointId{}
	}

	pair := b3CreateJoint(world, &def.Base, MoverJoint)
	joint := pair.jointSim

	joint.moverJoint = b3MoverJoint{
		linearVelocity: def.LinearVelocity,
		maxForce:       def.MaxForce,
	}

	jointId := JointId{Index1: int32(joint.jointId + 1), World0: world.worldId, Generation: pair.joint.generation}
	if world.recording != nil {
		recArgs := b3RecArgs_CreateMoverJoint{world: worldId, def: *def}
		b3RecWriteRet_CreateMoverJoint(world.recording, &recArgs, jointId)
	}
	return jointId
}

// IsValid checks the joint settings before creating a native joint.
func (def *PogoJointDef) IsValid() bool {
	return b3IsValidJointDef(&def.Base) &&
		(IsValidVec3(def.Normal) && IsNormalized(def.Normal)) &&
		(IsValidFloat(def.RestLength) && def.RestLength >= 0.0) &&
		(IsValidFloat(def.Hertz) && def.Hertz >= 0.0) &&
		(IsValidFloat(def.DampingRatio) && def.DampingRatio >= 0.0) &&
		(IsValidFloat(def.MaxTensionForce) && def.MaxTensionForce >= 0.0) &&
		(IsValidFloat(def.MaxCompressionForce) && def.MaxCompressionForce >= 0.0) &&
		IsValidFloat(def.Impulse) &&
		IsValidFloat(def.Velocity)
}

func CreatePogoJoint(worldId WorldId, def *PogoJointDef) JointId {
	if !b3CheckJointDef(&def.Base) || !def.IsValid() {
		b3Assert(false, "valid PogoJointDef")
		return JointId{}
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointId{}
	}

	pair := b3CreateJoint(world, &def.Base, PogoJoint)
	joint := pair.jointSim

	joint.pogoJoint = b3PogoJoint{
		normal:              def.Normal,
		restLength:          def.RestLength,
		hertz:               def.Hertz,
		dampingRatio:        def.DampingRatio,
		maxTensionForce:     def.MaxTensionForce,
		maxCompressionForce: def.MaxCompressionForce,
		impulse:             def.Impulse,
		velocity:            def.Velocity,
	}

	jointId := JointId{Index1: int32(joint.jointId + 1), World0: world.worldId, Generation: pair.joint.generation}
	if world.recording != nil {
		recArgs := b3RecArgs_CreatePogoJoint{world: worldId, def: *def}
		b3RecWriteRet_CreatePogoJoint(world.recording, &recArgs, jointId)
	}
	return jointId
}

// IsValid checks the joint settings before creating a native joint.
func (def *TireJointDef) IsValid() bool {
	return b3IsValidJointDef(&def.Base) &&
		(IsValidVec3(def.Normal) && IsNormalized(def.Normal)) &&
		(IsValidFloat(def.Radius) && def.Radius >= 0.0) &&
		(IsValidFloat(def.HalfWidth) && 0.0 <= def.HalfWidth && def.HalfWidth <= def.Radius) &&
		(IsValidFloat(def.MaxSuspensionLength) && def.MaxSuspensionLength >= 0.0) &&
		(IsValidFloat(def.RestLength) && def.RestLength >= 0.0) &&
		(IsValidFloat(def.SuspensionHertz) && def.SuspensionHertz >= 0.0) &&
		(IsValidFloat(def.SuspensionDampingRatio) && def.SuspensionDampingRatio >= 0.0) &&
		(IsValidFloat(def.BumpDampingRatio) && def.BumpDampingRatio >= 0.0) &&
		(IsValidFloat(def.MaxSuspensionForce) && def.MaxSuspensionForce >= 0.0) &&
		(IsValidFloat(def.BumpStopHertz) && def.BumpStopHertz >= 0.0) &&
		(IsValidFloat(def.BumpStopDampingRatio) && def.BumpStopDampingRatio >= 0.0) &&
		(IsValidFloat(def.LateralFriction) && def.LateralFriction >= 0.0) &&
		(IsValidFloat(def.RollingFriction) && def.RollingFriction >= 0.0) &&
		(IsValidFloat(def.RollingResistance) && def.RollingResistance >= 0.0) &&
		(IsValidFloat(def.BrakeForce) && def.BrakeForce >= 0.0) &&
		IsValidFloat(def.TireForceHeight) &&
		IsValidFloat(def.SuspensionImpulse) &&
		IsValidFloat(def.StopImpulse) &&
		IsValidFloat(def.LateralImpulse) &&
		IsValidFloat(def.RollingImpulse)
}

func CreateTireJoint(worldId WorldId, def *TireJointDef) JointId {
	if !b3CheckJointDef(&def.Base) || !def.IsValid() {
		b3Assert(false, "valid TireJointDef")
		return JointId{}
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointId{}
	}

	pair := b3CreateJoint(world, &def.Base, TireJoint)
	joint := pair.jointSim

	rotationA := b3GetBodyTransform(world, joint.bodyIdA).Q

	joint.tireJoint = b3TireJoint{
		localNormal:        InvRotateVector(rotationA, def.Normal),
		radius:             def.Radius,
		halfWidth:          def.HalfWidth,
		maxLength:          def.MaxSuspensionLength,
		restLength:         def.RestLength,
		hertz:              def.SuspensionHertz,
		dampingRatio:       def.SuspensionDampingRatio,
		bumpDampingRatio:   def.BumpDampingRatio,
		maxSuspensionForce: def.MaxSuspensionForce,
		stopHertz:          def.BumpStopHertz,
		stopDampingRatio:   def.BumpStopDampingRatio,
		lateralFriction:    def.LateralFriction,
		rollingFriction:    def.RollingFriction,
		rollingResistance:  def.RollingResistance,
		brakeForce:         def.BrakeForce,
		forceHeight:        def.TireForceHeight,
		suspensionImpulse:  MaxFloat(def.SuspensionImpulse, 0.0),
		stopImpulse:        MaxFloat(def.StopImpulse, 0.0),
		lateralImpulse:     def.LateralImpulse,
		rollingImpulse:     def.RollingImpulse,
		indexA:             NullIndex,
		indexB:             NullIndex,
	}

	jointId := JointId{Index1: int32(joint.jointId + 1), World0: world.worldId, Generation: pair.joint.generation}
	if world.recording != nil {
		recArgs := b3RecArgs_CreateTireJoint{world: worldId, def: *def}
		b3RecWriteRet_CreateTireJoint(world.recording, &recArgs, jointId)
	}
	return jointId
}

// IsValid checks the joint settings before creating a native joint.
func (def *FilterJointDef) IsValid() bool {
	return b3IsValidJointDef(&def.Base)
}

func CreateFilterJoint(worldId WorldId, def *FilterJointDef) JointId {
	if !b3CheckJointDef(&def.Base) || !def.IsValid() {
		b3Assert(false, "valid FilterJointDef")
		return JointId{}
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointId{}
	}

	pair := b3CreateJoint(world, &def.Base, FilterJoint)
	joint := pair.jointSim

	jointId := JointId{Index1: int32(joint.jointId + 1), World0: world.worldId, Generation: pair.joint.generation}
	if world.recording != nil {
		recArgs := b3RecArgs_CreateFilterJoint{world: worldId, def: *def}
		b3RecWriteRet_CreateFilterJoint(world.recording, &recArgs, jointId)
	}
	return jointId
}

// IsValid checks the joint settings before creating a native joint.
func (def *MotionLockJointDef) IsValid() bool {
	return b3IsValidJointDef(&def.Base)
}

func CreateMotionLockJoint(worldId WorldId, def *MotionLockJointDef) JointId {
	if !b3CheckJointDef(&def.Base) || !def.IsValid() {
		b3Assert(false, "valid MotionLockJointDef")
		return JointId{}
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointId{}
	}

	pair := b3CreateJoint(world, &def.Base, MotionLockJoint)
	joint := pair.jointSim

	joint.motionLockJoint = b3MotionLockJoint{
		lockLinear:     [3]bool{def.LockLinearX, def.LockLinearY, def.LockLinearZ},
		lockRotationXY: def.LockAngularXY,
	}

	jointId := JointId{Index1: int32(joint.jointId + 1), World0: world.worldId, Generation: pair.joint.generation}
	if world.recording != nil {
		recArgs := b3RecArgs_CreateMotionLockJoint{world: worldId, def: *def}
		b3RecWriteRet_CreateMotionLockJoint(world.recording, &recArgs, jointId)
	}
	return jointId
}

// IsValid checks the joint settings before creating a native joint.
func (def *ParallelJointDef) IsValid() bool {
	return b3IsValidJointDef(&def.Base) &&
		(IsValidFloat(def.Hertz) && def.Hertz >= 0.0) &&
		(IsValidFloat(def.DampingRatio) && def.DampingRatio >= 0.0) &&
		(IsValidFloat(def.MaxTorque) && def.MaxTorque >= 0.0)
}

func CreateParallelJoint(worldId WorldId, def *ParallelJointDef) JointId {
	if !b3CheckJointDef(&def.Base) || !def.IsValid() {
		b3Assert(false, "valid ParallelJointDef")
		return JointId{}
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointId{}
	}

	pair := b3CreateJoint(world, &def.Base, ParallelJoint)
	joint := pair.jointSim

	joint.parallelJoint = b3ParallelJoint{
		hertz:        def.Hertz,
		dampingRatio: def.DampingRatio,
		maxTorque:    def.MaxTorque,
	}

	jointId := JointId{Index1: int32(joint.jointId + 1), World0: world.worldId, Generation: pair.joint.generation}
	if world.recording != nil {
		recArgs := b3RecArgs_CreateParallelJoint{world: worldId, def: *def}
		b3RecWriteRet_CreateParallelJoint(world.recording, &recArgs, jointId)
	}
	return jointId
}

// IsValid checks the joint settings before creating a native joint.
func (def *PrismaticJointDef) IsValid() bool {
	return b3IsValidJointDef(&def.Base) &&
		IsValidFloat(def.Hertz) &&
		IsValidFloat(def.DampingRatio) &&
		IsValidFloat(def.TargetTranslation) &&
		IsValidFloat(def.LowerTranslation) &&
		IsValidFloat(def.UpperTranslation) &&
		IsValidFloat(def.MaxMotorForce) &&
		IsValidFloat(def.MotorSpeed) &&
		(def.LowerTranslation <= def.UpperTranslation)
}

func CreatePrismaticJoint(worldId WorldId, def *PrismaticJointDef) JointId {
	if !b3CheckJointDef(&def.Base) || !def.IsValid() {
		b3Assert(false, "valid PrismaticJointDef")
		return JointId{}
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointId{}
	}

	pair := b3CreateJoint(world, &def.Base, PrismaticJoint)
	joint := pair.jointSim

	joint.prismaticJoint = b3PrismaticJoint{
		hertz:             def.Hertz,
		dampingRatio:      def.DampingRatio,
		targetTranslation: def.TargetTranslation,
		lowerTranslation:  def.LowerTranslation,
		upperTranslation:  def.UpperTranslation,
		maxMotorForce:     def.MaxMotorForce,
		motorSpeed:        def.MotorSpeed,
		enableSpring:      def.EnableSpring,
		enableLimit:       def.EnableLimit,
		enableMotor:       def.EnableMotor,
	}

	jointId := JointId{Index1: int32(joint.jointId + 1), World0: world.worldId, Generation: pair.joint.generation}
	if world.recording != nil {
		recArgs := b3RecArgs_CreatePrismaticJoint{world: worldId, def: *def}
		b3RecWriteRet_CreatePrismaticJoint(world.recording, &recArgs, jointId)
	}
	return jointId
}

// IsValid checks the joint settings before creating a native joint.
func (def *RevoluteJointDef) IsValid() bool {
	return b3IsValidJointDef(&def.Base) &&
		IsValidFloat(def.TargetAngle) &&
		IsValidFloat(def.Hertz) &&
		IsValidFloat(def.DampingRatio) &&
		IsValidFloat(def.LowerAngle) &&
		IsValidFloat(def.UpperAngle) &&
		IsValidFloat(def.MaxMotorTorque) &&
		IsValidFloat(def.MotorSpeed)
}

func CreateRevoluteJoint(worldId WorldId, def *RevoluteJointDef) JointId {
	if !b3CheckJointDef(&def.Base) || !def.IsValid() {
		b3Assert(false, "valid RevoluteJointDef")
		return JointId{}
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointId{}
	}

	pair := b3CreateJoint(world, &def.Base, RevoluteJoint)
	joint := pair.jointSim

	lowerAngle := MinFloat(def.LowerAngle, def.UpperAngle)
	upperAngle := MaxFloat(def.LowerAngle, def.UpperAngle)

	joint.revoluteJoint = b3RevoluteJoint{
		hertz:          def.Hertz,
		dampingRatio:   def.DampingRatio,
		targetAngle:    ClampFloat(def.TargetAngle, -PI, PI),
		lowerAngle:     ClampFloat(lowerAngle, -0.99*PI, 0.99*PI),
		upperAngle:     ClampFloat(upperAngle, -0.99*PI, 0.99*PI),
		maxMotorTorque: def.MaxMotorTorque,
		motorSpeed:     def.MotorSpeed,
		enableSpring:   def.EnableSpring,
		enableLimit:    def.EnableLimit,
		enableMotor:    def.EnableMotor,
	}

	jointId := JointId{Index1: int32(joint.jointId + 1), World0: world.worldId, Generation: pair.joint.generation}
	if world.recording != nil {
		recArgs := b3RecArgs_CreateRevoluteJoint{world: worldId, def: *def}
		b3RecWriteRet_CreateRevoluteJoint(world.recording, &recArgs, jointId)
	}
	return jointId
}

// IsValid checks the joint settings before creating a native joint.
func (def *SphericalJointDef) IsValid() bool {
	return b3IsValidJointDef(&def.Base) &&
		IsValidFloat(def.Hertz) &&
		IsValidFloat(def.DampingRatio) &&
		IsValidQuat(def.TargetRotation) &&
		(IsValidFloat(def.ConeAngle) && 0.0 <= def.ConeAngle && def.ConeAngle <= 0.99*PI) &&
		IsValidFloat(def.LowerTwistAngle) &&
		IsValidFloat(def.UpperTwistAngle) &&
		IsValidFloat(def.MaxMotorTorque) &&
		IsValidVec3(def.MotorVelocity)
}

func CreateSphericalJoint(worldId WorldId, def *SphericalJointDef) JointId {
	if !b3CheckJointDef(&def.Base) || !def.IsValid() {
		b3Assert(false, "valid SphericalJointDef")
		return JointId{}
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointId{}
	}

	pair := b3CreateJoint(world, &def.Base, SphericalJoint)
	joint := pair.jointSim

	lowerAngle := MinFloat(def.LowerTwistAngle, def.UpperTwistAngle)
	upperAngle := MaxFloat(def.LowerTwistAngle, def.UpperTwistAngle)

	joint.sphericalJoint = b3SphericalJoint{
		hertz:            def.Hertz,
		dampingRatio:     def.DampingRatio,
		targetRotation:   def.TargetRotation,
		coneAngle:        ClampFloat(def.ConeAngle, 0.0, 0.5*PI),
		lowerTwistAngle:  ClampFloat(lowerAngle, -0.99*PI, 0.99*PI),
		upperTwistAngle:  ClampFloat(upperAngle, -0.99*PI, 0.99*PI),
		maxMotorTorque:   def.MaxMotorTorque,
		motorVelocity:    def.MotorVelocity,
		enableSpring:     def.EnableSpring,
		enableConeLimit:  def.EnableConeLimit,
		enableTwistLimit: def.EnableTwistLimit,
		enableMotor:      def.EnableMotor,
	}

	jointId := JointId{Index1: int32(joint.jointId + 1), World0: world.worldId, Generation: pair.joint.generation}
	if world.recording != nil {
		recArgs := b3RecArgs_CreateSphericalJoint{world: worldId, def: *def}
		b3RecWriteRet_CreateSphericalJoint(world.recording, &recArgs, jointId)
	}
	return jointId
}

// IsValid checks the joint settings before creating a native joint.
func (def *WeldJointDef) IsValid() bool {
	return b3IsValidJointDef(&def.Base) &&
		(IsValidFloat(def.AngularHertz) && def.AngularHertz >= 0.0) &&
		(IsValidFloat(def.AngularDampingRatio) && def.AngularDampingRatio >= 0.0) &&
		(IsValidFloat(def.LinearHertz) && def.LinearHertz >= 0.0) &&
		(IsValidFloat(def.LinearDampingRatio) && def.LinearDampingRatio >= 0.0)
}

func CreateWeldJoint(worldId WorldId, def *WeldJointDef) JointId {
	if !b3CheckJointDef(&def.Base) || !def.IsValid() {
		b3Assert(false, "valid WeldJointDef")
		return JointId{}
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointId{}
	}

	pair := b3CreateJoint(world, &def.Base, WeldJoint)
	joint := pair.jointSim

	joint.weldJoint = b3WeldJoint{
		linearHertz:         def.LinearHertz,
		linearDampingRatio:  def.LinearDampingRatio,
		angularHertz:        def.AngularHertz,
		angularDampingRatio: def.AngularDampingRatio,
	}

	jointId := JointId{Index1: int32(joint.jointId + 1), World0: world.worldId, Generation: pair.joint.generation}
	if world.recording != nil {
		recArgs := b3RecArgs_CreateWeldJoint{world: worldId, def: *def}
		b3RecWriteRet_CreateWeldJoint(world.recording, &recArgs, jointId)
	}
	return jointId
}

// IsValid checks the joint settings before creating a native joint.
func (def *WheelJointDef) IsValid() bool {
	return b3IsValidJointDef(&def.Base) &&
		IsValidFloat(def.SuspensionHertz) &&
		IsValidFloat(def.SuspensionDampingRatio) &&
		IsValidFloat(def.LowerSuspensionLimit) &&
		IsValidFloat(def.UpperSuspensionLimit) &&
		IsValidFloat(def.MaxSpinTorque) &&
		IsValidFloat(def.SpinSpeed) &&
		IsValidFloat(def.SteeringHertz) &&
		IsValidFloat(def.SteeringDampingRatio) &&
		IsValidFloat(def.TargetSteeringAngle) &&
		IsValidFloat(def.MaxSteeringTorque) &&
		IsValidFloat(def.LowerSteeringLimit) &&
		IsValidFloat(def.UpperSteeringLimit) &&
		(def.LowerSuspensionLimit <= def.UpperSuspensionLimit)
}

func CreateWheelJoint(worldId WorldId, def *WheelJointDef) JointId {
	if !b3CheckJointDef(&def.Base) || !def.IsValid() {
		b3Assert(false, "valid WheelJointDef")
		return JointId{}
	}

	world := b3GetUnlockedWorldFromId(worldId)
	if world == nil {
		return JointId{}
	}

	pair := b3CreateJoint(world, &def.Base, WheelJoint)
	joint := pair.jointSim

	joint.wheelJoint = b3WheelJoint{
		enableSuspensionSpring: def.EnableSuspensionSpring,
		suspensionHertz:        def.SuspensionHertz,
		suspensionDampingRatio: def.SuspensionDampingRatio,
		enableSuspensionLimit:  def.EnableSuspensionLimit,
		lowerSuspensionLimit:   def.LowerSuspensionLimit,
		upperSuspensionLimit:   def.UpperSuspensionLimit,
		enableSpinMotor:        def.EnableSpinMotor,
		maxSpinTorque:          def.MaxSpinTorque,
		spinSpeed:              def.SpinSpeed,
		enableSteering:         def.EnableSteering,
		steeringHertz:          def.SteeringHertz,
		steeringDampingRatio:   def.SteeringDampingRatio,
		targetSteeringAngle:    def.TargetSteeringAngle,
		maxSteeringTorque:      def.MaxSteeringTorque,
		enableSteeringLimit:    def.EnableSteeringLimit,
		lowerSteeringLimit:     def.LowerSteeringLimit,
		upperSteeringLimit:     def.UpperSteeringLimit,
	}

	jointId := JointId{Index1: int32(joint.jointId + 1), World0: world.worldId, Generation: pair.joint.generation}
	if world.recording != nil {
		recArgs := b3RecArgs_CreateWheelJoint{world: worldId, def: *def}
		b3RecWriteRet_CreateWheelJoint(world.recording, &recArgs, jointId)
	}
	return jointId
}

func b3DestroyJointInternal(world *b3World, joint *b3Joint, wakeBodies bool) {
	jointId := joint.jointId

	edgeA := &joint.edges[0]
	edgeB := &joint.edges[1]

	idA := edgeA.bodyId
	idB := edgeB.bodyId
	bodyA := &world.bodies.data[idA]
	bodyB := &world.bodies.data[idB]

	// Remove from body A.
	if edgeA.prevKey != NullIndex {
		prevJoint := &world.joints.data[edgeA.prevKey>>1]
		prevEdge := &prevJoint.edges[edgeA.prevKey&1]
		prevEdge.nextKey = edgeA.nextKey
	}

	if edgeA.nextKey != NullIndex {
		nextJoint := &world.joints.data[edgeA.nextKey>>1]
		nextEdge := &nextJoint.edges[edgeA.nextKey&1]
		nextEdge.prevKey = edgeA.prevKey
	}

	edgeKeyA := (jointId << 1) | 0
	if bodyA.headJointKey == edgeKeyA {
		bodyA.headJointKey = edgeA.nextKey
	}

	bodyA.jointCount -= 1

	// Remove from body B.
	if edgeB.prevKey != NullIndex {
		prevJoint := &world.joints.data[edgeB.prevKey>>1]
		prevEdge := &prevJoint.edges[edgeB.prevKey&1]
		prevEdge.nextKey = edgeB.nextKey
	}

	if edgeB.nextKey != NullIndex {
		nextJoint := &world.joints.data[edgeB.nextKey>>1]
		nextEdge := &nextJoint.edges[edgeB.nextKey&1]
		nextEdge.prevKey = edgeB.prevKey
	}

	edgeKeyB := (jointId << 1) | 1
	if bodyB.headJointKey == edgeKeyB {
		bodyB.headJointKey = edgeB.nextKey
	}

	bodyB.jointCount -= 1

	if joint.islandId != NullIndex {
		b3Assert(joint.setIndex > b3DisabledSet, "joint.setIndex > b3DisabledSet")
		b3UnlinkJoint(world, joint)
	} else {
		b3Assert(joint.setIndex <= b3DisabledSet, "joint.setIndex <= b3DisabledSet")
	}

	// Remove joint from solver set that owns it.
	setIndex := joint.setIndex
	localIndex := joint.localIndex

	if setIndex == b3AwakeSet {
		b3RemoveJointFromGraph(world, joint.edges[0].bodyId, joint.edges[1].bodyId, joint.colorIndex, localIndex)
	} else {
		set := b3GetSolverSet(world, setIndex)
		movedIndex := set.jointSims.removeSwap(localIndex)
		if movedIndex != NullIndex {
			movedJointSim := &set.jointSims.data[localIndex]
			movedId := movedJointSim.jointId
			movedJoint := &world.joints.data[movedId]
			b3Assert(movedJoint.localIndex == movedIndex, "movedJoint.localIndex == movedIndex")
			movedJoint.localIndex = localIndex
		}
	}

	joint.setIndex = NullIndex
	joint.localIndex = NullIndex
	joint.colorIndex = NullIndex
	joint.jointId = NullIndex
	b3FreeId(&world.jointIdPool, jointId)

	if wakeBodies {
		b3WakeBody(world, bodyA)
		b3WakeBody(world, bodyB)
	}

	b3ValidateSolverSets(world)
}

func DestroyJoint(jointId JointId, wakeAttached bool) {
	world := b3GetWorld(int(jointId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_DestroyJoint{joint: jointId, wakeAttached: wakeAttached}
		b3RecWrite_DestroyJoint(world.recording, &recArgs)
	}

	joint := b3GetJointFullId(world, jointId)
	b3DestroyJointInternal(world, joint, wakeAttached)
}

func JointGetType(jointId JointId) JointType {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	return joint.jointType
}

func JointGetBodyA(jointId JointId) BodyId {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	return b3MakeBodyId(world, joint.edges[0].bodyId)
}

func JointGetBodyB(jointId JointId) BodyId {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	return b3MakeBodyId(world, joint.edges[1].bodyId)
}

func JointGetWorld(jointId JointId) WorldId {
	world := b3GetWorld(int(jointId.World0))
	return WorldId{Index1: jointId.World0 + 1, Generation: world.generation}
}

func JointSetLocalFrameA(jointId JointId, localFrame Transform) {
	if !IsValidTransform(localFrame) {
		b3Log("invalid input in JointSetLocalFrameA\n")
		b3Assert(false, "IsValidTransform(localFrame)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_JointSetLocalFrameA{joint: jointId, localFrame: localFrame}
		b3RecWrite_JointSetLocalFrameA(world.recording, &recArgs)
	}
	joint := b3GetJointFullId(world, jointId)
	jointSim := b3GetJointSim(world, joint)
	jointSim.localFrameA = localFrame
}

func JointGetLocalFrameA(jointId JointId) Transform {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	jointSim := b3GetJointSim(world, joint)
	return jointSim.localFrameA
}

func JointSetLocalFrameB(jointId JointId, localFrame Transform) {
	if !IsValidTransform(localFrame) {
		b3Log("invalid input in JointSetLocalFrameB\n")
		b3Assert(false, "IsValidTransform(localFrame)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_JointSetLocalFrameB{joint: jointId, localFrame: localFrame}
		b3RecWrite_JointSetLocalFrameB(world.recording, &recArgs)
	}
	joint := b3GetJointFullId(world, jointId)
	jointSim := b3GetJointSim(world, joint)
	jointSim.localFrameB = localFrame
}

func JointGetLocalFrameB(jointId JointId) Transform {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	jointSim := b3GetJointSim(world, joint)
	return jointSim.localFrameB
}

func JointSetCollideConnected(jointId JointId, shouldCollide bool) {
	world := b3GetUnlockedWorld(int(jointId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_JointSetCollideConnected{joint: jointId, shouldCollide: shouldCollide}
		b3RecWrite_JointSetCollideConnected(world.recording, &recArgs)
	}

	joint := b3GetJointFullId(world, jointId)
	if joint.collideConnected == shouldCollide {
		return
	}

	joint.collideConnected = shouldCollide

	bodyA := &world.bodies.data[joint.edges[0].bodyId]
	bodyB := &world.bodies.data[joint.edges[1].bodyId]

	if shouldCollide {
		shapeId := bodyB.headShapeId
		if bodyA.shapeCount < bodyB.shapeCount {
			shapeId = bodyA.headShapeId
		}
		for shapeId != NullIndex {
			shape := &world.shapes.data[shapeId]
			if shape.proxyKey != NullIndex {
				b3BroadPhaseMarkProxyMovedSerial(&world.broadPhase, shape.proxyKey)
			}
			shapeId = shape.nextShapeId
		}
	} else {
		b3DestroyContactsBetweenBodies(world, bodyA, bodyB)
	}
}

func JointGetCollideConnected(jointId JointId) bool {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	return joint.collideConnected
}

func JointSetUserData(jointId JointId, userData any) {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	joint.userData = userData
}

func JointGetUserData(jointId JointId) any {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	return joint.userData
}

func JointWakeBodies(jointId JointId) {
	world := b3GetUnlockedWorld(int(jointId.World0))
	if world == nil {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_JointWakeBodies{joint: jointId}
		b3RecWrite_JointWakeBodies(world.recording, &recArgs)
	}

	world.locked = true

	joint := b3GetJointFullId(world, jointId)
	bodyA := &world.bodies.data[joint.edges[0].bodyId]
	bodyB := &world.bodies.data[joint.edges[1].bodyId]

	b3WakeBody(world, bodyA)
	b3WakeBody(world, bodyB)

	world.locked = false
}

func JointIsAwake(jointId JointId) bool {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	return joint.setIndex == b3AwakeSet
}

func b3GetJointSimTorque(world *b3World, base *b3JointSim) Vec3 {
	switch base.jointType {
	case ParallelJoint:
		return b3GetParallelJointTorque(world, base)
	case DistanceJoint:
		return Vec3Zero
	case FilterJoint:
		return Vec3Zero
	case MotorJoint:
		return b3GetMotorJointTorque(world, base)
	case PrismaticJoint:
		return b3GetPrismaticJointTorque(world, base)
	case RevoluteJoint:
		return b3GetRevoluteJointTorque(world, base)
	case SphericalJoint:
		return b3GetSphericalJointTorque(world, base)
	case WeldJoint:
		return b3GetWeldJointTorque(world, base)
	case WheelJoint:
		return b3GetWheelJointTorque(world, base)
	case MoverJoint, PogoJoint, TireJoint:
		return Vec3Zero
	case MotionLockJoint:
		return b3GetMotionLockJointTorque(world, base)
	default:
		b3Assert(false, "invalid joint type")
		return Vec3Zero
	}
}

func b3GetJointReaction(world *b3World, sim *b3JointSim, invTimeStep float32, force, torque *float32) {
	linearImpulse := float32(0.0)

	switch sim.jointType {
	case DistanceJoint:
		joint := &sim.distanceJoint
		linearImpulse = AbsFloat(joint.impulse + joint.lowerImpulse - joint.upperImpulse + joint.motorImpulse)
	case MotorJoint:
		joint := &sim.motorJoint
		linearImpulse = Length(Add(joint.linearVelocityImpulse, joint.linearSpringImpulse))
	case PrismaticJoint:
		joint := &sim.prismaticJoint
		impulse := Vec3{
			X: joint.motorImpulse + joint.lowerImpulse - joint.upperImpulse,
			Y: joint.perpImpulse.X,
			Z: joint.perpImpulse.Y,
		}
		linearImpulse = Length(impulse)
	case RevoluteJoint:
		linearImpulse = Length(sim.revoluteJoint.linearImpulse)
	case SphericalJoint:
		linearImpulse = Length(sim.sphericalJoint.linearImpulse)
	case WeldJoint:
		linearImpulse = Length(sim.weldJoint.linearImpulse)
	case WheelJoint:
		joint := &sim.wheelJoint
		perpImpulse := joint.linearImpulse
		axialImpulse := joint.suspensionSpringImpulse + joint.lowerSuspensionImpulse - joint.upperSuspensionImpulse
		linearImpulse = b3Sqrtf(float32(perpImpulse.X*perpImpulse.X) + float32(perpImpulse.Y*perpImpulse.Y) + float32(axialImpulse*axialImpulse))
	case MoverJoint:
		linearImpulse = b3Length2(sim.moverJoint.impulse)
	case PogoJoint:
		linearImpulse = AbsFloat(sim.pogoJoint.impulse)
	case TireJoint:
		joint := &sim.tireJoint
		impulse := Vec3{
			X: joint.suspensionImpulse + joint.stopImpulse,
			Y: joint.lateralImpulse,
			Z: joint.rollingImpulse,
		}
		linearImpulse = Length(impulse)
	case MotionLockJoint:
		linearImpulse = Length(sim.motionLockJoint.linearImpulse)
	}

	*force = linearImpulse * invTimeStep

	torqueVector := b3GetJointSimTorque(world, sim)
	*torque = Length(torqueVector)
}

func b3GetJointConstraintForce(world *b3World, joint *b3Joint) Vec3 {
	base := b3GetJointSim(world, joint)

	switch joint.jointType {
	case ParallelJoint:
		return Vec3Zero
	case DistanceJoint:
		return b3GetDistanceJointForce(world, base)
	case FilterJoint:
		return Vec3Zero
	case MotorJoint:
		return b3GetMotorJointForce(world, base)
	case PrismaticJoint:
		return b3GetPrismaticJointForce(world, base)
	case RevoluteJoint:
		return b3GetRevoluteJointForce(world, base)
	case SphericalJoint:
		return b3GetSphericalJointForce(world, base)
	case WeldJoint:
		return b3GetWeldJointForce(world, base)
	case WheelJoint:
		return b3GetWheelJointForce(world, base)
	case MoverJoint:
		return b3GetMoverJointForce(world, base)
	case PogoJoint:
		return b3GetPogoJointForce(world, base)
	case TireJoint:
		return b3GetTireJointForce(world, base)
	case MotionLockJoint:
		return b3GetMotionLockJointForce(world, base)
	default:
		b3Assert(false, "invalid joint type")
		return Vec3Zero
	}
}

func b3GetJointConstraintTorque(world *b3World, joint *b3Joint) Vec3 {
	return b3GetJointSimTorque(world, b3GetJointSim(world, joint))
}

func JointGetConstraintForce(jointId JointId) Vec3 {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	return b3GetJointConstraintForce(world, joint)
}

func JointGetConstraintTorque(jointId JointId) Vec3 {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	return b3GetJointConstraintTorque(world, joint)
}

func JointGetLinearSeparation(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	base := b3GetJointSim(world, joint)

	xfA := b3GetBodyTransform(world, joint.edges[0].bodyId)
	xfB := b3GetBodyTransform(world, joint.edges[1].bodyId)

	pA := TransformWorldPoint(xfA, base.localFrameA.P)
	pB := TransformWorldPoint(xfB, base.localFrameB.P)
	dp := SubPos(pB, pA)

	switch joint.jointType {
	case ParallelJoint:
		return 0.0
	case DistanceJoint:
		distanceJoint := &base.distanceJoint
		length := Length(dp)
		if distanceJoint.enableSpring {
			if distanceJoint.enableLimit {
				if length < distanceJoint.minLength {
					return distanceJoint.minLength - length
				}
				if length > distanceJoint.maxLength {
					return length - distanceJoint.maxLength
				}
				return 0.0
			}
			return 0.0
		}
		return AbsFloat(length - distanceJoint.length)
	case MotorJoint, MoverJoint, PogoJoint, TireJoint, FilterJoint:
		return 0.0
	case MotionLockJoint:
		motionLockJoint := &base.motionLockJoint
		localDelta := InvRotateVector(MulQuat(xfA.Q, base.localFrameA.Q), dp)
		if !motionLockJoint.lockLinear[0] {
			localDelta.X = 0.0
		}
		if !motionLockJoint.lockLinear[1] {
			localDelta.Y = 0.0
		}
		if !motionLockJoint.lockLinear[2] {
			localDelta.Z = 0.0
		}
		return Length(localDelta)
	case PrismaticJoint:
		prismaticJoint := &base.prismaticJoint
		axisA := RotateVector(xfA.Q, Vec3AxisX)
		perpA := Perp(axisA)
		perpendicularSeparation := AbsFloat(Dot(perpA, dp))
		limitSeparation := float32(0.0)
		if prismaticJoint.enableLimit {
			translation := Dot(axisA, dp)
			if translation < prismaticJoint.lowerTranslation {
				limitSeparation = prismaticJoint.lowerTranslation - translation
			}
			if prismaticJoint.upperTranslation < translation {
				limitSeparation = translation - prismaticJoint.upperTranslation
			}
		}
		return b3Sqrtf(float32(perpendicularSeparation*perpendicularSeparation) + float32(limitSeparation*limitSeparation))
	case RevoluteJoint, SphericalJoint:
		return Length(dp)
	case WeldJoint:
		if base.weldJoint.linearHertz == 0.0 {
			return Length(dp)
		}
		return 0.0
	case WheelJoint:
		wheelJoint := &base.wheelJoint
		axisA := RotateVector(xfA.Q, Vec3AxisX)
		perpA := Perp(axisA)
		perpendicularSeparation := AbsFloat(Dot(perpA, dp))
		limitSeparation := float32(0.0)
		if wheelJoint.enableSuspensionLimit {
			translation := Dot(axisA, dp)
			if translation < wheelJoint.lowerSuspensionLimit {
				limitSeparation = wheelJoint.lowerSuspensionLimit - translation
			}
			if wheelJoint.upperSuspensionLimit < translation {
				limitSeparation = translation - wheelJoint.upperSuspensionLimit
			}
		}
		return b3Sqrtf(float32(perpendicularSeparation*perpendicularSeparation) + float32(limitSeparation*limitSeparation))
	default:
		b3Assert(false, "invalid joint type")
		return 0.0
	}
}

func JointGetAngularSeparation(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointFullId(world, jointId)
	base := b3GetJointSim(world, joint)

	xfA := b3GetBodyTransform(world, joint.edges[0].bodyId)
	xfB := b3GetBodyTransform(world, joint.edges[1].bodyId)

	relQ := InvMulQuat(xfA.Q, xfB.Q)

	switch joint.jointType {
	case ParallelJoint:
		relQ.V.Z = 0.0
		return GetQuatAngle(relQ)
	case DistanceJoint, MotorJoint, MoverJoint, PogoJoint, TireJoint, FilterJoint:
		return 0.0
	case MotionLockJoint:
		if !base.motionLockJoint.lockRotationXY {
			return 0.0
		}
		axisA := RotateVector(MulQuat(xfA.Q, base.localFrameA.Q), Vec3AxisZ)
		axisB := RotateVector(MulQuat(xfB.Q, base.localFrameB.Q), Vec3AxisZ)
		return Atan2(Length(Cross(axisA, axisB)), Dot(axisA, axisB))
	case PrismaticJoint:
		return GetQuatAngle(relQ)
	case RevoluteJoint:
		revoluteJoint := &base.revoluteJoint
		if revoluteJoint.enableLimit {
			angle := GetTwistAngle(relQ)
			if angle < revoluteJoint.lowerAngle {
				return GetQuatAngle(relQ)
			}
			if revoluteJoint.upperAngle < angle {
				return GetQuatAngle(relQ)
			}
		}
		relQ.V.Z = 0.0
		return GetQuatAngle(relQ)
	case SphericalJoint:
		sphericalJoint := &base.sphericalJoint
		sum := float32(0.0)
		if sphericalJoint.enableConeLimit {
			swingAngle := GetSwingAngle(relQ)
			sum += MaxFloat(0.0, swingAngle-sphericalJoint.coneAngle)
		}
		if sphericalJoint.enableTwistLimit {
			twistAngle := GetTwistAngle(relQ)
			sum += MaxFloat(0.0, sphericalJoint.lowerTwistAngle-twistAngle)
			sum += MaxFloat(0.0, twistAngle-sphericalJoint.upperTwistAngle)
		}
		return sum
	case WeldJoint:
		if base.weldJoint.angularHertz == 0.0 {
			return GetQuatAngle(relQ)
		}
		return 0.0
	case WheelJoint:
		b3Assert(false, "wheel joint angular separation not implemented")
		return 0.0
	default:
		b3Assert(false, "invalid joint type")
		return 0.0
	}
}

// b3SolvePointConstraint solves K = [(1/m1 + 1/m2)*eye(3) - skew(r1)*invI1*skew(r1) - skew(r2)*invI2*skew(r2)]
func b3SolvePointConstraint(mA, mB float32, iA, iB Matrix3, rA, rB, rhs Vec3) Vec3 {
	axy := float32(rA.Z*iA.CY.Y) - float32(rA.Y*iA.CZ.Y)
	axz := float32(rA.Z*iA.CY.Z) - float32(rA.Y*iA.CZ.Z)
	ay := Sub(MulSV(rA.X, iA.CZ), MulSV(rA.Z, iA.CX))
	az := Sub(MulSV(rA.Y, iA.CX), MulSV(rA.X, iA.CY))

	bxy := float32(rB.Z*iB.CY.Y) - float32(rB.Y*iB.CZ.Y)
	bxz := float32(rB.Z*iB.CY.Z) - float32(rB.Y*iB.CZ.Z)
	by := Sub(MulSV(rB.X, iB.CZ), MulSV(rB.Z, iB.CX))
	bz := Sub(MulSV(rB.Y, iB.CX), MulSV(rB.X, iB.CY))

	m := mA + mB
	kxx := (float32(axy*rA.Z) - float32(axz*rA.Y)) + (float32(bxy*rB.Z) - float32(bxz*rB.Y)) + m
	kyy := (float32(ay.Z*rA.X) - float32(ay.X*rA.Z)) + (float32(by.Z*rB.X) - float32(by.X*rB.Z)) + m
	kzz := (float32(az.X*rA.Y) - float32(az.Y*rA.X)) + (float32(bz.X*rB.Y) - float32(bz.Y*rB.X)) + m
	kxy := (float32(ay.Y*rA.Z) - float32(ay.Z*rA.Y)) + (float32(by.Y*rB.Z) - float32(by.Z*rB.Y))
	kxz := (float32(az.Y*rA.Z) - float32(az.Z*rA.Y)) + (float32(bz.Y*rB.Z) - float32(bz.Z*rB.Y))
	kyz := (float32(az.Z*rA.X) - float32(az.X*rA.Z)) + (float32(bz.Z*rB.X) - float32(bz.X*rB.Z))

	cxx := float32(kyy*kzz) - float32(kyz*kyz)
	cyy := float32(kxx*kzz) - float32(kxz*kxz)
	czz := float32(kxx*kyy) - float32(kxy*kxy)
	cxy := float32(kxz*kyz) - float32(kxy*kzz)
	cxz := float32(kxy*kyz) - float32(kyy*kxz)
	cyz := float32(kxy*kxz) - float32(kxx*kyz)

	det := float32(kxx*cxx) + float32(kxy*cxy) + float32(kxz*cxz)
	if AbsFloat(det) > 1000.0*fltMin {
		invDet := float32(1.0) / det
		return Vec3{
			X: invDet * (float32(cxx*rhs.X) + float32(cxy*rhs.Y) + float32(cxz*rhs.Z)),
			Y: invDet * (float32(cxy*rhs.X) + float32(cyy*rhs.Y) + float32(cyz*rhs.Z)),
			Z: invDet * (float32(cxz*rhs.X) + float32(cyz*rhs.Y) + float32(czz*rhs.Z)),
		}
	}

	return Vec3Zero
}

func b3PrepareJoint(joint *b3JointSim, context *b3StepContext) {
	hertz := MinFloat(joint.constraintHertz, 0.25*context.invH)
	joint.constraintSoftness = b3MakeSoft(hertz, joint.constraintDampingRatio, context.h)

	switch joint.jointType {
	case ParallelJoint:
		b3PrepareParallelJoint(joint, context)
	case DistanceJoint:
		b3PrepareDistanceJoint(joint, context)
	case FilterJoint:
	case MotorJoint:
		b3PrepareMotorJoint(joint, context)
	case PrismaticJoint:
		b3PreparePrismaticJoint(joint, context)
	case RevoluteJoint:
		b3PrepareRevoluteJoint(joint, context)
	case SphericalJoint:
		b3PrepareSphericalJoint(joint, context)
	case WeldJoint:
		b3PrepareWeldJoint(joint, context)
	case WheelJoint:
		b3PrepareWheelJoint(joint, context)
	case MoverJoint:
		b3PrepareMoverJoint(joint, context)
	case PogoJoint:
		b3PreparePogoJoint(joint, context)
	case TireJoint:
		b3PrepareTireJoint(joint, context)
	case MotionLockJoint:
		b3PrepareMotionLockJoint(joint, context)
	default:
		b3Assert(false, "invalid joint type")
	}
}

func b3WarmStartJoint(joint *b3JointSim, context *b3StepContext) {
	switch joint.jointType {
	case ParallelJoint:
		b3WarmStartParallelJoint(joint, context)
	case DistanceJoint:
		b3WarmStartDistanceJoint(joint, context)
	case FilterJoint:
	case MotorJoint:
		b3WarmStartMotorJoint(joint, context)
	case PrismaticJoint:
		b3WarmStartPrismaticJoint(joint, context)
	case RevoluteJoint:
		b3WarmStartRevoluteJoint(joint, context)
	case SphericalJoint:
		b3WarmStartSphericalJoint(joint, context)
	case WeldJoint:
		b3WarmStartWeldJoint(joint, context)
	case WheelJoint:
		b3WarmStartWheelJoint(joint, context)
	case MoverJoint:
		b3WarmStartMoverJoint(joint, context)
	case PogoJoint:
		b3WarmStartPogoJoint(joint, context)
	case TireJoint:
		b3WarmStartTireJoint(joint, context)
	case MotionLockJoint:
		b3WarmStartMotionLockJoint(joint, context)
	default:
		b3Assert(false, "invalid joint type")
	}
}

func b3SolveJoint(joint *b3JointSim, context *b3StepContext, useBias bool) {
	switch joint.jointType {
	case ParallelJoint:
		b3SolveParallelJoint(joint, context)
	case DistanceJoint:
		b3SolveDistanceJoint(joint, context, useBias)
	case FilterJoint:
	case MotorJoint:
		b3SolveMotorJoint(joint, context)
	case PrismaticJoint:
		b3SolvePrismaticJoint(joint, context, useBias)
	case RevoluteJoint:
		b3SolveRevoluteJoint(joint, context, useBias)
	case SphericalJoint:
		b3SolveSphericalJoint(joint, context, useBias)
	case WeldJoint:
		b3SolveWeldJoint(joint, context, useBias)
	case WheelJoint:
		b3SolveWheelJoint(joint, context, useBias)
	case MoverJoint:
		b3SolveMoverJoint(joint, context)
	case PogoJoint:
		b3SolvePogoJoint(joint, context, useBias)
	case TireJoint:
		b3SolveTireJoint(joint, context, useBias)
	case MotionLockJoint:
		b3SolveMotionLockJoint(joint, context, useBias)
	default:
		b3Assert(false, "invalid joint type")
	}
}

func b3PrepareJointsOverflow(context *b3StepContext) {
	graph := context.graph
	joints := graph.colors[b3OverflowIndex].jointSims.data
	for i := range joints {
		b3PrepareJoint(&joints[i], context)
	}
}

func b3WarmStartJointsOverflow(context *b3StepContext) {
	graph := context.graph
	joints := graph.colors[b3OverflowIndex].jointSims.data
	for i := range joints {
		b3WarmStartJoint(&joints[i], context)
	}
}

func b3SolveJointsOverflow(context *b3StepContext, useBias bool) {
	graph := context.graph
	joints := graph.colors[b3OverflowIndex].jointSims.data
	for i := range joints {
		b3SolveJoint(&joints[i], context, useBias)
	}
}

func b3DrawJoint(draw *DebugDraw, world *b3World, joint *b3Joint) {
	bodyA := &world.bodies.data[joint.edges[0].bodyId]
	bodyB := &world.bodies.data[joint.edges[1].bodyId]
	if bodyA.setIndex == b3DisabledSet || bodyB.setIndex == b3DisabledSet {
		return
	}

	jointSim := b3GetJointSim(world, joint)

	transformA := b3GetBodyTransformQuick(world, bodyA)
	transformB := b3GetBodyTransformQuick(world, bodyB)
	pA := TransformWorldPoint(transformA, jointSim.localFrameA.P)
	pB := TransformWorldPoint(transformB, jointSim.localFrameB.P)

	color := ColorDarkSeaGreen

	scale := MaxFloat(0.0001, draw.JointScale*joint.drawScale)

	switch joint.jointType {
	case ParallelJoint:
		b3DrawParallelJoint(draw, jointSim, transformA, transformB, scale)
	case DistanceJoint:
		b3DrawDistanceJoint(draw, jointSim, transformA, transformB)
	case FilterJoint:
		draw.DrawSegmentFcn(pA, pB, ColorGold, draw.Context)
	case MotorJoint:
		draw.DrawSegmentFcn(pA, pB, ColorPlum, draw.Context)
		draw.DrawPointFcn(pA, 8.0, ColorYellowGreen, draw.Context)
		draw.DrawPointFcn(pB, 8.0, ColorPlum, draw.Context)
	case PrismaticJoint:
		b3DrawPrismaticJoint(draw, jointSim, transformA, transformB, scale)
	case RevoluteJoint:
		b3DrawRevoluteJoint(draw, jointSim, transformA, transformB, scale)
	case SphericalJoint:
		b3DrawSphericalJoint(draw, jointSim, transformA, transformB, scale)
	case WeldJoint:
		b3DrawWeldJoint(draw, jointSim, transformA, transformB, scale)
	case WheelJoint:
		b3DrawWheelJoint(draw, jointSim, transformA, transformB, scale)
	case MoverJoint:
		b3DrawMoverJoint(draw, world, jointSim, transformA, transformB)
	case PogoJoint:
		b3DrawPogoJoint(draw, world, jointSim, transformA, transformB, scale)
	case TireJoint:
		b3DrawTireJoint(draw, world, jointSim, transformA, transformB, scale)
	case MotionLockJoint:
		b3DrawMotionLockJoint(draw, jointSim, transformA, transformB, scale)
	default:
		draw.DrawSegmentFcn(transformA.P, pA, color, draw.Context)
		draw.DrawSegmentFcn(pA, pB, color, draw.Context)
		draw.DrawSegmentFcn(transformB.P, pB, color, draw.Context)
	}

	if draw.DrawGraphColors {
		graphColors := [GraphColorCount]HexColor{
			ColorRed, ColorOrange, ColorYellow, ColorGreen, ColorCyan, ColorBlue,
			ColorViolet, ColorPink, ColorChocolate, ColorGoldenRod, ColorCoral, ColorRosyBrown,
			ColorAqua, ColorPeru, ColorLime, ColorGold, ColorPlum, ColorSnow,
			ColorTeal, ColorKhaki, ColorSalmon, ColorPeachPuff, ColorHoneyDew, ColorBlack,
		}

		colorIndex := joint.colorIndex
		if colorIndex != NullIndex {
			p := LerpPosition(pA, pB, 0.5)
			draw.DrawPointFcn(p, 5.0, graphColors[colorIndex], draw.Context)
		}
	}

	if draw.DrawJointExtras && joint.jointType != MoverJoint && joint.jointType != PogoJoint && joint.jointType != TireJoint {
		force := b3GetJointConstraintForce(world, joint)
		torque := b3GetJointConstraintTorque(world, joint)
		p := LerpPosition(pA, pB, 0.5)

		draw.DrawSegmentFcn(p, OffsetPos(p, MulSV(draw.ForceScale, force)), ColorAzure, draw.Context)

		buffer := fmt.Sprintf("f = %g, t = %g", Length(force), Length(torque))
		draw.DrawStringFcn(p, buffer, ColorAzure, draw.Context)
	}
}
