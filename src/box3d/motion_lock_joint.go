// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

func MotionLockJointEnableLinearLock(jointId JointId, axis int, flag bool) {
	if !(0 <= axis && axis < 3) {
		b3Log("invalid input: 0 <= axis && axis < 3 in MotionLockJointEnableLinearLock\n")
		b3Assert(false, "0 <= axis && axis < 3")
		return
	}
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MotionLockJointEnableLinearLock{joint: jointId, axis: int32(axis), flag: flag}
		b3RecWrite_MotionLockJointEnableLinearLock(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, MotionLockJoint)
	joint := &base.motionLockJoint
	if flag != joint.lockLinear[axis] {
		joint.lockLinear[axis] = flag
		if axis == 0 {
			joint.linearImpulse.X = 0.0
		} else if axis == 1 {
			joint.linearImpulse.Y = 0.0
		} else {
			joint.linearImpulse.Z = 0.0
		}
	}
}

func MotionLockJointIsLinearLockEnabled(jointId JointId, axis int) bool {
	if !(0 <= axis && axis < 3) {
		b3Log("invalid input: 0 <= axis && axis < 3 in MotionLockJointIsLinearLockEnabled\n")
		b3Assert(false, "0 <= axis && axis < 3")
		return false
	}
	base := b3GetJointSimCheckType(jointId, MotionLockJoint)
	return base.motionLockJoint.lockLinear[axis]
}

func MotionLockJointEnableAngularLock(jointId JointId, flag bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MotionLockJointEnableAngularLock{joint: jointId, flag: flag}
		b3RecWrite_MotionLockJointEnableAngularLock(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, MotionLockJoint)
	joint := &base.motionLockJoint
	if flag != joint.lockRotationXY {
		joint.lockRotationXY = flag
		joint.angularImpulse = Vec2{}
	}
}

func MotionLockJointIsAngularLockEnabled(jointId JointId) bool {
	base := b3GetJointSimCheckType(jointId, MotionLockJoint)
	return base.motionLockJoint.lockRotationXY
}

func b3GetMotionLockJointForce(world *b3World, base *b3JointSim) Vec3 {
	transformA := b3GetBodyTransform(world, base.bodyIdA)
	force := MulSV(world.invH, base.motionLockJoint.linearImpulse)
	force = RotateVector(base.localFrameA.Q, force)
	return RotateVector(transformA.Q, force)
}

func b3GetMotionLockJointTorque(world *b3World, base *b3JointSim) Vec3 {
	joint := &base.motionLockJoint
	impulse := Blend2(joint.angularImpulse.X, joint.perpAxisX, joint.angularImpulse.Y, joint.perpAxisY)
	return MulSV(world.invH, impulse)
}

func b3IsZeroInverseInertia(m Matrix3) bool {
	return m.CX.X == 0.0 && m.CY.Y == 0.0 && m.CZ.Z == 0.0
}

func b3ComputePerpAxes(quatA, relQ Quat) (perpAxisX, perpAxisY Vec3) {
	rX := Add(MulSV(relQ.S, Vec3AxisX), Cross(relQ.V, Vec3AxisX))
	rY := Add(MulSV(relQ.S, Vec3AxisY), Cross(relQ.V, Vec3AxisY))
	return MulSV(0.5, RotateVector(quatA, rX)), MulSV(0.5, RotateVector(quatA, rY))
}

func b3GetMotionLockSeparation(joint *b3MotionLockJoint, stateA, stateB *b3BodyState, rA, rB Vec3) Vec3 {
	dpA := Add(stateA.deltaPosition, Sub(rA, joint.frameA.P))
	dpB := Add(stateB.deltaPosition, Sub(rB, joint.frameB.P))
	return Add(joint.separation, Sub(dpB, dpA))
}

func b3PrepareMotionLockJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == MotionLockJoint, "base.jointType == MotionLockJoint")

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

	joint := &base.motionLockJoint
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

	posA := OffsetPos(bodySimA.center, joint.frameA.P)
	posB := OffsetPos(bodySimB.center, joint.frameB.P)
	joint.separation = SubPos(posB, posA)

	zeroIA := b3IsZeroInverseInertia(base.invIA)
	zeroIB := b3IsZeroInverseInertia(base.invIB)
	anchorAtCenterB := joint.frameB.P.X == 0.0 && joint.frameB.P.Y == 0.0 && joint.frameB.P.Z == 0.0
	joint.diagonal = zeroIA && (zeroIB || anchorAtCenterB)

	quatB := joint.frameB.Q
	if DotQuat(joint.frameA.Q, quatB) < 0.0 {
		quatB = NegateQuat(quatB)
	}

	relQ := InvMulQuat(joint.frameA.Q, quatB)
	joint.perpAxisX, joint.perpAxisY = b3ComputePerpAxes(joint.frameA.Q, relQ)

	if !context.enableWarmStarting {
		joint.linearImpulse = Vec3Zero
		joint.angularImpulse = Vec2{}
	} else if base.fixedRotation {
		joint.angularImpulse = Vec2{}
	}
}

func b3WarmStartMotionLockJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == MotionLockJoint, "base.jointType == MotionLockJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	dummyState := b3IdentityBodyState

	joint := &base.motionLockJoint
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
	d := b3GetMotionLockSeparation(joint, stateA, stateB, rA, rB)

	axes := MakeMatrixFromQuat(MulQuat(stateA.deltaRotation, joint.frameA.Q))
	lambda := joint.linearImpulse
	P := Blend3(lambda.X, axes.CX, lambda.Y, axes.CY, lambda.Z, axes.CZ)

	angularImpulse := Blend2(joint.angularImpulse.X, joint.perpAxisX, joint.angularImpulse.Y, joint.perpAxisY)
	LA := Add(Cross(Add(rA, d), P), angularImpulse)
	LB := Add(Cross(rB, P), angularImpulse)

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = MulSub(stateA.linearVelocity, mA, P)
		stateA.angularVelocity = Sub(stateA.angularVelocity, MulMV(iA, LA))
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = MulAdd(stateB.linearVelocity, mB, P)
		stateB.angularVelocity = Add(stateB.angularVelocity, MulMV(iB, LB))
	}
}

func b3SolveMotionLockJoint(base *b3JointSim, context *b3StepContext, useBias bool) {
	b3Assert(base.jointType == MotionLockJoint, "base.jointType == MotionLockJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	dummyState := b3IdentityBodyState

	joint := &base.motionLockJoint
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

	massScale := float32(1.0)
	impulseScale := float32(0.0)
	if useBias {
		massScale = base.constraintSoftness.massScale
		impulseScale = base.constraintSoftness.impulseScale
	}

	if joint.lockRotationXY && !base.fixedRotation {
		quatB := MulQuat(stateB.deltaRotation, joint.frameB.Q)
		if DotQuat(quatA, quatB) < 0.0 {
			quatB = NegateQuat(quatB)
		}

		relQ := InvMulQuat(quatA, quatB)

		perpAxisX, perpAxisY := b3ComputePerpAxes(quatA, relQ)
		joint.perpAxisX = perpAxisX
		joint.perpAxisY = perpAxisY

		var bias Vec2
		if useBias {
			rate := base.constraintSoftness.biasRate
			bias = Vec2{X: rate * relQ.V.X, Y: rate * relQ.V.Y}
		}

		invInertiaSum := AddMM(iA, iB)
		kx := MulMV(invInertiaSum, perpAxisX)
		ky := MulMV(invInertiaSum, perpAxisY)
		kxx := Dot(perpAxisX, kx)
		kxy := Dot(perpAxisY, kx)
		kyy := Dot(perpAxisY, ky)
		k := b3Matrix2{CX: Vec2{X: kxx, Y: kxy}, CY: Vec2{X: kxy, Y: kyy}}

		wRel := Sub(wB, wA)
		cdot := Vec2{X: Dot(wRel, perpAxisX) + bias.X, Y: Dot(wRel, perpAxisY) + bias.Y}
		solution := b3Solve2(k, cdot)

		oldImpulse := joint.angularImpulse
		impulse := Vec2{
			X: float32(-massScale*solution.X) - float32(impulseScale*oldImpulse.X),
			Y: float32(-massScale*solution.Y) - float32(impulseScale*oldImpulse.Y),
		}
		joint.angularImpulse = b3Add2(oldImpulse, impulse)

		angularImpulse := Blend2(impulse.X, perpAxisX, impulse.Y, perpAxisY)
		wA = Sub(wA, MulMV(iA, angularImpulse))
		wB = Add(wB, MulMV(iB, angularImpulse))
	}

	var axisIndices [3]int
	count := 0
	for i := 0; i < 3; i++ {
		if joint.lockLinear[i] {
			axisIndices[count] = i
			count++
		}
	}

	if count > 0 {
		rA := RotateVector(stateA.deltaRotation, joint.frameA.P)
		rB := RotateVector(stateB.deltaRotation, joint.frameB.P)
		d := b3GetMotionLockSeparation(joint, stateA, stateB, rA, rB)
		rAd := Add(rA, d)

		frameAxes := MakeMatrixFromQuat(quatA)
		allAxes := [3]Vec3{frameAxes.CX, frameAxes.CY, frameAxes.CZ}

		vRel := Sub(Add(vB, Cross(wB, rB)), Add(vA, Cross(wA, rAd)))
		biasRate := float32(0.0)
		if useBias {
			biasRate = base.constraintSoftness.biasRate
		}

		var axes [3]Vec3
		var sA [3]Vec3
		var sB [3]Vec3
		var rhs [3]float32
		oldImpulses := [3]float32{joint.linearImpulse.X, joint.linearImpulse.Y, joint.linearImpulse.Z}
		var impulses [3]float32

		for i := 0; i < count; i++ {
			axis := allAxes[axisIndices[i]]
			axes[i] = axis
			sA[i] = Cross(rAd, axis)
			sB[i] = Cross(rB, axis)
			rhs[i] = Dot(vRel, axis) + float32(biasRate*Dot(d, axis))
		}

		m := mA + mB

		if joint.diagonal {
			invM := float32(0.0)
			if m > 0.0 {
				invM = 1.0 / m
			}
			for i := 0; i < count; i++ {
				impulses[i] = float32(-massScale*invM*rhs[i]) - float32(impulseScale*oldImpulses[axisIndices[i]])
			}
		} else {
			var kd [3][3]float32
			for i := 0; i < count; i++ {
				iAsA := MulMV(iA, sA[i])
				iBsB := MulMV(iB, sB[i])
				for j := i; j < count; j++ {
					k := Dot(sA[j], iAsA) + Dot(sB[j], iBsB)
					if i == j {
						k += m
					}
					kd[i][j] = k
					kd[j][i] = k
				}
			}

			var solution [3]float32
			if count == 1 {
				if kd[0][0] > 0.0 {
					solution[0] = rhs[0] / kd[0][0]
				}
			} else if count == 2 {
				k := b3Matrix2{
					CX: Vec2{X: kd[0][0], Y: kd[1][0]},
					CY: Vec2{X: kd[0][1], Y: kd[1][1]},
				}
				s := b3Solve2(k, Vec2{X: rhs[0], Y: rhs[1]})
				solution[0] = s.X
				solution[1] = s.Y
			} else {
				k := Matrix3{
					CX: Vec3{X: kd[0][0], Y: kd[1][0], Z: kd[2][0]},
					CY: Vec3{X: kd[0][1], Y: kd[1][1], Z: kd[2][1]},
					CZ: Vec3{X: kd[0][2], Y: kd[1][2], Z: kd[2][2]},
				}
				s := Solve3(k, Vec3{X: rhs[0], Y: rhs[1], Z: rhs[2]})
				solution[0] = s.X
				solution[1] = s.Y
				solution[2] = s.Z
			}

			for i := 0; i < count; i++ {
				impulses[i] = float32(-massScale*solution[i]) - float32(impulseScale*oldImpulses[axisIndices[i]])
			}
		}

		P := Vec3Zero
		LA := Vec3Zero
		LB := Vec3Zero
		for i := 0; i < count; i++ {
			oldImpulses[axisIndices[i]] += impulses[i]
			P = MulAdd(P, impulses[i], axes[i])
			LA = MulAdd(LA, impulses[i], sA[i])
			LB = MulAdd(LB, impulses[i], sB[i])
		}

		joint.linearImpulse = Vec3{X: oldImpulses[0], Y: oldImpulses[1], Z: oldImpulses[2]}

		vA = MulSub(vA, mA, P)
		vB = MulAdd(vB, mB, P)

		if !joint.diagonal {
			wA = Sub(wA, MulMV(iA, LA))
			wB = Add(wB, MulMV(iB, LB))
		}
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

func b3DrawMotionLockJoint(draw *DebugDraw, base *b3JointSim, transformA, transformB WorldTransform, scale float32) {
	joint := &base.motionLockJoint

	frameA := MulWorldTransforms(transformA, base.localFrameA)
	frameB := MulWorldTransforms(transformB, base.localFrameB)

	length := float32(0.1 * scale)
	axesA := MakeMatrixFromQuat(frameA.Q)
	axes := [3]Vec3{axesA.CX, axesA.CY, axesA.CZ}
	colors := [3]HexColor{ColorRed, ColorGreen, ColorBlue}

	for i := 0; i < 3; i++ {
		if !joint.lockLinear[i] {
			continue
		}

		offset := MulSV(length, axes[i])
		draw.DrawSegmentFcn(OffsetPos(frameA.P, Neg(offset)), OffsetPos(frameA.P, offset), colors[i], draw.Context)
	}

	if joint.lockRotationXY {
		axisB := RotateVector(frameB.Q, Vec3AxisZ)
		draw.DrawSegmentFcn(frameA.P, OffsetPos(frameA.P, MulSV(2.0*length, axes[2])), ColorYellow, draw.Context)
		draw.DrawSegmentFcn(frameB.P, OffsetPos(frameB.P, MulSV(2.0*length, axisB)), ColorOrange, draw.Context)
	}

	draw.DrawSegmentFcn(frameA.P, frameB.P, ColorDarkSeaGreen, draw.Context)
}
