// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

func DistanceJointSetLength(jointId JointId, length float32) {
	if !IsValidFloat(length) {
		b3Log("invalid input: IsValidFloat(length) in DistanceJointSetLength\n")
		b3Assert(false, "IsValidFloat(length)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_DistanceJointSetLength{joint: jointId, length: length}
		b3RecWrite_DistanceJointSetLength(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	joint := &base.distanceJoint

	joint.length = ClampFloat(length, LinearSlop(), Huge())
	joint.impulse = 0.0
	joint.lowerImpulse = 0.0
	joint.upperImpulse = 0.0
}

func DistanceJointGetLength(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	return base.distanceJoint.length
}

func DistanceJointEnableLimit(jointId JointId, enableLimit bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_DistanceJointEnableLimit{joint: jointId, enableLimit: enableLimit}
		b3RecWrite_DistanceJointEnableLimit(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	base.distanceJoint.enableLimit = enableLimit
}

func DistanceJointIsLimitEnabled(jointId JointId) bool {
	joint := b3GetJointSimCheckType(jointId, DistanceJoint)
	return joint.distanceJoint.enableLimit
}

func DistanceJointSetLengthRange(jointId JointId, minLength, maxLength float32) {
	if !IsValidFloat(minLength) {
		b3Log("invalid input: IsValidFloat(minLength) in DistanceJointSetLengthRange\n")
		b3Assert(false, "IsValidFloat(minLength)")
		return
	}
	if !IsValidFloat(maxLength) {
		b3Log("invalid input: IsValidFloat(maxLength) in DistanceJointSetLengthRange\n")
		b3Assert(false, "IsValidFloat(maxLength)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_DistanceJointSetLengthRange{joint: jointId, minLength: minLength, maxLength: maxLength}
		b3RecWrite_DistanceJointSetLengthRange(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	joint := &base.distanceJoint

	minLength = ClampFloat(minLength, LinearSlop(), Huge())
	maxLength = ClampFloat(maxLength, LinearSlop(), Huge())
	joint.minLength = MinFloat(minLength, maxLength)
	joint.maxLength = MaxFloat(minLength, maxLength)
	joint.impulse = 0.0
	joint.lowerImpulse = 0.0
	joint.upperImpulse = 0.0
}

func DistanceJointGetMinLength(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	return base.distanceJoint.minLength
}

func DistanceJointGetMaxLength(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	return base.distanceJoint.maxLength
}

func DistanceJointGetCurrentLength(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, DistanceJoint)

	world := b3GetUnlockedWorld(int(jointId.World0))
	if world == nil {
		return 0.0
	}

	transformA := b3GetBodyTransform(world, base.bodyIdA)
	transformB := b3GetBodyTransform(world, base.bodyIdB)

	pA := TransformWorldPoint(transformA, base.localFrameA.P)
	pB := TransformWorldPoint(transformB, base.localFrameB.P)
	d := SubPos(pB, pA)
	return Length(d)
}

func DistanceJointEnableSpring(jointId JointId, enableSpring bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_DistanceJointEnableSpring{joint: jointId, enableSpring: enableSpring}
		b3RecWrite_DistanceJointEnableSpring(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	base.distanceJoint.enableSpring = enableSpring
}

func DistanceJointIsSpringEnabled(jointId JointId) bool {
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	return base.distanceJoint.enableSpring
}

func DistanceJointSetSpringForceRange(jointId JointId, lowerForce, upperForce float32) {
	if !IsValidFloat(lowerForce) || !IsValidFloat(upperForce) || !(lowerForce <= upperForce) {
		b3Log("invalid input in DistanceJointSetSpringForceRange\n")
		b3Assert(false, "valid lowerForce <= upperForce")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_DistanceJointSetSpringForceRange{joint: jointId, lowerForce: lowerForce, upperForce: upperForce}
		b3RecWrite_DistanceJointSetSpringForceRange(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	base.distanceJoint.lowerSpringForce = lowerForce
	base.distanceJoint.upperSpringForce = upperForce
}

func DistanceJointGetSpringForceRange(jointId JointId) (lowerForce, upperForce float32) {
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	return base.distanceJoint.lowerSpringForce, base.distanceJoint.upperSpringForce
}

func DistanceJointSetSpringHertz(jointId JointId, hertz float32) {
	if !IsValidFloat(hertz) {
		b3Log("invalid input: IsValidFloat(hertz) in DistanceJointSetSpringHertz\n")
		b3Assert(false, "IsValidFloat(hertz)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_DistanceJointSetSpringHertz{joint: jointId, hertz: hertz}
		b3RecWrite_DistanceJointSetSpringHertz(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	base.distanceJoint.hertz = hertz
}

func DistanceJointSetSpringDampingRatio(jointId JointId, dampingRatio float32) {
	if !IsValidFloat(dampingRatio) {
		b3Log("invalid input: IsValidFloat(dampingRatio) in DistanceJointSetSpringDampingRatio\n")
		b3Assert(false, "IsValidFloat(dampingRatio)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_DistanceJointSetSpringDampingRatio{joint: jointId, dampingRatio: dampingRatio}
		b3RecWrite_DistanceJointSetSpringDampingRatio(world.recording, &recArgs)
	}
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	base.distanceJoint.dampingRatio = dampingRatio
}

func DistanceJointGetSpringHertz(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	return base.distanceJoint.hertz
}

func DistanceJointGetSpringDampingRatio(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	return base.distanceJoint.dampingRatio
}

func DistanceJointEnableMotor(jointId JointId, enableMotor bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_DistanceJointEnableMotor{joint: jointId, enableMotor: enableMotor}
		b3RecWrite_DistanceJointEnableMotor(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, DistanceJoint)
	if enableMotor != joint.distanceJoint.enableMotor {
		joint.distanceJoint.enableMotor = enableMotor
		joint.distanceJoint.motorImpulse = 0.0
	}
}

func DistanceJointIsMotorEnabled(jointId JointId) bool {
	joint := b3GetJointSimCheckType(jointId, DistanceJoint)
	return joint.distanceJoint.enableMotor
}

func DistanceJointSetMotorSpeed(jointId JointId, motorSpeed float32) {
	if !IsValidFloat(motorSpeed) {
		b3Log("invalid input: IsValidFloat(motorSpeed) in DistanceJointSetMotorSpeed\n")
		b3Assert(false, "IsValidFloat(motorSpeed)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_DistanceJointSetMotorSpeed{joint: jointId, motorSpeed: motorSpeed}
		b3RecWrite_DistanceJointSetMotorSpeed(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, DistanceJoint)
	joint.distanceJoint.motorSpeed = motorSpeed
}

func DistanceJointGetMotorSpeed(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, DistanceJoint)
	return joint.distanceJoint.motorSpeed
}

func DistanceJointGetMotorForce(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, DistanceJoint)
	return world.invH * base.distanceJoint.motorImpulse
}

func DistanceJointSetMaxMotorForce(jointId JointId, force float32) {
	if !IsValidFloat(force) {
		b3Log("invalid input: IsValidFloat(force) in DistanceJointSetMaxMotorForce\n")
		b3Assert(false, "IsValidFloat(force)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_DistanceJointSetMaxMotorForce{joint: jointId, force: force}
		b3RecWrite_DistanceJointSetMaxMotorForce(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, DistanceJoint)
	joint.distanceJoint.maxMotorForce = force
}

func DistanceJointGetMaxMotorForce(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, DistanceJoint)
	return joint.distanceJoint.maxMotorForce
}

func b3GetDistanceJointForce(world *b3World, base *b3JointSim) Vec3 {
	joint := &base.distanceJoint

	transformA := b3GetBodyTransform(world, base.bodyIdA)
	transformB := b3GetBodyTransform(world, base.bodyIdB)

	pA := TransformWorldPoint(transformA, base.localFrameA.P)
	pB := TransformWorldPoint(transformB, base.localFrameB.P)
	d := SubPos(pB, pA)
	axis := Normalize(d)
	force := (joint.impulse + joint.lowerImpulse - joint.upperImpulse + joint.motorImpulse) * world.invH
	return MulSV(force, axis)
}

func b3PrepareDistanceJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == DistanceJoint, "base.jointType == DistanceJoint")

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

	mA := bodySimA.invMass
	iA := bodySimA.invInertiaWorld
	mB := bodySimB.invMass
	iB := bodySimB.invInertiaWorld

	base.invMassA = mA
	base.invMassB = mB
	base.invIA = iA
	base.invIB = iB

	joint := &base.distanceJoint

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

	joint.anchorA = RotateVector(bodySimA.transform.Q, Sub(base.localFrameA.P, bodySimA.localCenter))
	joint.anchorB = RotateVector(bodySimB.transform.Q, Sub(base.localFrameB.P, bodySimB.localCenter))
	joint.deltaCenter = SubPos(bodySimB.center, bodySimA.center)

	rA := joint.anchorA
	rB := joint.anchorB
	separation := Add(Sub(rB, rA), joint.deltaCenter)
	axis := Normalize(separation)

	crA := Cross(rA, axis)
	crB := Cross(rB, axis)
	k := mA + mB + Dot(crA, MulMV(iA, crA)) + Dot(crB, MulMV(iB, crB))
	if k > 0.0 {
		joint.axialMass = 1.0 / k
	} else {
		joint.axialMass = 0.0
	}

	joint.distanceSoftness = b3MakeSoft(joint.hertz, joint.dampingRatio, context.h)

	if !context.enableWarmStarting {
		joint.impulse = 0.0
		joint.lowerImpulse = 0.0
		joint.upperImpulse = 0.0
		joint.motorImpulse = 0.0
	} else {
		soft := joint.enableSpring && (joint.minLength < joint.maxLength || !joint.enableLimit)

		if soft && !(joint.hertz > 0.0) {
			joint.impulse = 0.0
		}

		if !soft || !joint.enableLimit {
			joint.lowerImpulse = 0.0
			joint.upperImpulse = 0.0
		}

		if !soft || !joint.enableMotor {
			joint.motorImpulse = 0.0
		}
	}
}

func b3WarmStartDistanceJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == DistanceJoint, "base.jointType == DistanceJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	dummyState := b3IdentityBodyState

	joint := &base.distanceJoint
	stateA := &dummyState
	if joint.indexA != NullIndex {
		stateA = &context.states[joint.indexA]
	}
	stateB := &dummyState
	if joint.indexB != NullIndex {
		stateB = &context.states[joint.indexB]
	}

	rA := RotateVector(stateA.deltaRotation, joint.anchorA)
	rB := RotateVector(stateB.deltaRotation, joint.anchorB)

	ds := Add(Sub(stateB.deltaPosition, stateA.deltaPosition), Sub(rB, rA))
	separation := Add(joint.deltaCenter, ds)
	axis := Normalize(separation)

	axialImpulse := joint.impulse + joint.lowerImpulse - joint.upperImpulse + joint.motorImpulse
	P := MulSV(axialImpulse, axis)

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = MulSub(stateA.linearVelocity, mA, P)
		stateA.angularVelocity = Sub(stateA.angularVelocity, MulMV(iA, Cross(rA, P)))
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = MulAdd(stateB.linearVelocity, mB, P)
		stateB.angularVelocity = Add(stateB.angularVelocity, MulMV(iB, Cross(rB, P)))
	}
}

func b3SolveDistanceJoint(base *b3JointSim, context *b3StepContext, useBias bool) {
	b3Assert(base.jointType == DistanceJoint, "base.jointType == DistanceJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	dummyState := b3IdentityBodyState

	joint := &base.distanceJoint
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

	rA := RotateVector(stateA.deltaRotation, joint.anchorA)
	rB := RotateVector(stateB.deltaRotation, joint.anchorB)

	ds := Add(Sub(stateB.deltaPosition, stateA.deltaPosition), Sub(rB, rA))
	separation := Add(joint.deltaCenter, ds)

	length := Length(separation)
	axis := Normalize(separation)

	if joint.enableSpring && (joint.minLength < joint.maxLength || !joint.enableLimit) {
		if joint.hertz > 0.0 {
			vr := Add(Sub(vB, vA), Sub(Cross(wB, rB), Cross(wA, rA)))
			Cdot := Dot(axis, vr)
			C := length - joint.length
			bias := float32(joint.distanceSoftness.biasRate * C)

			m := joint.distanceSoftness.massScale * joint.axialMass
			oldImpulse := joint.impulse
			impulse := float32(-m*(Cdot+bias)) - float32(joint.distanceSoftness.impulseScale*oldImpulse)
			h := context.h
			joint.impulse = ClampFloat(joint.impulse+impulse, joint.lowerSpringForce*h, joint.upperSpringForce*h)
			impulse = joint.impulse - oldImpulse

			P := MulSV(impulse, axis)
			vA = MulSub(vA, mA, P)
			wA = Sub(wA, MulMV(iA, Cross(rA, P)))
			vB = MulAdd(vB, mB, P)
			wB = Add(wB, MulMV(iB, Cross(rB, P)))
		}

		if joint.enableLimit {
			// Lower limit.
			{
				vr := Add(Sub(vB, vA), Sub(Cross(wB, rB), Cross(wA, rA)))
				Cdot := Dot(axis, vr)

				C := length - joint.minLength

				bias := float32(0.0)
				massCoeff := float32(1.0)
				impulseCoeff := float32(0.0)
				if C > 0.0 {
					bias = C * context.invH
				} else if useBias {
					bias = base.constraintSoftness.biasRate * C
					massCoeff = base.constraintSoftness.massScale
					impulseCoeff = base.constraintSoftness.impulseScale
				}

				impulse := float32(-massCoeff*joint.axialMass*(Cdot+bias)) - float32(impulseCoeff*joint.lowerImpulse)
				newImpulse := MaxFloat(0.0, joint.lowerImpulse+impulse)
				impulse = newImpulse - joint.lowerImpulse
				joint.lowerImpulse = newImpulse

				P := MulSV(impulse, axis)
				vA = MulSub(vA, mA, P)
				wA = Sub(wA, MulMV(iA, Cross(rA, P)))
				vB = MulAdd(vB, mB, P)
				wB = Add(wB, MulMV(iB, Cross(rB, P)))
			}

			// Upper limit.
			{
				vr := Add(Sub(vA, vB), Sub(Cross(wA, rA), Cross(wB, rB)))
				Cdot := Dot(axis, vr)

				C := joint.maxLength - length

				bias := float32(0.0)
				massScale := float32(1.0)
				impulseScale := float32(0.0)
				if C > 0.0 {
					bias = C * context.invH
				} else if useBias {
					bias = base.constraintSoftness.biasRate * C
					massScale = base.constraintSoftness.massScale
					impulseScale = base.constraintSoftness.impulseScale
				}

				impulse := float32(-massScale*joint.axialMass*(Cdot+bias)) - float32(impulseScale*joint.upperImpulse)
				newImpulse := MaxFloat(0.0, joint.upperImpulse+impulse)
				impulse = newImpulse - joint.upperImpulse
				joint.upperImpulse = newImpulse

				P := MulSV(-impulse, axis)
				vA = MulSub(vA, mA, P)
				wA = Sub(wA, MulMV(iA, Cross(rA, P)))
				vB = MulAdd(vB, mB, P)
				wB = Add(wB, MulMV(iB, Cross(rB, P)))
			}
		}

		if joint.enableMotor {
			vr := Add(Sub(vB, vA), Sub(Cross(wB, rB), Cross(wA, rA)))
			Cdot := Dot(axis, vr)
			impulse := float32(joint.axialMass * (joint.motorSpeed - Cdot))
			oldImpulse := joint.motorImpulse
			maxImpulse := context.h * joint.maxMotorForce
			joint.motorImpulse = ClampFloat(joint.motorImpulse+impulse, -maxImpulse, maxImpulse)
			impulse = joint.motorImpulse - oldImpulse

			P := MulSV(impulse, axis)
			vA = MulSub(vA, mA, P)
			wA = Sub(wA, MulMV(iA, Cross(rA, P)))
			vB = MulAdd(vB, mB, P)
			wB = Add(wB, MulMV(iB, Cross(rB, P)))
		}
	} else {
		// Rigid constraint.
		vr := Add(Sub(vB, vA), Sub(Cross(wB, rB), Cross(wA, rA)))
		Cdot := Dot(axis, vr)

		C := length - joint.length

		bias := float32(0.0)
		massScale := float32(1.0)
		impulseScale := float32(0.0)
		if useBias {
			bias = base.constraintSoftness.biasRate * C
			massScale = base.constraintSoftness.massScale
			impulseScale = base.constraintSoftness.impulseScale
		}

		impulse := float32(-massScale*joint.axialMass*(Cdot+bias)) - float32(impulseScale*joint.impulse)
		joint.impulse += impulse

		P := MulSV(impulse, axis)
		vA = MulSub(vA, mA, P)
		wA = Sub(wA, MulMV(iA, Cross(rA, P)))
		vB = MulAdd(vB, mB, P)
		wB = Add(wB, MulMV(iB, Cross(rB, P)))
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

func b3DrawDistanceJoint(draw *DebugDraw, base *b3JointSim, transformA, transformB WorldTransform) {
	b3Assert(base.jointType == DistanceJoint, "base.jointType == DistanceJoint")

	joint := &base.distanceJoint

	pA := TransformWorldPoint(transformA, base.localFrameA.P)
	pB := TransformWorldPoint(transformB, base.localFrameB.P)

	axis := Normalize(SubPos(pB, pA))

	if joint.minLength < joint.maxLength && joint.enableLimit {
		pMin := OffsetPos(pA, MulSV(joint.minLength, axis))
		pMax := OffsetPos(pA, MulSV(joint.maxLength, axis))

		if joint.minLength > LinearSlop() {
			draw.DrawPointFcn(pMin, 6.0, ColorLightGreen, draw.Context)
		}

		if joint.maxLength < Huge() {
			draw.DrawPointFcn(pMax, 6.0, ColorRed, draw.Context)
		}

		if joint.minLength > LinearSlop() && joint.maxLength < Huge() {
			draw.DrawSegmentFcn(pMin, pMax, ColorGray, draw.Context)
		}
	}

	draw.DrawSegmentFcn(pA, pB, ColorWhite, draw.Context)
	draw.DrawPointFcn(pA, 4.0, ColorWhite, draw.Context)
	draw.DrawPointFcn(pB, 4.0, ColorWhite, draw.Context)

	if joint.hertz > 0.0 && joint.enableSpring {
		pRest := OffsetPos(pA, MulSV(joint.length, axis))
		draw.DrawPointFcn(pRest, 4.0, ColorBlue, draw.Context)
	}
}
