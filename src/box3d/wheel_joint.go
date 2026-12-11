// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

func WheelJointEnableSuspension(jointId JointId, enableSpring bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointEnableSuspension{joint: jointId, flag: enableSpring}
		b3RecWrite_WheelJointEnableSuspension(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)

	if enableSpring != joint.wheelJoint.enableSuspensionSpring {
		joint.wheelJoint.enableSuspensionSpring = enableSpring
		joint.wheelJoint.suspensionSpringImpulse = 0.0
	}
}

func WheelJointIsSuspensionEnabled(jointId JointId) bool {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.enableSuspensionSpring
}

func WheelJointSetSuspensionHertz(jointId JointId, hertz float32) {
	if !IsValidFloat(hertz) {
		b3Log("invalid input: IsValidFloat(hertz) in WheelJointSetSuspensionHertz\n")
		b3Assert(false, "IsValidFloat(hertz)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointSetSuspensionHertz{joint: jointId, hertz: hertz}
		b3RecWrite_WheelJointSetSuspensionHertz(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	joint.wheelJoint.suspensionHertz = hertz
}

func WheelJointGetSuspensionHertz(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.suspensionHertz
}

func WheelJointSetSuspensionDampingRatio(jointId JointId, dampingRatio float32) {
	if !IsValidFloat(dampingRatio) {
		b3Log("invalid input: IsValidFloat(dampingRatio) in WheelJointSetSuspensionDampingRatio\n")
		b3Assert(false, "IsValidFloat(dampingRatio)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointSetSuspensionDampingRatio{joint: jointId, dampingRatio: dampingRatio}
		b3RecWrite_WheelJointSetSuspensionDampingRatio(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	joint.wheelJoint.suspensionDampingRatio = dampingRatio
}

func WheelJointGetSuspensionDampingRatio(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.suspensionDampingRatio
}

func WheelJointEnableSuspensionLimit(jointId JointId, enableLimit bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointEnableSuspensionLimit{joint: jointId, flag: enableLimit}
		b3RecWrite_WheelJointEnableSuspensionLimit(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	if joint.wheelJoint.enableSuspensionLimit != enableLimit {
		joint.wheelJoint.lowerSuspensionImpulse = 0.0
		joint.wheelJoint.upperSuspensionImpulse = 0.0
		joint.wheelJoint.enableSuspensionLimit = enableLimit
	}
}

func WheelJointIsSuspensionLimitEnabled(jointId JointId) bool {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.enableSuspensionLimit
}

func WheelJointGetLowerSuspensionLimit(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.lowerSuspensionLimit
}

func WheelJointGetUpperSuspensionLimit(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.upperSuspensionLimit
}

func WheelJointSetSuspensionLimits(jointId JointId, lower, upper float32) {
	if !IsValidFloat(lower) {
		b3Log("invalid input: IsValidFloat(lower) in WheelJointSetSuspensionLimits\n")
		b3Assert(false, "IsValidFloat(lower)")
		return
	}
	if !IsValidFloat(upper) {
		b3Log("invalid input: IsValidFloat(upper) in WheelJointSetSuspensionLimits\n")
		b3Assert(false, "IsValidFloat(upper)")
		return
	}
	if !(lower <= upper) {
		b3Log("invalid input: lower <= upper in WheelJointSetSuspensionLimits\n")
		b3Assert(false, "lower <= upper")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointSetSuspensionLimits{joint: jointId, lower: lower, upper: upper}
		b3RecWrite_WheelJointSetSuspensionLimits(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	if lower != joint.wheelJoint.lowerSuspensionLimit || upper != joint.wheelJoint.upperSuspensionLimit {
		joint.wheelJoint.lowerSuspensionLimit = lower
		joint.wheelJoint.upperSuspensionLimit = upper
		joint.wheelJoint.lowerSuspensionImpulse = 0.0
		joint.wheelJoint.upperSuspensionImpulse = 0.0
	}
}

func WheelJointEnableSpinMotor(jointId JointId, enableMotor bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointEnableSpinMotor{joint: jointId, flag: enableMotor}
		b3RecWrite_WheelJointEnableSpinMotor(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	if joint.wheelJoint.enableSpinMotor != enableMotor {
		joint.wheelJoint.spinImpulse = 0.0
		joint.wheelJoint.enableSpinMotor = enableMotor
	}
}

func WheelJointIsSpinMotorEnabled(jointId JointId) bool {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.enableSpinMotor
}

func WheelJointSetSpinMotorSpeed(jointId JointId, motorSpeed float32) {
	if !IsValidFloat(motorSpeed) {
		b3Log("invalid input: IsValidFloat(motorSpeed) in WheelJointSetSpinMotorSpeed\n")
		b3Assert(false, "IsValidFloat(motorSpeed)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointSetSpinMotorSpeed{joint: jointId, speed: motorSpeed}
		b3RecWrite_WheelJointSetSpinMotorSpeed(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	joint.wheelJoint.spinSpeed = motorSpeed
}

func WheelJointGetSpinMotorSpeed(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.spinSpeed
}

func WheelJointSetMaxSpinTorque(jointId JointId, torque float32) {
	if !IsValidFloat(torque) {
		b3Log("invalid input: IsValidFloat(torque) in WheelJointSetMaxSpinTorque\n")
		b3Assert(false, "IsValidFloat(torque)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointSetMaxSpinTorque{joint: jointId, torque: torque}
		b3RecWrite_WheelJointSetMaxSpinTorque(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	joint.wheelJoint.maxSpinTorque = torque
}

func WheelJointGetMaxSpinTorque(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.maxSpinTorque
}

func WheelJointEnableSteering(jointId JointId, flag bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointEnableSteering{joint: jointId, flag: flag}
		b3RecWrite_WheelJointEnableSteering(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	if joint.wheelJoint.enableSteering != flag {
		joint.wheelJoint.angularImpulse = Vec2{X: 0.0, Y: 0.0}
		joint.wheelJoint.steeringSpringImpulse = 0.0
		joint.wheelJoint.lowerSteeringImpulse = 0.0
		joint.wheelJoint.upperSteeringImpulse = 0.0
		joint.wheelJoint.enableSteering = flag
	}
}

func WheelJointIsSteeringEnabled(jointId JointId) bool {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.enableSteering
}

func WheelJointSetSteeringHertz(jointId JointId, hertz float32) {
	if !IsValidFloat(hertz) {
		b3Log("invalid input: IsValidFloat(hertz) in WheelJointSetSteeringHertz\n")
		b3Assert(false, "IsValidFloat(hertz)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointSetSteeringHertz{joint: jointId, hertz: hertz}
		b3RecWrite_WheelJointSetSteeringHertz(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	joint.wheelJoint.steeringHertz = hertz
}

func WheelJointGetSteeringHertz(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.steeringHertz
}

func WheelJointSetSteeringDampingRatio(jointId JointId, dampingRatio float32) {
	if !IsValidFloat(dampingRatio) {
		b3Log("invalid input: IsValidFloat(dampingRatio) in WheelJointSetSteeringDampingRatio\n")
		b3Assert(false, "IsValidFloat(dampingRatio)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointSetSteeringDampingRatio{joint: jointId, dampingRatio: dampingRatio}
		b3RecWrite_WheelJointSetSteeringDampingRatio(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	joint.wheelJoint.steeringDampingRatio = dampingRatio
}

func WheelJointGetSteeringDampingRatio(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.steeringDampingRatio
}

func WheelJointSetMaxSteeringTorque(jointId JointId, maxTorque float32) {
	if !IsValidFloat(maxTorque) {
		b3Log("invalid input: IsValidFloat(maxTorque) in WheelJointSetMaxSteeringTorque\n")
		b3Assert(false, "IsValidFloat(maxTorque)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointSetMaxSteeringTorque{joint: jointId, torque: maxTorque}
		b3RecWrite_WheelJointSetMaxSteeringTorque(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	joint.wheelJoint.maxSteeringTorque = maxTorque
}

func WheelJointGetMaxSteeringTorque(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.maxSteeringTorque
}

func WheelJointEnableSteeringLimit(jointId JointId, flag bool) {
	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointEnableSteeringLimit{joint: jointId, flag: flag}
		b3RecWrite_WheelJointEnableSteeringLimit(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	if joint.wheelJoint.enableSteeringLimit != flag {
		joint.wheelJoint.lowerSteeringImpulse = 0.0
		joint.wheelJoint.upperSteeringImpulse = 0.0
		joint.wheelJoint.enableSteeringLimit = flag
	}
}

func WheelJointIsSteeringLimitEnabled(jointId JointId) bool {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.enableSteeringLimit
}

func WheelJointGetLowerSteeringLimit(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.lowerSteeringLimit
}

func WheelJointGetUpperSteeringLimit(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.upperSteeringLimit
}

func WheelJointSetSteeringLimits(jointId JointId, lowerRadians, upperRadians float32) {
	if !IsValidFloat(lowerRadians) {
		b3Log("invalid input: IsValidFloat(lowerRadians) in WheelJointSetSteeringLimits\n")
		b3Assert(false, "IsValidFloat(lowerRadians)")
		return
	}
	if !IsValidFloat(upperRadians) {
		b3Log("invalid input: IsValidFloat(upperRadians) in WheelJointSetSteeringLimits\n")
		b3Assert(false, "IsValidFloat(upperRadians)")
		return
	}
	if !(lowerRadians <= upperRadians) {
		b3Log("invalid input: lowerRadians <= upperRadians in WheelJointSetSteeringLimits\n")
		b3Assert(false, "lowerRadians <= upperRadians")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointSetSteeringLimits{joint: jointId, lower: lowerRadians, upper: upperRadians}
		b3RecWrite_WheelJointSetSteeringLimits(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	joint.wheelJoint.lowerSteeringLimit = lowerRadians
	joint.wheelJoint.upperSteeringLimit = upperRadians
}

func WheelJointSetTargetSteeringAngle(jointId JointId, radians float32) {
	if !IsValidFloat(radians) {
		b3Log("invalid input: IsValidFloat(radians) in WheelJointSetTargetSteeringAngle\n")
		b3Assert(false, "IsValidFloat(radians)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_WheelJointSetTargetSteeringAngle{joint: jointId, radians: radians}
		b3RecWrite_WheelJointSetTargetSteeringAngle(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	joint.wheelJoint.targetSteeringAngle = radians
}

func WheelJointGetTargetSteeringAngle(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return joint.wheelJoint.targetSteeringAngle
}

func WheelJointGetSpinSpeed(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, WheelJoint)

	idA := base.bodyIdA
	idB := base.bodyIdB

	bodyA := &world.bodies.data[idA]
	bodyB := &world.bodies.data[idB]

	setB := b3GetSolverSet(world, bodyB.setIndex)
	localIndexB := bodyB.localIndex
	bodySimB := &setB.bodySims.data[localIndexB]

	quatB := MulQuat(bodySimB.transform.Q, base.localFrameB.Q)
	spinAxis := RotateVector(quatB, Vec3AxisZ)

	wA := Vec3Zero
	stateA := b3GetBodyState(world, bodyA)
	if stateA != nil {
		wA = stateA.angularVelocity
	}

	wB := Vec3Zero
	stateB := b3GetBodyState(world, bodyB)
	if stateB != nil {
		wB = stateB.angularVelocity
	}

	speed := Dot(Sub(wB, wA), spinAxis)
	return speed
}

func WheelJointGetSpinTorque(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return world.invH * joint.wheelJoint.spinImpulse
}

func WheelJointGetSteeringAngle(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, WheelJoint)

	idA := base.bodyIdA
	idB := base.bodyIdB

	bodyA := &world.bodies.data[idA]
	bodyB := &world.bodies.data[idB]

	setA := b3GetSolverSet(world, bodyA.setIndex)
	setB := b3GetSolverSet(world, bodyB.setIndex)

	localIndexA := bodyA.localIndex
	localIndexB := bodyB.localIndex

	bodySimA := &setA.bodySims.data[localIndexA]
	bodySimB := &setB.bodySims.data[localIndexB]

	quatA := MulQuat(bodySimA.transform.Q, base.localFrameA.Q)
	quatB := MulQuat(bodySimB.transform.Q, base.localFrameB.Q)

	matrixA := MakeMatrixFromQuat(quatA)
	matrixB := MakeMatrixFromQuat(quatB)

	// Twist around x-axis
	cs := Dot(matrixB.CZ, matrixA.CZ)
	ss := -Dot(matrixB.CZ, matrixA.CY)

	return Atan2(ss, cs)
}

func WheelJointGetSteeringTorque(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	joint := b3GetJointSimCheckType(jointId, WheelJoint)
	return world.invH * joint.wheelJoint.steeringSpringImpulse
}

func b3GetWheelJointForce(world *b3World, base *b3JointSim) Vec3 {
	transformA := b3GetBodyTransform(world, base.bodyIdA)
	joint := &base.wheelJoint

	// impulse in joint space
	impulse := Vec3{
		X: joint.suspensionSpringImpulse + joint.lowerSuspensionImpulse - joint.upperSuspensionImpulse,
		Y: joint.linearImpulse.X,
		Z: joint.linearImpulse.Y,
	}

	// convert impulse to force
	force := MulSV(world.invH, impulse)

	// convert to body space
	force = RotateVector(base.localFrameA.Q, force)

	// convert to world space
	force = RotateVector(transformA.Q, force)
	return force
}

func b3GetWheelJointTorque(world *b3World, base *b3JointSim) Vec3 {
	b3Assert(base.jointType == WheelJoint, "base.jointType == WheelJoint")

	joint := &base.wheelJoint

	transformA := b3GetBodyTransform(world, base.bodyIdA)
	transformB := b3GetBodyTransform(world, base.bodyIdB)
	quatA := MulQuat(transformA.Q, base.localFrameA.Q)
	quatB := MulQuat(transformB.Q, base.localFrameB.Q)
	if DotQuat(quatA, quatB) < 0.0 {
		quatB = NegateQuat(quatB)
	}

	matrixA := MakeMatrixFromQuat(quatA)
	matrixB := MakeMatrixFromQuat(quatB)
	spinAxis := matrixB.CZ

	var impulse Vec3
	if joint.enableSteering {
		cs := Dot(matrixB.CZ, matrixA.CZ)
		ss := -Dot(matrixB.CZ, matrixA.CY)
		den := float32(cs*cs) + float32(ss*ss)
		if den > 0.0 {
			den = 1.0 / den
		} else {
			den = 0.0
		}
		steeringAxis := MulSV(den, Cross(matrixB.CZ, Sub(MulSV(-cs, matrixA.CY), MulSV(ss, matrixA.CZ))))

		perpAxis := Cross(spinAxis, matrixA.CX)
		steeringImpulse := joint.steeringSpringImpulse + joint.lowerSteeringImpulse - joint.upperSteeringImpulse
		impulse = b3Blend3(joint.angularImpulse.X, perpAxis, joint.spinImpulse, spinAxis, steeringImpulse, steeringAxis)
	} else {
		relQ := InvMulQuat(quatA, quatB)
		perpAxisX := MulSV(0.5, RotateVector(quatA, Add(MulSV(relQ.S, Vec3AxisX), Cross(relQ.V, Vec3AxisX))))
		perpAxisY := MulSV(0.5, RotateVector(quatA, Add(MulSV(relQ.S, Vec3AxisY), Cross(relQ.V, Vec3AxisY))))
		impulse = b3Blend3(joint.angularImpulse.X, perpAxisX, joint.angularImpulse.Y, perpAxisY, joint.spinImpulse, spinAxis)
	}

	return MulSV(world.invH, impulse)
}

func b3PrepareWheelJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == WheelJoint, "base.jointType == WheelJoint")

	// chase body id to the solver set where the body lives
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

	joint := &base.wheelJoint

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

	// Compute the initial center delta. Incremental position updates are relative to this.
	joint.deltaCenter = SubPos(bodySimB.center, bodySimA.center)

	rA := joint.frameA.P
	rB := joint.frameB.P

	matrixA := MakeMatrixFromQuat(joint.frameA.Q)
	matrixB := MakeMatrixFromQuat(joint.frameB.Q)

	{
		suspensionAxis := matrixA.CX
		rAn := Cross(rA, suspensionAxis)
		rBn := Cross(rB, suspensionAxis)

		k := base.invMassA + base.invMassB + Dot(rAn, MulMV(base.invIA, rAn)) + Dot(rBn, MulMV(base.invIB, rBn))
		if k > 0.0 {
			joint.suspensionMass = 1.0 / k
		} else {
			joint.suspensionMass = 0.0
		}
	}

	joint.suspensionSoftness = b3MakeSoft(joint.suspensionHertz, joint.suspensionDampingRatio, context.h)
	joint.steeringSoftness = b3MakeSoft(joint.steeringHertz, joint.steeringDampingRatio, context.h)

	{
		// Rotation axis is the z-axis of body B.
		spinAxis := matrixB.CZ
		k := Dot(spinAxis, MulMV(invInertiaSum, spinAxis))
		if k > 0.0 {
			joint.spinMass = 1.0 / k
		} else {
			joint.spinMass = 0.0
		}
	}

	{
		// Twist constraint around x-axis
		cs := Dot(matrixB.CZ, matrixA.CZ)
		ss := -Dot(matrixB.CZ, matrixA.CY)
		den := float32(cs*cs) + float32(ss*ss)
		if den > 0.0 {
			den = 1.0 / den
		} else {
			den = 0.0
		}
		steeringAxis := MulSV(den, Cross(matrixB.CZ, Sub(MulSV(-cs, matrixA.CY), MulSV(ss, matrixA.CZ))))

		k := Dot(steeringAxis, MulMV(invInertiaSum, steeringAxis))
		if k > 0.0 {
			joint.steeringMass = 1.0 / k
		} else {
			joint.steeringMass = 0.0
		}
	}

	if !context.enableWarmStarting {
		joint.linearImpulse = Vec2{X: 0.0, Y: 0.0}
		joint.angularImpulse = Vec2{X: 0.0, Y: 0.0}
		joint.spinImpulse = 0.0
		joint.suspensionSpringImpulse = 0.0
		joint.lowerSuspensionImpulse = 0.0
		joint.upperSuspensionImpulse = 0.0
		joint.steeringSpringImpulse = 0.0
		joint.lowerSteeringImpulse = 0.0
		joint.upperSteeringImpulse = 0.0
	} else if base.fixedRotation {
		joint.angularImpulse = Vec2{X: 0.0, Y: 0.0}
		joint.spinImpulse = 0.0
		joint.steeringSpringImpulse = 0.0
		joint.lowerSteeringImpulse = 0.0
		joint.upperSteeringImpulse = 0.0
	}
}

func b3WarmStartWheelJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == WheelJoint, "base.jointType == WheelJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	// dummy state for static bodies
	dummyState := b3IdentityBodyState

	joint := &base.wheelJoint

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

	quatA := MulQuat(stateA.deltaRotation, joint.frameA.Q)
	quatB := MulQuat(stateB.deltaRotation, joint.frameB.Q)
	if DotQuat(quatA, quatB) < 0.0 {
		// this keeps the rotation angle in the range [-pi, pi]
		quatB = NegateQuat(quatB)
	}

	matrixA := MakeMatrixFromQuat(quatA)
	matrixB := MakeMatrixFromQuat(quatB)

	sAx := Cross(Add(d, rA), matrixA.CX)
	sBx := Cross(rB, matrixA.CX)
	sAy := Cross(Add(d, rA), matrixA.CY)
	sBy := Cross(rB, matrixA.CY)
	sAz := Cross(Add(d, rA), matrixA.CZ)
	sBz := Cross(rB, matrixA.CZ)

	suspensionImpulse := joint.suspensionSpringImpulse + joint.lowerSuspensionImpulse - joint.upperSuspensionImpulse

	linearImpulseY := joint.linearImpulse.X
	linearImpulseZ := joint.linearImpulse.Y
	angularImpulseX := joint.angularImpulse.X
	angularImpulseY := joint.angularImpulse.Y

	linearImpulse := b3Blend3(suspensionImpulse, matrixA.CX, linearImpulseY, matrixA.CY, linearImpulseZ, matrixA.CZ)
	angularImpulseA := b3Blend3(suspensionImpulse, sAx, linearImpulseY, sAy, linearImpulseZ, sAz)
	angularImpulseB := b3Blend3(suspensionImpulse, sBx, linearImpulseY, sBy, linearImpulseZ, sBz)
	var angularImpulse Vec3

	spinAxis := matrixB.CZ

	if joint.enableSteering {
		// Twist constraint around x-axis
		cs := Dot(matrixB.CZ, matrixA.CZ)
		ss := -Dot(matrixB.CZ, matrixA.CY)
		den := float32(cs*cs) + float32(ss*ss)
		if den > 0.0 {
			den = 1.0 / den
		} else {
			den = 0.0
		}
		steeringAxis := MulSV(den, Cross(matrixB.CZ, Sub(MulSV(-cs, matrixA.CY), MulSV(ss, matrixA.CZ))))

		perpAxis := Cross(spinAxis, matrixA.CX)
		steeringImpulse := joint.steeringSpringImpulse + joint.lowerSteeringImpulse - joint.upperSteeringImpulse
		angularImpulse = b3Blend3(angularImpulseX, perpAxis, joint.spinImpulse, spinAxis, steeringImpulse, steeringAxis)
	} else {
		relQ := InvMulQuat(quatA, quatB)
		perpAxisX := MulSV(0.5, RotateVector(quatA, Add(MulSV(relQ.S, Vec3AxisX), Cross(relQ.V, Vec3AxisX))))
		perpAxisY := MulSV(0.5, RotateVector(quatA, Add(MulSV(relQ.S, Vec3AxisY), Cross(relQ.V, Vec3AxisY))))
		angularImpulse = b3Blend3(angularImpulseX, perpAxisX, angularImpulseY, perpAxisY, joint.spinImpulse, spinAxis)
	}

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = MulSub(stateA.linearVelocity, mA, linearImpulse)
		stateA.angularVelocity = Sub(stateA.angularVelocity, MulMV(iA, Add(angularImpulseA, angularImpulse)))
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = MulAdd(stateB.linearVelocity, mB, linearImpulse)
		stateB.angularVelocity = Add(stateB.angularVelocity, MulMV(iB, Add(angularImpulseB, angularImpulse)))
	}
}

func b3SolveWheelJoint(base *b3JointSim, context *b3StepContext, useBias bool) {
	b3Assert(base.jointType == WheelJoint, "base.jointType == WheelJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	// dummy state for static bodies
	dummyState := b3IdentityBodyState

	joint := &base.wheelJoint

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

	// current anchors
	rA := RotateVector(stateA.deltaRotation, joint.frameA.P)
	rB := RotateVector(stateB.deltaRotation, joint.frameB.P)

	quatA := MulQuat(stateA.deltaRotation, joint.frameA.Q)
	quatB := MulQuat(stateB.deltaRotation, joint.frameB.Q)

	if DotQuat(quatA, quatB) < 0.0 {
		// this keeps the rotation angle in the range [-pi, pi]
		quatB = NegateQuat(quatB)
	}

	relQ := InvMulQuat(quatA, quatB)
	matrixA := MakeMatrixFromQuat(quatA)
	matrixB := MakeMatrixFromQuat(quatB)

	d := Add(Add(Sub(stateB.deltaPosition, stateA.deltaPosition), joint.deltaCenter), Sub(rB, rA))
	sAx := Cross(Add(d, rA), matrixA.CX)
	sBx := Cross(rB, matrixA.CX)
	sAy := Cross(Add(d, rA), matrixA.CY)
	sBy := Cross(rB, matrixA.CY)
	sAz := Cross(Add(d, rA), matrixA.CZ)
	sBz := Cross(rB, matrixA.CZ)

	translation := Dot(matrixA.CX, d)

	// Steering param ib = cz_b, ia = cz_a, ja = -cy_a
	cs := Dot(matrixB.CZ, matrixA.CZ)
	ss := -Dot(matrixB.CZ, matrixA.CY)
	den := float32(cs*cs) + float32(ss*ss)
	if den > 0.0 {
		den = 1.0 / den
	} else {
		den = 0.0
	}
	steeringAxis := MulSV(den, Cross(matrixB.CZ, Sub(MulSV(-cs, matrixA.CY), MulSV(ss, matrixA.CZ))))

	// motor constraint
	if joint.enableSpinMotor && !fixedRotation {
		spinAxis := matrixB.CZ
		cdot := Dot(Sub(wB, wA), spinAxis) - joint.spinSpeed
		impulse := float32(-joint.spinMass * cdot)
		oldImpulse := joint.spinImpulse
		maxImpulse := context.h * joint.maxSpinTorque
		joint.spinImpulse = ClampFloat(joint.spinImpulse+impulse, -maxImpulse, maxImpulse)
		impulse = joint.spinImpulse - oldImpulse

		wA = Sub(wA, MulMV(iA, MulSV(impulse, spinAxis)))
		wB = Add(wB, MulMV(iB, MulSV(impulse, spinAxis)))
	}

	// suspension
	if joint.enableSuspensionSpring {
		// This is a real spring and should be applied even during relax
		c := translation
		bias := float32(joint.suspensionSoftness.biasRate * c)
		massScale := joint.suspensionSoftness.massScale
		impulseScale := joint.suspensionSoftness.impulseScale

		cdot := Dot(matrixA.CX, Sub(vB, vA)) + Dot(sBx, wB) - Dot(sAx, wA)
		impulse := float32(-massScale*joint.suspensionMass*(cdot+bias)) - float32(impulseScale*joint.suspensionSpringImpulse)
		joint.suspensionSpringImpulse += impulse

		linearImpulse := MulSV(impulse, matrixA.CX)
		angularImpulseA := MulSV(impulse, sAx)
		angularImpulseB := MulSV(impulse, sBx)

		vA = MulSub(vA, mA, linearImpulse)
		wA = Sub(wA, MulMV(iA, angularImpulseA))
		vB = MulAdd(vB, mB, linearImpulse)
		wB = Add(wB, MulMV(iB, angularImpulseB))
	}

	// steering
	if joint.enableSteering && !fixedRotation {
		steeringAngle := Atan2(ss, cs)

		{
			// This is a real spring and should be applied even during relax
			c := UnwindAngle(steeringAngle - joint.targetSteeringAngle)
			bias := float32(joint.steeringSoftness.biasRate * c)
			massScale := joint.steeringSoftness.massScale
			impulseScale := joint.steeringSoftness.impulseScale

			cdot := Dot(steeringAxis, Sub(wB, wA))
			oldImpulse := joint.steeringSpringImpulse
			impulse := float32(-massScale*joint.steeringMass*(cdot+bias)) - float32(impulseScale*oldImpulse)
			maxImpulse := context.h * joint.maxSteeringTorque
			joint.steeringSpringImpulse = ClampFloat(oldImpulse+impulse, -maxImpulse, maxImpulse)
			impulse = joint.steeringSpringImpulse - oldImpulse

			wA = Sub(wA, MulMV(iA, MulSV(impulse, steeringAxis)))
			wB = Add(wB, MulMV(iB, MulSV(impulse, steeringAxis)))
		}

		if joint.enableSteeringLimit {
			// Lower limit
			{
				c := steeringAngle - joint.lowerSteeringLimit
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

				cdot := Dot(steeringAxis, Sub(wB, wA))
				oldImpulse := joint.lowerSteeringImpulse
				impulse := float32(-massScale*joint.steeringMass*(cdot+bias)) - float32(impulseScale*oldImpulse)
				joint.lowerSteeringImpulse = MaxFloat(oldImpulse+impulse, 0.0)
				impulse = joint.lowerSteeringImpulse - oldImpulse

				wA = Sub(wA, MulMV(iA, MulSV(impulse, steeringAxis)))
				wB = Add(wB, MulMV(iB, MulSV(impulse, steeringAxis)))
			}

			// Upper limit
			// Note: signs are flipped to keep c positive when the constraint is satisfied.
			// This also keeps the impulse positive when the limit is active.
			{
				// sign flipped
				c := joint.upperSteeringLimit - steeringAngle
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

				// sign flipped on cdot
				cdot := Dot(steeringAxis, Sub(wA, wB))
				oldImpulse := joint.upperSteeringImpulse
				impulse := float32(-massScale*joint.steeringMass*(cdot+bias)) - float32(impulseScale*oldImpulse)
				joint.upperSteeringImpulse = MaxFloat(oldImpulse+impulse, 0.0)
				impulse = joint.upperSteeringImpulse - oldImpulse

				// sign flipped on applied impulse
				wA = Add(wA, MulMV(iA, MulSV(impulse, steeringAxis)))
				wB = Sub(wB, MulMV(iB, MulSV(impulse, steeringAxis)))
			}
		}
	}

	if joint.enableSuspensionLimit {
		// Lower limit
		{
			c := translation - joint.lowerSuspensionLimit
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

			cdot := Dot(matrixA.CX, Sub(vB, vA)) + Dot(sBx, wB) - Dot(sAx, wA)
			impulse := float32(-massScale*joint.suspensionMass*(cdot+bias)) - float32(impulseScale*joint.lowerSuspensionImpulse)
			oldImpulse := joint.lowerSuspensionImpulse
			joint.lowerSuspensionImpulse = MaxFloat(oldImpulse+impulse, 0.0)
			impulse = joint.lowerSuspensionImpulse - oldImpulse

			linearImpulse := MulSV(impulse, matrixA.CX)
			angularImpulseA := MulSV(impulse, sAx)
			angularImpulseB := MulSV(impulse, sBx)

			vA = MulSub(vA, mA, linearImpulse)
			wA = Sub(wA, MulMV(iA, angularImpulseA))
			vB = MulAdd(vB, mB, linearImpulse)
			wB = Add(wB, MulMV(iB, angularImpulseB))
		}

		// Upper limit
		// Note: signs are flipped to keep c positive when the constraint is satisfied.
		// This also keeps the impulse positive when the limit is active.
		{
			// sign flipped
			c := joint.upperSuspensionLimit - translation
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

			// sign flipped on cdot
			cdot := Dot(matrixA.CX, Sub(vA, vB)) + Dot(sAx, wA) - Dot(sBx, wB)
			impulse := float32(-massScale*joint.suspensionMass*(cdot+bias)) - float32(impulseScale*joint.upperSuspensionImpulse)
			oldImpulse := joint.upperSuspensionImpulse
			joint.upperSuspensionImpulse = MaxFloat(oldImpulse+impulse, 0.0)
			impulse = joint.upperSuspensionImpulse - oldImpulse

			linearImpulse := MulSV(impulse, matrixA.CX)
			angularImpulseA := MulSV(impulse, sAx)
			angularImpulseB := MulSV(impulse, sBx)

			// sign flipped on applied impulse
			vA = MulAdd(vA, mA, linearImpulse)
			wA = Add(wA, MulMV(iA, angularImpulseA))
			vB = MulSub(vB, mB, linearImpulse)
			wB = Sub(wB, MulMV(iB, angularImpulseB))
		}
	}

	// Collinearity constraint
	if !fixedRotation {
		if joint.enableSteering {
			bias := float32(0.0)
			massScale := float32(1.0)
			impulseScale := float32(0.0)
			if useBias {
				c := Dot(matrixA.CX, matrixB.CZ)

				bias = base.constraintSoftness.biasRate * c
				massScale = base.constraintSoftness.massScale
				impulseScale = base.constraintSoftness.impulseScale
			}

			u := Cross(matrixB.CZ, matrixA.CX)
			cdot := Dot(Sub(wB, wA), u)

			invInertiaSum := AddMM(iA, iB)
			k := Dot(u, MulMV(invInertiaSum, u))
			perpMass := float32(0.0)
			if k > 0.0 {
				perpMass = 1.0 / k
			}

			deltaImpulse := float32(-massScale*perpMass*(cdot+bias)) - float32(impulseScale*joint.angularImpulse.X)
			joint.angularImpulse.X += deltaImpulse

			wA = MulSub(wA, deltaImpulse, MulMV(iA, u))
			wB = MulAdd(wB, deltaImpulse, MulMV(iB, u))
		} else {
			bias := Vec2{X: 0.0, Y: 0.0}
			massScale := float32(1.0)
			impulseScale := float32(0.0)

			if useBias {
				c := Vec2{X: relQ.V.X, Y: relQ.V.Y}
				bias = Vec2{X: base.constraintSoftness.biasRate * c.X, Y: base.constraintSoftness.biasRate * c.Y}
				massScale = base.constraintSoftness.massScale
				impulseScale = base.constraintSoftness.impulseScale
			}

			// Collinearity constraint as 2-by-2
			perpAxisX := MulSV(0.5, RotateVector(quatA, Add(MulSV(relQ.S, Vec3AxisX), Cross(relQ.V, Vec3AxisX))))
			perpAxisY := MulSV(0.5, RotateVector(quatA, Add(MulSV(relQ.S, Vec3AxisY), Cross(relQ.V, Vec3AxisY))))

			invInertiaSum := AddMM(iA, iB)
			kxx := Dot(perpAxisX, MulMV(invInertiaSum, perpAxisX))
			kyy := Dot(perpAxisY, MulMV(invInertiaSum, perpAxisY))
			kxy := Dot(perpAxisX, MulMV(invInertiaSum, perpAxisY))

			k := b3Matrix2{CX: Vec2{X: kxx, Y: kxy}, CY: Vec2{X: kxy, Y: kyy}}

			wRel := Sub(wB, wA)
			cdot := Vec2{X: Dot(wRel, perpAxisX), Y: Dot(wRel, perpAxisY)}
			oldImpulse := joint.angularImpulse
			cdotPlusBias := Vec2{X: cdot.X + bias.X, Y: cdot.Y + bias.Y}
			sol := b3Solve2(k, cdotPlusBias)
			deltaImpulse := Vec2{
				X: float32(-massScale*sol.X) - float32(impulseScale*oldImpulse.X),
				Y: float32(-massScale*sol.Y) - float32(impulseScale*oldImpulse.Y),
			}
			joint.angularImpulse = Vec2{X: oldImpulse.X + deltaImpulse.X, Y: oldImpulse.Y + deltaImpulse.Y}

			angularImpulse := Blend2(deltaImpulse.X, perpAxisX, deltaImpulse.Y, perpAxisY)
			wA = Sub(wA, MulMV(iA, angularImpulse))
			wB = Add(wB, MulMV(iB, angularImpulse))
		}
	}

	// Solve point-to-line constraint
	{
		perpY := matrixA.CY
		perpZ := matrixA.CZ

		bias := Vec2{X: 0.0, Y: 0.0}
		massScale := float32(1.0)
		impulseScale := float32(0.0)
		if useBias {
			c := Vec2{X: Dot(perpY, d), Y: Dot(perpZ, d)}
			bias = Vec2{X: base.constraintSoftness.biasRate * c.X, Y: base.constraintSoftness.biasRate * c.Y}
			massScale = base.constraintSoftness.massScale
			impulseScale = base.constraintSoftness.impulseScale
		}

		vRel := Sub(Sub(Add(vB, Cross(wB, rB)), vA), Cross(wA, Add(rA, d)))
		cdot := Vec2{X: Dot(perpY, vRel), Y: Dot(perpZ, vRel)}

		kyy := mA + mB + Dot(sAy, MulMV(iA, sAy)) + Dot(sBy, MulMV(iB, sBy))
		kyz := Dot(sAy, MulMV(iA, sAz)) + Dot(sBy, MulMV(iB, sBz))
		kzz := mA + mB + Dot(sAz, MulMV(iA, sAz)) + Dot(sBz, MulMV(iB, sBz))

		k := b3Matrix2{CX: Vec2{X: kyy, Y: kyz}, CY: Vec2{X: kyz, Y: kzz}}

		oldImpulse := joint.linearImpulse
		cdotPlusBias := Vec2{X: cdot.X + bias.X, Y: cdot.Y + bias.Y}
		sol := b3Solve2(k, cdotPlusBias)
		deltaImpulse := Vec2{
			X: float32(-massScale*sol.X) - float32(impulseScale*oldImpulse.X),
			Y: float32(-massScale*sol.Y) - float32(impulseScale*oldImpulse.Y),
		}
		joint.linearImpulse = Vec2{X: oldImpulse.X + deltaImpulse.X, Y: oldImpulse.Y + deltaImpulse.Y}

		linearImpulse := Blend2(deltaImpulse.X, perpY, deltaImpulse.Y, perpZ)

		vA = MulSub(vA, mA, linearImpulse)
		wA = Sub(wA, MulMV(iA, Blend2(deltaImpulse.X, sAy, deltaImpulse.Y, sAz)))
		vB = MulAdd(vB, mB, linearImpulse)
		wB = Add(wB, MulMV(iB, Blend2(deltaImpulse.X, sBy, deltaImpulse.Y, sBz)))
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

func b3DrawWheelJoint(draw *DebugDraw, base *b3JointSim, transformA, transformB WorldTransform, scale float32) {
	b3Assert(base.jointType == WheelJoint, "base.jointType == WheelJoint")

	joint := &base.wheelJoint

	frameA := MulWorldTransforms(transformA, base.localFrameA)
	frameB := MulWorldTransforms(transformB, base.localFrameB)

	matrixA := MakeMatrixFromQuat(frameA.Q)
	matrixB := MakeMatrixFromQuat(frameB.Q)

	draw.DrawSegmentFcn(frameA.P, frameB.P, ColorBlue, draw.Context)

	if joint.enableSuspensionLimit {
		lower := OffsetPos(frameA.P, MulSV(joint.lowerSuspensionLimit, matrixA.CX))
		upper := OffsetPos(frameA.P, MulSV(joint.upperSuspensionLimit, matrixA.CX))
		perp := matrixA.CY
		draw.DrawSegmentFcn(lower, upper, ColorGray, draw.Context)
		draw.DrawSegmentFcn(OffsetPos(lower, MulSV(-0.1*scale, perp)), OffsetPos(lower, MulSV(0.1*scale, perp)), ColorGreen, draw.Context)
		draw.DrawSegmentFcn(OffsetPos(upper, MulSV(-0.1*scale, perp)), OffsetPos(upper, MulSV(0.1*scale, perp)), ColorRed, draw.Context)
	} else {
		draw.DrawSegmentFcn(OffsetPos(frameA.P, MulSV(-1.0*scale, matrixA.CX)),
			OffsetPos(frameA.P, MulSV(1.0*scale, matrixA.CX)), ColorGray, draw.Context)
	}

	if joint.enableSteering && joint.enableSteeringLimit {
		frame := WorldTransform{
			P: frameB.P,
			Q: frameA.Q,
		}

		radius := float32(0.5) * scale
		const sliceCount = 16
		lower := joint.lowerSteeringLimit
		upper := joint.upperSteeringLimit

		cs := ComputeCosSin(lower)
		delta := ComputeCosSin((upper - lower) / float32(sliceCount))
		vertex1 := TransformWorldPoint(frame, Vec3{X: 0.0, Y: -radius * cs.Sine, Z: radius * cs.Cosine})

		for index := 0; index < sliceCount; index++ {
			cosine := float32(delta.Cosine*cs.Cosine) - float32(delta.Sine*cs.Sine)
			sine := float32(delta.Sine*cs.Cosine) + float32(delta.Cosine*cs.Sine)
			cs.Cosine = cosine
			cs.Sine = sine

			vertex2 := TransformWorldPoint(frame, Vec3{X: 0.0, Y: -radius * cs.Sine, Z: radius * cs.Cosine})

			if index == 0 {
				draw.DrawSegmentFcn(frame.P, vertex1, ColorCyan, draw.Context)
			}

			if index == sliceCount-1 {
				draw.DrawSegmentFcn(vertex2, frame.P, ColorCyan, draw.Context)
			}
			draw.DrawSegmentFcn(vertex1, vertex2, ColorCyan, draw.Context)

			vertex1 = vertex2
		}
	}

	draw.DrawSegmentFcn(OffsetPos(frameB.P, MulSV(-0.5*scale, matrixB.CZ)),
		OffsetPos(frameB.P, MulSV(0.5*scale, matrixB.CZ)), ColorMagenta, draw.Context)

	draw.DrawPointFcn(frameA.P, 5.0, ColorGray, draw.Context)
	draw.DrawPointFcn(frameB.P, 5.0, ColorDimGray, draw.Context)
}
