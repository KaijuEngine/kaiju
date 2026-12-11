// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// 8-wide contact solver (src/contact_solver_wide.inl with B3_SIMD_WIDTH = 8).

package box3d

import "unsafe"

func b3AddV2W8(a, b b3Vec2W8) b3Vec2W8 {
	return b3Vec2W8{X: b3AddW8(a.X, b.X), Y: b3AddW8(a.Y, b.Y)}
}

func b3MulMV2W8(m b3SymMatrix2W8, a b3Vec2W8) b3Vec2W8 {
	return b3Vec2W8{
		X: b3AddW8(b3MulW8(m.CXX, a.X), b3MulW8(m.CXY, a.Y)),
		Y: b3AddW8(b3MulW8(m.CXY, a.X), b3MulW8(m.CYY, a.Y)),
	}
}

func b3MulMVW8(m b3SymMatrix3W8, a b3Vec3W8) b3Vec3W8 {
	return b3Vec3W8{
		X: b3AddW8(b3MulW8(m.CXX, a.X), b3AddW8(b3MulW8(m.CXY, a.Y), b3MulW8(m.CXZ, a.Z))),
		Y: b3AddW8(b3MulW8(m.CXY, a.X), b3AddW8(b3MulW8(m.CYY, a.Y), b3MulW8(m.CYZ, a.Z))),
		Z: b3AddW8(b3MulW8(m.CXZ, a.X), b3AddW8(b3MulW8(m.CYZ, a.Y), b3MulW8(m.CZZ, a.Z))),
	}
}

func b3MulSubMVW8(a b3Vec3W8, m b3SymMatrix3W8, b b3Vec3W8) b3Vec3W8 {
	c := b3MulMVW8(m, b)
	return b3Vec3W8{b3SubW8(a.X, c.X), b3SubW8(a.Y, c.Y), b3SubW8(a.Z, c.Z)}
}

func b3MulAddMVW8(a b3Vec3W8, m b3SymMatrix3W8, b b3Vec3W8) b3Vec3W8 {
	c := b3MulMVW8(m, b)
	return b3Vec3W8{b3AddW8(a.X, c.X), b3AddW8(a.Y, c.Y), b3AddW8(a.Z, c.Z)}
}

func b3InvRotateVectorW8(q b3QuatW8, a b3Vec3W8) b3Vec3W8 {
	t := b3CrossW8(q.V, a)
	t = b3Vec3W8{b3AddW8(t.X, t.X), b3AddW8(t.Y, t.Y), b3AddW8(t.Z, t.Z)}
	u := b3CrossW8(q.V, t)
	return b3Vec3W8{
		X: b3AddW8(b3SubW8(a.X, b3MulW8(q.S, t.X)), u.X),
		Y: b3AddW8(b3SubW8(a.Y, b3MulW8(q.S, t.Y)), u.Y),
		Z: b3AddW8(b3SubW8(a.Z, b3MulW8(q.S, t.Z)), u.Z),
	}
}

func b3GetWideContactConstraintByteCountW8() int {
	return int(unsafe.Sizeof(b3ConvexConstraintWideW8{}))
}

func b3GetWideMeshConstraintByteCountW8() int {
	return int(unsafe.Sizeof(b3ContactConstraintWideW8{}))
}

func b3GetWideMeshManifoldByteCountW8() int {
	return int(unsafe.Sizeof(b3ContactManifoldWideW8{}))
}

func b3GatherBodiesW8(states []b3BodyState, indices *[b3SIMDWidth8]int32) b3BodyStateW8 {
	identity := b3IdentityBodyState
	var simdBody b3BodyStateW8
	for lane := 0; lane < b3SIMDWidth8; lane++ {
		s := identity
		if idx := indices[lane]; idx != 0 {
			s = states[idx-1]
		}
		simdBody.v.X[lane] = s.linearVelocity.X
		simdBody.v.Y[lane] = s.linearVelocity.Y
		simdBody.v.Z[lane] = s.linearVelocity.Z
		simdBody.w.X[lane] = s.angularVelocity.X
		simdBody.w.Y[lane] = s.angularVelocity.Y
		simdBody.w.Z[lane] = s.angularVelocity.Z
		simdBody.dp.X[lane] = s.deltaPosition.X
		simdBody.dp.Y[lane] = s.deltaPosition.Y
		simdBody.dp.Z[lane] = s.deltaPosition.Z
		simdBody.dq.V.X[lane] = s.deltaRotation.V.X
		simdBody.dq.V.Y[lane] = s.deltaRotation.V.Y
		simdBody.dq.V.Z[lane] = s.deltaRotation.V.Z
		simdBody.dq.S[lane] = s.deltaRotation.S
	}
	return simdBody
}

func b3ScatterBodiesW8(states []b3BodyState, indices *[b3SIMDWidth8]int32, simdBody *b3BodyStateW8) {
	for lane := 0; lane < b3SIMDWidth8; lane++ {
		idx := int(indices[lane]) - 1
		if idx != -1 && (states[idx].flags&b3DynamicFlag) != 0 {
			state := &states[idx]
			state.linearVelocity.X = simdBody.v.X[lane]
			state.linearVelocity.Y = simdBody.v.Y[lane]
			state.linearVelocity.Z = simdBody.v.Z[lane]
			state.angularVelocity.X = simdBody.w.X[lane]
			state.angularVelocity.Y = simdBody.w.Y[lane]
			state.angularVelocity.Z = simdBody.w.Z[lane]
		}
	}
}

func b3GatherInvInertiaW8(simLanes *[b3SIMDWidth8]*b3BodySim) b3SymMatrix3W8 {
	var m b3SymMatrix3W8
	for lane := 0; lane < b3SIMDWidth8; lane++ {
		inv := &simLanes[lane].invInertiaWorld
		m.CXX[lane] = inv.CX.X
		m.CXY[lane] = inv.CX.Y
		m.CXZ[lane] = inv.CX.Z
		m.CYY[lane] = inv.CY.Y
		m.CYZ[lane] = inv.CY.Z
		m.CZZ[lane] = inv.CZ.Z
	}
	return m
}

func b3AddSymW8(a, b b3SymMatrix3W8) b3SymMatrix3W8 {
	return b3SymMatrix3W8{
		CXX: b3AddW8(a.CXX, b.CXX),
		CXY: b3AddW8(a.CXY, b.CXY),
		CXZ: b3AddW8(a.CXZ, b.CXZ),
		CYY: b3AddW8(a.CYY, b.CYY),
		CYZ: b3AddW8(a.CYZ, b.CYZ),
		CZZ: b3AddW8(a.CZZ, b.CZZ),
	}
}

func b3InvertSymW8(m b3SymMatrix3W8) b3SymMatrix3W8 {
	cxx := b3SubW8(b3MulW8(m.CYY, m.CZZ), b3MulW8(m.CYZ, m.CYZ))
	cxy := b3SubW8(b3MulW8(m.CXZ, m.CYZ), b3MulW8(m.CXY, m.CZZ))
	cxz := b3SubW8(b3MulW8(m.CXY, m.CYZ), b3MulW8(m.CXZ, m.CYY))
	cyy := b3SubW8(b3MulW8(m.CXX, m.CZZ), b3MulW8(m.CXZ, m.CXZ))
	cyz := b3SubW8(b3MulW8(m.CXY, m.CXZ), b3MulW8(m.CXX, m.CYZ))
	czz := b3SubW8(b3MulW8(m.CXX, m.CYY), b3MulW8(m.CXY, m.CXY))

	det := b3AddW8(b3MulW8(m.CXX, cxx), b3AddW8(b3MulW8(m.CXY, cxy), b3MulW8(m.CXZ, cxz)))
	valid := b3GreaterThanW8(b3AbsW8(det), b3SplatW8(1000.0*fltMin))
	invDet := b3BlendW8(b3ZeroW8(), b3DivW8(b3SplatW8(1.0), det), valid)

	return b3SymMatrix3W8{
		CXX: b3MulW8(invDet, cxx),
		CXY: b3MulW8(invDet, cxy),
		CXZ: b3MulW8(invDet, cxz),
		CYY: b3MulW8(invDet, cyy),
		CYZ: b3MulW8(invDet, cyz),
		CZZ: b3MulW8(invDet, czz),
	}
}

func b3PerpW8(a b3Vec3W8) b3Vec3W8 {
	zero := b3ZeroW8()
	half := b3SplatW8(0.5)
	mask := b3OrW8(b3LessThanW8(a.X, b3NegW8(half)), b3GreaterThanW8(a.X, half))

	var p b3Vec3W8
	p.X = b3BlendW8(zero, a.Y, mask)
	p.Y = b3BlendW8(a.Z, b3NegW8(a.X), mask)
	p.Z = b3BlendW8(b3NegW8(a.Y), zero, mask)

	lengthSquared := b3DotW8(p, p)
	valid := b3GreaterThanW8(lengthSquared, b3SplatW8(1000.0*fltMin))
	s := b3BlendW8(zero, b3DivW8(b3SplatW8(1.0), b3SqrtW8(lengthSquared)), valid)
	return b3MulSVW8(s, p)
}

func b3IntsToFloatW8(v *[b3SIMDWidth8]int) b3FloatW8 {
	return b3SetW8(
		float32(v[0]), float32(v[1]), float32(v[2]), float32(v[3]),
		float32(v[4]), float32(v[5]), float32(v[6]), float32(v[7]),
	)
}

func b3PrepareConstraintW8(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8,
	contacts *[b3SIMDWidth8]*b3Contact, manifoldCount int, context *b3StepContext, warmStartScale b3FloatW8) bool {
	sims := context.sims
	states := context.states
	bodies := context.world.bodies.data

	zeroW := b3ZeroW8()
	oneW := b3SplatW8(1.0)
	twoW := b3SplatW8(2.0)
	invTau := b3SplatW8(float32(1.0) / SpeculativeDistance())
	minFrictionWeight := b3SplatW8(MinFrictionWeight)
	minDet := b3SplatW8(1000.0 * fltMin)
	separationLimit := b3SplatW8(b3ToiRigidSeparationLimit())
	toiRigidSeparation := b3ToiRigidSeparation()

	var contactLanes [b3SIMDWidth8]*b3Contact
	var simLanesA [b3SIMDWidth8]*b3BodySim
	var simLanesB [b3SIMDWidth8]*b3BodySim
	var manifoldCounts [b3SIMDWidth8]int
	hitEventLanes := 0
	var separationFloor b3FloatW8
	maxManifoldCount := 0

	for lane := 0; lane < b3SIMDWidth8; lane++ {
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

			simFlags := simLanesA[lane].flags | simLanesB[lane].flags
			if (simFlags & b3HadTimeOfImpact) != 0 {
				separationFloor[lane] = toiRigidSeparation
			} else {
				separationFloor[lane] = -fltMax
			}
			maxManifoldCount = MaxInt(maxManifoldCount, contact.manifoldCount)
		} else {
			c.indexA[lane] = 0
			c.indexB[lane] = 0
			manifoldCounts[lane] = 0

			contactLanes[lane] = &b3ZeroContact
			simLanesA[lane] = &b3ZeroBodySim
			simLanesB[lane] = &b3ZeroBodySim
			separationFloor[lane] = -fltMax
		}
	}

	b3Validate(maxManifoldCount == manifoldCount, "maxManifoldCount == manifoldCount")
	c.manifoldCount = int32(manifoldCount)

	var mA, mB b3FloatW8
	var tangentVelocity b3Vec3W8
	for lane := 0; lane < b3SIMDWidth8; lane++ {
		mA[lane] = simLanesA[lane].invMass
		mB[lane] = simLanesB[lane].invMass
		c.friction[lane] = contactLanes[lane].friction
		c.rollingResistance[lane] = contactLanes[lane].rollingResistance
		c.restitution[lane] = contactLanes[lane].restitution
		tangentVelocity.X[lane] = contactLanes[lane].tangentVelocity.X
		tangentVelocity.Y[lane] = contactLanes[lane].tangentVelocity.Y
		tangentVelocity.Z[lane] = contactLanes[lane].tangentVelocity.Z
	}
	iA := b3GatherInvInertiaW8(&simLanesA)
	iB := b3GatherInvInertiaW8(&simLanesB)
	c.invMassA = mA
	c.invMassB = mB
	c.invIA = iA
	c.invIB = iB

	invIAB := b3AddSymW8(iA, iB)
	if !b3AllZeroW8(c.rollingResistance) {
		c.rollingMass = b3InvertSymW8(invIAB)
	} else {
		c.rollingMass = b3SymMatrix3W8{}
	}

	rollingResistanceMask := b3GreaterThanW8(c.rollingResistance, zeroW)

	for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
		cm := &manifolds[manifoldIndex]

		var manifoldLanes [b3SIMDWidth8]*Manifold
		var activeLanes [b3SIMDWidth8]int
		var pointCounts [b3SIMDWidth8]int
		pointCount := 0
		for lane := 0; lane < b3SIMDWidth8; lane++ {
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
		cm.rollingMask = b3AndW8(rollingResistanceMask, b3GreaterThanW8(b3IntsToFloatW8(&activeLanes), zeroW))

		var normal, frictionImpulse, rollingImpulse b3Vec3W8
		var twistImpulse b3FloatW8
		for lane := 0; lane < b3SIMDWidth8; lane++ {
			ml := manifoldLanes[lane]
			normal.X[lane] = ml.Normal.X
			normal.Y[lane] = ml.Normal.Y
			normal.Z[lane] = ml.Normal.Z
			twistImpulse[lane] = ml.TwistImpulse
			frictionImpulse.X[lane] = ml.FrictionImpulse.X
			frictionImpulse.Y[lane] = ml.FrictionImpulse.Y
			frictionImpulse.Z[lane] = ml.FrictionImpulse.Z
			rollingImpulse.X[lane] = ml.RollingImpulse.X
			rollingImpulse.Y[lane] = ml.RollingImpulse.Y
			rollingImpulse.Z[lane] = ml.RollingImpulse.Z
		}

		tangent1 := b3PerpW8(normal)
		tangent2 := b3CrossW8(tangent1, normal)
		cm.normal = normal
		cm.tangent1 = tangent1
		cm.tangent2 = tangent2
		cm.tangentVelocity1 = b3DotW8(tangentVelocity, tangent1)
		cm.tangentVelocity2 = b3DotW8(tangentVelocity, tangent2)

		cm.twistImpulse = b3MulW8(warmStartScale, twistImpulse)
		cm.rollingImpulse.X = b3BlendW8(zeroW, b3MulW8(warmStartScale, rollingImpulse.X), cm.rollingMask)
		cm.rollingImpulse.Y = b3BlendW8(zeroW, b3MulW8(warmStartScale, rollingImpulse.Y), cm.rollingMask)
		cm.rollingImpulse.Z = b3BlendW8(zeroW, b3MulW8(warmStartScale, rollingImpulse.Z), cm.rollingMask)
		cm.frictionImpulse.X = b3MulW8(warmStartScale, b3DotW8(frictionImpulse, tangent1))
		cm.frictionImpulse.Y = b3MulW8(warmStartScale, b3DotW8(frictionImpulse, tangent2))

		pointCountW := b3IntsToFloatW8(&pointCounts)

		centerA := b3Vec3W8{}
		centerB := b3Vec3W8{}
		totalFrictionWeight := zeroW

		for pointIndex := 0; pointIndex < pointCount; pointIndex++ {
			cp := &cm.points[pointIndex]
			pointMask := b3GreaterThanW8(pointCountW, b3SplatW8(float32(pointIndex)))

			var rA, rB b3Vec3W8
			var separation, normalImpulse b3FloatW8
			for lane := 0; lane < b3SIMDWidth8; lane++ {
				pt := &manifoldLanes[lane].Points[pointIndex]
				rA.X[lane] = pt.AnchorA.X
				rA.Y[lane] = pt.AnchorA.Y
				rA.Z[lane] = pt.AnchorA.Z
				rB.X[lane] = pt.AnchorB.X
				rB.Y[lane] = pt.AnchorB.Y
				rB.Z[lane] = pt.AnchorB.Z
				separation[lane] = pt.Separation
				normalImpulse[lane] = pt.NormalImpulse
			}

			rA.X = b3BlendW8(zeroW, rA.X, pointMask)
			rA.Y = b3BlendW8(zeroW, rA.Y, pointMask)
			rA.Z = b3BlendW8(zeroW, rA.Z, pointMask)
			rB.X = b3BlendW8(zeroW, rB.X, pointMask)
			rB.Y = b3BlendW8(zeroW, rB.Y, pointMask)
			rB.Z = b3BlendW8(zeroW, rB.Z, pointMask)
			separation = b3BlendW8(zeroW, separation, pointMask)
			normalImpulse = b3BlendW8(zeroW, normalImpulse, pointMask)

			weight := b3MinW8(b3MaxW8(b3SubW8(twoW, b3MulW8(separation, invTau)), minFrictionWeight), oneW)
			weight = b3BlendW8(zeroW, weight, pointMask)
			centerA = b3MulAddSVW8(centerA, weight, rA)
			centerB = b3MulAddSVW8(centerB, weight, rB)
			totalFrictionWeight = b3AddW8(totalFrictionWeight, weight)

			cp.anchorAs = rA
			cp.anchorBs = rB
			liftMask := b3GreaterThanW8(separation, separationLimit)
			lifted := b3BlendW8(separation, b3MaxW8(separation, separationFloor), liftMask)
			cp.baseSeparations = b3SubW8(lifted, b3DotW8(b3SubVW8(rB, rA), normal))
			cp.normalImpulses = b3MulW8(warmStartScale, normalImpulse)
			cp.totalNormalImpulses = zeroW
			cp.relativeVelocities = zeroW
			cp.restitutionImpulses = zeroW

			rnA := b3CrossW8(rA, normal)
			rnB := b3CrossW8(rB, normal)
			kNormal := b3AddW8(mA, mB)
			kNormal = b3AddW8(kNormal, b3DotW8(rnA, b3MulMVW8(iA, rnA)))
			kNormal = b3AddW8(kNormal, b3DotW8(rnB, b3MulMVW8(iB, rnB)))
			valid := b3AndW8(b3GreaterThanW8(kNormal, zeroW), pointMask)
			cp.normalMasses = b3BlendW8(zeroW, b3DivW8(oneW, kNormal), valid)
		}

		frictionValid := b3GreaterThanW8(totalFrictionWeight, zeroW)
		invWeight := b3BlendW8(zeroW, b3DivW8(oneW, totalFrictionWeight), frictionValid)
		centerA = b3MulSVW8(invWeight, centerA)
		centerB = b3MulSVW8(invWeight, centerB)
		cm.centerA = centerA
		cm.centerB = centerB

		for pointIndex := 0; pointIndex < pointCount; pointIndex++ {
			cp := &cm.points[pointIndex]
			pointMask := b3GreaterThanW8(pointCountW, b3SplatW8(float32(pointIndex)))
			d := b3SubVW8(cp.anchorAs, centerA)
			cp.leverArms = b3BlendW8(zeroW, b3SqrtW8(b3DotW8(d, d)), pointMask)
		}

		{
			rtA1 := b3CrossW8(centerA, tangent1)
			rtA2 := b3CrossW8(centerA, tangent2)
			rtB1 := b3CrossW8(centerB, tangent1)
			rtB2 := b3CrossW8(centerB, tangent2)
			iArtA1 := b3MulMVW8(iA, rtA1)
			iArtA2 := b3MulMVW8(iA, rtA2)
			iBrtB1 := b3MulMVW8(iB, rtB1)
			iBrtB2 := b3MulMVW8(iB, rtB2)

			kxx := b3AddW8(b3AddW8(b3AddW8(mA, mB), b3DotW8(rtA1, iArtA1)), b3DotW8(rtB1, iBrtB1))
			kyy := b3AddW8(b3AddW8(b3AddW8(mA, mB), b3DotW8(rtA2, iArtA2)), b3DotW8(rtB2, iBrtB2))
			kxy := b3AddW8(b3DotW8(rtA1, iArtA2), b3DotW8(rtB1, iBrtB2))

			det := b3SubW8(b3MulW8(kxx, kyy), b3MulW8(kxy, kxy))
			valid := b3AndW8(b3GreaterThanW8(b3AbsW8(det), minDet), frictionValid)
			invDet := b3BlendW8(zeroW, b3DivW8(oneW, det), valid)
			cm.tangentMass.CXX = b3MulW8(invDet, kyy)
			cm.tangentMass.CXY = b3NegW8(b3MulW8(invDet, kxy))
			cm.tangentMass.CYY = b3MulW8(invDet, kxx)
		}

		{
			kTwist := b3DotW8(normal, b3MulMVW8(invIAB, normal))
			cm.twistMass = b3BlendW8(zeroW, b3DivW8(oneW, kTwist), b3GreaterThanW8(kTwist, zeroW))
		}
	}

	haveRestitution := b3AnyTrueW8(b3GreaterThanW8(c.restitution, zeroW))
	if hitEventLanes != 0 || haveRestitution {
		bA := b3GatherBodiesW8(states, &c.indexA)
		bB := b3GatherBodiesW8(states, &c.indexB)

		for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
			cm := &manifolds[manifoldIndex]

			for pointIndex := 0; pointIndex < int(cm.pointCount); pointIndex++ {
				cp := &cm.points[pointIndex]

				vrA := b3AddVW8(bA.v, b3CrossW8(bA.w, cp.anchorAs))
				vrB := b3AddVW8(bB.v, b3CrossW8(bB.w, cp.anchorBs))
				vn := b3DotW8(cm.normal, b3SubVW8(vrB, vrA))
				cp.relativeVelocities = vn

				if hitEventLanes != 0 {
					for lane := 0; lane < b3SIMDWidth8; lane++ {
						if (hitEventLanes&(1<<lane)) == 0 || manifoldIndex >= manifoldCounts[lane] {
							continue
						}

						manifold := &c.contacts[lane].manifolds[manifoldIndex]
						if pointIndex < manifold.PointCount {
							manifold.Points[pointIndex].NormalVelocity = vn[lane]
						}
					}
				}
			}
		}
	}

	return haveRestitution
}

func b3PrepareContactsConvexW8(block b3SolverBlock, context *b3StepContext) {
	world := context.world
	spans := &context.widePrepareSpans
	wideBase := context.wideConstraintsW8
	warmStartScale := b3ZeroW8()
	if world.enableWarmStarting {
		warmStartScale = b3SplatW8(1.0)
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
		contactIds := spans[colorIndex].contacts

		for ; wideIndex < colorWideEndIndex; wideIndex++ {
			cc := &wideBase[wideIndex]
			localWideIndex := wideIndex - colorWideStart

			var contacts [b3SIMDWidth8]*b3Contact
			for lane := 0; lane < b3SIMDWidth8; lane++ {
				contactIndex := b3SIMDWidth8*localWideIndex + lane
				if contactIndex < colorContactCount {
					contacts[lane] = &world.contacts.data[contactIds[contactIndex]]
					b3Assert(contacts[lane].manifoldCount == 1, "convex contact manifoldCount == 1")
				} else {
					contacts[lane] = nil
				}
			}

			haveRestitution := b3PrepareConstraintW8(&cc.base, unsafe.Slice(&cc.manifold, 1), &contacts, 1, context, warmStartScale)
			anyRestitution = anyRestitution || haveRestitution
		}

		colorIndex += 1
	}

	if anyRestitution {
		context.anyRestitution.Store(1)
	}
}

func b3PrepareContactsMeshWideW8(block b3SolverBlock, context *b3StepContext) {
	world := context.world
	spans := &context.meshPrepareSpans
	wideBase := context.wideMeshConstraintsW8
	wideManifolds := context.wideMeshManifoldsW8
	manifoldStarts := context.wideMeshManifoldStarts
	warmStartScale := b3ZeroW8()
	if world.enableWarmStarting {
		warmStartScale = b3SplatW8(1.0)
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
		order := spans[colorIndex].order

		for ; wideIndex < colorWideEndIndex; wideIndex++ {
			c := &wideBase[wideIndex]
			mStart := manifoldStarts[wideIndex] - manifoldStarts[0]
			manifoldCount := manifoldStarts[wideIndex+1] - manifoldStarts[wideIndex]
			manifolds := wideManifolds[mStart : mStart+manifoldCount]
			localWideIndex := wideIndex - colorWideStart

			var contacts [b3SIMDWidth8]*b3Contact
			for lane := 0; lane < b3SIMDWidth8; lane++ {
				contactIndex := b3SIMDWidth8*localWideIndex + lane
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

			haveRestitution := b3PrepareConstraintW8(c, manifolds, &contacts, manifoldCount, context, warmStartScale)
			anyRestitution = anyRestitution || haveRestitution
		}

		colorIndex += 1
	}

	if anyRestitution {
		context.anyRestitution.Store(1)
	}
}

func b3WarmStartConstraintW8Scalar(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8, manifoldCount int, states []b3BodyState) {
	zeroW := b3ZeroW8()
	anyRolling := !b3AllZeroW8(c.rollingResistance)

	linearImpulse := b3Vec3W8{}
	angularImpulseA := b3Vec3W8{}
	angularImpulseB := b3Vec3W8{}

	for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
		cm := &manifolds[manifoldIndex]

		totalNormalImpulse := zeroW
		momentA := b3Vec3W8{}
		momentB := b3Vec3W8{}

		for pointIndex := 0; pointIndex < int(cm.pointCount); pointIndex++ {
			cp := &cm.points[pointIndex]
			normalImpulse := cp.normalImpulses
			totalNormalImpulse = b3AddW8(totalNormalImpulse, normalImpulse)
			momentA = b3MulAddSVW8(momentA, normalImpulse, cp.anchorAs)
			momentB = b3MulAddSVW8(momentB, normalImpulse, cp.anchorBs)
		}

		normal := cm.normal
		frictionImpulse := b3MulSVW8(cm.frictionImpulse.X, cm.tangent1)
		frictionImpulse = b3MulAddSVW8(frictionImpulse, cm.frictionImpulse.Y, cm.tangent2)

		linear := b3MulAddSVW8(frictionImpulse, totalNormalImpulse, normal)

		twistImpulse := b3MulSVW8(cm.twistImpulse, normal)
		angularA := b3AddVW8(b3AddVW8(b3CrossW8(momentA, normal), b3CrossW8(cm.centerA, frictionImpulse)), twistImpulse)
		angularB := b3AddVW8(b3AddVW8(b3CrossW8(momentB, normal), b3CrossW8(cm.centerB, frictionImpulse)), twistImpulse)

		if anyRolling {
			angularA = b3AddVW8(angularA, cm.rollingImpulse)
			angularB = b3AddVW8(angularB, cm.rollingImpulse)
		}

		linearImpulse = b3AddVW8(linearImpulse, linear)
		angularImpulseA = b3AddVW8(angularImpulseA, angularA)
		angularImpulseB = b3AddVW8(angularImpulseB, angularB)
	}

	bA := b3GatherBodiesW8(states, &c.indexA)
	bB := b3GatherBodiesW8(states, &c.indexB)

	bA.w = b3MulSubMVW8(bA.w, c.invIA, angularImpulseA)
	bA.v = b3MulSubSVW8(bA.v, c.invMassA, linearImpulse)
	bB.w = b3MulAddMVW8(bB.w, c.invIB, angularImpulseB)
	bB.v = b3MulAddSVW8(bB.v, c.invMassB, linearImpulse)

	b3ScatterBodiesW8(states, &c.indexA, &bA)
	b3ScatterBodiesW8(states, &c.indexB, &bB)
}

func b3PushConstraintW8Scalar(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8, manifoldCount int,
	states []b3BodyState, p *b3PushParams) {
	invH := b3SplatW8(p.invH)
	contactSpeed := b3SplatW8(p.contactSpeed)
	dynamicBiasRate := b3SplatW8(p.dynamicBiasRate)
	dynamicMassScale := b3SplatW8(p.dynamicMassScale)
	dynamicImpulseScale := b3SplatW8(p.dynamicImpulseScale)
	staticBiasRate := b3SplatW8(p.staticBiasRate)
	staticMassScale := b3SplatW8(p.staticMassScale)
	staticImpulseScale := b3SplatW8(p.staticImpulseScale)

	oneW := b3SplatW8(1.0)
	zeroW := b3ZeroW8()

	bA := b3GatherBodiesW8(states, &c.indexA)
	bB := b3GatherBodiesW8(states, &c.indexB)

	softMask := b3SoftMaskW8(c.indexA[:], c.indexB[:])
	biasRate := b3BlendW8(dynamicBiasRate, staticBiasRate, softMask)
	massScale := b3BlendW8(dynamicMassScale, staticMassScale, softMask)
	impulseScale := b3BlendW8(dynamicImpulseScale, staticImpulseScale, softMask)

	dp := b3SubVW8(bB.dp, bA.dp)
	invMass := b3AddW8(c.invMassA, c.invMassB)

	for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
		cm := &manifolds[manifoldIndex]

		normalSeparation := b3DotW8(cm.normal, dp)
		normalA := b3InvRotateVectorW8(bA.dq, cm.normal)
		normalB := b3InvRotateVectorW8(bB.dq, cm.normal)

		linearNormalVelocity := b3DotW8(cm.normal, b3SubVW8(bB.v, bA.v))
		manifoldImpulse := zeroW

		for pointIndex := 0; pointIndex < int(cm.pointCount); pointIndex++ {
			cp := &cm.points[pointIndex]

			rA := cp.anchorAs
			rB := cp.anchorBs

			s := b3AddW8(b3AddW8(normalSeparation, b3SubW8(b3DotW8(normalB, rB), b3DotW8(normalA, rA))),
				cp.baseSeparations)

			separated := b3GreaterThanW8(s, zeroW)
			specBias := b3MulW8(s, invH)
			overlapBias := b3MaxW8(b3MulW8(biasRate, s), contactSpeed)
			velocityBias := b3BlendW8(overlapBias, specBias, separated)

			pointMassScale := b3BlendW8(massScale, oneW, separated)
			pointImpulseScale := b3BlendW8(impulseScale, zeroW, separated)

			uA := b3CrossW8(rA, cm.normal)
			uB := b3CrossW8(rB, cm.normal)
			gA := b3MulMVW8(c.invIA, uA)
			gB := b3MulMVW8(c.invIB, uB)

			vn := b3AddW8(linearNormalVelocity, b3SubW8(b3DotW8(uB, bB.w), b3DotW8(uA, bA.w)))

			negImpulse := b3AddW8(b3MulW8(cp.normalMasses, b3AddW8(b3MulW8(pointMassScale, vn), velocityBias)),
				b3MulW8(pointImpulseScale, cp.normalImpulses))
			impulse := b3MaxW8(b3NegW8(negImpulse), b3NegW8(cp.normalImpulses))
			cp.normalImpulses = b3AddW8(cp.normalImpulses, impulse)

			linearNormalVelocity = b3MulAddW8(linearNormalVelocity, invMass, impulse)
			manifoldImpulse = b3AddW8(manifoldImpulse, impulse)
			bA.w = b3MulSubSVW8(bA.w, impulse, gA)
			bB.w = b3MulAddSVW8(bB.w, impulse, gB)
		}

		P := b3MulSVW8(manifoldImpulse, cm.normal)
		bA.v = b3MulSubSVW8(bA.v, c.invMassA, P)
		bB.v = b3MulAddSVW8(bB.v, c.invMassB, P)
	}

	b3ScatterBodiesW8(states, &c.indexA, &bA)
	b3ScatterBodiesW8(states, &c.indexB, &bB)
}

func b3SolveConstraintW8Scalar(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8, manifoldCount int,
	states []b3BodyState, invHScalar float32) {
	invH := b3SplatW8(invHScalar)
	oneW := b3SplatW8(1.0)
	zeroW := b3ZeroW8()
	epsilonW := b3SplatW8(fltEps)

	bA := b3GatherBodiesW8(states, &c.indexA)
	bB := b3GatherBodiesW8(states, &c.indexB)

	anyRolling := !b3AllZeroW8(c.rollingResistance)
	dp := b3SubVW8(bB.dp, bA.dp)
	invMass := b3AddW8(c.invMassA, c.invMassB)

	for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
		cm := &manifolds[manifoldIndex]

		normalSeparation := b3DotW8(cm.normal, dp)
		normalA := b3InvRotateVectorW8(bA.dq, cm.normal)
		normalB := b3InvRotateVectorW8(bB.dq, cm.normal)

		dv := b3SubVW8(bB.v, bA.v)
		linearNormalVelocity := b3DotW8(cm.normal, dv)
		linearTangentVelocity1 := b3SubW8(b3DotW8(cm.tangent1, dv), cm.tangentVelocity1)
		linearTangentVelocity2 := b3SubW8(b3DotW8(cm.tangent2, dv), cm.tangentVelocity2)
		manifoldImpulse := zeroW

		totalNormalImpulse := zeroW
		totalTwistLimit := zeroW

		for pointIndex := 0; pointIndex < int(cm.pointCount); pointIndex++ {
			cp := &cm.points[pointIndex]

			rA := cp.anchorAs
			rB := cp.anchorBs

			s := b3AddW8(b3AddW8(normalSeparation, b3SubW8(b3DotW8(normalB, rB), b3DotW8(normalA, rA))),
				cp.baseSeparations)

			velocityBias := b3MaxW8(zeroW, b3MulW8(s, invH))

			uA := b3CrossW8(rA, cm.normal)
			uB := b3CrossW8(rB, cm.normal)
			gA := b3MulMVW8(c.invIA, uA)
			gB := b3MulMVW8(c.invIB, uB)

			vn := b3AddW8(linearNormalVelocity, b3SubW8(b3DotW8(uB, bB.w), b3DotW8(uA, bA.w)))

			negImpulse := b3MulW8(cp.normalMasses, b3AddW8(vn, velocityBias))
			impulse := b3MaxW8(b3NegW8(negImpulse), b3NegW8(cp.normalImpulses))
			newImpulse := b3AddW8(cp.normalImpulses, impulse)
			cp.normalImpulses = newImpulse
			cp.totalNormalImpulses = b3AddW8(cp.totalNormalImpulses, newImpulse)
			totalNormalImpulse = b3AddW8(totalNormalImpulse, newImpulse)
			totalTwistLimit = b3AddW8(totalTwistLimit, b3MulW8(cp.leverArms, newImpulse))

			linearNormalVelocity = b3MulAddW8(linearNormalVelocity, invMass, impulse)
			manifoldImpulse = b3AddW8(manifoldImpulse, impulse)
			bA.w = b3MulSubSVW8(bA.w, impulse, gA)
			bB.w = b3MulAddSVW8(bB.w, impulse, gB)
		}

		if anyRolling {
			deltaImpulse := b3MulMVW8(c.rollingMass, b3SubVW8(bA.w, bB.w))
			oldImpulse := cm.rollingImpulse
			cm.rollingImpulse = b3AddVW8(oldImpulse, deltaImpulse)

			maxImpulse := b3MulW8(c.rollingResistance, totalNormalImpulse)
			lengthSquared := b3DotW8(cm.rollingImpulse, cm.rollingImpulse)

			mask := b3GreaterThanW8(lengthSquared, b3MulAddW8(epsilonW, maxImpulse, maxImpulse))
			normalize := b3DivW8(maxImpulse, b3AddW8(b3SqrtW8(lengthSquared), epsilonW))
			scale := b3BlendW8(oneW, normalize, mask)

			scaledImpulse := b3MulSVW8(scale, cm.rollingImpulse)
			cm.rollingImpulse.X = b3BlendW8(zeroW, scaledImpulse.X, cm.rollingMask)
			cm.rollingImpulse.Y = b3BlendW8(zeroW, scaledImpulse.Y, cm.rollingMask)
			cm.rollingImpulse.Z = b3BlendW8(zeroW, scaledImpulse.Z, cm.rollingMask)

			deltaImpulse = b3SubVW8(cm.rollingImpulse, oldImpulse)

			bA.w = b3MulSubMVW8(bA.w, c.invIA, deltaImpulse)
			bB.w = b3MulAddMVW8(bB.w, c.invIB, deltaImpulse)
		}

		{
			twistSpeed := b3DotW8(cm.normal, b3SubVW8(bB.w, bA.w))
			maxLambda := b3MulW8(c.friction, totalTwistLimit)
			oldImpulse := cm.twistImpulse
			impulse := b3NegW8(b3MulW8(cm.twistMass, twistSpeed))
			impulse = b3MaxW8(b3SubW8(b3NegW8(maxLambda), oldImpulse), b3MinW8(impulse, b3SubW8(maxLambda, oldImpulse)))
			cm.twistImpulse = b3AddW8(oldImpulse, impulse)

			bA.w = b3MulSubSVW8(bA.w, impulse, b3MulMVW8(c.invIA, cm.normal))
			bB.w = b3MulAddSVW8(bB.w, impulse, b3MulMVW8(c.invIB, cm.normal))
		}

		{
			tangent1 := cm.tangent1
			tangent2 := cm.tangent2
			rA := cm.centerA
			rB := cm.centerB

			angularRelativeVelocity := b3SubVW8(b3CrossW8(bB.w, rB), b3CrossW8(bA.w, rA))

			vt := b3Vec2W8{
				X: b3AddW8(linearTangentVelocity1, b3DotW8(angularRelativeVelocity, tangent1)),
				Y: b3AddW8(linearTangentVelocity2, b3DotW8(angularRelativeVelocity, tangent2)),
			}

			deltaImpulse := b3MulMV2W8(cm.tangentMass, vt)
			deltaImpulse = b3Vec2W8{X: b3NegW8(deltaImpulse.X), Y: b3NegW8(deltaImpulse.Y)}
			newImpulse := b3AddV2W8(cm.frictionImpulse, deltaImpulse)

			maxImpulse := b3MulW8(c.friction, totalNormalImpulse)
			lengthSquared := b3AddW8(b3MulW8(newImpulse.X, newImpulse.X), b3MulW8(newImpulse.Y, newImpulse.Y))
			mask := b3GreaterThanW8(lengthSquared, b3MulW8(maxImpulse, maxImpulse))

			normalize := b3DivW8(maxImpulse, b3AddW8(b3SqrtW8(lengthSquared), epsilonW))
			scale := b3BlendW8(oneW, normalize, mask)
			newImpulse = b3Vec2W8{
				X: b3MulW8(scale, newImpulse.X),
				Y: b3MulW8(scale, newImpulse.Y),
			}

			deltaImpulse = b3Vec2W8{
				X: b3SubW8(newImpulse.X, cm.frictionImpulse.X),
				Y: b3SubW8(newImpulse.Y, cm.frictionImpulse.Y),
			}

			cm.frictionImpulse = newImpulse

			P := b3AddVW8(b3MulSVW8(deltaImpulse.X, tangent1), b3MulSVW8(deltaImpulse.Y, tangent2))
			bA.w = b3MulSubMVW8(bA.w, c.invIA, b3CrossW8(rA, P))
			bB.w = b3MulAddMVW8(bB.w, c.invIB, b3CrossW8(rB, P))

			P = b3MulAddSVW8(P, manifoldImpulse, cm.normal)
			bA.v = b3MulSubSVW8(bA.v, c.invMassA, P)
			bB.v = b3MulAddSVW8(bB.v, c.invMassB, P)
		}
	}

	b3ScatterBodiesW8(states, &c.indexA, &bA)
	b3ScatterBodiesW8(states, &c.indexB, &bB)
}

func b3ApplyRestitutionConstraintW8Scalar(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8, manifoldCount int,
	states []b3BodyState, invHScalar, negRestitutionThresholdScalar float32, propagate bool) {
	if !propagate && b3AllZeroW8(c.restitution) {
		return
	}

	invH := b3SplatW8(invHScalar)
	negRestitutionThreshold := b3SplatW8(negRestitutionThresholdScalar)
	zeroW := b3ZeroW8()

	bA := b3GatherBodiesW8(states, &c.indexA)
	bB := b3GatherBodiesW8(states, &c.indexB)

	restitutionMask := b3GreaterThanW8(c.restitution, zeroW)
	dp := b3SubVW8(bB.dp, bA.dp)

	for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
		cm := &manifolds[manifoldIndex]

		normalSeparation := b3DotW8(cm.normal, dp)
		normalA := b3InvRotateVectorW8(bA.dq, cm.normal)
		normalB := b3InvRotateVectorW8(bB.dq, cm.normal)

		for pointIndex := 0; pointIndex < int(cm.pointCount); pointIndex++ {
			cp := &cm.points[pointIndex]

			rA := cp.anchorAs
			rB := cp.anchorBs

			s := b3AddW8(b3AddW8(normalSeparation, b3SubW8(b3DotW8(normalB, rB), b3DotW8(normalA, rA))),
				cp.baseSeparations)

			normalMass := cp.normalMasses
			if !propagate {
				normalMass = b3BlendW8(zeroW, cp.normalMasses, restitutionMask)
			}

			compressionImpulse := b3SubW8(cp.totalNormalImpulses, cp.restitutionImpulses)
			armed := b3AndW8(b3AndW8(restitutionMask, b3LessThanW8(cp.relativeVelocities, negRestitutionThreshold)),
				b3GreaterThanW8(compressionImpulse, zeroW))

			specBias := b3MaxW8(zeroW, b3MulW8(s, invH))
			velocityBias := b3BlendW8(specBias, b3MulW8(c.restitution, cp.relativeVelocities), armed)

			vrA := b3AddVW8(bA.v, b3CrossW8(bA.w, rA))
			vrB := b3AddVW8(bB.v, b3CrossW8(bB.w, rB))
			vn := b3DotW8(b3SubVW8(vrB, vrA), cm.normal)

			negImpulse := b3MulW8(normalMass, b3AddW8(vn, velocityBias))

			newImpulse := b3MaxW8(b3SubW8(cp.normalImpulses, negImpulse), zeroW)
			impulse := b3SubW8(newImpulse, cp.normalImpulses)

			approachImpulse := b3MinW8(b3MaxW8(b3NegW8(b3MulW8(normalMass, vn)), zeroW), b3MaxW8(impulse, zeroW))
			allowance := b3SubW8(b3MulW8(c.restitution, b3AddW8(compressionImpulse, approachImpulse)), cp.restitutionImpulses)
			maxImpulse := b3AddW8(approachImpulse, b3MaxW8(allowance, zeroW))
			impulse = b3BlendW8(impulse, b3MinW8(impulse, maxImpulse), armed)

			cp.normalImpulses = b3AddW8(cp.normalImpulses, impulse)
			cp.restitutionImpulses = b3AddW8(cp.restitutionImpulses, b3SubW8(impulse, approachImpulse))
			cp.totalNormalImpulses = b3AddW8(cp.totalNormalImpulses, impulse)

			P := b3MulSVW8(impulse, cm.normal)
			bA.w = b3MulSubMVW8(bA.w, c.invIA, b3CrossW8(rA, P))
			bA.v = b3MulSubSVW8(bA.v, c.invMassA, P)
			bB.w = b3MulAddMVW8(bB.w, c.invIB, b3CrossW8(rB, P))
			bB.v = b3MulAddSVW8(bB.v, c.invMassB, P)
		}
	}

	b3ScatterBodiesW8(states, &c.indexA, &bA)
	b3ScatterBodiesW8(states, &c.indexB, &bB)
}

func b3StoreConstraintImpulsesW8(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8,
	manifoldCount, fixedManifoldCount int, negHitThreshold float32, hitEventBitSet *b3BitSet, hasHitEvents *bool) {
	for lane := 0; lane < b3SIMDWidth8; lane++ {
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

			f1 := cm.frictionImpulse.X[lane]
			f2 := cm.frictionImpulse.Y[lane]
			m.FrictionImpulse = Vec3{
				X: float32(f1*cm.tangent1.X[lane]) + float32(f2*cm.tangent2.X[lane]),
				Y: float32(f1*cm.tangent1.Y[lane]) + float32(f2*cm.tangent2.Y[lane]),
				Z: float32(f1*cm.tangent1.Z[lane]) + float32(f2*cm.tangent2.Z[lane]),
			}
			m.TwistImpulse = cm.twistImpulse[lane]
			m.RollingImpulse = Vec3{
				X: cm.rollingImpulse.X[lane],
				Y: cm.rollingImpulse.Y[lane],
				Z: cm.rollingImpulse.Z[lane],
			}

			pointCount := m.PointCount
			b3Assert(pointCount <= int(cm.pointCount), "pointCount <= cm.pointCount")
			for pointIndex := 0; pointIndex < pointCount; pointIndex++ {
				cp := &cm.points[pointIndex]
				mp := &m.Points[pointIndex]
				mp.NormalImpulse = cp.normalImpulses[lane]
				mp.TotalNormalImpulse = cp.totalNormalImpulses[lane]
			}
		}

		if (contact.flags & b3SimEnableHitEvent) != 0 {
			flagged := false
			for manifoldIndex := 0; manifoldIndex < laneManifoldCount && !flagged; manifoldIndex++ {
				m := &contact.manifolds[manifoldIndex]
				for pointIndex := 0; pointIndex < m.PointCount; pointIndex++ {
					mp := &m.Points[pointIndex]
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

func b3WarmStartContactsConvexW8(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	constraints := context.graph.colors[block.colorIndex].wideConstraintsW8
	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		cc := &constraints[i]
		b3WarmStartConstraintW8(&cc.base, unsafe.Slice(&cc.manifold, 1), 1, states)
	}
}

func b3PushContactsConvexW8(block b3SolverBlock, context *b3StepContext) {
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
	constraints := context.graph.colors[block.colorIndex].wideConstraintsW8
	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		cc := &constraints[i]
		b3PushConstraintW8(&cc.base, unsafe.Slice(&cc.manifold, 1), 1, states, &params)
	}
}

func b3SolveContactsConvexW8(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	invH := context.invH
	constraints := context.graph.colors[block.colorIndex].wideConstraintsW8
	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		cc := &constraints[i]
		b3SolveConstraintW8(&cc.base, unsafe.Slice(&cc.manifold, 1), 1, states, invH)
	}
}

func b3ApplyRestitutionConvexW8(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	invH := context.invH
	negRestitutionThreshold := -context.world.restitutionThreshold
	propagate := context.world.enableRestitutionPropagation

	constraints := context.graph.colors[block.colorIndex].wideConstraintsW8
	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		cc := &constraints[i]
		b3ApplyRestitutionConstraintW8(&cc.base, unsafe.Slice(&cc.manifold, 1), 1, states, invH, negRestitutionThreshold, propagate)
	}
}

func b3StoreImpulsesConvexW8(block b3SolverBlock, context *b3StepContext, workerIndex int) {
	world := context.world
	taskContext := &world.taskContexts.data[workerIndex]
	hitEventBitSet := &taskContext.hitEventBitSet
	hasHitEvents := taskContext.hasHitEvents
	negHitThreshold := -world.hitEventThreshold

	constraints := context.wideConstraintsW8
	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		cc := &constraints[i]
		b3StoreConstraintImpulsesW8(&cc.base, unsafe.Slice(&cc.manifold, 1), 1, 1, negHitThreshold, hitEventBitSet, &hasHitEvents)
	}

	taskContext.hasHitEvents = hasHitEvents
}

func b3WarmStartContactsMeshWideW8(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	color := &context.graph.colors[block.colorIndex]
	constraints := color.wideMeshConstraintsW8
	wideManifolds := color.wideMeshManifoldsW8
	manifoldStarts := color.wideMeshManifoldStarts

	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		c := &constraints[i]
		mc := int(c.manifoldCount)
		mStart := manifoldStarts[i] - manifoldStarts[0]
		b3WarmStartConstraintW8(c, wideManifolds[mStart:mStart+mc], mc, states)
	}
}

func b3PushContactsMeshWideW8(block b3SolverBlock, context *b3StepContext) {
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
	constraints := color.wideMeshConstraintsW8
	wideManifolds := color.wideMeshManifoldsW8
	manifoldStarts := color.wideMeshManifoldStarts

	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		c := &constraints[i]
		mc := int(c.manifoldCount)
		mStart := manifoldStarts[i] - manifoldStarts[0]
		b3PushConstraintW8(c, wideManifolds[mStart:mStart+mc], mc, states, &params)
	}
}

func b3SolveContactsMeshWideW8(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	invH := context.invH

	color := &context.graph.colors[block.colorIndex]
	constraints := color.wideMeshConstraintsW8
	wideManifolds := color.wideMeshManifoldsW8
	manifoldStarts := color.wideMeshManifoldStarts

	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		c := &constraints[i]
		mc := int(c.manifoldCount)
		mStart := manifoldStarts[i] - manifoldStarts[0]
		b3SolveConstraintW8(c, wideManifolds[mStart:mStart+mc], mc, states, invH)
	}
}

func b3ApplyRestitutionMeshWideW8(block b3SolverBlock, context *b3StepContext) {
	states := context.states
	invH := context.invH
	negRestitutionThreshold := -context.world.restitutionThreshold
	propagate := context.world.enableRestitutionPropagation

	color := &context.graph.colors[block.colorIndex]
	constraints := color.wideMeshConstraintsW8
	wideManifolds := color.wideMeshManifoldsW8
	manifoldStarts := color.wideMeshManifoldStarts

	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		c := &constraints[i]
		mc := int(c.manifoldCount)
		mStart := manifoldStarts[i] - manifoldStarts[0]
		b3ApplyRestitutionConstraintW8(c, wideManifolds[mStart:mStart+mc], mc, states, invH, negRestitutionThreshold, propagate)
	}
}

func b3StoreImpulsesMeshWideW8(block b3SolverBlock, context *b3StepContext, workerIndex int) {
	world := context.world
	taskContext := &world.taskContexts.data[workerIndex]
	hitEventBitSet := &taskContext.hitEventBitSet
	hasHitEvents := taskContext.hasHitEvents
	negHitThreshold := -world.hitEventThreshold

	constraints := context.wideMeshConstraintsW8
	wideManifolds := context.wideMeshManifoldsW8
	manifoldStarts := context.wideMeshManifoldStarts

	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		c := &constraints[i]
		mc := int(c.manifoldCount)
		mStart := manifoldStarts[i] - manifoldStarts[0]
		b3StoreConstraintImpulsesW8(c, wideManifolds[mStart:mStart+mc], mc, 0, negHitThreshold, hitEventBitSet, &hasHitEvents)
	}

	taskContext.hasHitEvents = hasHitEvents
}
