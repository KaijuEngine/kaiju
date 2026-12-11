// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

func WeldJointSetLinearHertz(jointId JointId, hertz float32) {
	if !(IsValidFloat(hertz) && hertz >= 0.0) {
		b3Log("invalid input: IsValidFloat(hertz) && hertz >= 0.0 in WeldJointSetLinearHertz\n")
		b3Assert(false, "IsValidFloat(hertz) && hertz >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WeldJointSetLinearHertz{joint: jointId, hertz: hertz}
		b3RecWrite_WeldJointSetLinearHertz(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, WeldJoint)
	base.weldJoint.linearHertz = hertz
}

func WeldJointGetLinearHertz(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, WeldJoint)
	return base.weldJoint.linearHertz
}

func WeldJointSetLinearDampingRatio(jointId JointId, dampingRatio float32) {
	if !(IsValidFloat(dampingRatio) && dampingRatio >= 0.0) {
		b3Log("invalid input: IsValidFloat(dampingRatio) && dampingRatio >= 0.0 in WeldJointSetLinearDampingRatio\n")
		b3Assert(false, "IsValidFloat(dampingRatio) && dampingRatio >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WeldJointSetLinearDampingRatio{joint: jointId, dampingRatio: dampingRatio}
		b3RecWrite_WeldJointSetLinearDampingRatio(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, WeldJoint)
	base.weldJoint.linearDampingRatio = dampingRatio
}

func WeldJointGetLinearDampingRatio(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, WeldJoint)
	return base.weldJoint.linearDampingRatio
}

func WeldJointSetAngularHertz(jointId JointId, hertz float32) {
	if !(IsValidFloat(hertz) && hertz >= 0.0) {
		b3Log("invalid input: IsValidFloat(hertz) && hertz >= 0.0 in WeldJointSetAngularHertz\n")
		b3Assert(false, "IsValidFloat(hertz) && hertz >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WeldJointSetAngularHertz{joint: jointId, hertz: hertz}
		b3RecWrite_WeldJointSetAngularHertz(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, WeldJoint)
	base.weldJoint.angularHertz = hertz
}

func WeldJointGetAngularHertz(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, WeldJoint)
	return base.weldJoint.angularHertz
}

func WeldJointSetAngularDampingRatio(jointId JointId, dampingRatio float32) {
	if !(IsValidFloat(dampingRatio) && dampingRatio >= 0.0) {
		b3Log("invalid input: IsValidFloat(dampingRatio) && dampingRatio >= 0.0 in WeldJointSetAngularDampingRatio\n")
		b3Assert(false, "IsValidFloat(dampingRatio) && dampingRatio >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WeldJointSetAngularDampingRatio{joint: jointId, dampingRatio: dampingRatio}
		b3RecWrite_WeldJointSetAngularDampingRatio(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, WeldJoint)
	base.weldJoint.angularDampingRatio = dampingRatio
}

func WeldJointGetAngularDampingRatio(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, WeldJoint)
	return base.weldJoint.angularDampingRatio
}

func b3GetWeldJointForce(world *b3World, base *b3JointSim) Vec3 {
	force := MulSV(world.invH, base.weldJoint.linearImpulse)
	return force
}

func b3GetWeldJointTorque(world *b3World, base *b3JointSim) Vec3 {
	return MulSV(world.invH, base.weldJoint.angularImpulse)
}

func b3PrepareWeldJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == WeldJoint, "base.jointType == WeldJoint")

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

	joint := &base.weldJoint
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
	joint.angularMass = InvertMatrix(invInertiaSum)

	if joint.linearHertz == 0.0 {
		joint.linearSpring = base.constraintSoftness
	} else {
		joint.linearSpring = b3MakeSoft(joint.linearHertz, joint.linearDampingRatio, context.h)
	}

	if joint.angularHertz == 0.0 {
		joint.angularSpring = base.constraintSoftness
	} else {
		joint.angularSpring = b3MakeSoft(joint.angularHertz, joint.angularDampingRatio, context.h)
	}

	if !context.enableWarmStarting {
		joint.linearImpulse = Vec3Zero
		joint.angularImpulse = Vec3Zero
	} else if base.fixedRotation {
		joint.angularImpulse = Vec3Zero
	}
}

func b3WarmStartWeldJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == WeldJoint, "base.jointType == WeldJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	// dummy state for static bodies
	dummyState := b3IdentityBodyState

	joint := &base.weldJoint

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

	rA := RotateVector(stateA.deltaRotation, joint.frameA.P)
	rB := RotateVector(stateB.deltaRotation, joint.frameB.P)

	vA = MulSub(vA, mA, joint.linearImpulse)
	wA = Sub(wA, MulMV(iA, Add(Cross(rA, joint.linearImpulse), joint.angularImpulse)))

	vB = MulAdd(vB, mB, joint.linearImpulse)
	wB = Add(wB, MulMV(iB, Add(Cross(rB, joint.linearImpulse), joint.angularImpulse)))

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = vA
		stateA.angularVelocity = wA
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = vB
		stateB.angularVelocity = wB
	}
}

func b3SolveWeldJoint(base *b3JointSim, context *b3StepContext, useBias bool) {
	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	// dummy state for static bodies
	dummyState := b3IdentityBodyState

	joint := &base.weldJoint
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
	quatA := MulQuat(stateA.deltaRotation, joint.frameA.Q)
	quatB := MulQuat(stateB.deltaRotation, joint.frameB.Q)

	if DotQuat(quatA, quatB) < 0.0 {
		// this keeps the rotation angle in the range [-pi, pi]
		quatB = NegateQuat(quatB)
	}

	relQ := InvMulQuat(quatA, quatB)

	// angular constraint
	if !fixedRotation {
		bias := Vec3Zero
		massScale := float32(1.0)
		impulseScale := float32(0.0)
		if useBias || joint.angularHertz > 0.0 {
			targetQuat := QuatIdentity
			deltaRotation := b3DeltaQuatToRotation(relQ, targetQuat)
			c := Neg(RotateVector(quatA, deltaRotation))

			bias = MulSV(joint.angularSpring.biasRate, c)
			massScale = joint.angularSpring.massScale
			impulseScale = joint.angularSpring.impulseScale
		}

		cdot := Sub(wB, wA)
		impulse := MulSub(MulSV(-massScale, MulMV(joint.angularMass, Add(cdot, bias))), impulseScale, joint.angularImpulse)
		joint.angularImpulse = Add(joint.angularImpulse, impulse)

		wA = Sub(wA, MulMV(iA, impulse))
		wB = Add(wB, MulMV(iB, impulse))
	}

	// linear constraint
	{
		rA := RotateVector(stateA.deltaRotation, joint.frameA.P)
		rB := RotateVector(stateB.deltaRotation, joint.frameB.P)

		cdot := Sub(Add(vB, Cross(wB, rB)), Add(vA, Cross(wA, rA)))

		bias := Vec3Zero
		massScale := float32(1.0)
		impulseScale := float32(0.0)
		if useBias || joint.linearHertz > 0.0 {
			dcA := stateA.deltaPosition
			dcB := stateB.deltaPosition

			separation := Add(Add(Sub(dcB, dcA), Sub(rB, rA)), joint.deltaCenter)

			bias = MulSV(joint.linearSpring.biasRate, separation)
			massScale = joint.linearSpring.massScale
			impulseScale = joint.linearSpring.impulseScale
		}

		b := b3SolvePointConstraint(mA, mB, base.invIA, base.invIB, rA, rB, Add(cdot, bias))

		impulse := MulSub(MulSV(-massScale, b), impulseScale, joint.linearImpulse)
		joint.linearImpulse = Add(joint.linearImpulse, impulse)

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

func b3DrawWeldJoint(draw *DebugDraw, base *b3JointSim, transformA, transformB WorldTransform, scale float32) {
	frameA := MulWorldTransforms(transformA, base.localFrameA)
	frameB := MulWorldTransforms(transformB, base.localFrameB)

	extents := Vec3{X: 0.1 * scale, Y: 0.05 * scale, Z: 0.025 * scale}
	draw.DrawBoxFcn(extents, frameA, ColorDarkOrange, draw.Context)
	draw.DrawBoxFcn(extents, frameB, ColorDarkCyan, draw.Context)
}
