// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

func MoverJointSetLinearVelocity(jointId JointId, velocity Vec3) {
	if !IsValidVec3(velocity) {
		b3Log("invalid input: IsValidVec3(velocity) in MoverJointSetLinearVelocity\n")
		b3Assert(false, "IsValidVec3(velocity)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MoverJointSetLinearVelocity{joint: jointId, velocity: velocity}
		b3RecWrite_MoverJointSetLinearVelocity(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, MoverJoint)
	joint.moverJoint.linearVelocity = velocity
}

func MoverJointGetLinearVelocity(jointId JointId) Vec3 {
	joint := b3GetJointSimCheckType(jointId, MoverJoint)
	return joint.moverJoint.linearVelocity
}

func MoverJointSetMaxVelocityForce(jointId JointId, maxForce float32) {
	if !(IsValidFloat(maxForce) && maxForce >= 0.0) {
		b3Log("invalid input: IsValidFloat(maxForce) && maxForce >= 0.0 in MoverJointSetMaxVelocityForce\n")
		b3Assert(false, "IsValidFloat(maxForce) && maxForce >= 0.0")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_MoverJointSetMaxVelocityForce{joint: jointId, maxForce: maxForce}
		b3RecWrite_MoverJointSetMaxVelocityForce(world.recording, &recArgs)
	}
	joint := b3GetJointSimCheckType(jointId, MoverJoint)
	joint.moverJoint.maxForce = maxForce
}

func MoverJointGetMaxVelocityForce(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, MoverJoint)
	return joint.moverJoint.maxForce
}

func b3GetMoverJointForce(world *b3World, base *b3JointSim) Vec3 {
	joint := &base.moverJoint
	P := Blend2(joint.impulse.X, joint.axisX, joint.impulse.Y, joint.axisZ)
	return MulSV(world.invH, P)
}

func b3PrepareMoverJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == MoverJoint, "base.jointType == MoverJoint")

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
	mB := bodySimB.invMass

	base.invMassA = mA
	base.invMassB = mB
	base.invIA = Mat3Zero
	base.invIB = Mat3Zero

	joint := &base.moverJoint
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

	quatB := MulQuat(bodySimB.transform.Q, base.localFrameB.Q)
	matrixB := MakeMatrixFromQuat(quatB)
	joint.axisX = matrixB.CX
	joint.axisZ = matrixB.CZ

	k := mA + mB
	if k > 0.0 {
		joint.linearMass = 1.0 / k
	} else {
		joint.linearMass = 0.0
	}

	if !context.enableWarmStarting {
		joint.impulse = Vec2{}
	}
}

func b3WarmStartMoverJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == MoverJoint, "base.jointType == MoverJoint")

	mA := base.invMassA
	mB := base.invMassB

	joint := &base.moverJoint

	dummyState := b3IdentityBodyState

	stateA := &dummyState
	if joint.indexA != NullIndex {
		stateA = &context.states[joint.indexA]
	}
	stateB := &dummyState
	if joint.indexB != NullIndex {
		stateB = &context.states[joint.indexB]
	}

	P := Blend2(joint.impulse.X, joint.axisX, joint.impulse.Y, joint.axisZ)
	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = MulSub(stateA.linearVelocity, mA, P)
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = MulAdd(stateB.linearVelocity, mB, P)
	}
}

func b3SolveMoverJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == MoverJoint, "base.jointType == MoverJoint")

	mA := base.invMassA
	mB := base.invMassB

	dummyState := b3IdentityBodyState

	joint := &base.moverJoint
	stateA := &dummyState
	if joint.indexA != NullIndex {
		stateA = &context.states[joint.indexA]
	}
	stateB := &dummyState
	if joint.indexB != NullIndex {
		stateB = &context.states[joint.indexB]
	}

	vA := stateA.linearVelocity
	vB := stateB.linearVelocity

	maxForce := joint.maxForce
	vr := Sub(Sub(vB, vA), joint.linearVelocity)
	cdot := Vec2{X: Dot(vr, joint.axisX), Y: Dot(vr, joint.axisZ)}
	deltaImpulse := b3MulSV2(-joint.linearMass, cdot)
	newImpulse := Vec2{
		X: joint.impulse.X + deltaImpulse.X,
		Y: joint.impulse.Y + deltaImpulse.Y,
	}

	maxImpulse := context.h * maxForce

	lengthSquared := b3Dot2(newImpulse, newImpulse)
	if lengthSquared > maxImpulse*maxImpulse {
		scale := maxImpulse / b3Sqrtf(lengthSquared)
		newImpulse.X *= scale
		newImpulse.Y *= scale
	}

	deltaImpulse = b3Sub2(newImpulse, joint.impulse)
	joint.impulse = newImpulse

	P := Blend2(deltaImpulse.X, joint.axisX, deltaImpulse.Y, joint.axisZ)
	vA = MulSub(vA, mA, P)
	vB = MulAdd(vB, mB, P)

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = vA
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = vB
	}
}

func b3LerpColor(a, b HexColor, t float32) HexColor {
	var result uint32
	for shift := uint(0); shift < 24; shift += 8 {
		ca := float32((uint32(a) >> shift) & 0xFF)
		cb := float32((uint32(b) >> shift) & 0xFF)
		c := uint32(LerpFloat(ca, cb, t) + 0.5)
		result |= c << shift
	}
	return HexColor(result)
}

func b3DrawArrow(draw *DebugDraw, a, b Pos, planeNormal Vec3, size float32, color HexColor) {
	draw.DrawSegmentFcn(a, b, color, draw.Context)

	shaft := SubPos(b, a)
	shaftLen := Length(shaft)
	if shaftLen < 1e-6 {
		return
	}

	dir := Vec3{X: shaft.X / shaftLen, Y: shaft.Y / shaftLen, Z: shaft.Z / shaftLen}
	headLen := size

	perp := Normalize(Cross(planeNormal, dir))
	backFromTip := MulSV(-headLen, dir)
	sideStep := MulSV(headLen*0.5, perp)
	tip1 := OffsetPos(b, Add(backFromTip, sideStep))
	tip2 := OffsetPos(b, Sub(backFromTip, sideStep))
	draw.DrawSegmentFcn(b, tip1, color, draw.Context)
	draw.DrawSegmentFcn(b, tip2, color, draw.Context)
}

func b3DrawMoverJoint(draw *DebugDraw, world *b3World, base *b3JointSim, transformA, transformB WorldTransform) {
	b3Assert(base.jointType == MoverJoint, "base.jointType == MoverJoint")
	_ = transformA

	joint := &base.moverJoint

	frameB := MulWorldTransforms(transformB, base.localFrameB)
	matrixB := MakeMatrixFromQuat(frameB.Q)
	axisX := matrixB.CX
	axisZ := matrixB.CZ

	bodyA := &world.bodies.data[base.bodyIdA]
	bodyB := &world.bodies.data[base.bodyIdB]
	stateA := b3GetBodyState(world, bodyA)
	stateB := b3GetBodyState(world, bodyB)
	vA := Vec3Zero
	if stateA != nil {
		vA = stateA.linearVelocity
	}
	vB := Vec3Zero
	if stateB != nil {
		vB = stateB.linearVelocity
	}

	velocityError := Sub(Sub(vB, vA), joint.linearVelocity)
	planarVelocityError := Vec2{X: Dot(velocityError, axisX), Y: Dot(velocityError, axisZ)}
	targetVelocity := Vec2{X: Dot(joint.linearVelocity, axisX), Y: Dot(joint.linearVelocity, axisZ)}

	color := ColorWhite
	targetSpeed := b3Length2(targetVelocity)
	if targetSpeed > 0.0 {
		t := ClampFloat(b3Length2(planarVelocityError)/targetSpeed, 0.0, 1.0)
		color = b3LerpColor(ColorWhite, ColorBlue, t)
	}

	radius := draw.JointScale
	rx := MulSV(radius, axisX)
	rz := MulSV(radius, axisZ)
	const segmentCount = 32
	cs := ComputeCosSin(2.0 * PI / segmentCount)
	x1, y1 := float32(1.0), float32(0.0)
	p1 := OffsetPos(frameB.P, rx)
	for i := 0; i < segmentCount; i++ {
		x2 := float32(cs.Cosine*x1) - float32(cs.Sine*y1)
		y2 := float32(cs.Sine*x1) + float32(cs.Cosine*y1)
		p2 := OffsetPos(frameB.P, Blend2(x2, rx, y2, rz))
		draw.DrawSegmentFcn(p1, p2, color, draw.Context)
		x1 = x2
		y1 = y2
		p1 = p2
	}

	if joint.maxForce > 0.0 {
		force := Blend2(joint.impulse.X, rx, joint.impulse.Y, rz)
		dir := Normalize(force)
		origin := OffsetPos(frameB.P, MulSV(-radius, dir))
		scale := world.invH / joint.maxForce
		tip := OffsetPos(origin, MulSV(scale, force))
		b3DrawArrow(draw, origin, tip, matrixB.CY, 0.1*draw.JointScale, ColorWhite)
	}
}
