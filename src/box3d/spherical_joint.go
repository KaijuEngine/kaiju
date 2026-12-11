// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

func SphericalJointEnableConeLimit(jointId JointId, enableLimit bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_SphericalJointEnableConeLimit{joint: jointId, enableLimit: enableLimit}
		b3RecWrite_SphericalJointEnableConeLimit(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	if enableLimit != base.sphericalJoint.enableConeLimit {
		base.sphericalJoint.swingImpulse = 0.0
	}
	base.sphericalJoint.enableConeLimit = enableLimit
}

func SphericalJointIsConeLimitEnabled(jointId JointId) bool {
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	return base.sphericalJoint.enableConeLimit
}

func SphericalJointGetConeLimit(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	return base.sphericalJoint.coneAngle
}

func SphericalJointSetConeLimit(jointId JointId, angleRadians float32) {
	if !(IsValidFloat(angleRadians) && 0 <= angleRadians && angleRadians <= 0.5*PI) {
		b3Log("invalid input: IsValidFloat(angleRadians) && 0 <= angleRadians && angleRadians <= 0.5*PI in SphericalJointSetConeLimit\n")
		b3Assert(false, "IsValidFloat(angleRadians) && 0 <= angleRadians && angleRadians <= 0.5*PI")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_SphericalJointSetConeLimit{joint: jointId, angleRadians: angleRadians}
		b3RecWrite_SphericalJointSetConeLimit(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	base.sphericalJoint.coneAngle = angleRadians
}

func SphericalJointGetConeAngle(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	transformA := b3GetBodyTransform(world, base.bodyIdA)
	transformB := b3GetBodyTransform(world, base.bodyIdB)

	quatA := MulQuat(transformA.Q, base.localFrameA.Q)
	quatB := MulQuat(transformB.Q, base.localFrameB.Q)

	if DotQuat(quatA, quatB) < 0.0 {
		// this keeps the swing angle in the range [0, pi]
		quatB = NegateQuat(quatB)
	}

	relQ := InvMulQuat(quatA, quatB)

	return GetSwingAngle(relQ)
}

func SphericalJointEnableTwistLimit(jointId JointId, enableLimit bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_SphericalJointEnableTwistLimit{joint: jointId, enableLimit: enableLimit}
		b3RecWrite_SphericalJointEnableTwistLimit(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	if enableLimit != base.sphericalJoint.enableTwistLimit {
		base.sphericalJoint.lowerTwistImpulse = 0.0
		base.sphericalJoint.upperTwistImpulse = 0.0
	}
	base.sphericalJoint.enableTwistLimit = enableLimit
}

func SphericalJointIsTwistLimitEnabled(jointId JointId) bool {
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	return base.sphericalJoint.enableTwistLimit
}

func SphericalJointGetLowerTwistLimit(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	return base.sphericalJoint.lowerTwistAngle
}

func SphericalJointGetUpperTwistLimit(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	return base.sphericalJoint.upperTwistAngle
}

func SphericalJointSetTwistLimits(jointId JointId, lowerLimitRadians, upperLimitRadians float32) {
	if !IsValidFloat(lowerLimitRadians) {
		b3Log("invalid input: IsValidFloat(lowerLimitRadians) in SphericalJointSetTwistLimits\n")
		b3Assert(false, "IsValidFloat(lowerLimitRadians)")
		return
	}
	if !IsValidFloat(upperLimitRadians) {
		b3Log("invalid input: IsValidFloat(upperLimitRadians) in SphericalJointSetTwistLimits\n")
		b3Assert(false, "IsValidFloat(upperLimitRadians)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_SphericalJointSetTwistLimits{joint: jointId, lower: lowerLimitRadians, upper: upperLimitRadians}
		b3RecWrite_SphericalJointSetTwistLimits(world.recording, &recArgs)
	}

	lowerAngle := MinFloat(lowerLimitRadians, upperLimitRadians)
	upperAngle := MaxFloat(lowerLimitRadians, upperLimitRadians)

	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	base.sphericalJoint.lowerTwistAngle = ClampFloat(lowerAngle, -0.99*PI, 0.99*PI)
	base.sphericalJoint.upperTwistAngle = ClampFloat(upperAngle, -0.99*PI, 0.99*PI)
}

func SphericalJointGetTwistAngle(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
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

func SphericalJointEnableSpring(jointId JointId, enableSpring bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_SphericalJointEnableSpring{joint: jointId, enableSpring: enableSpring}
		b3RecWrite_SphericalJointEnableSpring(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	if enableSpring != base.sphericalJoint.enableSpring {
		base.sphericalJoint.springImpulse = Vec3Zero
	}
	base.sphericalJoint.enableSpring = enableSpring
}

func SphericalJointIsSpringEnabled(jointId JointId) bool {
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	return base.sphericalJoint.enableSpring
}

func SphericalJointSetTargetRotation(jointId JointId, targetRotation Quat) {
	if !IsValidQuat(targetRotation) {
		b3Log("invalid input: IsValidQuat(targetRotation) in SphericalJointSetTargetRotation\n")
		b3Assert(false, "IsValidQuat(targetRotation)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_SphericalJointSetTargetRotation{joint: jointId, targetRotation: targetRotation}
		b3RecWrite_SphericalJointSetTargetRotation(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	base.sphericalJoint.targetRotation = targetRotation
}

func SphericalJointGetTargetRotation(jointId JointId) Quat {
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	return base.sphericalJoint.targetRotation
}

func SphericalJointSetSpringHertz(jointId JointId, hertz float32) {
	if !(IsValidFloat(hertz) && hertz >= 0.0) {
		b3Log("invalid input: IsValidFloat(hertz) && hertz >= 0.0 in SphericalJointSetSpringHertz\n")
		b3Assert(false, "IsValidFloat(hertz) && hertz >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_SphericalJointSetSpringHertz{joint: jointId, hertz: hertz}
		b3RecWrite_SphericalJointSetSpringHertz(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	base.sphericalJoint.hertz = hertz
}

func SphericalJointGetSpringHertz(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	return base.sphericalJoint.hertz
}

func SphericalJointSetSpringDampingRatio(jointId JointId, dampingRatio float32) {
	if !(IsValidFloat(dampingRatio) && dampingRatio >= 0.0) {
		b3Log("invalid input: IsValidFloat(dampingRatio) && dampingRatio >= 0.0 in SphericalJointSetSpringDampingRatio\n")
		b3Assert(false, "IsValidFloat(dampingRatio) && dampingRatio >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_SphericalJointSetSpringDampingRatio{joint: jointId, dampingRatio: dampingRatio}
		b3RecWrite_SphericalJointSetSpringDampingRatio(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	base.sphericalJoint.dampingRatio = dampingRatio
}

func SphericalJointGetSpringDampingRatio(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	return base.sphericalJoint.dampingRatio
}

func SphericalJointEnableMotor(jointId JointId, enableMotor bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_SphericalJointEnableMotor{joint: jointId, enableMotor: enableMotor}
		b3RecWrite_SphericalJointEnableMotor(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	if enableMotor != base.sphericalJoint.enableMotor {
		base.sphericalJoint.motorImpulse = Vec3Zero
	}
	base.sphericalJoint.enableMotor = enableMotor
}

func SphericalJointIsMotorEnabled(jointId JointId) bool {
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	return base.sphericalJoint.enableMotor
}

func SphericalJointSetMotorVelocity(jointId JointId, motorVelocity Vec3) {
	if !IsValidVec3(motorVelocity) {
		b3Log("invalid input: IsValidVec3(motorVelocity) in SphericalJointSetMotorVelocity\n")
		b3Assert(false, "IsValidVec3(motorVelocity)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_SphericalJointSetMotorVelocity{joint: jointId, motorVelocity: motorVelocity}
		b3RecWrite_SphericalJointSetMotorVelocity(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	base.sphericalJoint.motorVelocity = motorVelocity
}

func SphericalJointGetMotorVelocity(jointId JointId) Vec3 {
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	return base.sphericalJoint.motorVelocity
}

func SphericalJointSetMaxMotorTorque(jointId JointId, maxForce float32) {
	if !(IsValidFloat(maxForce) && maxForce >= 0.0) {
		b3Log("invalid input: IsValidFloat(maxForce) && maxForce >= 0.0 in SphericalJointSetMaxMotorTorque\n")
		b3Assert(false, "IsValidFloat(maxForce) && maxForce >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_SphericalJointSetMaxMotorTorque{joint: jointId, torque: maxForce}
		b3RecWrite_SphericalJointSetMaxMotorTorque(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	base.sphericalJoint.maxMotorTorque = maxForce
}

func SphericalJointGetMaxMotorTorque(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	return base.sphericalJoint.maxMotorTorque
}

func SphericalJointGetMotorTorque(jointId JointId) Vec3 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, SphericalJoint)
	return MulSV(world.invH, base.sphericalJoint.motorImpulse)
}

func b3GetSphericalJointForce(world *b3World, base *b3JointSim) Vec3 {
	force := MulSV(world.invH, base.sphericalJoint.linearImpulse)
	return force
}

func b3GetSphericalJointTorque(world *b3World, base *b3JointSim) Vec3 {
	joint := &base.sphericalJoint
	impulse := Add(joint.springImpulse, joint.motorImpulse)
	impulse = MulSub(impulse, joint.swingImpulse, joint.swingAxis)
	impulse = MulAdd(impulse, joint.lowerTwistImpulse-joint.upperTwistImpulse, joint.twistJacobian)
	return MulSV(world.invH, impulse)
}

// Point-to-point constraint
// C = p2 - p1
// Cdot = v2 - v1
//      = v2 + cross(w2, r2) - v1 - cross(w1, r1)
// J = [-I r1_skew I -r2_skew ]
// K = J * invM * transpose(J)
// transpose(skew(r)) = -skew(r)
// K = diag(1/m1 + 1/m2) - r1_skew * invI1 * r1_skew - r2_skew * invI2 * r2_skew
//
// r_skew = R * skew(r_local) * RT
// invI = R * invI_local * RT
// r_skew * invI * r_skew = R * skew(r_local) * RT * R * invI_local * RT * R * r_skew * RT
//                        = R * ( skew(r_local) * invI_local * skew(r_local) ) * RT

func b3PrepareSphericalJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == SphericalJoint, "base.jointType == SphericalJoint")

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

	joint := &base.sphericalJoint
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

	// Cone axis is the z-axis of body A.
	coneAxis := RotateVector(joint.frameA.Q, Vec3AxisZ)

	// Twist axis is the z-axis of body B.
	twistAxis := RotateVector(joint.frameB.Q, Vec3AxisZ)

	if joint.enableConeLimit {
		// Swing axis may be zero
		swingAxis := Normalize(Cross(coneAxis, twistAxis))
		k := Dot(swingAxis, MulMV(invInertiaSum, swingAxis))
		if k > 0.0 {
			joint.swingMass = 1.0 / k
		} else {
			joint.swingMass = 0.0
		}
		joint.swingAxis = swingAxis
	}

	if joint.enableTwistLimit {
		relQ := InvMulQuat(joint.frameA.Q, joint.frameB.Q)
		tanThetaOver2 := b3Sqrtf((float32(relQ.V.X*relQ.V.X) + float32(relQ.V.Y*relQ.V.Y)) / (float32(relQ.V.Z*relQ.V.Z) + float32(relQ.S*relQ.S)))

		swingAxis := Normalize(Cross(coneAxis, twistAxis))
		perpAxis := Cross(swingAxis, coneAxis)
		twistJacobian := MulAdd(coneAxis, tanThetaOver2, perpAxis)
		k := Dot(twistJacobian, MulMV(invInertiaSum, twistJacobian))
		if k > 0.0 {
			joint.twistMass = 1.0 / k
		} else {
			joint.twistMass = 0.0
		}
		joint.twistJacobian = twistJacobian
	}

	if !base.fixedRotation {
		joint.rotationMass = InvertMatrix(invInertiaSum)
	} else {
		joint.rotationMass = Mat3Zero
	}

	joint.springSoftness = b3MakeSoft(joint.hertz, joint.dampingRatio, context.h)

	if !context.enableWarmStarting {
		joint.linearImpulse = Vec3Zero
		joint.motorImpulse = Vec3Zero
		joint.springImpulse = Vec3Zero
		joint.swingImpulse = 0.0
		joint.lowerTwistImpulse = 0.0
		joint.upperTwistImpulse = 0.0
	} else if base.fixedRotation {
		joint.motorImpulse = Vec3Zero
		joint.springImpulse = Vec3Zero
		joint.swingImpulse = 0.0
		joint.lowerTwistImpulse = 0.0
		joint.upperTwistImpulse = 0.0
	}
}

func b3WarmStartSphericalJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == SphericalJoint, "base.jointType == SphericalJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	// dummy state for static bodies
	dummyState := b3IdentityBodyState

	joint := &base.sphericalJoint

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

	angularImpulse := Add(joint.springImpulse, joint.motorImpulse)
	angularImpulse = MulSub(angularImpulse, joint.swingImpulse, joint.swingAxis)
	angularImpulse = MulAdd(angularImpulse, joint.lowerTwistImpulse-joint.upperTwistImpulse, joint.twistJacobian)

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

func b3SolveSphericalJoint(base *b3JointSim, context *b3StepContext, useBias bool) {
	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	// dummy state for static bodies
	dummyState := b3IdentityBodyState

	joint := &base.sphericalJoint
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

	relQ := InvMulQuat(quatA, quatB)

	if !fixedRotation && (joint.enableSpring || joint.enableMotor || joint.enableTwistLimit || joint.enableConeLimit) {
		invInertiaSum := AddMM(iA, iB)
		cdot := Sub(wB, wA)
		angularImpulse := Vec3Zero

		// Solve spring
		if joint.enableSpring {
			// Rotation constraint error
			deltaRotation := b3DeltaQuatToRotation(relQ, joint.targetRotation)
			c := Neg(RotateVector(quatA, deltaRotation))

			bias := MulSV(joint.springSoftness.biasRate, c)
			massScale := joint.springSoftness.massScale
			impulseScale := joint.springSoftness.impulseScale

			impulse := MulSub(MulSV(-massScale, MulMV(joint.rotationMass, Add(cdot, bias))), impulseScale, joint.springImpulse)
			joint.springImpulse = Add(joint.springImpulse, impulse)

			cdot = Add(cdot, MulMV(invInertiaSum, impulse))
			angularImpulse = Add(angularImpulse, impulse)
		}

		if joint.enableMotor {
			// Motor velocity in joint frame A.
			motorVelocity := RotateVector(quatA, joint.motorVelocity)
			lambda := Neg(MulMV(joint.rotationMass, Sub(cdot, motorVelocity)))
			newImpulse := Add(joint.motorImpulse, lambda)
			length := Length(newImpulse)
			maxImpulse := joint.maxMotorTorque * context.h
			if length > maxImpulse {
				newImpulse = MulSV(maxImpulse/length, newImpulse)
			}

			lambda = Sub(newImpulse, joint.motorImpulse)
			joint.motorImpulse = newImpulse

			cdot = Add(cdot, MulMV(invInertiaSum, lambda))
			angularImpulse = Add(angularImpulse, lambda)
		}

		if joint.enableTwistLimit {
			twistAngle := GetTwistAngle(relQ)

			twistJacobian := joint.twistJacobian
			twistResponse := MulMV(invInertiaSum, twistJacobian)

			// Lower limit
			{
				c := twistAngle - joint.lowerTwistAngle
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

				twistCdot := Dot(cdot, twistJacobian)
				oldImpulse := joint.lowerTwistImpulse
				deltaImpulse := MaxFloat(float32(-massScale*joint.twistMass*(twistCdot+bias))-float32(impulseScale*oldImpulse), -oldImpulse)
				joint.lowerTwistImpulse = oldImpulse + deltaImpulse

				cdot = MulAdd(cdot, deltaImpulse, twistResponse)
				angularImpulse = MulAdd(angularImpulse, deltaImpulse, twistJacobian)
			}

			// Upper limit
			{
				c := joint.upperTwistAngle - twistAngle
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
				twistCdot := -Dot(cdot, twistJacobian)
				oldImpulse := joint.upperTwistImpulse
				deltaImpulse := MaxFloat(float32(-massScale*joint.twistMass*(twistCdot+bias))-float32(impulseScale*oldImpulse), -oldImpulse)
				joint.upperTwistImpulse = oldImpulse + deltaImpulse

				// sign flipped on applied impulse
				cdot = MulSub(cdot, deltaImpulse, twistResponse)
				angularImpulse = MulSub(angularImpulse, deltaImpulse, twistJacobian)
			}
		}

		if joint.enableConeLimit {
			swingAngle := GetSwingAngle(relQ)

			swingAxis := joint.swingAxis

			c := joint.coneAngle - swingAngle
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
			swingCdot := -Dot(cdot, swingAxis)
			oldImpulse := joint.swingImpulse
			deltaImpulse := MaxFloat(float32(-massScale*joint.swingMass*(swingCdot+bias))-float32(impulseScale*oldImpulse), -oldImpulse)
			joint.swingImpulse = oldImpulse + deltaImpulse

			// sign flipped on applied impulse
			angularImpulse = MulSub(angularImpulse, deltaImpulse, swingAxis)
		}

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

			separation := Add(Sub(dcB, dcA), Sub(rB, rA))
			separation = Add(separation, joint.deltaCenter)

			bias = MulSV(base.constraintSoftness.biasRate, separation)
			massScale = base.constraintSoftness.massScale
			impulseScale = base.constraintSoftness.impulseScale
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

func b3DrawSphericalJoint(draw *DebugDraw, base *b3JointSim, transformA, transformB WorldTransform, scale float32) {
	frameA := MulWorldTransforms(transformA, base.localFrameA)

	length1 := float32(0.1) * scale
	draw.DrawSegmentFcn(frameA.P, OffsetPos(frameA.P, MulSV(length1, RotateVector(frameA.Q, Vec3AxisX))), ColorRed, draw.Context)
	draw.DrawSegmentFcn(frameA.P, OffsetPos(frameA.P, MulSV(length1, RotateVector(frameA.Q, Vec3AxisY))), ColorGreen, draw.Context)
	draw.DrawSegmentFcn(frameA.P, OffsetPos(frameA.P, MulSV(length1, RotateVector(frameA.Q, Vec3AxisZ))), ColorBlue, draw.Context)

	frameB := MulWorldTransforms(transformB, base.localFrameB)

	length2 := float32(0.2) * scale
	draw.DrawSegmentFcn(frameB.P, OffsetPos(frameB.P, MulSV(length2, RotateVector(frameB.Q, Vec3AxisZ))), ColorOrange, draw.Context)

	joint := &base.sphericalJoint
	const kSliceCount = 16

	// Twist limit
	if joint.enableTwistLimit {
		quatA := frameA.Q
		quatB := frameB.Q

		if DotQuat(quatA, quatB) < 0.0 {
			// this keeps the twist angle in the range [-pi, pi]
			quatB = NegateQuat(quatB)
		}

		relQ := InvMulQuat(quatA, quatB)

		wedgeRadius := float32(0.1) * scale
		for index := 0; index < kSliceCount; index++ {
			t1 := float32(float32(index+0) / float32(kSliceCount))
			alpha1 := float32((1.0-t1)*joint.lowerTwistAngle) + float32(t1*joint.upperTwistAngle)
			t2 := float32(float32(index+1) / float32(kSliceCount))
			alpha2 := float32((1.0-t2)*joint.lowerTwistAngle) + float32(t2*joint.upperTwistAngle)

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

	// Swing limit
	if joint.enableConeLimit {
		radius := float32(0.1) * scale
		coneRadius := radius * Sin(joint.coneAngle)
		coneHeight := radius * Cos(joint.coneAngle)

		for index := 0; index < kSliceCount; index++ {
			phi1 := float32(2.0) * float32(index+0) / float32(kSliceCount) * PI
			phi2 := float32(2.0) * float32(index+1) / float32(kSliceCount) * PI

			vertex1 := Vec3{X: coneRadius * Cos(phi1), Y: coneRadius * Sin(phi1), Z: coneHeight}
			vertex2 := Vec3{X: coneRadius * Cos(phi2), Y: coneRadius * Sin(phi2), Z: coneHeight}

			draw.DrawSegmentFcn(frameA.P, TransformWorldPoint(frameA, vertex1), ColorCyan, draw.Context)
			draw.DrawSegmentFcn(TransformWorldPoint(frameA, vertex1), TransformWorldPoint(frameA, vertex2), ColorCyan, draw.Context)
		}
	}
}
