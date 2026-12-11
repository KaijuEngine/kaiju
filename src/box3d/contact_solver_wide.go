// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "unsafe"

// a + b
func b3AddV2W4(a, b b3Vec2W4) b3Vec2W4 {
	return b3Vec2W4{
		X: b3AddW4(a.X, b.X),
		Y: b3AddW4(a.Y, b.Y),
	}
}

// m * a
func b3MulMV2W4(m b3SymMatrix2W4, a b3Vec2W4) b3Vec2W4 {
	return b3Vec2W4{
		X: b3AddW4(b3MulW4(m.CXX, a.X), b3MulW4(m.CXY, a.Y)),
		Y: b3AddW4(b3MulW4(m.CXY, a.X), b3MulW4(m.CYY, a.Y)),
	}
}

// m * a
func b3MulMVW4(m b3SymMatrix3W4, a b3Vec3W4) b3Vec3W4 {
	return b3Vec3W4{
		X: b3AddW4(b3MulW4(m.CXX, a.X), b3AddW4(b3MulW4(m.CXY, a.Y), b3MulW4(m.CXZ, a.Z))),
		Y: b3AddW4(b3MulW4(m.CXY, a.X), b3AddW4(b3MulW4(m.CYY, a.Y), b3MulW4(m.CYZ, a.Z))),
		Z: b3AddW4(b3MulW4(m.CXZ, a.X), b3AddW4(b3MulW4(m.CYZ, a.Y), b3MulW4(m.CZZ, a.Z))),
	}
}

// a - m * b
func b3MulSubMVW4(a b3Vec3W4, m b3SymMatrix3W4, b b3Vec3W4) b3Vec3W4 {
	c := b3Vec3W4{
		X: b3AddW4(b3MulW4(m.CXX, b.X), b3AddW4(b3MulW4(m.CXY, b.Y), b3MulW4(m.CXZ, b.Z))),
		Y: b3AddW4(b3MulW4(m.CXY, b.X), b3AddW4(b3MulW4(m.CYY, b.Y), b3MulW4(m.CYZ, b.Z))),
		Z: b3AddW4(b3MulW4(m.CXZ, b.X), b3AddW4(b3MulW4(m.CYZ, b.Y), b3MulW4(m.CZZ, b.Z))),
	}

	return b3Vec3W4{b3SubW4(a.X, c.X), b3SubW4(a.Y, c.Y), b3SubW4(a.Z, c.Z)}
}

// a + m * b
func b3MulAddMVW4(a b3Vec3W4, m b3SymMatrix3W4, b b3Vec3W4) b3Vec3W4 {
	c := b3Vec3W4{
		X: b3AddW4(b3MulW4(m.CXX, b.X), b3AddW4(b3MulW4(m.CXY, b.Y), b3MulW4(m.CXZ, b.Z))),
		Y: b3AddW4(b3MulW4(m.CXY, b.X), b3AddW4(b3MulW4(m.CYY, b.Y), b3MulW4(m.CYZ, b.Z))),
		Z: b3AddW4(b3MulW4(m.CXZ, b.X), b3AddW4(b3MulW4(m.CYZ, b.Y), b3MulW4(m.CZZ, b.Z))),
	}

	return b3Vec3W4{b3AddW4(a.X, c.X), b3AddW4(a.Y, c.Y), b3AddW4(a.Z, c.Z)}
}

func b3MulM3VW4(m b3Matrix3W4, a b3Vec3W4) b3Vec3W4 {
	return b3Vec3W4{
		X: b3AddW4(b3MulW4(m.CX.X, a.X), b3AddW4(b3MulW4(m.CY.X, a.Y), b3MulW4(m.CZ.X, a.Z))),
		Y: b3AddW4(b3MulW4(m.CX.Y, a.X), b3AddW4(b3MulW4(m.CY.Y, a.Y), b3MulW4(m.CZ.Y, a.Z))),
		Z: b3AddW4(b3MulW4(m.CX.Z, a.X), b3AddW4(b3MulW4(m.CY.Z, a.Y), b3MulW4(m.CZ.Z, a.Z))),
	}
}

func b3InvRotateVectorW4(q b3QuatW4, a b3Vec3W4) b3Vec3W4 {
	t := b3CrossW4(q.V, a)
	t = b3Vec3W4{b3AddW4(t.X, t.X), b3AddW4(t.Y, t.Y), b3AddW4(t.Z, t.Z)}
	u := b3CrossW4(q.V, t)
	return b3Vec3W4{
		X: b3AddW4(b3SubW4(a.X, b3MulW4(q.S, t.X)), u.X),
		Y: b3AddW4(b3SubW4(a.Y, b3MulW4(q.S, t.Y)), u.Y),
		Z: b3AddW4(b3SubW4(a.Z, b3MulW4(q.S, t.Z)), u.Z),
	}
}

func b3GetWideContactConstraintByteCountW4() int {
	return int(unsafe.Sizeof(b3ConvexConstraintWideW4{}))
}

func b3GetWideMeshConstraintByteCountW4() int {
	return int(unsafe.Sizeof(b3ContactConstraintWideW4{}))
}

func b3GetWideMeshManifoldByteCountW4() int {
	return int(unsafe.Sizeof(b3ContactManifoldWideW4{}))
}

func b3GatherBodiesW4(states []b3BodyState, indices *[b3SIMDWidth4]int32) b3BodyStateW4 {
	identity := b3IdentityBodyState

	s1 := identity
	if indices[0] != 0 {
		s1 = states[indices[0]-1]
	}
	s2 := identity
	if indices[1] != 0 {
		s2 = states[indices[1]-1]
	}
	s3 := identity
	if indices[2] != 0 {
		s3 = states[indices[2]-1]
	}
	s4 := identity
	if indices[3] != 0 {
		s4 = states[indices[3]-1]
	}

	var simdBody b3BodyStateW4
	simdBody.v.X = b3FloatW4{s1.linearVelocity.X, s2.linearVelocity.X, s3.linearVelocity.X, s4.linearVelocity.X}
	simdBody.v.Y = b3FloatW4{s1.linearVelocity.Y, s2.linearVelocity.Y, s3.linearVelocity.Y, s4.linearVelocity.Y}
	simdBody.v.Z = b3FloatW4{s1.linearVelocity.Z, s2.linearVelocity.Z, s3.linearVelocity.Z, s4.linearVelocity.Z}
	simdBody.w.X = b3FloatW4{s1.angularVelocity.X, s2.angularVelocity.X, s3.angularVelocity.X, s4.angularVelocity.X}
	simdBody.w.Y = b3FloatW4{s1.angularVelocity.Y, s2.angularVelocity.Y, s3.angularVelocity.Y, s4.angularVelocity.Y}
	simdBody.w.Z = b3FloatW4{s1.angularVelocity.Z, s2.angularVelocity.Z, s3.angularVelocity.Z, s4.angularVelocity.Z}
	simdBody.dp.X = b3FloatW4{s1.deltaPosition.X, s2.deltaPosition.X, s3.deltaPosition.X, s4.deltaPosition.X}
	simdBody.dp.Y = b3FloatW4{s1.deltaPosition.Y, s2.deltaPosition.Y, s3.deltaPosition.Y, s4.deltaPosition.Y}
	simdBody.dp.Z = b3FloatW4{s1.deltaPosition.Z, s2.deltaPosition.Z, s3.deltaPosition.Z, s4.deltaPosition.Z}
	simdBody.dq.V.X = b3FloatW4{s1.deltaRotation.V.X, s2.deltaRotation.V.X, s3.deltaRotation.V.X, s4.deltaRotation.V.X}
	simdBody.dq.V.Y = b3FloatW4{s1.deltaRotation.V.Y, s2.deltaRotation.V.Y, s3.deltaRotation.V.Y, s4.deltaRotation.V.Y}
	simdBody.dq.V.Z = b3FloatW4{s1.deltaRotation.V.Z, s2.deltaRotation.V.Z, s3.deltaRotation.V.Z, s4.deltaRotation.V.Z}
	simdBody.dq.S = b3FloatW4{s1.deltaRotation.S, s2.deltaRotation.S, s3.deltaRotation.S, s4.deltaRotation.S}

	return simdBody
}

// This writes only the velocities back to the solver bodies
func b3ScatterBodiesW4(states []b3BodyState, indices *[b3SIMDWidth4]int32, simdBody *b3BodyStateW4) {
	index1 := int(indices[0]) - 1
	if index1 != -1 && (states[index1].flags&b3DynamicFlag) != 0 {
		state := &states[index1]
		state.linearVelocity.X = simdBody.v.X.X
		state.linearVelocity.Y = simdBody.v.Y.X
		state.linearVelocity.Z = simdBody.v.Z.X
		state.angularVelocity.X = simdBody.w.X.X
		state.angularVelocity.Y = simdBody.w.Y.X
		state.angularVelocity.Z = simdBody.w.Z.X
	}

	index2 := int(indices[1]) - 1
	if index2 != -1 && (states[index2].flags&b3DynamicFlag) != 0 {
		state := &states[index2]
		state.linearVelocity.X = simdBody.v.X.Y
		state.linearVelocity.Y = simdBody.v.Y.Y
		state.linearVelocity.Z = simdBody.v.Z.Y
		state.angularVelocity.X = simdBody.w.X.Y
		state.angularVelocity.Y = simdBody.w.Y.Y
		state.angularVelocity.Z = simdBody.w.Z.Y
	}

	index3 := int(indices[2]) - 1
	if index3 != -1 && (states[index3].flags&b3DynamicFlag) != 0 {
		state := &states[index3]
		state.linearVelocity.X = simdBody.v.X.Z
		state.linearVelocity.Y = simdBody.v.Y.Z
		state.linearVelocity.Z = simdBody.v.Z.Z
		state.angularVelocity.X = simdBody.w.X.Z
		state.angularVelocity.Y = simdBody.w.Y.Z
		state.angularVelocity.Z = simdBody.w.Z.Z
	}

	index4 := int(indices[3]) - 1
	if index4 != -1 && (states[index4].flags&b3DynamicFlag) != 0 {
		state := &states[index4]
		state.linearVelocity.X = simdBody.v.X.W
		state.linearVelocity.Y = simdBody.v.Y.W
		state.linearVelocity.Z = simdBody.v.Z.W
		state.angularVelocity.X = simdBody.w.X.W
		state.angularVelocity.Y = simdBody.w.Y.W
		state.angularVelocity.Z = simdBody.w.Z.W
	}
}

var (
	b3ZeroContact  b3Contact
	b3ZeroManifold Manifold
	b3ZeroBodySim  b3BodySim
)

func b3GatherInvInertiaW4(simLanes *[b3SIMDWidth4]*b3BodySim) b3SymMatrix3W4 {
	i0 := &simLanes[0].invInertiaWorld
	i1 := &simLanes[1].invInertiaWorld
	i2 := &simLanes[2].invInertiaWorld
	i3 := &simLanes[3].invInertiaWorld

	return b3SymMatrix3W4{
		CXX: b3SetW4(i0.CX.X, i1.CX.X, i2.CX.X, i3.CX.X),
		CXY: b3SetW4(i0.CX.Y, i1.CX.Y, i2.CX.Y, i3.CX.Y),
		CXZ: b3SetW4(i0.CX.Z, i1.CX.Z, i2.CX.Z, i3.CX.Z),
		CYY: b3SetW4(i0.CY.Y, i1.CY.Y, i2.CY.Y, i3.CY.Y),
		CYZ: b3SetW4(i0.CY.Z, i1.CY.Z, i2.CY.Z, i3.CY.Z),
		CZZ: b3SetW4(i0.CZ.Z, i1.CZ.Z, i2.CZ.Z, i3.CZ.Z),
	}
}

func b3AddSymW4(a, b b3SymMatrix3W4) b3SymMatrix3W4 {
	return b3SymMatrix3W4{
		CXX: b3AddW4(a.CXX, b.CXX),
		CXY: b3AddW4(a.CXY, b.CXY),
		CXZ: b3AddW4(a.CXZ, b.CXZ),
		CYY: b3AddW4(a.CYY, b.CYY),
		CYZ: b3AddW4(a.CYZ, b.CYZ),
		CZZ: b3AddW4(a.CZZ, b.CZZ),
	}
}

func b3InvertSymW4(m b3SymMatrix3W4) b3SymMatrix3W4 {
	cxx := b3SubW4(b3MulW4(m.CYY, m.CZZ), b3MulW4(m.CYZ, m.CYZ))
	cxy := b3SubW4(b3MulW4(m.CXZ, m.CYZ), b3MulW4(m.CXY, m.CZZ))
	cxz := b3SubW4(b3MulW4(m.CXY, m.CYZ), b3MulW4(m.CXZ, m.CYY))
	cyy := b3SubW4(b3MulW4(m.CXX, m.CZZ), b3MulW4(m.CXZ, m.CXZ))
	cyz := b3SubW4(b3MulW4(m.CXY, m.CXZ), b3MulW4(m.CXX, m.CYZ))
	czz := b3SubW4(b3MulW4(m.CXX, m.CYY), b3MulW4(m.CXY, m.CXY))

	det := b3AddW4(b3MulW4(m.CXX, cxx), b3AddW4(b3MulW4(m.CXY, cxy), b3MulW4(m.CXZ, cxz)))
	valid := b3GreaterThanW4(b3AbsW4(det), b3SplatW4(1000.0*fltMin))
	invDet := b3BlendW4(b3ZeroW4(), b3DivW4(b3SplatW4(1.0), det), valid)

	return b3SymMatrix3W4{
		CXX: b3MulW4(invDet, cxx),
		CXY: b3MulW4(invDet, cxy),
		CXZ: b3MulW4(invDet, cxz),
		CYY: b3MulW4(invDet, cyy),
		CYZ: b3MulW4(invDet, cyz),
		CZZ: b3MulW4(invDet, czz),
	}
}

func b3PerpW4(a b3Vec3W4) b3Vec3W4 {
	zero := b3ZeroW4()
	half := b3SplatW4(0.5)
	mask := b3OrW4(b3LessThanW4(a.X, b3NegW4(half)), b3GreaterThanW4(a.X, half))

	var p b3Vec3W4
	p.X = b3BlendW4(zero, a.Y, mask)
	p.Y = b3BlendW4(a.Z, b3NegW4(a.X), mask)
	p.Z = b3BlendW4(b3NegW4(a.Y), zero, mask)

	lengthSquared := b3DotW4(p, p)
	valid := b3GreaterThanW4(lengthSquared, b3SplatW4(1000.0*fltMin))
	s := b3BlendW4(zero, b3DivW4(b3SplatW4(1.0), b3SqrtW4(lengthSquared)), valid)
	return b3MulSVW4(s, p)
}

func b3IntsToFloatW4(v *[b3SIMDWidth4]int) b3FloatW4 {
	return b3SetW4(float32(v[0]), float32(v[1]), float32(v[2]), float32(v[3]))
}

func b3LaneW4(v b3FloatW4, lane int) float32 {
	switch lane {
	case 0:
		return v.X
	case 1:
		return v.Y
	case 2:
		return v.Z
	default:
		return v.W
	}
}

func b3PrepareConstraintW4(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4,
	contacts *[b3SIMDWidth4]*b3Contact, manifoldCount int, context *b3StepContext, warmStartScale b3FloatW4) bool {
	sims := context.sims
	states := context.states
	bodies := context.world.bodies.data

	zeroW := b3ZeroW4()
	oneW := b3SplatW4(1.0)
	twoW := b3SplatW4(2.0)
	invTau := b3SplatW4(float32(1.0) / SpeculativeDistance())
	minFrictionWeight := b3SplatW4(MinFrictionWeight)
	minDet := b3SplatW4(1000.0 * fltMin)
	separationLimit := b3SplatW4(b3ToiRigidSeparationLimit())
	toiRigidSeparation := b3ToiRigidSeparation()

	var contactLanes [b3SIMDWidth4]*b3Contact
	var simLanesA [b3SIMDWidth4]*b3BodySim
	var simLanesB [b3SIMDWidth4]*b3BodySim
	var manifoldCounts [b3SIMDWidth4]int
	hitEventLanes := 0
	var separationFloors [b3SIMDWidth4]float32
	maxManifoldCount := 0

	for lane := 0; lane < b3SIMDWidth4; lane++ {
		contact := contacts[lane]
		c.contacts[lane] = contact

		if contact != nil {
			indexA := b3DecodeAwakeIndex(contact.encodedBodySimA)
			indexB := b3DecodeAwakeIndex(contact.encodedBodySimB)

			if b3ValidationEnabled {
				bodyA := &bodies[contact.edges[0].bodyId]
				bodyB := &bodies[contact.edges[1].bodyId]
				b3Assert(contact.encodedBodySimA == b3EncodeBodySimIndex(bodyA), "encodedBodySimA valid")
				b3Assert(contact.encodedBodySimB == b3EncodeBodySimIndex(bodyB), "encodedBodySimB valid")
			}

			c.indexA[lane] = int32(indexA + 1)
			c.indexB[lane] = int32(indexB + 1)
			manifoldCounts[lane] = contact.manifoldCount

			contactLanes[lane] = contact
			if indexA == NullIndex {
				simLanesA[lane] = &b3ZeroBodySim
			} else {
				simLanesA[lane] = &sims[indexA]
			}
			if indexB == NullIndex {
				simLanesB[lane] = &b3ZeroBodySim
			} else {
				simLanesB[lane] = &sims[indexB]
			}
			if (contact.flags & b3SimEnableHitEvent) != 0 {
				hitEventLanes |= 1 << lane
			}

			// When a body has a TOI event, we make the contact rigid by putting it slightly into the speculative band.
			simFlags := simLanesA[lane].flags | simLanesB[lane].flags
			if (simFlags & b3HadTimeOfImpact) != 0 {
				separationFloors[lane] = toiRigidSeparation
			} else {
				separationFloors[lane] = -fltMax
			}
			maxManifoldCount = MaxInt(maxManifoldCount, contact.manifoldCount)
		} else {
			c.indexA[lane] = 0
			c.indexB[lane] = 0
			manifoldCounts[lane] = 0

			contactLanes[lane] = &b3ZeroContact
			simLanesA[lane] = &b3ZeroBodySim
			simLanesB[lane] = &b3ZeroBodySim
			separationFloors[lane] = -fltMax
		}
	}

	separationFloor := b3SetW4(separationFloors[0], separationFloors[1], separationFloors[2], separationFloors[3])

	b3Validate(maxManifoldCount == manifoldCount, "maxManifoldCount == manifoldCount")
	c.manifoldCount = int32(manifoldCount)

	mA := b3SetW4(simLanesA[0].invMass, simLanesA[1].invMass, simLanesA[2].invMass, simLanesA[3].invMass)
	mB := b3SetW4(simLanesB[0].invMass, simLanesB[1].invMass, simLanesB[2].invMass, simLanesB[3].invMass)
	iA := b3GatherInvInertiaW4(&simLanesA)
	iB := b3GatherInvInertiaW4(&simLanesB)
	c.invMassA = mA
	c.invMassB = mB
	c.invIA = iA
	c.invIB = iB

	c.friction = b3SetW4(contactLanes[0].friction, contactLanes[1].friction, contactLanes[2].friction, contactLanes[3].friction)
	c.rollingResistance = b3SetW4(contactLanes[0].rollingResistance, contactLanes[1].rollingResistance, contactLanes[2].rollingResistance, contactLanes[3].rollingResistance)
	c.restitution = b3SetW4(contactLanes[0].restitution, contactLanes[1].restitution, contactLanes[2].restitution, contactLanes[3].restitution)
	tangentVelocity := b3Vec3W4{
		X: b3SetW4(contactLanes[0].tangentVelocity.X, contactLanes[1].tangentVelocity.X, contactLanes[2].tangentVelocity.X, contactLanes[3].tangentVelocity.X),
		Y: b3SetW4(contactLanes[0].tangentVelocity.Y, contactLanes[1].tangentVelocity.Y, contactLanes[2].tangentVelocity.Y, contactLanes[3].tangentVelocity.Y),
		Z: b3SetW4(contactLanes[0].tangentVelocity.Z, contactLanes[1].tangentVelocity.Z, contactLanes[2].tangentVelocity.Z, contactLanes[3].tangentVelocity.Z),
	}

	invIAB := b3AddSymW4(iA, iB)
	if !b3AllZeroW4(c.rollingResistance) {
		c.rollingMass = b3InvertSymW4(invIAB)
	} else {
		c.rollingMass = b3SymMatrix3W4{zeroW, zeroW, zeroW, zeroW, zeroW, zeroW}
	}

	rollingResistanceMask := b3GreaterThanW4(c.rollingResistance, zeroW)

	for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
		cm := &manifolds[manifoldIndex]

		var manifoldLanes [b3SIMDWidth4]*Manifold
		var activeLanes [b3SIMDWidth4]int
		var pointCounts [b3SIMDWidth4]int
		pointCount := 0
		for lane := 0; lane < b3SIMDWidth4; lane++ {
			if manifoldIndex < manifoldCounts[lane] {
				manifold := &contactLanes[lane].manifolds[manifoldIndex]
				manifoldLanes[lane] = manifold
				activeLanes[lane] = 1
				pointCounts[lane] = manifold.PointCount
			} else {
				manifoldLanes[lane] = &b3ZeroManifold
				activeLanes[lane] = 0
				pointCounts[lane] = 0
			}

			pointCount = MaxInt(pointCount, pointCounts[lane])
		}

		b3Validate(0 <= pointCount && pointCount <= MaxManifoldPoints, "valid wide pointCount")
		cm.pointCount = int32(pointCount)
		cm.rollingMask = b3AndW4(rollingResistanceMask, b3GreaterThanW4(b3IntsToFloatW4(&activeLanes), zeroW))

		m0, m1, m2, m3 := manifoldLanes[0], manifoldLanes[1], manifoldLanes[2], manifoldLanes[3]
		normal := b3Vec3W4{
			X: b3SetW4(m0.Normal.X, m1.Normal.X, m2.Normal.X, m3.Normal.X),
			Y: b3SetW4(m0.Normal.Y, m1.Normal.Y, m2.Normal.Y, m3.Normal.Y),
			Z: b3SetW4(m0.Normal.Z, m1.Normal.Z, m2.Normal.Z, m3.Normal.Z),
		}
		twistImpulse := b3SetW4(m0.TwistImpulse, m1.TwistImpulse, m2.TwistImpulse, m3.TwistImpulse)
		frictionImpulse := b3Vec3W4{
			X: b3SetW4(m0.FrictionImpulse.X, m1.FrictionImpulse.X, m2.FrictionImpulse.X, m3.FrictionImpulse.X),
			Y: b3SetW4(m0.FrictionImpulse.Y, m1.FrictionImpulse.Y, m2.FrictionImpulse.Y, m3.FrictionImpulse.Y),
			Z: b3SetW4(m0.FrictionImpulse.Z, m1.FrictionImpulse.Z, m2.FrictionImpulse.Z, m3.FrictionImpulse.Z),
		}
		rollingImpulse := b3Vec3W4{
			X: b3SetW4(m0.RollingImpulse.X, m1.RollingImpulse.X, m2.RollingImpulse.X, m3.RollingImpulse.X),
			Y: b3SetW4(m0.RollingImpulse.Y, m1.RollingImpulse.Y, m2.RollingImpulse.Y, m3.RollingImpulse.Y),
			Z: b3SetW4(m0.RollingImpulse.Z, m1.RollingImpulse.Z, m2.RollingImpulse.Z, m3.RollingImpulse.Z),
		}

		tangent1 := b3PerpW4(normal)
		tangent2 := b3CrossW4(tangent1, normal)
		cm.normal = normal
		cm.tangent1 = tangent1
		cm.tangent2 = tangent2
		cm.tangentVelocity1 = b3DotW4(tangentVelocity, tangent1)
		cm.tangentVelocity2 = b3DotW4(tangentVelocity, tangent2)

		cm.twistImpulse = b3MulW4(warmStartScale, twistImpulse)
		cm.rollingImpulse.X = b3BlendW4(zeroW, b3MulW4(warmStartScale, rollingImpulse.X), cm.rollingMask)
		cm.rollingImpulse.Y = b3BlendW4(zeroW, b3MulW4(warmStartScale, rollingImpulse.Y), cm.rollingMask)
		cm.rollingImpulse.Z = b3BlendW4(zeroW, b3MulW4(warmStartScale, rollingImpulse.Z), cm.rollingMask)
		cm.frictionImpulse.X = b3MulW4(warmStartScale, b3DotW4(frictionImpulse, tangent1))
		cm.frictionImpulse.Y = b3MulW4(warmStartScale, b3DotW4(frictionImpulse, tangent2))

		pointCountW := b3IntsToFloatW4(&pointCounts)

		centerA := b3Vec3W4{zeroW, zeroW, zeroW}
		centerB := b3Vec3W4{zeroW, zeroW, zeroW}
		totalFrictionWeight := zeroW

		for pointIndex := 0; pointIndex < pointCount; pointIndex++ {
			cp := &cm.points[pointIndex]
			pointMask := b3GreaterThanW4(pointCountW, b3SplatW4(float32(pointIndex)))

			p0 := &m0.Points[pointIndex]
			p1 := &m1.Points[pointIndex]
			p2 := &m2.Points[pointIndex]
			p3 := &m3.Points[pointIndex]

			rA := b3Vec3W4{
				X: b3SetW4(p0.AnchorA.X, p1.AnchorA.X, p2.AnchorA.X, p3.AnchorA.X),
				Y: b3SetW4(p0.AnchorA.Y, p1.AnchorA.Y, p2.AnchorA.Y, p3.AnchorA.Y),
				Z: b3SetW4(p0.AnchorA.Z, p1.AnchorA.Z, p2.AnchorA.Z, p3.AnchorA.Z),
			}
			rB := b3Vec3W4{
				X: b3SetW4(p0.AnchorB.X, p1.AnchorB.X, p2.AnchorB.X, p3.AnchorB.X),
				Y: b3SetW4(p0.AnchorB.Y, p1.AnchorB.Y, p2.AnchorB.Y, p3.AnchorB.Y),
				Z: b3SetW4(p0.AnchorB.Z, p1.AnchorB.Z, p2.AnchorB.Z, p3.AnchorB.Z),
			}
			separation := b3SetW4(p0.Separation, p1.Separation, p2.Separation, p3.Separation)
			normalImpulse := b3SetW4(p0.NormalImpulse, p1.NormalImpulse, p2.NormalImpulse, p3.NormalImpulse)

			rA.X = b3BlendW4(zeroW, rA.X, pointMask)
			rA.Y = b3BlendW4(zeroW, rA.Y, pointMask)
			rA.Z = b3BlendW4(zeroW, rA.Z, pointMask)
			rB.X = b3BlendW4(zeroW, rB.X, pointMask)
			rB.Y = b3BlendW4(zeroW, rB.Y, pointMask)
			rB.Z = b3BlendW4(zeroW, rB.Z, pointMask)
			separation = b3BlendW4(zeroW, separation, pointMask)
			normalImpulse = b3BlendW4(zeroW, normalImpulse, pointMask)

			// C0 friction center decay. Needed to prevent spinning top drift (GyroscopicPrecession sample).
			weight := b3MinW4(b3MaxW4(b3SubW4(twoW, b3MulW4(separation, invTau)), minFrictionWeight), oneW)
			weight = b3BlendW4(zeroW, weight, pointMask)
			centerA = b3MulAddSVW4(centerA, weight, rA)
			centerB = b3MulAddSVW4(centerB, weight, rB)
			totalFrictionWeight = b3AddW4(totalFrictionWeight, weight)

			cp.anchorAs = rA
			cp.anchorBs = rB
			liftMask := b3GreaterThanW4(separation, separationLimit)
			lifted := b3BlendW4(separation, b3MaxW4(separation, separationFloor), liftMask)
			cp.baseSeparations = b3SubW4(lifted, b3DotW4(b3SubVW4(rB, rA), normal))
			cp.normalImpulses = b3MulW4(warmStartScale, normalImpulse)
			cp.totalNormalImpulses = zeroW
			cp.relativeVelocities = zeroW
			cp.restitutionImpulses = zeroW

			rnA := b3CrossW4(rA, normal)
			rnB := b3CrossW4(rB, normal)
			kNormal := b3AddW4(mA, mB)
			kNormal = b3AddW4(kNormal, b3DotW4(rnA, b3MulMVW4(iA, rnA)))
			kNormal = b3AddW4(kNormal, b3DotW4(rnB, b3MulMVW4(iB, rnB)))
			valid := b3AndW4(b3GreaterThanW4(kNormal, zeroW), pointMask)
			cp.normalMasses = b3BlendW4(zeroW, b3DivW4(oneW, kNormal), valid)
		}

		frictionValid := b3GreaterThanW4(totalFrictionWeight, zeroW)
		invWeight := b3BlendW4(zeroW, b3DivW4(oneW, totalFrictionWeight), frictionValid)
		centerA = b3MulSVW4(invWeight, centerA)
		centerB = b3MulSVW4(invWeight, centerB)
		cm.centerA = centerA
		cm.centerB = centerB

		for pointIndex := 0; pointIndex < pointCount; pointIndex++ {
			cp := &cm.points[pointIndex]
			pointMask := b3GreaterThanW4(pointCountW, b3SplatW4(float32(pointIndex)))
			d := b3SubVW4(cp.anchorAs, centerA)
			cp.leverArms = b3BlendW4(zeroW, b3SqrtW4(b3DotW4(d, d)), pointMask)
		}

		{
			rtA1 := b3CrossW4(centerA, tangent1)
			rtA2 := b3CrossW4(centerA, tangent2)
			rtB1 := b3CrossW4(centerB, tangent1)
			rtB2 := b3CrossW4(centerB, tangent2)
			iArtA1 := b3MulMVW4(iA, rtA1)
			iArtA2 := b3MulMVW4(iA, rtA2)
			iBrtB1 := b3MulMVW4(iB, rtB1)
			iBrtB2 := b3MulMVW4(iB, rtB2)

			kxx := b3AddW4(b3AddW4(b3AddW4(mA, mB), b3DotW4(rtA1, iArtA1)), b3DotW4(rtB1, iBrtB1))
			kyy := b3AddW4(b3AddW4(b3AddW4(mA, mB), b3DotW4(rtA2, iArtA2)), b3DotW4(rtB2, iBrtB2))
			kxy := b3AddW4(b3DotW4(rtA1, iArtA2), b3DotW4(rtB1, iBrtB2))

			det := b3SubW4(b3MulW4(kxx, kyy), b3MulW4(kxy, kxy))
			valid := b3AndW4(b3GreaterThanW4(b3AbsW4(det), minDet), frictionValid)
			invDet := b3BlendW4(zeroW, b3DivW4(oneW, det), valid)
			cm.tangentMass.CXX = b3MulW4(invDet, kyy)
			cm.tangentMass.CXY = b3NegW4(b3MulW4(invDet, kxy))
			cm.tangentMass.CYY = b3MulW4(invDet, kxx)
		}

		{
			kTwist := b3DotW4(normal, b3MulMVW4(invIAB, normal))
			cm.twistMass = b3BlendW4(zeroW, b3DivW4(oneW, kTwist), b3GreaterThanW4(kTwist, zeroW))
		}
	}

	// Only sample contact point normal velocity if needed.
	haveRestitution := b3AnyTrueW4(b3GreaterThanW4(c.restitution, zeroW))
	if hitEventLanes != 0 || haveRestitution {
		bA := b3GatherBodiesW4(states, &c.indexA)
		bB := b3GatherBodiesW4(states, &c.indexB)

		for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
			cm := &manifolds[manifoldIndex]

			for pointIndex := 0; pointIndex < int(cm.pointCount); pointIndex++ {
				cp := &cm.points[pointIndex]

				vrA := b3AddVW4(bA.v, b3CrossW4(bA.w, cp.anchorAs))
				vrB := b3AddVW4(bB.v, b3CrossW4(bB.w, cp.anchorBs))
				vn := b3DotW4(cm.normal, b3SubVW4(vrB, vrA))
				cp.relativeVelocities = vn

				if hitEventLanes != 0 {
					var normalVelocities [b3SIMDWidth4]float32
					b3StoreW4(normalVelocities[:], vn)

					for lane := 0; lane < b3SIMDWidth4; lane++ {
						if (hitEventLanes&(1<<lane)) == 0 || manifoldIndex >= manifoldCounts[lane] {
							continue
						}

						manifold := &c.contacts[lane].manifolds[manifoldIndex]
						if pointIndex < manifold.PointCount {
							manifold.Points[pointIndex].NormalVelocity = normalVelocities[lane]
						}
					}
				}
			}
		}
	}

	return haveRestitution
}

func b3PrepareContactsConvexW4(block b3SolverBlock, context *b3StepContext) {
	world := context.world
	spans := &context.widePrepareSpans
	wideBase := context.wideConstraints
	warmStartScale := b3ZeroW4()
	if world.enableWarmStarting {
		warmStartScale = b3SplatW4(1.0)
	}
	anyRestitution := false

	wideIndex := block.startIndex
	endWideIndex := block.startIndex + int(block.count)

	// Find color for start index. Linear search but fast.
	colorIndex := 0
	for spans[colorIndex+1].start <= wideIndex {
		colorIndex += 1
	}

	// Loop over block
	for wideIndex < endWideIndex {
		colorWideStart := spans[colorIndex].start
		colorWideEndIndex := MinInt(spans[colorIndex+1].start, endWideIndex)
		colorContactCount := spans[colorIndex].count
		contactIds := spans[colorIndex].contacts

		// Loop over color
		for ; wideIndex < colorWideEndIndex; wideIndex++ {
			cc := &wideBase[wideIndex]
			localWideIndex := wideIndex - colorWideStart

			var contacts [b3SIMDWidth4]*b3Contact
			for lane := 0; lane < b3SIMDWidth4; lane++ {
				contactIndex := b3SIMDWidth4*localWideIndex + lane
				if contactIndex < colorContactCount {
					contacts[lane] = &world.contacts.data[contactIds[contactIndex]]
					b3Assert(contacts[lane].manifoldCount == 1, "convex contact manifoldCount == 1")
				} else {
					contacts[lane] = nil
				}
			}

			haveRestitution := b3PrepareConstraintW4(&cc.base, unsafe.Slice(&cc.manifold, 1), &contacts, 1, context, warmStartScale)
			anyRestitution = anyRestitution || haveRestitution
		}

		// Advance to next color
		colorIndex += 1
	}

	if anyRestitution {
		context.anyRestitution.Store(1)
	}
}

func b3PrepareContactsMeshWideW4(block b3SolverBlock, context *b3StepContext) {
	world := context.world
	spans := &context.meshPrepareSpans
	wideBase := context.wideMeshConstraints
	wideManifolds := context.wideMeshManifolds
	manifoldStarts := context.wideMeshManifoldStarts
	warmStartScale := b3ZeroW4()
	if world.enableWarmStarting {
		warmStartScale = b3SplatW4(1.0)
	}
	anyRestitution := false

	wideIndex := block.startIndex
	endWideIndex := block.startIndex + int(block.count)

	colorIndex := 0
	for spans[colorIndex+1].start <= wideIndex {
		colorIndex += 1
	}

	for wideIndex < endWideIndex {
		colorWideStart := spans[colorIndex].start
		colorWideEndIndex := MinInt(spans[colorIndex+1].start, endWideIndex)
		colorContactCount := spans[colorIndex].count
		specs := spans[colorIndex].contacts

		// This order is used to group contacts with similar manifold counts to keep the lanes full.
		order := spans[colorIndex].order

		for ; wideIndex < colorWideEndIndex; wideIndex++ {
			c := &wideBase[wideIndex]
			mStart := manifoldStarts[wideIndex] - manifoldStarts[0]
			manifoldCount := manifoldStarts[wideIndex+1] - manifoldStarts[wideIndex]
			manifolds := wideManifolds[mStart : mStart+manifoldCount]
			localWideIndex := wideIndex - colorWideStart

			var contacts [b3SIMDWidth4]*b3Contact
			for lane := 0; lane < b3SIMDWidth4; lane++ {
				contactIndex := b3SIMDWidth4*localWideIndex + lane
				if contactIndex < colorContactCount {
					spec := &specs[order[contactIndex]]
					contact := &world.contacts.data[spec.contactId]
					b3Assert(contact.contactId == spec.contactId, "contactId == spec.contactId")
					b3Assert(contact.manifoldCount == int(spec.manifoldCount), "manifoldCount == spec.manifoldCount")
					contacts[lane] = contact
				} else {
					contacts[lane] = nil
				}
			}

			haveRestitution := b3PrepareConstraintW4(c, manifolds, &contacts, manifoldCount, context, warmStartScale)
			anyRestitution = anyRestitution || haveRestitution
		}

		colorIndex += 1
	}

	if anyRestitution {
		context.anyRestitution.Store(1)
	}
}

func b3WarmStartConstraintW4Scalar(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4, manifoldCount int, states []b3BodyState) {
	zeroW := b3ZeroW4()
	anyRolling := !b3AllZeroW4(c.rollingResistance)

	linearImpulse := b3Vec3W4{zeroW, zeroW, zeroW}
	angularImpulseA := b3Vec3W4{zeroW, zeroW, zeroW}
	angularImpulseB := b3Vec3W4{zeroW, zeroW, zeroW}

	for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
		cm := &manifolds[manifoldIndex]

		totalNormalImpulse := zeroW
		momentA := b3Vec3W4{zeroW, zeroW, zeroW}
		momentB := b3Vec3W4{zeroW, zeroW, zeroW}

		for pointIndex := 0; pointIndex < int(cm.pointCount); pointIndex++ {
			cp := &cm.points[pointIndex]
			normalImpulse := cp.normalImpulses
			totalNormalImpulse = b3AddW4(totalNormalImpulse, normalImpulse)
			momentA = b3MulAddSVW4(momentA, normalImpulse, cp.anchorAs)
			momentB = b3MulAddSVW4(momentB, normalImpulse, cp.anchorBs)
		}

		normal := cm.normal
		frictionImpulse := b3MulSVW4(cm.frictionImpulse.X, cm.tangent1)
		frictionImpulse = b3MulAddSVW4(frictionImpulse, cm.frictionImpulse.Y, cm.tangent2)

		linear := b3MulAddSVW4(frictionImpulse, totalNormalImpulse, normal)

		twistImpulse := b3MulSVW4(cm.twistImpulse, normal)
		angularA := b3AddVW4(b3AddVW4(b3CrossW4(momentA, normal), b3CrossW4(cm.centerA, frictionImpulse)), twistImpulse)
		angularB := b3AddVW4(b3AddVW4(b3CrossW4(momentB, normal), b3CrossW4(cm.centerB, frictionImpulse)), twistImpulse)

		if anyRolling {
			angularA = b3AddVW4(angularA, cm.rollingImpulse)
			angularB = b3AddVW4(angularB, cm.rollingImpulse)
		}

		linearImpulse = b3AddVW4(linearImpulse, linear)
		angularImpulseA = b3AddVW4(angularImpulseA, angularA)
		angularImpulseB = b3AddVW4(angularImpulseB, angularB)
	}

	bA := b3GatherBodiesW4(states, &c.indexA)
	bB := b3GatherBodiesW4(states, &c.indexB)

	bA.w = b3MulSubMVW4(bA.w, c.invIA, angularImpulseA)
	bA.v = b3MulSubSVW4(bA.v, c.invMassA, linearImpulse)
	bB.w = b3MulAddMVW4(bB.w, c.invIB, angularImpulseB)
	bB.v = b3MulAddSVW4(bB.v, c.invMassB, linearImpulse)

	b3ScatterBodiesW4(states, &c.indexA, &bA)
	b3ScatterBodiesW4(states, &c.indexB, &bB)
}

// Solve the non-penetration constraints with the soft bias. No friction and no restitution.
func b3PushConstraintW4Scalar(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4, manifoldCount int,
	states []b3BodyState, p *b3PushParams) {
	invH := b3SplatW4(p.invH)
	contactSpeed := b3SplatW4(p.contactSpeed)
	dynamicBiasRate := b3SplatW4(p.dynamicBiasRate)
	dynamicMassScale := b3SplatW4(p.dynamicMassScale)
	dynamicImpulseScale := b3SplatW4(p.dynamicImpulseScale)
	staticBiasRate := b3SplatW4(p.staticBiasRate)
	staticMassScale := b3SplatW4(p.staticMassScale)
	staticImpulseScale := b3SplatW4(p.staticImpulseScale)

	oneW := b3SplatW4(1.0)
	zeroW := b3ZeroW4()

	bA := b3GatherBodiesW4(states, &c.indexA)
	bB := b3GatherBodiesW4(states, &c.indexB)

	softMask := b3SoftMaskW4(c.indexA[:], c.indexB[:])
	biasRate := b3BlendW4(dynamicBiasRate, staticBiasRate, softMask)
	massScale := b3BlendW4(dynamicMassScale, staticMassScale, softMask)
	impulseScale := b3BlendW4(dynamicImpulseScale, staticImpulseScale, softMask)

	dp := b3SubVW4(bB.dp, bA.dp)
	invMass := b3AddW4(c.invMassA, c.invMassB)

	for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
		cm := &manifolds[manifoldIndex]

		// Convert normals to local space to reduce transform math.
		normalSeparation := b3DotW4(cm.normal, dp)
		normalA := b3InvRotateVectorW4(bA.dq, cm.normal)
		normalB := b3InvRotateVectorW4(bB.dq, cm.normal)

		linearNormalVelocity := b3DotW4(cm.normal, b3SubVW4(bB.v, bA.v))
		manifoldImpulse := zeroW

		for pointIndex := 0; pointIndex < int(cm.pointCount); pointIndex++ {
			cp := &cm.points[pointIndex]

			// Fixed anchor points for applying impulses
			rA := cp.anchorAs
			rB := cp.anchorBs

			s := b3AddW4(b3AddW4(normalSeparation, b3SubW4(b3DotW4(normalB, rB), b3DotW4(normalA, rA))),
				cp.baseSeparations)

			// Apply speculative bias if separation is greater than zero, otherwise apply soft constraint bias
			separated := b3GreaterThanW4(s, zeroW)

			// Speculative bias - positive
			specBias := b3MulW4(s, invH)

			// Overlap bias - negative
			overlapBias := b3MaxW4(b3MulW4(biasRate, s), contactSpeed)
			velocityBias := b3BlendW4(overlapBias, specBias, separated)

			pointMassScale := b3BlendW4(massScale, oneW, separated)
			pointImpulseScale := b3BlendW4(impulseScale, zeroW, separated)

			uA := b3CrossW4(rA, cm.normal)
			uB := b3CrossW4(rB, cm.normal)
			gA := b3MulMVW4(c.invIA, uA)
			gB := b3MulMVW4(c.invIB, uB)

			vn := b3AddW4(linearNormalVelocity, b3SubW4(b3DotW4(uB, bB.w), b3DotW4(uA, bA.w)))

			negImpulse := b3AddW4(b3MulW4(cp.normalMasses, b3AddW4(b3MulW4(pointMassScale, vn), velocityBias)),
				b3MulW4(pointImpulseScale, cp.normalImpulses))
			impulse := b3MaxW4(b3NegW4(negImpulse), b3NegW4(cp.normalImpulses))
			cp.normalImpulses = b3AddW4(cp.normalImpulses, impulse)

			linearNormalVelocity = b3MulAddW4(linearNormalVelocity, invMass, impulse)
			manifoldImpulse = b3AddW4(manifoldImpulse, impulse)
			bA.w = b3MulSubSVW4(bA.w, impulse, gA)
			bB.w = b3MulAddSVW4(bB.w, impulse, gB)
		}

		P := b3MulSVW4(manifoldImpulse, cm.normal)
		bA.v = b3MulSubSVW4(bA.v, c.invMassA, P)
		bB.v = b3MulAddSVW4(bB.v, c.invMassB, P)
	}

	b3ScatterBodiesW4(states, &c.indexA, &bA)
	b3ScatterBodiesW4(states, &c.indexB, &bB)
}

// Solve the normal constraint, friction, and rolling resistance.
func b3SolveConstraintW4Scalar(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4, manifoldCount int,
	states []b3BodyState, invHScalar float32) {
	invH := b3SplatW4(invHScalar)
	oneW := b3SplatW4(1.0)
	zeroW := b3ZeroW4()
	epsilonW := b3SplatW4(fltEps)

	bA := b3GatherBodiesW4(states, &c.indexA)
	bB := b3GatherBodiesW4(states, &c.indexB)

	anyRolling := !b3AllZeroW4(c.rollingResistance)
	dp := b3SubVW4(bB.dp, bA.dp)
	invMass := b3AddW4(c.invMassA, c.invMassB)

	for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
		cm := &manifolds[manifoldIndex]

		normalSeparation := b3DotW4(cm.normal, dp)
		normalA := b3InvRotateVectorW4(bA.dq, cm.normal)
		normalB := b3InvRotateVectorW4(bB.dq, cm.normal)

		dv := b3SubVW4(bB.v, bA.v)
		linearNormalVelocity := b3DotW4(cm.normal, dv)
		linearTangentVelocity1 := b3SubW4(b3DotW4(cm.tangent1, dv), cm.tangentVelocity1)
		linearTangentVelocity2 := b3SubW4(b3DotW4(cm.tangent2, dv), cm.tangentVelocity2)
		manifoldImpulse := zeroW

		totalNormalImpulse := zeroW
		totalTwistLimit := zeroW

		// Normal constraints
		for pointIndex := 0; pointIndex < int(cm.pointCount); pointIndex++ {
			cp := &cm.points[pointIndex]

			// Fixed anchor points for applying impulses
			rA := cp.anchorAs
			rB := cp.anchorBs

			s := b3AddW4(b3AddW4(normalSeparation, b3SubW4(b3DotW4(normalB, rB), b3DotW4(normalA, rA))),
				cp.baseSeparations)

			// Speculative bias, positive if separated and zero if overlapped
			velocityBias := b3MaxW4(zeroW, b3MulW4(s, invH))

			uA := b3CrossW4(rA, cm.normal)
			uB := b3CrossW4(rB, cm.normal)
			gA := b3MulMVW4(c.invIA, uA)
			gB := b3MulMVW4(c.invIB, uB)

			vn := b3AddW4(linearNormalVelocity, b3SubW4(b3DotW4(uB, bB.w), b3DotW4(uA, bA.w)))

			negImpulse := b3MulW4(cp.normalMasses, b3AddW4(vn, velocityBias))
			impulse := b3MaxW4(b3NegW4(negImpulse), b3NegW4(cp.normalImpulses))
			newImpulse := b3AddW4(cp.normalImpulses, impulse)
			cp.normalImpulses = newImpulse
			cp.totalNormalImpulses = b3AddW4(cp.totalNormalImpulses, newImpulse)
			totalNormalImpulse = b3AddW4(totalNormalImpulse, newImpulse)
			totalTwistLimit = b3AddW4(totalTwistLimit, b3MulW4(cp.leverArms, newImpulse))

			linearNormalVelocity = b3MulAddW4(linearNormalVelocity, invMass, impulse)
			manifoldImpulse = b3AddW4(manifoldImpulse, impulse)
			bA.w = b3MulSubSVW4(bA.w, impulse, gA)
			bB.w = b3MulAddSVW4(bB.w, impulse, gB)
		}

		// Rolling resistance. After normal constraints because it uses the normal impulse.
		if anyRolling {
			// flip A/B order to negate
			deltaImpulse := b3MulMVW4(c.rollingMass, b3SubVW4(bA.w, bB.w))
			oldImpulse := cm.rollingImpulse
			cm.rollingImpulse = b3AddVW4(oldImpulse, deltaImpulse)

			maxImpulse := b3MulW4(c.rollingResistance, totalNormalImpulse)
			lengthSquared := b3DotW4(cm.rollingImpulse, cm.rollingImpulse)

			mask := b3GreaterThanW4(lengthSquared, b3MulAddW4(epsilonW, maxImpulse, maxImpulse))

			normalize := b3DivW4(maxImpulse, b3AddW4(b3SqrtW4(lengthSquared), epsilonW))
			scale := b3BlendW4(oneW, normalize, mask)

			// Blend the result to ensure there are no +/-0 determinism problems, since 0 * -1 == -0.
			scaledImpulse := b3MulSVW4(scale, cm.rollingImpulse)
			cm.rollingImpulse.X = b3BlendW4(zeroW, scaledImpulse.X, cm.rollingMask)
			cm.rollingImpulse.Y = b3BlendW4(zeroW, scaledImpulse.Y, cm.rollingMask)
			cm.rollingImpulse.Z = b3BlendW4(zeroW, scaledImpulse.Z, cm.rollingMask)

			deltaImpulse = b3SubVW4(cm.rollingImpulse, oldImpulse)

			bA.w = b3MulSubMVW4(bA.w, c.invIA, deltaImpulse)
			bB.w = b3MulAddMVW4(bB.w, c.invIB, deltaImpulse)
		}

		// Central twist friction. Friction goes last to improve stacking stability.
		{
			twistSpeed := b3DotW4(cm.normal, b3SubVW4(bB.w, bA.w))
			maxLambda := b3MulW4(c.friction, totalTwistLimit)
			oldImpulse := cm.twistImpulse
			impulse := b3NegW4(b3MulW4(cm.twistMass, twistSpeed))
			impulse = b3MaxW4(b3SubW4(b3NegW4(maxLambda), oldImpulse), b3MinW4(impulse, b3SubW4(maxLambda, oldImpulse)))
			cm.twistImpulse = b3AddW4(oldImpulse, impulse)

			bA.w = b3MulSubSVW4(bA.w, impulse, b3MulMVW4(c.invIA, cm.normal))
			bB.w = b3MulAddSVW4(bB.w, impulse, b3MulMVW4(c.invIB, cm.normal))
		}

		// Central friction. Friction goes last to improve stacking stability.
		{
			tangent1 := cm.tangent1
			tangent2 := cm.tangent2

			// Fixed anchor points for applying impulses
			rA := cm.centerA
			rB := cm.centerB

			angularRelativeVelocity := b3SubVW4(b3CrossW4(bB.w, rB), b3CrossW4(bA.w, rA))

			// Relative tangent velocity at contact
			vt := b3Vec2W4{
				X: b3AddW4(linearTangentVelocity1, b3DotW4(angularRelativeVelocity, tangent1)),
				Y: b3AddW4(linearTangentVelocity2, b3DotW4(angularRelativeVelocity, tangent2)),
			}

			// Incremental tangent impulse
			deltaImpulse := b3MulMV2W4(cm.tangentMass, vt)
			deltaImpulse = b3Vec2W4{X: b3NegW4(deltaImpulse.X), Y: b3NegW4(deltaImpulse.Y)}
			newImpulse := b3AddV2W4(cm.frictionImpulse, deltaImpulse)

			maxImpulse := b3MulW4(c.friction, totalNormalImpulse)

			// Clamp the accumulated impulse
			lengthSquared := b3AddW4(b3MulW4(newImpulse.X, newImpulse.X), b3MulW4(newImpulse.Y, newImpulse.Y))

			// Max impulse can be zero
			mask := b3GreaterThanW4(lengthSquared, b3MulW4(maxImpulse, maxImpulse))

			// Add epsilon to avoid divide by zero.
			normalize := b3DivW4(maxImpulse, b3AddW4(b3SqrtW4(lengthSquared), epsilonW))
			scale := b3BlendW4(oneW, normalize, mask)
			newImpulse = b3Vec2W4{
				X: b3MulW4(scale, newImpulse.X),
				Y: b3MulW4(scale, newImpulse.Y),
			}

			deltaImpulse = b3Vec2W4{
				X: b3SubW4(newImpulse.X, cm.frictionImpulse.X),
				Y: b3SubW4(newImpulse.Y, cm.frictionImpulse.Y),
			}

			cm.frictionImpulse = newImpulse

			// Apply delta impulse
			P := b3AddVW4(b3MulSVW4(deltaImpulse.X, tangent1), b3MulSVW4(deltaImpulse.Y, tangent2))
			bA.w = b3MulSubMVW4(bA.w, c.invIA, b3CrossW4(rA, P))
			bB.w = b3MulAddMVW4(bB.w, c.invIB, b3CrossW4(rB, P))

			P = b3MulAddSVW4(P, manifoldImpulse, cm.normal)
			bA.v = b3MulSubSVW4(bA.v, c.invMassA, P)
			bB.v = b3MulAddSVW4(bB.v, c.invMassB, P)
		}
	}

	b3ScatterBodiesW4(states, &c.indexA, &bA)
	b3ScatterBodiesW4(states, &c.indexB, &bB)
}

func b3ApplyRestitutionConstraintW4Scalar(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4, manifoldCount int,
	states []b3BodyState, invHScalar, negRestitutionThresholdScalar float32, propagate bool) {
	if !propagate && b3AllZeroW4(c.restitution) {
		return
	}

	invH := b3SplatW4(invHScalar)
	negRestitutionThreshold := b3SplatW4(negRestitutionThresholdScalar)
	zeroW := b3ZeroW4()

	bA := b3GatherBodiesW4(states, &c.indexA)
	bB := b3GatherBodiesW4(states, &c.indexB)

	restitutionMask := b3GreaterThanW4(c.restitution, zeroW)
	dp := b3SubVW4(bB.dp, bA.dp)

	for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
		cm := &manifolds[manifoldIndex]

		normalSeparation := b3DotW4(cm.normal, dp)
		normalA := b3InvRotateVectorW4(bA.dq, cm.normal)
		normalB := b3InvRotateVectorW4(bB.dq, cm.normal)

		for pointIndex := 0; pointIndex < int(cm.pointCount); pointIndex++ {
			cp := &cm.points[pointIndex]

			rA := cp.anchorAs
			rB := cp.anchorBs

			s := b3AddW4(b3AddW4(normalSeparation, b3SubW4(b3DotW4(normalB, rB), b3DotW4(normalA, rA))),
				cp.baseSeparations)

			normalMass := cp.normalMasses
			if !propagate {
				normalMass = b3BlendW4(zeroW, cp.normalMasses, restitutionMask)
			}

			compressionImpulse := b3SubW4(cp.totalNormalImpulses, cp.restitutionImpulses)
			armed := b3AndW4(b3AndW4(restitutionMask, b3LessThanW4(cp.relativeVelocities, negRestitutionThreshold)),
				b3GreaterThanW4(compressionImpulse, zeroW))

			specBias := b3MaxW4(zeroW, b3MulW4(s, invH))
			velocityBias := b3BlendW4(specBias, b3MulW4(c.restitution, cp.relativeVelocities), armed)

			vrA := b3AddVW4(bA.v, b3CrossW4(bA.w, rA))
			vrB := b3AddVW4(bB.v, b3CrossW4(bB.w, rB))
			vn := b3DotW4(b3SubVW4(vrB, vrA), cm.normal)

			negImpulse := b3MulW4(normalMass, b3AddW4(vn, velocityBias))

			newImpulse := b3MaxW4(b3SubW4(cp.normalImpulses, negImpulse), zeroW)
			impulse := b3SubW4(newImpulse, cp.normalImpulses)

			approachImpulse := b3MinW4(b3MaxW4(b3NegW4(b3MulW4(normalMass, vn)), zeroW), b3MaxW4(impulse, zeroW))
			allowance := b3SubW4(b3MulW4(c.restitution, b3AddW4(compressionImpulse, approachImpulse)), cp.restitutionImpulses)
			maxImpulse := b3AddW4(approachImpulse, b3MaxW4(allowance, zeroW))
			impulse = b3BlendW4(impulse, b3MinW4(impulse, maxImpulse), armed)

			cp.normalImpulses = b3AddW4(cp.normalImpulses, impulse)
			cp.restitutionImpulses = b3AddW4(cp.restitutionImpulses, b3SubW4(impulse, approachImpulse))
			cp.totalNormalImpulses = b3AddW4(cp.totalNormalImpulses, impulse)

			P := b3MulSVW4(impulse, cm.normal)
			bA.w = b3MulSubMVW4(bA.w, c.invIA, b3CrossW4(rA, P))
			bA.v = b3MulSubSVW4(bA.v, c.invMassA, P)
			bB.w = b3MulAddMVW4(bB.w, c.invIB, b3CrossW4(rB, P))
			bB.v = b3MulAddSVW4(bB.v, c.invMassB, P)
		}
	}

	b3ScatterBodiesW4(states, &c.indexA, &bA)
	b3ScatterBodiesW4(states, &c.indexB, &bB)
}

func b3StoreConstraintImpulsesW4(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4,
	manifoldCount, fixedManifoldCount int, negHitThreshold float32, hitEventBitSet *b3BitSet, hasHitEvents *bool) {
	for lane := 0; lane < b3SIMDWidth4; lane++ {
		contact := c.contacts[lane]
		if contact == nil {
			continue
		}

		laneManifoldCount := contact.manifoldCount
		if fixedManifoldCount > 0 {
			laneManifoldCount = fixedManifoldCount
		}
		b3Assert(laneManifoldCount == contact.manifoldCount && laneManifoldCount <= manifoldCount, "valid laneManifoldCount")

		for manifoldIndex := 0; manifoldIndex < laneManifoldCount; manifoldIndex++ {
			cm := &manifolds[manifoldIndex]
			m := &contact.manifolds[manifoldIndex]

			f1 := b3LaneW4(cm.frictionImpulse.X, lane)
			f2 := b3LaneW4(cm.frictionImpulse.Y, lane)
			m.FrictionImpulse = Vec3{
				X: float32(f1*b3LaneW4(cm.tangent1.X, lane)) + float32(f2*b3LaneW4(cm.tangent2.X, lane)),
				Y: float32(f1*b3LaneW4(cm.tangent1.Y, lane)) + float32(f2*b3LaneW4(cm.tangent2.Y, lane)),
				Z: float32(f1*b3LaneW4(cm.tangent1.Z, lane)) + float32(f2*b3LaneW4(cm.tangent2.Z, lane)),
			}
			m.TwistImpulse = b3LaneW4(cm.twistImpulse, lane)
			m.RollingImpulse = Vec3{
				X: b3LaneW4(cm.rollingImpulse.X, lane),
				Y: b3LaneW4(cm.rollingImpulse.Y, lane),
				Z: b3LaneW4(cm.rollingImpulse.Z, lane),
			}

			pointCount := m.PointCount
			b3Assert(pointCount <= int(cm.pointCount), "pointCount <= cm.pointCount")
			for pointIndex := 0; pointIndex < pointCount; pointIndex++ {
				cp := &cm.points[pointIndex]
				mp := &m.Points[pointIndex]
				mp.NormalImpulse = b3LaneW4(cp.normalImpulses, lane)
				mp.TotalNormalImpulse = b3LaneW4(cp.totalNormalImpulses, lane)
			}
		}

		if (contact.flags & b3SimEnableHitEvent) != 0 {
			flagged := false
			for manifoldIndex := 0; manifoldIndex < laneManifoldCount && !flagged; manifoldIndex++ {
				m := &contact.manifolds[manifoldIndex]
				for pointIndex := 0; pointIndex < m.PointCount; pointIndex++ {
					mp := &m.Points[pointIndex]

					// Need to check total impulse because the point may be speculative and not colliding
					if mp.NormalVelocity < negHitThreshold && mp.TotalNormalImpulse > 0.0 {
						b3SetBit(hitEventBitSet, uint32(contact.contactId))
						*hasHitEvents = true
						flagged = true
						break
					}
				}
			}
		}
	}
}

func b3WarmStartContactsConvexW4(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	constraints := context.graph.colors[block.colorIndex].wideConstraints
	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		cc := &constraints[i]
		b3WarmStartConstraintW4(&cc.base, unsafe.Slice(&cc.manifold, 1), 1, states)
	}
}

func b3PushContactsConvexW4(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	params := b3PushParams{
		invH:                context.invH,
		contactSpeed:        -context.world.contactSpeed,
		dynamicBiasRate:     context.contactSoftness.massScale * context.contactSoftness.biasRate,
		dynamicMassScale:    context.contactSoftness.massScale,
		dynamicImpulseScale: context.contactSoftness.impulseScale,
		staticBiasRate:      context.staticSoftness.massScale * context.staticSoftness.biasRate,
		staticMassScale:     context.staticSoftness.massScale,
		staticImpulseScale:  context.staticSoftness.impulseScale,
	}

	constraints := context.graph.colors[block.colorIndex].wideConstraints
	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		cc := &constraints[i]
		b3PushConstraintW4(&cc.base, unsafe.Slice(&cc.manifold, 1), 1, states, &params)
	}
}

func b3SolveContactsConvexW4(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	invH := context.invH
	constraints := context.graph.colors[block.colorIndex].wideConstraints
	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		cc := &constraints[i]
		b3SolveConstraintW4(&cc.base, unsafe.Slice(&cc.manifold, 1), 1, states, invH)
	}
}

func b3ApplyRestitutionConvexW4(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	invH := context.invH
	negRestitutionThreshold := -context.world.restitutionThreshold
	propagate := context.world.enableRestitutionPropagation

	constraints := context.graph.colors[block.colorIndex].wideConstraints
	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		cc := &constraints[i]
		b3ApplyRestitutionConstraintW4(&cc.base, unsafe.Slice(&cc.manifold, 1), 1, states, invH, negRestitutionThreshold, propagate)
	}
}

func b3StoreImpulsesConvexW4(block b3SolverBlock, context *b3StepContext, workerIndex int) {
	world := context.world
	taskContext := &world.taskContexts.data[workerIndex]
	hitEventBitSet := &taskContext.hitEventBitSet
	hasHitEvents := taskContext.hasHitEvents
	negHitThreshold := -world.hitEventThreshold

	constraints := context.wideConstraints
	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		cc := &constraints[i]
		b3StoreConstraintImpulsesW4(&cc.base, unsafe.Slice(&cc.manifold, 1), 1, 1, negHitThreshold, hitEventBitSet, &hasHitEvents)
	}

	taskContext.hasHitEvents = hasHitEvents
}

func b3WarmStartContactsMeshWideW4(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	color := &context.graph.colors[block.colorIndex]
	constraints := color.wideMeshConstraints
	wideManifolds := color.wideMeshManifolds
	manifoldStarts := color.wideMeshManifoldStarts

	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		c := &constraints[i]
		mc := int(c.manifoldCount)
		mStart := manifoldStarts[i] - manifoldStarts[0]
		b3WarmStartConstraintW4(c, wideManifolds[mStart:mStart+mc], mc, states)
	}
}

func b3PushContactsMeshWideW4(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	params := b3PushParams{
		invH:                context.invH,
		contactSpeed:        -context.world.contactSpeed,
		dynamicBiasRate:     context.contactSoftness.massScale * context.contactSoftness.biasRate,
		dynamicMassScale:    context.contactSoftness.massScale,
		dynamicImpulseScale: context.contactSoftness.impulseScale,
		staticBiasRate:      context.staticSoftness.massScale * context.staticSoftness.biasRate,
		staticMassScale:     context.staticSoftness.massScale,
		staticImpulseScale:  context.staticSoftness.impulseScale,
	}

	color := &context.graph.colors[block.colorIndex]
	constraints := color.wideMeshConstraints
	wideManifolds := color.wideMeshManifolds
	manifoldStarts := color.wideMeshManifoldStarts

	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		c := &constraints[i]
		mc := int(c.manifoldCount)
		mStart := manifoldStarts[i] - manifoldStarts[0]
		b3PushConstraintW4(c, wideManifolds[mStart:mStart+mc], mc, states, &params)
	}
}

func b3SolveContactsMeshWideW4(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	invH := context.invH

	color := &context.graph.colors[block.colorIndex]
	constraints := color.wideMeshConstraints
	wideManifolds := color.wideMeshManifolds
	manifoldStarts := color.wideMeshManifoldStarts

	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		c := &constraints[i]
		mc := int(c.manifoldCount)
		mStart := manifoldStarts[i] - manifoldStarts[0]
		b3SolveConstraintW4(c, wideManifolds[mStart:mStart+mc], mc, states, invH)
	}
}

func b3ApplyRestitutionMeshWideW4(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	invH := context.invH
	negRestitutionThreshold := -context.world.restitutionThreshold
	propagate := context.world.enableRestitutionPropagation

	color := &context.graph.colors[block.colorIndex]
	constraints := color.wideMeshConstraints
	wideManifolds := color.wideMeshManifolds
	manifoldStarts := color.wideMeshManifoldStarts

	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		c := &constraints[i]
		mc := int(c.manifoldCount)
		mStart := manifoldStarts[i] - manifoldStarts[0]
		b3ApplyRestitutionConstraintW4(c, wideManifolds[mStart:mStart+mc], mc, states, invH, negRestitutionThreshold, propagate)
	}
}

func b3StoreImpulsesMeshWideW4(block b3SolverBlock, context *b3StepContext, workerIndex int) {
	world := context.world
	taskContext := &world.taskContexts.data[workerIndex]
	hitEventBitSet := &taskContext.hitEventBitSet
	hasHitEvents := taskContext.hasHitEvents
	negHitThreshold := -world.hitEventThreshold

	constraints := context.wideMeshConstraints
	wideManifolds := context.wideMeshManifolds
	manifoldStarts := context.wideMeshManifoldStarts

	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		c := &constraints[i]
		mc := int(c.manifoldCount)
		mStart := manifoldStarts[i] - manifoldStarts[0]
		b3StoreConstraintImpulsesW4(c, wideManifolds[mStart:mStart+mc], mc, 0, negHitThreshold, hitEventBitSet, &hasHitEvents)
	}

	taskContext.hasHitEvents = hasHitEvents
}
