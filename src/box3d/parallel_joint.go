// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

func ParallelJointSetSpringHertz(jointId JointId, hertz float32) {
	if !(IsValidFloat(hertz) && hertz >= 0.0) {
		b3Log("invalid input: IsValidFloat(hertz) && hertz >= 0.0 in ParallelJointSetSpringHertz\n")
		b3Assert(false, "IsValidFloat(hertz) && hertz >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_ParallelJointSetSpringHertz{joint: jointId, hertz: hertz}
		b3RecWrite_ParallelJointSetSpringHertz(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, ParallelJoint)
	base.parallelJoint.hertz = hertz
}

func ParallelJointGetSpringHertz(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, ParallelJoint)
	return base.parallelJoint.hertz
}

func ParallelJointSetSpringDampingRatio(jointId JointId, dampingRatio float32) {
	if !(IsValidFloat(dampingRatio) && dampingRatio >= 0.0) {
		b3Log("invalid input: IsValidFloat(dampingRatio) && dampingRatio >= 0.0 in ParallelJointSetSpringDampingRatio\n")
		b3Assert(false, "IsValidFloat(dampingRatio) && dampingRatio >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_ParallelJointSetSpringDampingRatio{joint: jointId, dampingRatio: dampingRatio}
		b3RecWrite_ParallelJointSetSpringDampingRatio(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, ParallelJoint)
	base.parallelJoint.dampingRatio = dampingRatio
}

func ParallelJointGetSpringDampingRatio(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, ParallelJoint)
	return base.parallelJoint.dampingRatio
}

func ParallelJointSetMaxTorque(jointId JointId, maxForce float32) {
	if !(IsValidFloat(maxForce) && maxForce >= 0.0) {
		b3Log("invalid input: IsValidFloat(maxForce) && maxForce >= 0.0 in ParallelJointSetMaxTorque\n")
		b3Assert(false, "IsValidFloat(maxForce) && maxForce >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_ParallelJointSetMaxTorque{joint: jointId, maxTorque: maxForce}
		b3RecWrite_ParallelJointSetMaxTorque(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, ParallelJoint)
	base.parallelJoint.maxTorque = maxForce
}

func ParallelJointGetMaxTorque(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, ParallelJoint)
	return base.parallelJoint.maxTorque
}

func b3GetParallelJointTorque(world *b3World, base *b3JointSim) Vec3 {
	joint := &base.parallelJoint
	angularImpulse := Blend2(joint.perpImpulse.X, joint.perpAxisX, joint.perpImpulse.Y, joint.perpAxisY)
	return MulSV(world.invH, angularImpulse)
}

func b3PrepareParallelJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == ParallelJoint, "base.jointType == ParallelJoint")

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

	joint := &base.parallelJoint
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

	joint.quatA = MulQuat(bodySimA.transform.Q, base.localFrameA.Q)
	joint.quatB = MulQuat(bodySimB.transform.Q, base.localFrameB.Q)

	quatB := joint.quatB
	if DotQuat(joint.quatA, quatB) < 0.0 {
		quatB = NegateQuat(quatB)
	}

	relQ := InvMulQuat(joint.quatA, quatB)

	joint.perpAxisX = MulSV(0.5, RotateVector(joint.quatA, Add(MulSV(relQ.S, Vec3AxisX), Cross(relQ.V, Vec3AxisX))))
	joint.perpAxisY = MulSV(0.5, RotateVector(joint.quatA, Add(MulSV(relQ.S, Vec3AxisY), Cross(relQ.V, Vec3AxisY))))

	joint.softness = b3MakeSoft(joint.hertz, joint.dampingRatio, context.h)

	if !context.enableWarmStarting {
		joint.perpImpulse = Vec2{}
	} else if base.fixedRotation || !(joint.maxTorque > 0.0) {
		joint.perpImpulse = Vec2{}
	}
}

func b3WarmStartParallelJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == ParallelJoint, "base.jointType == ParallelJoint")

	iA := base.invIA
	iB := base.invIB

	dummyState := b3IdentityBodyState

	joint := &base.parallelJoint

	stateA := &dummyState
	if joint.indexA != NullIndex {
		stateA = &context.states[joint.indexA]
	}
	stateB := &dummyState
	if joint.indexB != NullIndex {
		stateB = &context.states[joint.indexB]
	}

	wA := stateA.angularVelocity
	wB := stateB.angularVelocity

	angularImpulse := Blend2(joint.perpImpulse.X, joint.perpAxisX, joint.perpImpulse.Y, joint.perpAxisY)

	wA = Sub(wA, MulMV(iA, angularImpulse))
	wB = Add(wB, MulMV(iB, angularImpulse))

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.angularVelocity = wA
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.angularVelocity = wB
	}
}

func b3SolveParallelJoint(base *b3JointSim, context *b3StepContext) {
	iA := base.invIA
	iB := base.invIB

	dummyState := b3IdentityBodyState

	joint := &base.parallelJoint
	stateA := &dummyState
	if joint.indexA != NullIndex {
		stateA = &context.states[joint.indexA]
	}
	stateB := &dummyState
	if joint.indexB != NullIndex {
		stateB = &context.states[joint.indexB]
	}

	wA := stateA.angularVelocity
	wB := stateB.angularVelocity

	fixedRotation := base.fixedRotation
	quatA := MulQuat(stateA.deltaRotation, joint.quatA)
	quatB := MulQuat(stateB.deltaRotation, joint.quatB)

	if DotQuat(quatA, quatB) < 0.0 {
		quatB = NegateQuat(quatB)
	}

	relQ := InvMulQuat(quatA, quatB)

	if !fixedRotation && joint.maxTorque > 0.0 {
		c := Vec2{X: relQ.V.X, Y: relQ.V.Y}
		bias := Vec2{X: float32(joint.softness.biasRate * c.X), Y: float32(joint.softness.biasRate * c.Y)}
		massScale := joint.softness.massScale
		impulseScale := joint.softness.impulseScale

		perpAxisX := MulSV(0.5, RotateVector(quatA, Add(MulSV(relQ.S, Vec3AxisX), Cross(relQ.V, Vec3AxisX))))
		perpAxisY := MulSV(0.5, RotateVector(quatA, Add(MulSV(relQ.S, Vec3AxisY), Cross(relQ.V, Vec3AxisY))))
		joint.perpAxisX = perpAxisX
		joint.perpAxisY = perpAxisY

		invInertiaSum := AddMM(iA, iB)
		kxx := Dot(perpAxisX, MulMV(invInertiaSum, perpAxisX))
		kyy := Dot(perpAxisY, MulMV(invInertiaSum, perpAxisY))
		kxy := Dot(perpAxisX, MulMV(invInertiaSum, perpAxisY))

		k := b3Matrix2{CX: Vec2{X: kxx, Y: kxy}, CY: Vec2{X: kxy, Y: kyy}}

		wRel := Sub(wB, wA)
		cdot := Vec2{X: Dot(wRel, perpAxisX), Y: Dot(wRel, perpAxisY)}

		maxImpulse := context.h * joint.maxTorque
		oldImpulse := joint.perpImpulse
		cdotPlusBias := Vec2{X: cdot.X + bias.X, Y: cdot.Y + bias.Y}
		sol := b3Solve2(k, cdotPlusBias)
		deltaImpulse := Vec2{
			X: float32(-massScale*sol.X) - float32(impulseScale*oldImpulse.X),
			Y: float32(-massScale*sol.Y) - float32(impulseScale*oldImpulse.Y),
		}
		joint.perpImpulse = Vec2{X: oldImpulse.X + deltaImpulse.X, Y: oldImpulse.Y + deltaImpulse.Y}
		if b3LengthSquared2(joint.perpImpulse) > maxImpulse*maxImpulse {
			s := maxImpulse / b3Length2(joint.perpImpulse)
			joint.perpImpulse = Vec2{X: s * joint.perpImpulse.X, Y: s * joint.perpImpulse.Y}
		}

		deltaImpulse = b3Sub2(joint.perpImpulse, oldImpulse)

		angularImpulse := Blend2(deltaImpulse.X, perpAxisX, deltaImpulse.Y, perpAxisY)
		wA = Sub(wA, MulMV(iA, angularImpulse))
		wB = Add(wB, MulMV(iB, angularImpulse))
	}

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.angularVelocity = wA
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.angularVelocity = wB
	}
}

func b3DrawParallelJoint(draw *DebugDraw, base *b3JointSim, transformA, transformB WorldTransform, scale float32) {
	length := 0.1 * scale

	frameA := MulWorldTransforms(transformA, base.localFrameA)
	draw.DrawSegmentFcn(frameA.P, OffsetPos(frameA.P, MulSV(length, RotateVector(frameA.Q, Vec3AxisZ))), ColorGreen, draw.Context)

	frameB := MulWorldTransforms(transformB, base.localFrameB)
	draw.DrawSegmentFcn(frameB.P, OffsetPos(frameB.P, MulSV(length, RotateVector(frameB.Q, Vec3AxisZ))), ColorBlue, draw.Context)
}
