// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

// Point-to-point linear constraint
// C = pB - pA
// Cdot = vB - vA
//      = vB + cross(wB, rB) - vA - cross(wA, rA)
// Cdot = J * v
// J = [-E -skew(rA) E skew(rB) ]
//
// K = J * invM * JT
//   = [(1/mA + 1/mB) * E - skew(rA) * invIA * skew(rA) - skew(rB) * invIB * skew(rB)]

// Perpendicularity constraint
// frameA = qA * localFrameA
// frameB = qB * localFrameB
// qRel = conj(frameA) * frameB
// C = [qRel.x; qRel.y]
// qRelDot = 0.5 * conj(frameA) * (wB - wA) * frameB
// Cdot = [qRelDot.x, qRelDot.y]
// Pulling out wB and wA
// sr = qRel.s
// vr = qRel.v
// Jx = 0.5 * rotate(frameA, sr * ex + cross(vr, ex))
// Jy = 0.5 * rotate(frameA, sr * ey + cross(vr, ey))

// Motor constraint
// Cdot = wB - wA
// J = [0 0 -E 0 0 E]
// K = invIA + invIB

func RevoluteJointEnableLimit(jointId JointId, enableLimit bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_RevoluteJointEnableLimit{joint: jointId, enableLimit: enableLimit}
		b3RecWrite_RevoluteJointEnableLimit(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	if enableLimit != base.revoluteJoint.enableLimit {
		base.revoluteJoint.lowerImpulse = 0.0
		base.revoluteJoint.upperImpulse = 0.0
	}
	base.revoluteJoint.enableLimit = enableLimit
}

func RevoluteJointIsLimitEnabled(jointId JointId) bool {
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	return base.revoluteJoint.enableLimit
}

func RevoluteJointGetLowerLimit(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	return base.revoluteJoint.lowerAngle
}

func RevoluteJointGetUpperLimit(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	return base.revoluteJoint.upperAngle
}

func RevoluteJointSetLimits(jointId JointId, lowerLimitRadians, upperLimitRadians float32) {
	if !IsValidFloat(lowerLimitRadians) {
		b3Log("invalid input: IsValidFloat(lowerLimitRadians) in RevoluteJointSetLimits\n")
		b3Assert(false, "IsValidFloat(lowerLimitRadians)")
		return
	}
	if !IsValidFloat(upperLimitRadians) {
		b3Log("invalid input: IsValidFloat(upperLimitRadians) in RevoluteJointSetLimits\n")
		b3Assert(false, "IsValidFloat(upperLimitRadians)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_RevoluteJointSetLimits{joint: jointId, lower: lowerLimitRadians, upper: upperLimitRadians}
		b3RecWrite_RevoluteJointSetLimits(world.recording, &recArgs)
	}

	lowerAngle := MinFloat(lowerLimitRadians, upperLimitRadians)
	upperAngle := MaxFloat(lowerLimitRadians, upperLimitRadians)

	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	base.revoluteJoint.lowerAngle = ClampFloat(lowerAngle, -0.99*PI, 0.99*PI)
	base.revoluteJoint.upperAngle = ClampFloat(upperAngle, -0.99*PI, 0.99*PI)
}

func RevoluteJointGetAngle(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	transformA := b3GetBodyTransform(world, base.bodyIdA)
	transformB := b3GetBodyTransform(world, base.bodyIdB)

	quatA := MulQuat(transformA.Q, base.localFrameA.Q)
	quatB := MulQuat(transformB.Q, base.localFrameB.Q)

	if DotQuat(quatA, quatB) < 0.0 {
		// this keeps the twist angle in the range [-pi, pi]
		quatB = NegateQuat(quatB)
	}

	relQ := InvMulQuat(quatA, quatB)

	return GetTwistAngle(relQ)
}

func RevoluteJointEnableSpring(jointId JointId, enableSpring bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_RevoluteJointEnableSpring{joint: jointId, enableSpring: enableSpring}
		b3RecWrite_RevoluteJointEnableSpring(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	if enableSpring != base.revoluteJoint.enableSpring {
		base.revoluteJoint.springImpulse = 0.0
	}
	base.revoluteJoint.enableSpring = enableSpring
}

func RevoluteJointIsSpringEnabled(jointId JointId) bool {
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	return base.revoluteJoint.enableSpring
}

func RevoluteJointSetTargetAngle(jointId JointId, targetRadians float32) {
	if !(IsValidFloat(targetRadians) && -PI <= targetRadians && targetRadians <= PI) {
		b3Log("invalid input: IsValidFloat(targetRadians) && -PI <= targetRadians && targetRadians <= PI in RevoluteJointSetTargetAngle\n")
		b3Assert(false, "IsValidFloat(targetRadians) && -PI <= targetRadians && targetRadians <= PI")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_RevoluteJointSetTargetAngle{joint: jointId, angle: targetRadians}
		b3RecWrite_RevoluteJointSetTargetAngle(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	base.revoluteJoint.targetAngle = targetRadians
}

func RevoluteJointGetTargetAngle(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	return base.revoluteJoint.targetAngle
}

func RevoluteJointSetSpringHertz(jointId JointId, hertz float32) {
	if !(IsValidFloat(hertz) && hertz >= 0.0) {
		b3Log("invalid input: IsValidFloat(hertz) && hertz >= 0.0 in RevoluteJointSetSpringHertz\n")
		b3Assert(false, "IsValidFloat(hertz) && hertz >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_RevoluteJointSetSpringHertz{joint: jointId, hertz: hertz}
		b3RecWrite_RevoluteJointSetSpringHertz(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	base.revoluteJoint.hertz = hertz
}

func RevoluteJointGetSpringHertz(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	return base.revoluteJoint.hertz
}

func RevoluteJointSetSpringDampingRatio(jointId JointId, dampingRatio float32) {
	if !(IsValidFloat(dampingRatio) && dampingRatio >= 0.0) {
		b3Log("invalid input: IsValidFloat(dampingRatio) && dampingRatio >= 0.0 in RevoluteJointSetSpringDampingRatio\n")
		b3Assert(false, "IsValidFloat(dampingRatio) && dampingRatio >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_RevoluteJointSetSpringDampingRatio{joint: jointId, dampingRatio: dampingRatio}
		b3RecWrite_RevoluteJointSetSpringDampingRatio(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	base.revoluteJoint.dampingRatio = dampingRatio
}

func RevoluteJointGetSpringDampingRatio(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	return base.revoluteJoint.dampingRatio
}

func RevoluteJointEnableMotor(jointId JointId, enableMotor bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_RevoluteJointEnableMotor{joint: jointId, enableMotor: enableMotor}
		b3RecWrite_RevoluteJointEnableMotor(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	if enableMotor != base.revoluteJoint.enableMotor {
		base.revoluteJoint.motorImpulse = 0.0
	}
	base.revoluteJoint.enableMotor = enableMotor
}

func RevoluteJointIsMotorEnabled(jointId JointId) bool {
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	return base.revoluteJoint.enableMotor
}

func RevoluteJointSetMotorSpeed(jointId JointId, motorSpeed float32) {
	if !IsValidFloat(motorSpeed) {
		b3Log("invalid input: IsValidFloat(motorSpeed) in RevoluteJointSetMotorSpeed\n")
		b3Assert(false, "IsValidFloat(motorSpeed)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_RevoluteJointSetMotorSpeed{joint: jointId, motorSpeed: motorSpeed}
		b3RecWrite_RevoluteJointSetMotorSpeed(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	base.revoluteJoint.motorSpeed = motorSpeed
}

func RevoluteJointGetMotorSpeed(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	return base.revoluteJoint.motorSpeed
}

func RevoluteJointSetMaxMotorTorque(jointId JointId, maxForce float32) {
	if !(IsValidFloat(maxForce) && maxForce >= 0.0) {
		b3Log("invalid input: IsValidFloat(maxForce) && maxForce >= 0.0 in RevoluteJointSetMaxMotorTorque\n")
		b3Assert(false, "IsValidFloat(maxForce) && maxForce >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_RevoluteJointSetMaxMotorTorque{joint: jointId, torque: maxForce}
		b3RecWrite_RevoluteJointSetMaxMotorTorque(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	base.revoluteJoint.maxMotorTorque = maxForce
}

func RevoluteJointGetMaxMotorTorque(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	return base.revoluteJoint.maxMotorTorque
}

func RevoluteJointGetMotorTorque(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, RevoluteJoint)
	return world.invH * base.revoluteJoint.motorImpulse
}

func b3GetRevoluteJointForce(world *b3World, base *b3JointSim) Vec3 {
	force := MulSV(world.invH, base.revoluteJoint.linearImpulse)
	return force
}

func b3GetRevoluteJointTorque(world *b3World, base *b3JointSim) Vec3 {
	joint := &base.revoluteJoint

	axialImpulse := joint.springImpulse + joint.motorImpulse + joint.lowerImpulse - joint.upperImpulse
	angularImpulse := Add(MulSV(joint.perpImpulse.X, joint.perpAxisX), MulSV(joint.perpImpulse.Y, joint.perpAxisY))
	angularImpulse = MulAdd(angularImpulse, axialImpulse, joint.rotationAxisZ)

	return MulSV(world.invH, angularImpulse)
}

func b3PrepareRevoluteJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == RevoluteJoint, "base.jointType == RevoluteJoint")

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

	joint := &base.revoluteJoint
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
	// Avoid round-off here as much as possible.
	// b3Vec3 pf = (xf.p - c) + rot(xf.q, f.p)
	// pf = xf.p - (xf.p + rot(xf.q, lc)) + rot(xf.q, f.p)
	// pf = rot(xf.q, f.p - lc)
	joint.frameA.Q = MulQuat(bodySimA.transform.Q, base.localFrameA.Q)
	joint.frameA.P = RotateVector(bodySimA.transform.Q, Sub(base.localFrameA.P, bodySimA.localCenter))
	joint.frameB.Q = MulQuat(bodySimB.transform.Q, base.localFrameB.Q)
	joint.frameB.P = RotateVector(bodySimB.transform.Q, Sub(base.localFrameB.P, bodySimB.localCenter))

	joint.deltaCenter = SubPos(bodySimB.center, bodySimA.center)

	{
		// Rotation axis is the z-axis of body A.
		rotationAxisZ := RotateVector(joint.frameA.Q, Vec3AxisZ)
		k := Dot(rotationAxisZ, MulMV(invInertiaSum, rotationAxisZ))
		if k > 0.0 {
			joint.axialMass = 1.0 / k
		} else {
			joint.axialMass = 0.0
		}
		joint.rotationAxisZ = rotationAxisZ
	}

	quatB := joint.frameB.Q
	if DotQuat(joint.frameA.Q, quatB) < 0.0 {
		quatB = NegateQuat(quatB)
	}

	relQ := InvMulQuat(joint.frameA.Q, quatB)

	{
		// These are needed for warm starting
		joint.perpAxisX = MulSV(0.5, RotateVector(joint.frameA.Q, Add(MulSV(relQ.S, Vec3AxisX), Cross(relQ.V, Vec3AxisX))))
		joint.perpAxisY = MulSV(0.5, RotateVector(joint.frameA.Q, Add(MulSV(relQ.S, Vec3AxisY), Cross(relQ.V, Vec3AxisY))))
	}

	joint.springSoftness = b3MakeSoft(joint.hertz, joint.dampingRatio, context.h)

	if !context.enableWarmStarting {
		joint.linearImpulse = Vec3Zero
		joint.perpImpulse = Vec2{X: 0.0, Y: 0.0}
		joint.motorImpulse = 0.0
		joint.springImpulse = 0.0
		joint.lowerImpulse = 0.0
		joint.upperImpulse = 0.0
	} else if base.fixedRotation {
		joint.perpImpulse = Vec2{X: 0.0, Y: 0.0}
		joint.motorImpulse = 0.0
		joint.springImpulse = 0.0
		joint.lowerImpulse = 0.0
		joint.upperImpulse = 0.0
	}
}

func b3WarmStartRevoluteJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == RevoluteJoint, "base.jointType == RevoluteJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	// dummy state for static bodies
	dummyState := b3IdentityBodyState

	joint := &base.revoluteJoint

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

	axialImpulse := joint.springImpulse + joint.motorImpulse + joint.lowerImpulse - joint.upperImpulse
	angularImpulse := Add(MulSV(joint.perpImpulse.X, joint.perpAxisX), MulSV(joint.perpImpulse.Y, joint.perpAxisY))
	angularImpulse = MulAdd(angularImpulse, axialImpulse, joint.rotationAxisZ)

	vA = MulSub(vA, mA, joint.linearImpulse)
	wA = Sub(wA, MulMV(iA, Add(Cross(rA, joint.linearImpulse), angularImpulse)))

	vB = MulAdd(vB, mB, joint.linearImpulse)
	wB = Add(wB, MulMV(iB, Add(Cross(rB, joint.linearImpulse), angularImpulse)))

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = vA
		stateA.angularVelocity = wA
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = vB
		stateB.angularVelocity = wB
	}
}

func b3SolveRevoluteJoint(base *b3JointSim, context *b3StepContext, useBias bool) {
	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	// dummy state for static bodies
	dummyState := b3IdentityBodyState

	joint := &base.revoluteJoint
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

	if !fixedRotation && (joint.enableSpring || joint.enableMotor || joint.enableLimit) {
		axis := joint.rotationAxisZ
		gA := MulMV(iA, axis)
		gB := MulMV(iB, axis)
		k := Dot(axis, Add(gA, gB))
		axialCdot := Dot(Sub(wB, wA), axis)
		axialImpulse := float32(0.0)

		// Solve spring
		if joint.enableSpring {
			// Get the substep relative rotation
			targetAngle := joint.targetAngle
			angle := GetTwistAngle(relQ)
			c := UnwindAngle(angle - targetAngle)

			bias := float32(joint.springSoftness.biasRate * c)
			massScale := joint.springSoftness.massScale
			impulseScale := joint.springSoftness.impulseScale

			deltaImpulse := float32(-massScale*joint.axialMass*(axialCdot+bias)) - float32(impulseScale*joint.springImpulse)
			joint.springImpulse += deltaImpulse

			axialCdot += float32(k * deltaImpulse)
			axialImpulse += deltaImpulse
		}

		if joint.enableMotor {
			cdot := axialCdot - joint.motorSpeed
			oldImpulse := joint.motorImpulse
			maxImpulse := float32(joint.maxMotorTorque * context.h)
			deltaImpulse := ClampFloat(-joint.axialMass*cdot, float32(-maxImpulse)-oldImpulse, maxImpulse-oldImpulse)
			joint.motorImpulse = oldImpulse + deltaImpulse

			axialCdot += float32(k * deltaImpulse)
			axialImpulse += deltaImpulse
		}

		if joint.enableLimit {
			angle := GetTwistAngle(relQ)

			// Lower limit
			{
				c := angle - joint.lowerAngle
				bias := float32(0.0)
				massScale := float32(1.0)
				impulseScale := float32(0.0)
				if c > 0.0 {
					// speculation
					bias = c * context.invH
				} else if useBias {
					bias = base.constraintSoftness.biasRate * c
					massScale = base.constraintSoftness.massScale
					impulseScale = base.constraintSoftness.impulseScale
				}

				oldImpulse := joint.lowerImpulse
				deltaImpulse := MaxFloat(float32(-massScale*joint.axialMass*(axialCdot+bias))-float32(impulseScale*oldImpulse), -oldImpulse)
				joint.lowerImpulse = oldImpulse + deltaImpulse

				axialCdot += float32(k * deltaImpulse)
				axialImpulse += deltaImpulse
			}

			// Upper limit
			{
				c := joint.upperAngle - angle
				bias := float32(0.0)
				massScale := float32(1.0)
				impulseScale := float32(0.0)
				if c > 0.0 {
					// speculation
					bias = c * context.invH
				} else if useBias {
					bias = base.constraintSoftness.biasRate * c
					massScale = base.constraintSoftness.massScale
					impulseScale = base.constraintSoftness.impulseScale
				}

				// sign flipped on Cdot
				cdot := -axialCdot
				oldImpulse := joint.upperImpulse
				deltaImpulse := MaxFloat(float32(-massScale*joint.axialMass*(cdot+bias))-float32(impulseScale*oldImpulse), -oldImpulse)
				joint.upperImpulse = oldImpulse + deltaImpulse

				// sign flipped on applied impulse
				axialImpulse -= deltaImpulse
			}
		}

		wA = MulSub(wA, axialImpulse, gA)
		wB = MulAdd(wB, axialImpulse, gB)
	}

	// Collinearity constraint
	if !fixedRotation {
		bias := Vec2{X: 0.0, Y: 0.0}
		massScale := float32(1.0)
		impulseScale := float32(0.0)

		if useBias {
			c := Vec2{X: relQ.V.X, Y: relQ.V.Y}
			bias = b3MulSV2(base.constraintSoftness.biasRate, c)
			massScale = base.constraintSoftness.massScale
			impulseScale = base.constraintSoftness.impulseScale
		}

		// Collinearity constraint as 2-by-2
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
		oldImpulse := joint.perpImpulse
		solution := b3Solve2(k, b3Add2(cdot, bias))
		deltaImpulse := b3Sub2(b3MulSV2(-massScale, solution), b3MulSV2(impulseScale, oldImpulse))
		joint.perpImpulse = b3Add2(joint.perpImpulse, deltaImpulse)

		angularImpulse := Add(MulSV(deltaImpulse.X, perpAxisX), MulSV(deltaImpulse.Y, perpAxisY))
		wA = Sub(wA, MulMV(iA, angularImpulse))
		wB = Add(wB, MulMV(iB, angularImpulse))
	}

	// Solve point-to-point constraint
	{
		rA := RotateVector(stateA.deltaRotation, joint.frameA.P)
		rB := RotateVector(stateB.deltaRotation, joint.frameB.P)

		cdot := Sub(Sub(Add(vB, Cross(wB, rB)), vA), Cross(wA, rA))

		bias := Vec3Zero
		massScale := float32(1.0)
		impulseScale := float32(0.0)
		if useBias {
			dcA := stateA.deltaPosition
			dcB := stateB.deltaPosition

			separation := Add(Add(Sub(dcB, dcA), Sub(rB, rA)), joint.deltaCenter)

			bias = MulSV(base.constraintSoftness.biasRate, separation)
			massScale = base.constraintSoftness.massScale
			impulseScale = base.constraintSoftness.impulseScale
		}

		b := b3SolvePointConstraint(mA, mB, base.invIA, base.invIB, rA, rB, Add(cdot, bias))

		impulse := Sub(MulSV(-massScale, b), MulSV(impulseScale, joint.linearImpulse))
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

func b3DrawRevoluteJoint(draw *DebugDraw, base *b3JointSim, transformA, transformB WorldTransform, scale float32) {
	frameA := MulWorldTransforms(transformA, base.localFrameA)

	length1 := float32(0.1) * scale
	draw.DrawSegmentFcn(frameA.P, OffsetPos(frameA.P, MulSV(length1, RotateVector(frameA.Q, Vec3AxisX))), ColorRed, draw.Context)
	draw.DrawSegmentFcn(frameA.P, OffsetPos(frameA.P, MulSV(length1, RotateVector(frameA.Q, Vec3AxisY))), ColorGreen, draw.Context)
	draw.DrawSegmentFcn(frameA.P, OffsetPos(frameA.P, MulSV(length1, RotateVector(frameA.Q, Vec3AxisZ))), ColorBlue, draw.Context)

	frameB := MulWorldTransforms(transformB, base.localFrameB)

	joint := &base.revoluteJoint
	const kSliceCount = 16

	// Twist limit
	if joint.enableLimit {
		quatA := frameA.Q
		quatB := frameB.Q

		if DotQuat(quatA, quatB) < 0.0 {
			// this keeps the twist angle in the range [-pi, pi]
			quatB = NegateQuat(quatB)
		}

		relQ := InvMulQuat(quatA, quatB)

		wedgeRadius := float32(0.2) * scale
		for index := 0; index < kSliceCount; index++ {
			t1 := float32(float32(index+0) / float32(kSliceCount))
			alpha1 := float32((1.0-t1)*joint.lowerAngle) + float32(t1*joint.upperAngle)
			t2 := float32(float32(index+1) / float32(kSliceCount))
			alpha2 := float32((1.0-t2)*joint.lowerAngle) + float32(t2*joint.upperAngle)

			vertex1 := Vec3{X: wedgeRadius * Cos(alpha1), Y: wedgeRadius * Sin(alpha1), Z: 0.0}
			vertex2 := Vec3{X: wedgeRadius * Cos(alpha2), Y: wedgeRadius * Sin(alpha2), Z: 0.0}

			if index == 0 {
				draw.DrawSegmentFcn(frameA.P, TransformWorldPoint(frameA, vertex1), ColorCyan, draw.Context)
			}

			if index == kSliceCount-1 {
				draw.DrawSegmentFcn(TransformWorldPoint(frameA, vertex2), frameA.P, ColorCyan, draw.Context)
			}
			draw.DrawSegmentFcn(TransformWorldPoint(frameA, vertex1), TransformWorldPoint(frameA, vertex2), ColorCyan, draw.Context)
		}

		twistAngle := GetTwistAngle(relQ)
		p2 := Vec3{X: wedgeRadius * Cos(twistAngle), Y: wedgeRadius * Sin(twistAngle), Z: 0.0}
		draw.DrawSegmentFcn(frameA.P, TransformWorldPoint(frameA, p2), ColorYellow, draw.Context)
	}
}
