// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "fmt"

// Used to clamp the dot product between the suspension axis and the contact normal. Limits the effect of the normal
// on the suspension compression.
const b3TireMinCosine float32 = 0.25

func TireJointSetContact(jointId JointId, localPointA, normal Vec3) {
	if !IsValidVec3(localPointA) {
		b3Log("invalid input: IsValidVec3(localPointA) in TireJointSetContact\n")
		b3Assert(false, "IsValidVec3(localPointA)")
		return
	}
	if !(IsValidVec3(normal) && IsNormalized(normal)) {
		b3Log("invalid input: IsValidVec3(normal) && IsNormalized(normal) in TireJointSetContact\n")
		b3Assert(false, "IsValidVec3(normal) && IsNormalized(normal)")
		return
	}

	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, TireJoint)
	joint := &base.tireJoint

	rotationA := b3GetBodyTransform(world, base.bodyIdA).Q
	localNormal := InvRotateVector(rotationA, normal)

	p := base.localFrameA.P
	n := joint.localNormal
	if p.X == localPointA.X && p.Y == localPointA.Y && p.Z == localPointA.Z &&
		n.X == localNormal.X && n.Y == localNormal.Y && n.Z == localNormal.Z {
		return
	}

	if world.recording != nil {
		recArgs := b3RecArgs_TireJointSetContact{joint: jointId, localPoint: localPointA, normal: normal}
		b3RecWrite_TireJointSetContact(world.recording, &recArgs)
	}
	base.localFrameA.P = localPointA
	joint.localNormal = localNormal
}

func TireJointGetNormal(jointId JointId) Vec3 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, TireJoint)
	rotationA := b3GetBodyTransform(world, base.bodyIdA).Q
	return RotateVector(rotationA, base.tireJoint.localNormal)
}

func TireJointSetBrakeForce(jointId JointId, force float32) {
	if !(IsValidFloat(force) && force >= 0.0) {
		b3Log("invalid input: IsValidFloat(force) && force >= 0.0 in TireJointSetBrakeForce\n")
		b3Assert(false, "IsValidFloat(force) && force >= 0.0")
		return
	}

	base := b3GetJointSimCheckType(jointId, TireJoint)
	if base.tireJoint.brakeForce == force {
		return
	}

	world := b3GetWorld(int(jointId.World0))
	if world.recording != nil {
		recArgs := b3RecArgs_TireJointSetBrakeForce{joint: jointId, force: force}
		b3RecWrite_TireJointSetBrakeForce(world.recording, &recArgs)
	}
	base.tireJoint.brakeForce = force
}

func TireJointGetBrakeForce(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, TireJoint)
	return base.tireJoint.brakeForce
}

// Distance of contact point to the axle accounting for lean. Equal to the wheel radius
// when lean is zero.
func b3GetTireContactRadius(joint *b3TireJoint, normal, axle Vec3) float32 {
	lean := Dot(normal, axle)
	upright := b3Sqrtf(MaxFloat(0.0, 1.0-float32(lean*lean)))
	return float32((joint.radius-joint.halfWidth)*upright) + joint.halfWidth
}

func b3ComputeTireSuspensionLength(base *b3JointSim, transformA, transformB WorldTransform) float32 {
	joint := &base.tireJoint
	pA := TransformWorldPoint(transformA, base.localFrameA.P)
	mount := TransformWorldPoint(transformB, base.localFrameB.P)
	normal := RotateVector(transformA.Q, joint.localNormal)
	frameQB := MulQuat(transformB.Q, base.localFrameB.Q)
	axis := RotateVector(frameQB, Vec3AxisX)
	axle := RotateVector(frameQB, Vec3AxisZ)
	cosine := MaxFloat(Dot(axis, normal), b3TireMinCosine)
	clearance := Dot(SubPos(mount, pA), normal) - b3GetTireContactRadius(joint, normal, axle)
	return clearance / cosine
}

func TireJointGetSuspensionLength(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, TireJoint)
	transformA := b3GetBodyTransform(world, base.bodyIdA)
	transformB := b3GetBodyTransform(world, base.bodyIdB)
	return b3ComputeTireSuspensionLength(base, transformA, transformB)
}

func TireJointGetNormalForce(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, TireJoint)
	return world.invH * (base.tireJoint.suspensionImpulse + base.tireJoint.stopImpulse)
}

func TireJointGetLateralForce(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, TireJoint)
	return world.invH * base.tireJoint.lateralImpulse
}

func TireJointGetRollingForce(jointId JointId) float32 {
	world := b3GetWorld(int(jointId.World0))
	base := b3GetJointSimCheckType(jointId, TireJoint)
	return world.invH * base.tireJoint.rollingImpulse
}

func TireJointIsSaturated(jointId JointId) bool {
	base := b3GetJointSimCheckType(jointId, TireJoint)
	return base.tireJoint.saturated
}

func TireJointGetSuspensionImpulse(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, TireJoint)
	return base.tireJoint.suspensionImpulse
}

func TireJointGetStopImpulse(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, TireJoint)
	return base.tireJoint.stopImpulse
}

func TireJointGetLateralImpulse(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, TireJoint)
	return base.tireJoint.lateralImpulse
}

func TireJointGetRollingImpulse(jointId JointId) float32 {
	base := b3GetJointSimCheckType(jointId, TireJoint)
	return base.tireJoint.rollingImpulse
}

func b3GetTireJointForce(world *b3World, base *b3JointSim) Vec3 {
	joint := &base.tireJoint
	impulse := MulSV(joint.suspensionImpulse+joint.stopImpulse, joint.normal)
	impulse = MulAdd(impulse, joint.lateralImpulse, joint.lateralAxis)
	impulse = MulAdd(impulse, joint.rollingImpulse, joint.rollingAxis)
	return MulSV(world.invH, impulse)
}

func b3ComputeTireAxialMass(mA, mB float32, iA, iB Matrix3, rA, rB, axis Vec3) float32 {
	rnA := Cross(rA, axis)
	rnB := Cross(rB, axis)
	k := mA + mB + Dot(rnA, MulMV(iA, rnA)) + Dot(rnB, MulMV(iB, rnB))
	if k > 0.0 {
		return 1.0 / k
	}
	return 0.0
}

func b3PrepareTireJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == TireJoint, "base.jointType == TireJoint")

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

	mA := bodySimA.invMass
	mB := bodySimB.invMass
	iA := bodySimA.invInertiaWorld
	iB := bodySimB.invInertiaWorld

	base.invMassA = mA
	base.invMassB = mB
	base.invIA = iA
	base.invIB = iB

	joint := &base.tireJoint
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

	qA := bodySimA.transform.Q
	qB := bodySimB.transform.Q
	frameQB := MulQuat(qB, base.localFrameB.Q)

	joint.originA = RotateVector(qA, Sub(base.localFrameA.P, bodySimA.localCenter))
	joint.mountB = RotateVector(qB, Sub(base.localFrameB.P, bodySimB.localCenter))
	joint.axis = RotateVector(frameQB, Vec3AxisX)
	joint.deltaCenter = SubPos(bodySimB.center, bodySimA.center)

	normal := RotateVector(qA, joint.localNormal)
	joint.normal = normal
	joint.cosine = MaxFloat(Dot(joint.axis, normal), b3TireMinCosine)

	axle := RotateVector(frameQB, Vec3AxisZ)
	joint.contactRadius = b3GetTireContactRadius(joint, normal, axle)

	separation := Sub(Add(joint.deltaCenter, joint.mountB), joint.originA)
	clearance := Dot(separation, normal) - joint.contactRadius
	length := ClampFloat(clearance/joint.cosine, 0.0, joint.maxLength)

	wheelContact := Sub(MulSub(joint.mountB, length, joint.axis), MulSV(joint.contactRadius, normal))
	joint.anchorB = wheelContact

	contactFromA := Add(joint.deltaCenter, wheelContact)
	height := Dot(Sub(contactFromA, joint.originA), normal)
	joint.anchorA = MulSub(contactFromA, height, normal)
	joint.frictionAnchorB = MulAdd(wheelContact, joint.forceHeight, normal)

	lateral := MulSub(axle, Dot(axle, normal), normal)
	var lateralLength float32
	lateral = GetLengthAndNormalize(&lateralLength, lateral)
	if lateralLength < 0.1 {
		lateral = Perp(normal)
	}
	joint.lateralAxis = lateral
	joint.rollingAxis = Cross(normal, lateral)

	joint.normalMass = b3ComputeTireAxialMass(mA, mB, iA, iB, joint.anchorA, joint.anchorB, normal)
	joint.lateralMass = b3ComputeTireAxialMass(mA, mB, iA, iB, joint.anchorA, joint.frictionAnchorB, lateral)
	joint.rollingMass = b3ComputeTireAxialMass(mA, mB, iA, iB, joint.anchorA, joint.frictionAnchorB, joint.rollingAxis)

	// Softness for extension, compression, and bottom out.
	joint.springSoftness = b3MakeSoft(joint.hertz, joint.dampingRatio, context.h)
	joint.bumpSoftness = b3MakeSoft(joint.hertz, joint.bumpDampingRatio, context.h)
	joint.stopSoftness = b3MakeSoft(joint.stopHertz, joint.stopDampingRatio, context.h)

	if !context.enableWarmStarting {
		joint.suspensionImpulse = 0.0
		joint.stopImpulse = 0.0
		joint.lateralImpulse = 0.0
		joint.rollingImpulse = 0.0
	}
}

func b3WarmStartTireJoint(base *b3JointSim, context *b3StepContext) {
	b3Assert(base.jointType == TireJoint, "base.jointType == TireJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	joint := &base.tireJoint

	dummyState := b3IdentityBodyState
	stateA := &dummyState
	if joint.indexA != NullIndex {
		stateA = &context.states[joint.indexA]
	}
	stateB := &dummyState
	if joint.indexB != NullIndex {
		stateB = &context.states[joint.indexB]
	}

	normalImpulse := MulSV(joint.suspensionImpulse+joint.stopImpulse, joint.normal)
	frictionImpulse := MulSV(joint.lateralImpulse, joint.lateralAxis)
	frictionImpulse = MulAdd(frictionImpulse, joint.rollingImpulse, joint.rollingAxis)
	linearImpulse := Add(normalImpulse, frictionImpulse)

	angularImpulseA := Cross(joint.anchorA, linearImpulse)
	angularImpulseB := Add(Cross(joint.anchorB, normalImpulse), Cross(joint.frictionAnchorB, frictionImpulse))

	if (stateA.flags & b3DynamicFlag) != 0 {
		stateA.linearVelocity = MulSub(stateA.linearVelocity, mA, linearImpulse)
		stateA.angularVelocity = Sub(stateA.angularVelocity, MulMV(iA, angularImpulseA))
	}

	if (stateB.flags & b3DynamicFlag) != 0 {
		stateB.linearVelocity = MulAdd(stateB.linearVelocity, mB, linearImpulse)
		stateB.angularVelocity = Add(stateB.angularVelocity, MulMV(iB, angularImpulseB))
	}
}

func b3SolveTireJoint(base *b3JointSim, context *b3StepContext, useBias bool) {
	b3Assert(base.jointType == TireJoint, "base.jointType == TireJoint")

	mA := base.invMassA
	mB := base.invMassB
	iA := base.invIA
	iB := base.invIB

	joint := &base.tireJoint

	dummyState := b3IdentityBodyState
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

	normal := joint.normal
	anchorA := joint.anchorA
	anchorB := joint.anchorB

	originA := RotateVector(stateA.deltaRotation, joint.originA)
	mountB := RotateVector(stateB.deltaRotation, joint.mountB)
	dp := Sub(stateB.deltaPosition, stateA.deltaPosition)
	separation := Add(Add(dp, joint.deltaCenter), Sub(mountB, originA))
	clearance := Dot(separation, normal) - joint.contactRadius
	length := clearance / joint.cosine

	// Suspension
	{
		oldImpulse := joint.suspensionImpulse
		newImpulse := float32(0.0)

		if joint.hertz > 0.0 && length <= joint.maxLength {
			c := clearance - float32(joint.restLength*joint.cosine)
			vn := Dot(Sub(Add(vB, Cross(wB, anchorB)), Add(vA, Cross(wA, anchorA))), normal)

			// Used different softness for compression and extension. Lower damping on compression to smooth the ride.
			softness := joint.springSoftness
			if vn < 0.0 {
				softness = joint.bumpSoftness
			}
			impulse := float32(-softness.massScale*joint.normalMass*(vn+float32(softness.biasRate*c))) - float32(softness.impulseScale*oldImpulse)
			maxImpulse := context.h * joint.maxSuspensionForce
			newImpulse = ClampFloat(oldImpulse+impulse, 0.0, maxImpulse)
		}

		joint.suspensionImpulse = newImpulse
		impulse := newImpulse - oldImpulse

		P := MulSV(impulse, normal)
		vA = MulSub(vA, mA, P)
		wA = Sub(wA, MulMV(iA, Cross(anchorA, P)))
		vB = MulAdd(vB, mB, P)
		wB = Add(wB, MulMV(iB, Cross(anchorB, P)))
	}

	// Bottom out
	{
		bias := float32(0.0)
		massScale := float32(1.0)
		impulseScale := float32(0.0)

		active := true
		if joint.stopHertz > 0.0 {
			// Bottom out?
			active = clearance <= 0.0
			bias = joint.stopSoftness.massScale * joint.stopSoftness.biasRate * clearance
			massScale = joint.stopSoftness.massScale
			impulseScale = joint.stopSoftness.impulseScale
		} else if clearance > 0.0 {
			// Speculative
			bias = clearance * context.invH
		} else if useBias {
			softness := context.contactSoftness
			if joint.indexA == NullIndex {
				softness = context.staticSoftness
			}
			bias = MaxFloat(softness.massScale*softness.biasRate*clearance, -context.world.contactSpeed)
			massScale = softness.massScale
			impulseScale = softness.impulseScale
		}

		vn := Dot(Sub(Add(vB, Cross(wB, anchorB)), Add(vA, Cross(wA, anchorA))), normal)
		impulse := float32(-joint.normalMass*(float32(massScale*vn)+bias)) - float32(impulseScale*joint.stopImpulse)
		newImpulse := float32(0.0)
		if active {
			newImpulse = MaxFloat(joint.stopImpulse+impulse, 0.0)
		}
		impulse = newImpulse - joint.stopImpulse
		joint.stopImpulse = newImpulse

		P := MulSV(impulse, normal)
		vA = MulSub(vA, mA, P)
		wA = Sub(wA, MulMV(iA, Cross(anchorA, P)))
		vB = MulAdd(vB, mB, P)
		wB = Add(wB, MulMV(iB, Cross(anchorB, P)))
	}

	// Friction. Technically shouldn't eval during bias, but testing shows it works better with it and performance
	// doesn't matter much for this joint.
	{
		frictionAnchorB := joint.frictionAnchorB
		lateral := joint.lateralAxis
		rolling := joint.rollingAxis

		normalImpulse := joint.suspensionImpulse + joint.stopImpulse

		dv := Sub(Add(vB, Cross(wB, frictionAnchorB)), Add(vA, Cross(wA, anchorA)))
		lateralImpulse := joint.lateralImpulse - float32(joint.lateralMass*Dot(dv, lateral))
		rollingImpulse := joint.rollingImpulse - float32(joint.rollingMass*Dot(dv, rolling))

		// Braking.
		maxBrakeImpulse := float32(context.h*joint.brakeForce) + float32(joint.rollingResistance*normalImpulse)
		rollingImpulse = ClampFloat(rollingImpulse, -maxBrakeImpulse, maxBrakeImpulse)

		// Lateral and longitudinal friction. Restricted to an ellipse.
		maxLateral := joint.lateralFriction * normalImpulse
		maxRolling := joint.rollingFriction * normalImpulse
		saturated := false
		if maxLateral > 0.0 && maxRolling > 0.0 {
			x := lateralImpulse / maxLateral
			y := rollingImpulse / maxRolling
			s2 := float32(x*x) + float32(y*y)
			if s2 > 1.0 {
				s := float32(1.0) / b3Sqrtf(s2)
				lateralImpulse *= s
				rollingImpulse *= s
				saturated = true
			}
		} else {
			lateralImpulse = ClampFloat(lateralImpulse, -maxLateral, maxLateral)
			rollingImpulse = ClampFloat(rollingImpulse, -maxRolling, maxRolling)
		}

		joint.saturated = saturated

		deltaLateral := lateralImpulse - joint.lateralImpulse
		deltaRolling := rollingImpulse - joint.rollingImpulse
		joint.lateralImpulse = lateralImpulse
		joint.rollingImpulse = rollingImpulse

		P := MulAdd(MulSV(deltaLateral, lateral), deltaRolling, rolling)
		vA = MulSub(vA, mA, P)
		wA = Sub(wA, MulMV(iA, Cross(anchorA, P)))
		vB = MulAdd(vB, mB, P)
		wB = Add(wB, MulMV(iB, Cross(frictionAnchorB, P)))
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

func b3DrawTireJoint(draw *DebugDraw, world *b3World, base *b3JointSim, transformA, transformB WorldTransform, scale float32) {
	b3Assert(base.jointType == TireJoint, "base.jointType == TireJoint")
	_ = scale

	joint := &base.tireJoint

	frameQB := MulQuat(transformB.Q, base.localFrameB.Q)
	axis := RotateVector(frameQB, Vec3AxisX)
	axle := RotateVector(frameQB, Vec3AxisZ)
	normal := RotateVector(transformA.Q, joint.localNormal)
	pA := TransformWorldPoint(transformA, base.localFrameA.P)
	mount := TransformWorldPoint(transformB, base.localFrameB.P)

	length := b3ComputeTireSuspensionLength(base, transformA, transformB)
	drawLength := ClampFloat(length, 0.0, joint.maxLength)
	hub := OffsetPos(mount, MulSV(-drawLength, axis))

	normalForce := world.invH * (joint.suspensionImpulse + joint.stopImpulse)

	var color HexColor
	if normalForce == 0.0 {
		color = ColorGray
	} else if joint.saturated {
		color = ColorRed
	} else if joint.stopImpulse > 0.0 {
		color = ColorOrange
	} else {
		color = ColorLimeGreen
	}

	draw.DrawSegmentFcn(mount, hub, ColorWhite, draw.Context)
	draw.DrawPointFcn(mount, 5.0, ColorWhite, draw.Context)

	u := Cross(axle, axis)
	var ul float32
	u = GetLengthAndNormalize(&ul, u)
	v := Cross(axle, u)

	segmentCount := 16
	radius := joint.radius
	p1 := OffsetPos(hub, MulSV(radius, u))
	for i := 1; i <= segmentCount; i++ {
		angle := float32(2.0) * PI * float32(i) / float32(segmentCount)
		cs := ComputeCosSin(angle)
		offset := MulAdd(MulSV(radius*cs.Cosine, u), radius*cs.Sine, v)
		p2 := OffsetPos(hub, offset)
		draw.DrawSegmentFcn(p1, p2, color, draw.Context)
		p1 = p2
	}

	draw.DrawPointFcn(pA, 6.0, color, draw.Context)
	draw.DrawSegmentFcn(pA, OffsetPos(pA, MulSV(0.25*radius, normal)), ColorOrange, draw.Context)

	if draw.DrawJointExtras {
		buffer := fmt.Sprintf("L = %.3f, N = %.0f, lat = %.0f, roll = %.0f", length, normalForce,
			world.invH*joint.lateralImpulse, world.invH*joint.rollingImpulse)
		draw.DrawStringFcn(hub, buffer, color, draw.Context)
	}
}
