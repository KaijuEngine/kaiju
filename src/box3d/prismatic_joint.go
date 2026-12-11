// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

// Linear constraint (point-to-line)
// joint axis is along joint frame A local z-axis
// perpX and perpY are world vectors fixed in A
//
// d = pB - pA = xB + rB - xA - rA
// Cx = dot(perpX, d)
// Cy = dot(perpY, d)

// CdotX = dot(d, cross(wA, perpX)) + dot(perpX, vB + cross(wB, rB) - vA - cross(wA, rA))
//      = -dot(perpX, vA) - dot(cross(d + rA, perpX), wA) + dot(perpX, vB) + dot(cross(rB, perpX), vB)
// Jx = [-perpX, -cross(d + rA, perpX), perpX, cross(rB, perpX)]
// similar for perpY

// Motor/limit/spring linear constraint
// axis is the world joint axis fixed in A
//
// C = dot(axis, d)
// Cdot = dot(d, cross(wA, axis)) + dot(axis, vB + cross(wB, rB) - vA - cross(wA, rA))
// Cdot = -dot(axis, vA) - dot(cross(d + rA, axis), wA) + dot(axis, vB) + dot(cross(rB, axis), vB)
// J = [-axis -cross(d + rA, axis) axis cross(rB, axis)]

// Predictive limit is applied even when the limit is not active.
// Prevents a constraint speed that can lead to a constraint error in one time step.
// Want C2 = C1 + h * Cdot >= 0
// Or:
// Cdot + C1/h >= 0
// I do not apply a negative constraint error because that is handled in position correction.
// So:
// Cdot + max(C1, 0)/h >= 0

func PrismaticJointEnableLimit(jointId JointId, enableLimit bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PrismaticJointEnableLimit{joint: jointId, enableLimit: enableLimit}
		b3RecWrite_PrismaticJointEnableLimit(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	if enableLimit != base.prismaticJoint.enableLimit {
		base.prismaticJoint.lowerImpulse = 0.0
		base.prismaticJoint.upperImpulse = 0.0
	}
	base.prismaticJoint.enableLimit = enableLimit
}

func PrismaticJointIsLimitEnabled(jointId JointId) bool {
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	return base.prismaticJoint.enableLimit
}

func PrismaticJointGetLowerLimit(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	return base.prismaticJoint.lowerTranslation
}

func PrismaticJointGetUpperLimit(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	return base.prismaticJoint.upperTranslation
}

func PrismaticJointSetLimits(jointId JointId, lower, upper float32) {
	if !IsValidFloat(lower) {
		b3Log("invalid input: IsValidFloat(lower) in PrismaticJointSetLimits\n")
		b3Assert(false, "IsValidFloat(lower)")
		return
	}
	if !IsValidFloat(upper) {
		b3Log("invalid input: IsValidFloat(upper) in PrismaticJointSetLimits\n")
		b3Assert(false, "IsValidFloat(upper)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PrismaticJointSetLimits{joint: jointId, lower: lower, upper: upper}
		b3RecWrite_PrismaticJointSetLimits(world.recording, &recArgs)
	}
	lowerAngle := MinFloat(lower, upper)
	upperAngle := MaxFloat(lower, upper)

	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	base.prismaticJoint.lowerTranslation = lowerAngle
	base.prismaticJoint.upperTranslation = upperAngle
}

func PrismaticJointGetTranslation(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	transformA := b3GetBodyTransform(world, base.bodyIdA)
	transformB := b3GetBodyTransform(world, base.bodyIdB)

	jointAxis := RotateVector(base.localFrameA.Q, Vec3AxisX)
	jointAxis = RotateVector(transformA.Q, jointAxis)

	anchorA := RotateVector(transformA.Q, base.localFrameA.P)
	anchorB := RotateVector(transformB.Q, base.localFrameB.P)
	d := Add(SubPos(transformB.P, transformA.P), Sub(anchorB, anchorA))
	translation := Dot(d, jointAxis)
	return translation
}

func PrismaticJointEnableSpring(jointId JointId, enableSpring bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PrismaticJointEnableSpring{joint: jointId, enableSpring: enableSpring}
		b3RecWrite_PrismaticJointEnableSpring(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	if enableSpring != base.prismaticJoint.enableSpring {
		base.prismaticJoint.springImpulse = 0.0
	}
	base.prismaticJoint.enableSpring = enableSpring
}

func PrismaticJointIsSpringEnabled(jointId JointId) bool {
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	return base.prismaticJoint.enableSpring
}

func PrismaticJointSetTargetTranslation(jointId JointId, targetTranslation float32) {
	if !IsValidFloat(targetTranslation) {
		b3Log("invalid input: IsValidFloat(targetTranslation) in PrismaticJointSetTargetTranslation\n")
		b3Assert(false, "IsValidFloat(targetTranslation)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PrismaticJointSetTargetTranslation{joint: jointId, translation: targetTranslation}
		b3RecWrite_PrismaticJointSetTargetTranslation(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	base.prismaticJoint.targetTranslation = targetTranslation
}

func PrismaticJointGetTargetTranslation(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	return base.prismaticJoint.targetTranslation
}

func PrismaticJointSetSpringHertz(jointId JointId, hertz float32) {
	if !(IsValidFloat(hertz) && hertz >= 0.0) {
		b3Log("invalid input: IsValidFloat(hertz) && hertz >= 0.0 in PrismaticJointSetSpringHertz\n")
		b3Assert(false, "IsValidFloat(hertz) && hertz >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PrismaticJointSetSpringHertz{joint: jointId, hertz: hertz}
		b3RecWrite_PrismaticJointSetSpringHertz(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	base.prismaticJoint.hertz = hertz
}

func PrismaticJointGetSpringHertz(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	return base.prismaticJoint.hertz
}

func PrismaticJointSetSpringDampingRatio(jointId JointId, dampingRatio float32) {
	if !(IsValidFloat(dampingRatio) && dampingRatio >= 0.0) {
		b3Log("invalid input: IsValidFloat(dampingRatio) && dampingRatio >= 0.0 in PrismaticJointSetSpringDampingRatio\n")
		b3Assert(false, "IsValidFloat(dampingRatio) && dampingRatio >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PrismaticJointSetSpringDampingRatio{joint: jointId, dampingRatio: dampingRatio}
		b3RecWrite_PrismaticJointSetSpringDampingRatio(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	base.prismaticJoint.dampingRatio = dampingRatio
}

func PrismaticJointGetSpringDampingRatio(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	return base.prismaticJoint.dampingRatio
}

func PrismaticJointEnableMotor(jointId JointId, enableMotor bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PrismaticJointEnableMotor{joint: jointId, enableMotor: enableMotor}
		b3RecWrite_PrismaticJointEnableMotor(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	if enableMotor != base.prismaticJoint.enableMotor {
		base.prismaticJoint.motorImpulse = 0.0
	}
	base.prismaticJoint.enableMotor = enableMotor
}

func PrismaticJointIsMotorEnabled(jointId JointId) bool {
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	return base.prismaticJoint.enableMotor
}

func PrismaticJointSetMotorSpeed(jointId JointId, motorSpeed float32) {
	if !IsValidFloat(motorSpeed) {
		b3Log("invalid input: IsValidFloat(motorSpeed) in PrismaticJointSetMotorSpeed\n")
		b3Assert(false, "IsValidFloat(motorSpeed)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PrismaticJointSetMotorSpeed{joint: jointId, motorSpeed: motorSpeed}
		b3RecWrite_PrismaticJointSetMotorSpeed(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	base.prismaticJoint.motorSpeed = motorSpeed
}

func PrismaticJointGetMotorSpeed(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	return base.prismaticJoint.motorSpeed
}

func PrismaticJointSetMaxMotorForce(jointId JointId, maxForce float32) {
	if !(IsValidFloat(maxForce) && maxForce >= 0.0) {
		b3Log("invalid input: IsValidFloat(maxForce) && maxForce >= 0.0 in PrismaticJointSetMaxMotorForce\n")
		b3Assert(false, "IsValidFloat(maxForce) && maxForce >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PrismaticJointSetMaxMotorForce{joint: jointId, force: maxForce}
		b3RecWrite_PrismaticJointSetMaxMotorForce(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	base.prismaticJoint.maxMotorForce = maxForce
}

func PrismaticJointGetMaxMotorForce(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	return base.prismaticJoint.maxMotorForce
}

func PrismaticJointGetMotorForce(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)
	return world.invH * base.prismaticJoint.motorImpulse
}

func PrismaticJointGetSpeed(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, PrismaticJoint)

	bodyA := &world.bodies.data[base.bodyIdA]
	bodyB := &world.bodies.data[base.bodyIdB]
	bodySimA := b3GetBodySim(world, bodyA)
	bodySimB := b3GetBodySim(world, bodyB)
	stateA := b3GetBodyState(world, bodyA)
	stateB := b3GetBodyState(world, bodyB)

	qA := bodySimA.transform.Q
	qB := bodySimB.transform.Q

	axisA := RotateVector(qA, RotateVector(base.localFrameA.Q, Vec3AxisX))
	rA := RotateVector(qA, Sub(base.localFrameA.P, bodySimA.localCenter))
	rB := RotateVector(qB, Sub(base.localFrameB.P, bodySimB.localCenter))

	// Difference the centers in double so the speed stays exact far from the origin.
	d := Add(SubPos(bodySimB.center, bodySimA.center), Sub(rB, rA))

	vA := Vec3Zero
	wA := Vec3Zero
	if stateA != nil {
		vA = stateA.linearVelocity
		wA = stateA.angularVelocity
	}
	vB := Vec3Zero
	wB := Vec3Zero
	if stateB != nil {
		vB = stateB.linearVelocity
		wB = stateB.angularVelocity
	}

	vRel := Sub(Add(vB, Cross(wB, rB)), Add(vA, Cross(wA, rA)))

	// The axis moves with body A, so account for its rotation.
	speed := Dot(d, Cross(wA, axisA)) + Dot(axisA, vRel)
	return speed
}

func b3GetPrismaticJointForce(world *b3World, base *b3JointSim) Vec3 {
	transformA := b3GetBodyTransform(world, base.bodyIdA)
	joint := &base.prismaticJoint

	// impulse in joint space
	impulse := Vec3{
		X: joint.motorImpulse + joint.lowerImpulse - joint.upperImpulse + joint.springImpulse,
		Y: joint.perpImpulse.X,
		Z: joint.perpImpulse.Y,
	}

	// convert impulse to force
	force := MulSV(world.invH, impulse)

	// convert to body space
	force = RotateVector(base.localFrameA.Q, force)

	// convert to world space
	force = RotateVector(transformA.Q, force)
	return force
}

func b3GetPrismaticJointTorque(world *b3World, base *b3JointSim) Vec3 {
	return MulSV(world.invH, base.prismaticJoint.angularImpulse)
}

func b3PreparePrismaticJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == PrismaticJoint, "base.jointType == PrismaticJoint")

	world := context.world

	bodyA := &world.bodies.data[base.bodyIdA]
	bodyB := &world.bodies.data[base.bodyIdB]

	b3Assert(bodyA.setIndex == b3AwakeSet || bodyB.setIndex == b3AwakeSet, "at least one body awake")
	setA := b3GetFixedSolverSet(world, bodyA.setIndex)
	setB := b3GetFixedSolverSet(world, bodyB.setIndex)

	localIndexA := bodyA.localIndex
	localIndexB := bodyB.localIndex

	bodySimA := &setA.bodySims.data[localIndexA]
	bodySimB := &setB.bodySims.data[localIndexB]

	base.invMassA = bodySimA.invMass
	base.invMassB = bodySimB.invMass
	base.invIA = bodySimA.invInertiaWorld
	base.invIB = bodySimB.invInertiaWorld

	invInertiaSum := AddMM(base.invIA, base.invIB)
	base.fixedRotation = Det(invInertiaSum) < 1000.0*fltMin

	joint := &base.prismaticJoint
	if bodyA.setIndex == b3AwakeSet {
		joint.indexA = localIndexA
	} else {
		joint.indexA = NullIndex
	}
	if bodyB.setIndex == b3AwakeSet {
		joint.indexB = localIndexB
	} else {
		joint.indexB = NullIndex
	}

	// Compute joint anchor frames with world space rotation, relative to center of mass
	joint.frameA.Q = MulQuat(bodySimA.transform.Q, base.localFrameA.Q)
	joint.frameA.P = RotateVector(bodySimA.transform.Q, Sub(base.localFrameA.P, bodySimA.localCenter))
	joint.frameB.Q = MulQuat(bodySimB.transform.Q, base.localFrameB.Q)
	joint.frameB.P = RotateVector(bodySimB.transform.Q, Sub(base.localFrameB.P, bodySimB.localCenter))

	joint.deltaCenter = SubPos(bodySimB.center, bodySimA.center)
	joint.rotationMass = InvertMatrix(invInertiaSum)

	// Initial joint axes in world space
	matrixA := MakeMatrixFromQuat(joint.frameA.Q)
	joint.jointAxis = matrixA.CX
	joint.perpAxisY = matrixA.CY
	joint.perpAxisZ = matrixA.CZ

	joint.springSoftness = b3MakeSoft(joint.hertz, joint.dampingRatio, context.h)

	if !context.enableWarmStarting {
		joint.perpImpulse = Vec2{X: 0.0, Y: 0.0}
		joint.angularImpulse = Vec3{X: 0.0, Y: 0.0, Z: 0.0}
		joint.motorImpulse = 0.0
		joint.springImpulse = 0.0
		joint.lowerImpulse = 0.0
		joint.upperImpulse = 0.0
	} else if base.fixedRotation {
		joint.angularImpulse = Vec3Zero
	}
}

func b3WarmStartPrismaticJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == PrismaticJoint, "base.jointType == PrismaticJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	// dummy state for static bodies
	dummyState := b3IdentityBodyState

	joint := &base.prismaticJoint

	stateA := &dummyState
	if joint.indexA != NullIndex {
		stateA = &context.states[joint.indexA]
	}
	stateB := &dummyState
	if joint.indexB != NullIndex {
		stateB = &context.states[joint.indexB]
	}

	rA := RotateVector(stateA.deltaRotation, joint.frameA.P)
	rB := RotateVector(stateB.deltaRotation, joint.frameB.P)
	d := Add(Add(Sub(stateB.deltaPosition, stateA.deltaPosition), joint.deltaCenter), Sub(rB, rA))
	jointAxis := RotateVector(stateA.deltaRotation, joint.jointAxis)
	sAx := Cross(Add(rA, d), jointAxis)
	sBx := Cross(rB, jointAxis)

	perpY := RotateVector(stateA.deltaRotation, joint.perpAxisY)
	perpZ := RotateVector(stateA.deltaRotation, joint.perpAxisZ)
	sAy := Cross(Add(rA, d), perpY)
	sBy := Cross(rB, perpY)
	sAz := Cross(Add(rA, d), perpZ)
	sBz := Cross(rB, perpZ)

	axialImpulse := joint.springImpulse + joint.motorImpulse + joint.lowerImpulse - joint.upperImpulse
	perpImpulse := joint.perpImpulse

	P := b3Blend3(axialImpulse, jointAxis, perpImpulse.X, perpY, perpImpulse.Y, perpZ)
	LA := Add(b3Blend3(axialImpulse, sAx, perpImpulse.X, sAy, perpImpulse.Y, sAz), joint.angularImpulse)
	LB := Add(b3Blend3(axialImpulse, sBx, perpImpulse.X, sBy, perpImpulse.Y, sBz), joint.angularImpulse)

	vA := stateA.linearVelocity
	wA := stateA.angularVelocity
	vB := stateB.linearVelocity
	wB := stateB.angularVelocity
	vA = MulSub(vA, mA, P)
	wA = Sub(wA, MulMV(iA, LA))
	vB = MulAdd(vB, mB, P)
	wB = Add(wB, MulMV(iB, LB))

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = vA
		stateA.angularVelocity = wA
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = vB
		stateB.angularVelocity = wB
	}
}

func b3SolvePrismaticJoint(base *b3JointSim, context *b3StepContext, useBias bool) {
	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	// dummy state for static bodies
	dummyState := b3IdentityBodyState

	joint := &base.prismaticJoint
	stateA := &dummyState
	if joint.indexA != NullIndex {
		stateA = &context.states[joint.indexA]
	}
	stateB := &dummyState
	if joint.indexB != NullIndex {
		stateB = &context.states[joint.indexB]
	}

	vA := stateA.linearVelocity
	wA := stateA.angularVelocity
	vB := stateB.linearVelocity
	wB := stateB.angularVelocity

	fixedRotation := base.fixedRotation
	rA := RotateVector(stateA.deltaRotation, joint.frameA.P)
	rB := RotateVector(stateB.deltaRotation, joint.frameB.P)

	dcA := stateA.deltaPosition
	dcB := stateB.deltaPosition
	d := Add(Add(Sub(dcB, dcA), joint.deltaCenter), Sub(rB, rA))

	jointAxis := RotateVector(stateA.deltaRotation, joint.jointAxis)
	sAx := Cross(Add(rA, d), jointAxis)
	sBx := Cross(rB, jointAxis)
	jointTranslation := Dot(d, jointAxis)
	targetTranslation := joint.targetTranslation

	// The axial effective mass must be fresh to avoid divergence when the joint is stressed
	ka := mA + mB + Dot(sAx, MulMV(iA, sAx)) + Dot(sBx, MulMV(iB, sBx))
	axialMass := float32(0.0)
	if ka > 0.0 {
		axialMass = 1.0 / ka
	}

	// Solve spring
	if joint.enableSpring {
		// Get the substep relative rotation
		c := jointTranslation - targetTranslation

		bias := float32(joint.springSoftness.biasRate * c)
		massScale := joint.springSoftness.massScale
		impulseScale := joint.springSoftness.impulseScale

		vRel := Sub(Sub(Add(vB, Cross(wB, rB)), vA), Cross(wA, Add(rA, d)))
		cdot := Dot(vRel, jointAxis)
		deltaImpulse := float32(-massScale*axialMass*(cdot+bias)) - float32(impulseScale*joint.springImpulse)
		joint.springImpulse += deltaImpulse

		P := MulSV(deltaImpulse, jointAxis)
		LA := MulSV(deltaImpulse, sAx)
		LB := MulSV(deltaImpulse, sBx)

		vA = MulSub(vA, mA, P)
		wA = Sub(wA, MulMV(iA, LA))
		vB = MulAdd(vB, mB, P)
		wB = Add(wB, MulMV(iB, LB))
	}

	if joint.enableMotor {
		vRel := Sub(Sub(Add(vB, Cross(wB, rB)), vA), Cross(wA, Add(rA, d)))
		cdot := Dot(vRel, jointAxis) - joint.motorSpeed

		deltaImpulse := float32(-axialMass * cdot)
		newImpulse := joint.motorImpulse + deltaImpulse
		maxImpulse := joint.maxMotorForce * context.h
		newImpulse = ClampFloat(newImpulse, -maxImpulse, maxImpulse)
		deltaImpulse = newImpulse - joint.motorImpulse
		joint.motorImpulse = newImpulse

		P := MulSV(deltaImpulse, jointAxis)
		LA := MulSV(deltaImpulse, sAx)
		LB := MulSV(deltaImpulse, sBx)

		vA = MulSub(vA, mA, P)
		wA = Sub(wA, MulMV(iA, LA))
		vB = MulAdd(vB, mB, P)
		wB = Add(wB, MulMV(iB, LB))
	}

	if joint.enableLimit {
		speculativeDistance := float32(0.25) * (joint.upperTranslation - joint.lowerTranslation)

		// Lower limit
		{
			C := jointTranslation - joint.lowerTranslation

			if C < speculativeDistance {
				bias := float32(0.0)
				massScale := float32(1.0)
				impulseScale := float32(0.0)
				if C > 0.0 {
					// speculation
					bias = C * context.invH
				} else if useBias {
					bias = base.constraintSoftness.biasRate * C
					massScale = base.constraintSoftness.massScale
					impulseScale = base.constraintSoftness.impulseScale
				}

				vRel := Sub(Sub(Add(vB, Cross(wB, rB)), vA), Cross(wA, Add(rA, d)))
				cdot := Dot(vRel, jointAxis)
				oldImpulse := joint.lowerImpulse
				deltaImpulse := float32(-massScale*axialMass*(cdot+bias)) - float32(impulseScale*oldImpulse)
				joint.lowerImpulse = MaxFloat(oldImpulse+deltaImpulse, 0.0)
				deltaImpulse = joint.lowerImpulse - oldImpulse

				P := MulSV(deltaImpulse, jointAxis)
				LA := MulSV(deltaImpulse, sAx)
				LB := MulSV(deltaImpulse, sBx)

				vA = MulSub(vA, mA, P)
				wA = Sub(wA, MulMV(iA, LA))
				vB = MulAdd(vB, mB, P)
				wB = Add(wB, MulMV(iB, LB))
			} else {
				joint.lowerImpulse = 0.0
			}
		}

		// Upper limit
		{
			C := joint.upperTranslation - jointTranslation

			if C < speculativeDistance {
				bias := float32(0.0)
				massScale := float32(1.0)
				impulseScale := float32(0.0)
				if C > 0.0 {
					// speculation
					bias = C * context.invH
				} else if useBias {
					bias = base.constraintSoftness.biasRate * C
					massScale = base.constraintSoftness.massScale
					impulseScale = base.constraintSoftness.impulseScale
				}

				// sign flipped on Cdot
				vRel := Sub(Sub(Add(vB, Cross(wB, rB)), vA), Cross(wA, Add(rA, d)))
				cdot := -Dot(vRel, jointAxis)
				oldImpulse := joint.upperImpulse
				deltaImpulse := float32(-massScale*axialMass*(cdot+bias)) - float32(impulseScale*oldImpulse)
				joint.upperImpulse = MaxFloat(oldImpulse+deltaImpulse, 0.0)

				// sign flipped on applied impulse
				negDeltaImpulse := oldImpulse - joint.upperImpulse
				P := MulSV(negDeltaImpulse, jointAxis)
				LA := MulSV(negDeltaImpulse, sAx)
				LB := MulSV(negDeltaImpulse, sBx)

				vA = MulSub(vA, mA, P)
				wA = Sub(wA, MulMV(iA, LA))
				vB = MulAdd(vB, mB, P)
				wB = Add(wB, MulMV(iB, LB))
			} else {
				joint.upperImpulse = 0.0
			}
		}
	}

	// Rotation constraint
	if !fixedRotation {
		bias := Vec3{X: 0.0, Y: 0.0, Z: 0.0}
		massScale := float32(1.0)
		impulseScale := float32(0.0)

		if useBias {
			quatA := MulQuat(stateA.deltaRotation, joint.frameA.Q)
			quatB := MulQuat(stateB.deltaRotation, joint.frameB.Q)

			relQ := InvMulQuat(quatA, quatB)
			targetQuat := QuatIdentity
			deltaRotation := b3DeltaQuatToRotation(relQ, targetQuat)
			c := Neg(RotateVector(quatA, deltaRotation))

			bias = MulSV(base.constraintSoftness.biasRate, c)
			massScale = base.constraintSoftness.massScale
			impulseScale = base.constraintSoftness.impulseScale
		}

		cdot := Sub(wB, wA)
		impulse := Sub(
			MulSV(-massScale, MulMV(joint.rotationMass, Add(cdot, bias))),
			MulSV(impulseScale, joint.angularImpulse))
		joint.angularImpulse = Add(joint.angularImpulse, impulse)

		wA = Sub(wA, MulMV(iA, impulse))
		wB = Add(wB, MulMV(iB, impulse))
	}

	// Solve point-to-line constraint
	{
		perpY := RotateVector(stateA.deltaRotation, joint.perpAxisY)
		perpZ := RotateVector(stateA.deltaRotation, joint.perpAxisZ)

		bias := Vec2{X: 0.0, Y: 0.0}
		massScale := float32(1.0)
		impulseScale := float32(0.0)
		if useBias {
			c := Vec2{X: Dot(perpY, d), Y: Dot(perpZ, d)}
			bias = b3MulSV2(base.constraintSoftness.biasRate, c)
			massScale = base.constraintSoftness.massScale
			impulseScale = base.constraintSoftness.impulseScale
		}

		vRel := Sub(Sub(Add(vB, Cross(wB, rB)), vA), Cross(wA, Add(rA, d)))
		cdot := Vec2{X: Dot(perpY, vRel), Y: Dot(perpZ, vRel)}

		// K = [(1/mA + 1/mB) * eye(2) - skew(rA) * invIA * skew(rA) - skew(rB) * invIB * skew(rB)]
		// Jx = [-perpX, -cross(d + rA, perpX), perpX, cross(rB, perpX)]
		sAy := Cross(Add(rA, d), perpY)
		sBy := Cross(rB, perpY)
		sAz := Cross(Add(rA, d), perpZ)
		sBz := Cross(rB, perpZ)

		kyy := mA + mB + Dot(sAy, MulMV(iA, sAy)) + Dot(sBy, MulMV(iB, sBy))
		kyz := Dot(sAy, MulMV(iA, sAz)) + Dot(sBy, MulMV(iB, sBz))
		kzz := mA + mB + Dot(sAz, MulMV(iA, sAz)) + Dot(sBz, MulMV(iB, sBz))

		K := b3Matrix2{CX: Vec2{X: kyy, Y: kyz}, CY: Vec2{X: kyz, Y: kzz}}

		oldImpulse := joint.perpImpulse
		sol := b3Solve2(K, b3Add2(cdot, bias))
		deltaImpulse := b3Sub2(b3MulSV2(-massScale, sol), b3MulSV2(impulseScale, oldImpulse))
		joint.perpImpulse = b3Add2(oldImpulse, deltaImpulse)

		P := Blend2(deltaImpulse.X, perpY, deltaImpulse.Y, perpZ)

		vA = MulSub(vA, mA, P)
		wA = Sub(wA, MulMV(iA, Blend2(deltaImpulse.X, sAy, deltaImpulse.Y, sAz)))
		vB = MulAdd(vB, mB, P)
		wB = Add(wB, MulMV(iB, Blend2(deltaImpulse.X, sBy, deltaImpulse.Y, sBz)))
	}

	b3Assert(IsValidVec3(vA), "IsValidVec3(vA)")
	b3Assert(IsValidVec3(wA), "IsValidVec3(wA)")
	b3Assert(IsValidVec3(vB), "IsValidVec3(vB)")
	b3Assert(IsValidVec3(wB), "IsValidVec3(wB)")

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = vA
		stateA.angularVelocity = wA
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = vB
		stateB.angularVelocity = wB
	}
}

func b3DrawPrismaticJoint(draw *DebugDraw, base *b3JointSim, transformA, transformB WorldTransform, scale float32) {
	frameA := MulWorldTransforms(transformA, base.localFrameA)
	frameB := MulWorldTransforms(transformB, base.localFrameB)

	R := MakeMatrixFromQuat(frameA.Q)
	axis := R.CX
	perpY := R.CY
	perpZ := R.CZ

	s := float32(0.2) * scale
	draw.DrawSegmentFcn(frameA.P, OffsetPos(frameA.P, MulSV(s, perpY)), ColorGreen, draw.Context)
	draw.DrawSegmentFcn(frameA.P, OffsetPos(frameA.P, MulSV(s, perpZ)), ColorBlue, draw.Context)

	joint := &base.prismaticJoint
	if joint.enableLimit {
		p1 := OffsetPos(frameA.P, MulSV(joint.lowerTranslation, axis))
		p2 := OffsetPos(frameA.P, MulSV(joint.upperTranslation, axis))
		draw.DrawSegmentFcn(p1, p2, ColorOrange, draw.Context)
		draw.DrawPointFcn(p1, 10.0, ColorGreen, draw.Context)
		draw.DrawPointFcn(p2, 10.0, ColorRed, draw.Context)
	} else {
		p1 := OffsetPos(frameA.P, MulSV(-0.5*scale, axis))
		p2 := OffsetPos(frameA.P, MulSV(0.5*scale, axis))
		draw.DrawSegmentFcn(p1, p2, ColorOrange, draw.Context)
	}

	draw.DrawPointFcn(frameB.P, 8.0, ColorViolet, draw.Context)
}
