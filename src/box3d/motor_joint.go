// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

func MotorJointSetLinearVelocity(jointId JointId, velocity Vec3) {
	if !IsValidVec3(velocity) {
		b3Log("invalid input: IsValidVec3(velocity) in MotorJointSetLinearVelocity\n")
		b3Assert(false, "IsValidVec3(velocity)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MotorJointSetLinearVelocity{joint: jointId, velocity: velocity}
		b3RecWrite_MotorJointSetLinearVelocity(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	joint.motorJoint.linearVelocity = velocity
}

func MotorJointGetLinearVelocity(jointId JointId) Vec3 {
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	return joint.motorJoint.linearVelocity
}

func MotorJointSetAngularVelocity(jointId JointId, velocity Vec3) {
	if !IsValidVec3(velocity) {
		b3Log("invalid input: IsValidVec3(velocity) in MotorJointSetAngularVelocity\n")
		b3Assert(false, "IsValidVec3(velocity)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MotorJointSetAngularVelocity{joint: jointId, velocity: velocity}
		b3RecWrite_MotorJointSetAngularVelocity(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	joint.motorJoint.angularVelocity = velocity
}

func MotorJointGetAngularVelocity(jointId JointId) Vec3 {
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	return joint.motorJoint.angularVelocity
}

func MotorJointSetMaxVelocityTorque(jointId JointId, maxTorque float32) {
	if !IsValidFloat(maxTorque) {
		b3Log("invalid input: IsValidFloat(maxTorque) in MotorJointSetMaxVelocityTorque\n")
		b3Assert(false, "IsValidFloat(maxTorque)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MotorJointSetMaxVelocityTorque{joint: jointId, maxTorque: maxTorque}
		b3RecWrite_MotorJointSetMaxVelocityTorque(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	joint.motorJoint.maxVelocityTorque = maxTorque
}

func MotorJointGetMaxVelocityTorque(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	return joint.motorJoint.maxVelocityTorque
}

func MotorJointSetMaxVelocityForce(jointId JointId, maxForce float32) {
	if !IsValidFloat(maxForce) {
		b3Log("invalid input: IsValidFloat(maxForce) in MotorJointSetMaxVelocityForce\n")
		b3Assert(false, "IsValidFloat(maxForce)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MotorJointSetMaxVelocityForce{joint: jointId, maxForce: maxForce}
		b3RecWrite_MotorJointSetMaxVelocityForce(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	joint.motorJoint.maxVelocityForce = maxForce
}

func MotorJointGetMaxVelocityForce(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	return joint.motorJoint.maxVelocityForce
}

func MotorJointSetLinearHertz(jointId JointId, hertz float32) {
	if !IsValidFloat(hertz) {
		b3Log("invalid input: IsValidFloat(hertz) in MotorJointSetLinearHertz\n")
		b3Assert(false, "IsValidFloat(hertz)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MotorJointSetLinearHertz{joint: jointId, hertz: hertz}
		b3RecWrite_MotorJointSetLinearHertz(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	joint.motorJoint.linearHertz = hertz
}

func MotorJointGetLinearHertz(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	return joint.motorJoint.linearHertz
}

func MotorJointSetLinearDampingRatio(jointId JointId, damping float32) {
	if !IsValidFloat(damping) {
		b3Log("invalid input: IsValidFloat(damping) in MotorJointSetLinearDampingRatio\n")
		b3Assert(false, "IsValidFloat(damping)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MotorJointSetLinearDampingRatio{joint: jointId, damping: damping}
		b3RecWrite_MotorJointSetLinearDampingRatio(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	joint.motorJoint.linearDampingRatio = damping
}

func MotorJointGetLinearDampingRatio(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	return joint.motorJoint.linearDampingRatio
}

func MotorJointSetAngularHertz(jointId JointId, hertz float32) {
	if !IsValidFloat(hertz) {
		b3Log("invalid input: IsValidFloat(hertz) in MotorJointSetAngularHertz\n")
		b3Assert(false, "IsValidFloat(hertz)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MotorJointSetAngularHertz{joint: jointId, hertz: hertz}
		b3RecWrite_MotorJointSetAngularHertz(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	joint.motorJoint.angularHertz = hertz
}

func MotorJointGetAngularHertz(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	return joint.motorJoint.angularHertz
}

func MotorJointSetAngularDampingRatio(jointId JointId, damping float32) {
	if !IsValidFloat(damping) {
		b3Log("invalid input: IsValidFloat(damping) in MotorJointSetAngularDampingRatio\n")
		b3Assert(false, "IsValidFloat(damping)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MotorJointSetAngularDampingRatio{joint: jointId, damping: damping}
		b3RecWrite_MotorJointSetAngularDampingRatio(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	joint.motorJoint.angularDampingRatio = damping
}

func MotorJointGetAngularDampingRatio(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	return joint.motorJoint.angularDampingRatio
}

func MotorJointSetMaxSpringForce(jointId JointId, maxForce float32) {
	if !IsValidFloat(maxForce) {
		b3Log("invalid input: IsValidFloat(maxForce) in MotorJointSetMaxSpringForce\n")
		b3Assert(false, "IsValidFloat(maxForce)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MotorJointSetMaxSpringForce{joint: jointId, maxForce: maxForce}
		b3RecWrite_MotorJointSetMaxSpringForce(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	joint.motorJoint.maxSpringForce = MaxFloat(0.0, maxForce)
}

func MotorJointGetMaxSpringForce(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	return joint.motorJoint.maxSpringForce
}

func MotorJointSetMaxSpringTorque(jointId JointId, maxTorque float32) {
	if !IsValidFloat(maxTorque) {
		b3Log("invalid input: IsValidFloat(maxTorque) in MotorJointSetMaxSpringTorque\n")
		b3Assert(false, "IsValidFloat(maxTorque)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MotorJointSetMaxSpringTorque{joint: jointId, maxTorque: maxTorque}
		b3RecWrite_MotorJointSetMaxSpringTorque(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	joint.motorJoint.maxSpringTorque = MaxFloat(0.0, maxTorque)
}

func MotorJointGetMaxSpringTorque(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, MotorJoint)
	return joint.motorJoint.maxSpringTorque
}

func b3GetMotorJointForce(world *b3World, base *b3JointSim) Vec3 {
	return MulSV(world.invH, Add(base.motorJoint.linearVelocityImpulse, base.motorJoint.linearSpringImpulse))
}

func b3GetMotorJointTorque(world *b3World, base *b3JointSim) Vec3 {
	return MulSV(world.invH, Add(base.motorJoint.angularVelocityImpulse, base.motorJoint.angularSpringImpulse))
}

func b3PrepareMotorJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == MotorJoint, "base.jointType == MotorJoint")

	idA := base.bodyIdA
	idB := base.bodyIdB

	world := context.world

	bodyA := &world.bodies.data[idA]
	bodyB := &world.bodies.data[idB]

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

	joint := &base.motorJoint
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

	joint.frameA.Q = MulQuat(bodySimA.transform.Q, base.localFrameA.Q)
	joint.frameA.P = RotateVector(bodySimA.transform.Q, Sub(base.localFrameA.P, bodySimA.localCenter))
	joint.frameB.Q = MulQuat(bodySimB.transform.Q, base.localFrameB.Q)
	joint.frameB.P = RotateVector(bodySimB.transform.Q, Sub(base.localFrameB.P, bodySimB.localCenter))

	joint.deltaCenter = SubPos(bodySimB.center, bodySimA.center)

	joint.linearSpring = b3MakeSoft(joint.linearHertz, joint.linearDampingRatio, context.h)
	joint.angularSpring = b3MakeSoft(joint.angularHertz, joint.angularDampingRatio, context.h)

	joint.angularMass = InvertMatrix(invInertiaSum)

	if !context.enableWarmStarting {
		joint.linearVelocityImpulse = Vec3Zero
		joint.angularVelocityImpulse = Vec3Zero
		joint.linearSpringImpulse = Vec3Zero
		joint.angularSpringImpulse = Vec3Zero
	} else {
		if !(joint.maxSpringForce > 0.0 && joint.linearHertz > 0.0) {
			joint.linearSpringImpulse = Vec3Zero
		}

		if !(joint.maxVelocityForce > 0.0) {
			joint.linearVelocityImpulse = Vec3Zero
		}

		if base.fixedRotation || !(joint.maxSpringTorque > 0.0 && joint.angularHertz > 0.0) {
			joint.angularSpringImpulse = Vec3Zero
		}

		if base.fixedRotation || !(joint.maxVelocityTorque > 0.0) {
			joint.angularVelocityImpulse = Vec3Zero
		}
	}
}

func b3WarmStartMotorJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == MotorJoint, "base.jointType == MotorJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	joint := &base.motorJoint

	dummyState := b3IdentityBodyState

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

	linearImpulse := Add(joint.linearVelocityImpulse, joint.linearSpringImpulse)
	angularImpulse := Add(joint.angularVelocityImpulse, joint.angularSpringImpulse)

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = MulSub(stateA.linearVelocity, mA, linearImpulse)
		stateA.angularVelocity = Sub(stateA.angularVelocity, MulMV(iA, Add(Cross(rA, linearImpulse), angularImpulse)))
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = MulAdd(stateB.linearVelocity, mB, linearImpulse)
		stateB.angularVelocity = Add(stateB.angularVelocity, MulMV(iB, Add(Cross(rB, linearImpulse), angularImpulse)))
	}
}

func b3SolveMotorJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == MotorJoint, "base.jointType == MotorJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	dummyState := b3IdentityBodyState

	joint := &base.motorJoint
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

	quatA := MulQuat(stateA.deltaRotation, joint.frameA.Q)
	quatB := MulQuat(stateB.deltaRotation, joint.frameB.Q)

	if DotQuat(quatA, quatB) < 0.0 {
		quatB = NegateQuat(quatB)
	}

	relQ := InvMulQuat(quatA, quatB)

	// Angular spring.
	if joint.maxSpringTorque > 0.0 && joint.angularHertz > 0.0 {
		targetQuat := QuatIdentity
		deltaRotation := b3DeltaQuatToRotation(relQ, targetQuat)
		c := Neg(RotateVector(quatA, deltaRotation))

		bias := MulSV(joint.angularSpring.biasRate, c)
		massScale := joint.angularSpring.massScale
		impulseScale := joint.angularSpring.impulseScale

		cdot := Sub(wB, wA)

		maxImpulse := context.h * joint.maxSpringTorque
		oldImpulse := joint.angularSpringImpulse
		impulse := MulSub(MulSV(-massScale, MulMV(joint.angularMass, Add(cdot, bias))), impulseScale, oldImpulse)
		joint.angularSpringImpulse = Add(oldImpulse, impulse)
		if LengthSquared(joint.angularSpringImpulse) > maxImpulse*maxImpulse {
			joint.angularSpringImpulse = MulSV(maxImpulse, Normalize(joint.angularSpringImpulse))
		}
		impulse = Sub(joint.angularSpringImpulse, oldImpulse)

		wA = Sub(wA, MulMV(iA, impulse))
		wB = Add(wB, MulMV(iB, impulse))
	}

	// Angular velocity.
	if joint.maxVelocityTorque > 0.0 {
		cdot := Sub(Sub(wB, wA), joint.angularVelocity)
		impulse := Neg(MulMV(joint.angularMass, cdot))

		maxImpulse := context.h * joint.maxVelocityTorque
		oldImpulse := joint.angularVelocityImpulse
		joint.angularVelocityImpulse = Add(oldImpulse, impulse)
		if LengthSquared(joint.angularVelocityImpulse) > maxImpulse*maxImpulse {
			joint.angularVelocityImpulse = MulSV(maxImpulse, Normalize(joint.angularVelocityImpulse))
		}
		impulse = Sub(joint.angularVelocityImpulse, oldImpulse)

		wA = Sub(wA, MulMV(iA, impulse))
		wB = Add(wB, MulMV(iB, impulse))
	}

	rA := RotateVector(stateA.deltaRotation, joint.frameA.P)
	rB := RotateVector(stateB.deltaRotation, joint.frameB.P)

	// Linear spring.
	if joint.maxSpringForce > 0.0 && joint.linearHertz > 0.0 {
		dcA := stateA.deltaPosition
		dcB := stateB.deltaPosition
		c := Add(Add(Sub(dcB, dcA), Sub(rB, rA)), joint.deltaCenter)

		bias := MulSV(joint.linearSpring.biasRate, c)
		massScale := joint.linearSpring.massScale
		impulseScale := joint.linearSpring.impulseScale

		cdot := Sub(Add(vB, Cross(wB, rB)), Add(vA, Cross(wA, rA)))

		b := b3SolvePointConstraint(mA, mB, base.invIA, base.invIB, rA, rB, Add(cdot, bias))

		oldImpulse := joint.linearSpringImpulse
		impulse := MulSub(MulSV(-massScale, b), impulseScale, oldImpulse)
		maxImpulse := context.h * joint.maxSpringForce
		joint.linearSpringImpulse = Add(joint.linearSpringImpulse, impulse)

		if LengthSquared(joint.linearSpringImpulse) > maxImpulse*maxImpulse {
			joint.linearSpringImpulse = MulSV(maxImpulse, Normalize(joint.linearSpringImpulse))
		}

		impulse = Sub(joint.linearSpringImpulse, oldImpulse)

		vA = MulSub(vA, mA, impulse)
		wA = Sub(wA, MulMV(iA, Cross(rA, impulse)))
		vB = MulAdd(vB, mB, impulse)
		wB = Add(wB, MulMV(iB, Cross(rB, impulse)))
	}

	// Linear velocity.
	if joint.maxVelocityForce > 0.0 {
		cdot := Sub(Add(vB, Cross(wB, rB)), Add(vA, Cross(wA, rA)))
		cdot = Sub(cdot, joint.linearVelocity)

		b := b3SolvePointConstraint(mA, mB, base.invIA, base.invIB, rA, rB, cdot)
		impulse := Neg(b)

		oldImpulse := joint.linearVelocityImpulse
		maxImpulse := context.h * joint.maxVelocityForce
		joint.linearVelocityImpulse = Add(joint.linearVelocityImpulse, impulse)

		if LengthSquared(joint.linearVelocityImpulse) > maxImpulse*maxImpulse {
			joint.linearVelocityImpulse = MulSV(maxImpulse, Normalize(joint.linearVelocityImpulse))
		}

		impulse = Sub(joint.linearVelocityImpulse, oldImpulse)

		vA = MulSub(vA, mA, impulse)
		wA = Sub(wA, MulMV(iA, Cross(rA, impulse)))
		vB = MulAdd(vB, mB, impulse)
		wB = Add(wB, MulMV(iB, Cross(rB, impulse)))
	}

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = vA
		stateA.angularVelocity = wA
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = vB
		stateB.angularVelocity = wB
	}
}
