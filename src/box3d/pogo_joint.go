// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "fmt"

func PogoJointSetRestLength(jointId JointId, length float32) {
	if !(IsValidFloat(length) && length >= 0.0) {
		b3Log("invalid input: IsValidFloat(length) && length >= 0.0 in PogoJointSetRestLength\n")
		b3Assert(false, "IsValidFloat(length) && length >= 0.0")
		return
	}

	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	if joint.pogoJoint.restLength == length {
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PogoJointSetRestLength{joint: jointId, length: length}
		b3RecWrite_PogoJointSetRestLength(world.recording, &recArgs)
	}
	joint.pogoJoint.restLength = length
}

func PogoJointGetRestLength(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	return joint.pogoJoint.restLength
}

func PogoJointSetSpringHertz(jointId JointId, hertz float32) {
	if !(IsValidFloat(hertz) && hertz >= 0.0) {
		b3Log("invalid input: IsValidFloat(hertz) && hertz >= 0.0 in PogoJointSetSpringHertz\n")
		b3Assert(false, "IsValidFloat(hertz) && hertz >= 0.0")
		return
	}

	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	if joint.pogoJoint.hertz == hertz {
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PogoJointSetSpringHertz{joint: jointId, hertz: hertz}
		b3RecWrite_PogoJointSetSpringHertz(world.recording, &recArgs)
	}
	joint.pogoJoint.hertz = hertz
}

func PogoJointGetSpringHertz(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	return joint.pogoJoint.hertz
}

func PogoJointSetSpringDampingRatio(jointId JointId, dampingRatio float32) {
	if !(IsValidFloat(dampingRatio) && dampingRatio >= 0.0) {
		b3Log("invalid input: IsValidFloat(dampingRatio) && dampingRatio >= 0.0 in PogoJointSetSpringDampingRatio\n")
		b3Assert(false, "IsValidFloat(dampingRatio) && dampingRatio >= 0.0")
		return
	}

	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	if joint.pogoJoint.dampingRatio == dampingRatio {
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PogoJointSetSpringDampingRatio{joint: jointId, dampingRatio: dampingRatio}
		b3RecWrite_PogoJointSetSpringDampingRatio(world.recording, &recArgs)
	}
	joint.pogoJoint.dampingRatio = dampingRatio
}

func PogoJointGetSpringDampingRatio(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	return joint.pogoJoint.dampingRatio
}

func PogoJointSetMaxTensionForce(jointId JointId, force float32) {
	if !(IsValidFloat(force) && force >= 0.0) {
		b3Log("invalid input: IsValidFloat(force) && force >= 0.0 in PogoJointSetMaxTensionForce\n")
		b3Assert(false, "IsValidFloat(force) && force >= 0.0")
		return
	}

	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	if joint.pogoJoint.maxTensionForce == force {
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PogoJointSetMaxTensionForce{joint: jointId, force: force}
		b3RecWrite_PogoJointSetMaxTensionForce(world.recording, &recArgs)
	}
	joint.pogoJoint.maxTensionForce = force
}

func PogoJointGetMaxTensionForce(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	return joint.pogoJoint.maxTensionForce
}

func PogoJointSetMaxCompressionForce(jointId JointId, force float32) {
	if !(IsValidFloat(force) && force >= 0.0) {
		b3Log("invalid input: IsValidFloat(force) && force >= 0.0 in PogoJointSetMaxCompressionForce\n")
		b3Assert(false, "IsValidFloat(force) && force >= 0.0")
		return
	}

	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	if joint.pogoJoint.maxCompressionForce == force {
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PogoJointSetMaxCompressionForce{joint: jointId, force: force}
		b3RecWrite_PogoJointSetMaxCompressionForce(world.recording, &recArgs)
	}
	joint.pogoJoint.maxCompressionForce = force
}

func PogoJointGetMaxCompressionForce(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	return joint.pogoJoint.maxCompressionForce
}

func PogoJointSetNormal(jointId JointId, normal Vec3) {
	if !(IsValidVec3(normal) && IsNormalized(normal)) {
		b3Log("invalid input: IsValidVec3(normal) && IsNormalized(normal) in PogoJointSetNormal\n")
		b3Assert(false, "IsValidVec3(normal) && IsNormalized(normal)")
		return
	}

	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	current := joint.pogoJoint.normal
	if current.X == normal.X && current.Y == normal.Y && current.Z == normal.Z {
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_PogoJointSetNormal{joint: jointId, normal: normal}
		b3RecWrite_PogoJointSetNormal(world.recording, &recArgs)
	}
	joint.pogoJoint.normal = normal
}

func PogoJointGetNormal(jointId JointId) Vec3 {
	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	return joint.pogoJoint.normal
}

func PogoJointGetCurrentLength(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, PogoJoint)

	worldTransformA := b3GetBodyTransform(world, base.bodyIdA)
	transformA := ToRelativeTransform(worldTransformA, worldTransformA.P)
	transformB := ToRelativeTransform(b3GetBodyTransform(world, base.bodyIdB), worldTransformA.P)

	axis := RotateVector(MulQuat(transformB.Q, base.localFrameB.Q), Vec3AxisY)
	pA := TransformPoint(transformA, base.localFrameA.P)
	pB := TransformPoint(transformB, base.localFrameB.P)
	return Dot(Sub(pB, pA), axis)
}

func PogoJointGetImpulse(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	return joint.pogoJoint.impulse
}

func PogoJointGetCurrentSpeed(jointId JointId) float32 {
	joint := b3GetJointSimCheckType(jointId, PogoJoint)
	return joint.pogoJoint.velocity
}

func b3GetPogoJointForce(world *b3World, base *b3JointSim) Vec3 {
	return MulSV(world.invH*base.pogoJoint.impulse, base.pogoJoint.normal)
}

func b3PreparePogoJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == PogoJoint, "base.jointType == PogoJoint")

	world := context.world

	idA := base.bodyIdA
	idB := base.bodyIdB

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
	iA := bodySimA.invInertiaWorld
	iB := bodySimB.invInertiaWorld

	base.invMassA = mA
	base.invMassB = mB
	base.invIA = iA
	base.invIB = iB

	joint := &base.pogoJoint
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

	rnA := Cross(joint.frameA.P, joint.normal)
	rnB := Cross(joint.frameB.P, joint.normal)
	k := mA + mB + Dot(rnA, MulMV(iA, rnA)) + Dot(rnB, MulMV(iB, rnB))
	if k > 0.0 {
		joint.linearMass = 1.0 / k
	} else {
		joint.linearMass = 0.0
	}

	if !context.enableWarmStarting {
		joint.velocity = 0.0
		joint.impulse = 0.0
	}
}

func b3WarmStartPogoJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == PogoJoint, "base.jointType == PogoJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	joint := &base.pogoJoint

	if joint.hertz == 0.0 {
		joint.impulse = 0.0
		return
	}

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

	linearImpulse := MulSV(joint.impulse, joint.normal)

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = MulSub(stateA.linearVelocity, mA, linearImpulse)
		stateA.angularVelocity = Sub(stateA.angularVelocity, MulMV(iA, Cross(rA, linearImpulse)))
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = MulAdd(stateB.linearVelocity, mB, linearImpulse)
		stateB.angularVelocity = Add(stateB.angularVelocity, MulMV(iB, Cross(rB, linearImpulse)))
	}
}

func b3SolvePogoJoint(base *b3JointSim, context *b3StepContext, useBias bool) {
	b3Assert(base.jointType == PogoJoint, "base.jointType == PogoJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	dummyState := b3IdentityBodyState

	joint := &base.pogoJoint
	if joint.hertz == 0.0 {
		joint.impulse = 0.0
		joint.velocity = 0.0
		return
	}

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

	bias := float32(0.0)
	if useBias {
		dcA := stateA.deltaPosition
		dcB := stateB.deltaPosition
		d := Add(Add(Sub(dcB, dcA), Sub(rB, rA)), joint.deltaCenter)

		pogoAxis := RotateVector(joint.frameB.Q, Vec3AxisY)
		c := Dot(pogoAxis, d) - joint.restLength

		joint.velocity = SpringDamper(joint.hertz, joint.dampingRatio, c, joint.velocity, context.h)
		bias = -joint.velocity
	}

	vr := Sub(Add(vB, Cross(wB, rB)), Add(vA, Cross(wA, rA)))
	cdot := Dot(joint.normal, vr)

	maxTensionImpulse := context.h * joint.maxTensionForce
	maxCompressionImpulse := context.h * joint.maxCompressionForce
	oldImpulse := joint.impulse
	impulse := float32(-joint.linearMass * (cdot + bias))
	joint.impulse = ClampFloat(joint.impulse+impulse, -maxTensionImpulse, maxCompressionImpulse)
	impulse = joint.impulse - oldImpulse

	P := MulSV(impulse, joint.normal)
	vA = MulSub(vA, mA, P)
	wA = Sub(wA, MulMV(iA, Cross(rA, P)))
	vB = MulAdd(vB, mB, P)
	wB = Add(wB, MulMV(iB, Cross(rB, P)))

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = vA
		stateA.angularVelocity = wA
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = vB
		stateB.angularVelocity = wB
	}
}

func b3DrawPogoJoint(draw *DebugDraw, world *b3World, base *b3JointSim, transformA, transformB WorldTransform, scale float32) {
	b3Assert(base.jointType == PogoJoint, "base.jointType == PogoJoint")

	joint := &base.pogoJoint

	pA := TransformWorldPoint(transformA, base.localFrameA.P)
	pB := TransformWorldPoint(transformB, base.localFrameB.P)
	axis := RotateVector(MulQuat(transformB.Q, base.localFrameB.Q), Vec3AxisY)
	perp1 := Perp(axis)
	perp2 := Cross(axis, perp1)

	length := Dot(SubPos(pB, pA), axis)
	foot := OffsetPos(pB, MulSV(-length, axis))

	force := world.invH * joint.impulse

	saturation := float32(0.99)

	var color HexColor
	if joint.hertz == 0.0 {
		color = ColorGray
	} else if force > 0.0 && force >= saturation*joint.maxCompressionForce {
		color = ColorRed
	} else if force < 0.0 && -force >= saturation*joint.maxTensionForce {
		color = ColorRed
	} else if force > 0.0 {
		color = ColorLimeGreen
	} else if force < 0.0 {
		color = ColorDeepSkyBlue
	} else {
		color = ColorLightGray
	}

	segmentCount := 12
	width := 0.1 * scale
	p1 := pB
	for i := 1; i <= segmentCount; i++ {
		var side float32
		if i == segmentCount {
			side = 0.0
		} else if (i & 1) != 0 {
			side = width
		} else {
			side = -width
		}
		t := float32(i) / float32(segmentCount)
		p2 := OffsetPos(pB, MulAdd(MulSV(-t*length, axis), side, perp2))
		draw.DrawSegmentFcn(p1, p2, color, draw.Context)
		p1 = p2
	}

	rest := OffsetPos(pB, MulSV(-joint.restLength, axis))
	tick := 1.5 * width
	draw.DrawSegmentFcn(OffsetPos(rest, MulSV(-tick, perp1)), OffsetPos(rest, MulSV(tick, perp1)), ColorWhite, draw.Context)
	draw.DrawSegmentFcn(OffsetPos(rest, MulSV(-tick, perp2)), OffsetPos(rest, MulSV(tick, perp2)), ColorWhite, draw.Context)

	if Length(SubPos(pA, foot)) > LinearSlop() {
		draw.DrawSegmentFcn(foot, pA, ColorDimGray, draw.Context)
	}

	draw.DrawPointFcn(pA, 6.0, color, draw.Context)
	draw.DrawSegmentFcn(pA, OffsetPos(pA, MulSV(0.5*scale, joint.normal)), ColorOrange, draw.Context)

	if draw.DrawJointExtras {
		buffer := fmt.Sprintf("length = %.3f, rest = %.3f, f = %.1f, v = %.3f", length, joint.restLength, force, joint.velocity)
		draw.DrawStringFcn(pB, buffer, color, draw.Context)
	}
}
