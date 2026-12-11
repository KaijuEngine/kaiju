// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

// This is used to make a contact point fully rigid with no push out for a time of impact.
// It behaves like a speculative contact point that is slightly offset.
func b3ToiRigidSeparation() float32 {
	return 0.01 * LinearSlop()
}

// This is used in combination with b3ToiRigidSeparation to avoid making a deeper contact point rigid in a
// secondary TOI (inner sphere fallback or second triangle). These deeper contact points need the push out.
func b3ToiRigidSeparationLimit() float32 {
	return float32(-MeshRestOffset()) - LinearSlop()
}

// contact separation for sub-stepping
// s = s0 + dot(cB + rB - cA - rA, normal)
// normal is held constant
// body positions c can translation and anchors r can rotate
// s(t) = s0 + dot(cB(t) + rB(t) - cA(t) - rA(t), normal)
// s(t) = s0 + dot(cB0 + dpB + rot(dqB, rB0) - cA0 - dpA - rot(dqA, rA0), normal)
// s(t) = s0 + dot(cB0 - cA0, normal) + dot(dpB - dpA + rot(dqB, rB0) - rot(dqA, rA0), normal)
// s_base = s0 + dot(cB0 - cA0, normal)

// Prepare overflow constraints
func b3PrepareContactsOverflow(context *b3StepContext) {
	world := context.world
	bodySims := context.sims
	states := context.states

	warmStartScale := float32(0.0)
	if world.enableWarmStarting {
		warmStartScale = 1.0
	}
	anyRestitution := false

	// Used for friction center weighting.
	invTau := float32(1.0) / SpeculativeDistance()

	overflow := &world.constraintGraph.colors[b3OverflowIndex]
	manifoldBase := overflow.manifoldConstraints
	base := overflow.contactConstraints
	specs := overflow.contacts.data
	contactCount := overflow.contacts.count()

	toiRigidSeparation := b3ToiRigidSeparation()
	toiRigidSeparationLimit := b3ToiRigidSeparationLimit()

	for index := 0; index < contactCount; index++ {
		contactConstraint := &base[index]

		contactId := specs[index].contactId
		contact := &world.contacts.data[contactId]
		b3Assert(contact.contactId == contactId, "contact.contactId == contactId")

		indexA := b3DecodeAwakeIndex(contact.encodedBodySimA)
		indexB := b3DecodeAwakeIndex(contact.encodedBodySimB)

		if b3ValidationEnabled {
			bodyA := &world.bodies.data[contact.edges[0].bodyId]
			bodyB := &world.bodies.data[contact.edges[1].bodyId]
			b3Assert(contact.encodedBodySimA == b3EncodeBodySimIndex(bodyA), "encodedBodySimA valid")
			b3Assert(contact.encodedBodySimB == b3EncodeBodySimIndex(bodyB), "encodedBodySimB valid")
		}

		var simFlags uint32

		// Body A data
		var mA float32
		var iA Matrix3

		if indexA == NullIndex {
			mA = 0.0
			iA = Mat3Zero
		} else {
			simA := &bodySims[indexA]
			mA = simA.invMass
			iA = simA.invInertiaWorld
			simFlags |= simA.flags
		}

		// Body B data
		var mB float32
		var iB Matrix3

		if indexB == NullIndex {
			mB = 0.0
			iB = Mat3Zero
		} else {
			simB := &bodySims[indexB]
			mB = simB.invMass
			iB = simB.invInertiaWorld
			simFlags |= simB.flags
		}

		// When a body has a TOI event, we make the contact rigid by putting it slightly into the speculative band.
		separationFloor := -fltMax
		if (simFlags & b3HadTimeOfImpact) != 0 {
			separationFloor = toiRigidSeparation
		}

		manifoldCount := contact.manifoldCount
		contactConstraint.contact = contact
		contactConstraint.manifoldCount = manifoldCount
		contactConstraint.indexA = indexA
		contactConstraint.indexB = indexB
		contactConstraint.invIA = iA
		contactConstraint.invMassA = mA
		contactConstraint.invIB = iB
		contactConstraint.invMassB = mB
		contactConstraint.rollingMass = InvertMatrix(AddMM(iA, iB))
		if (contact.flags & b3ContactStaticFlag) != 0 {
			contactConstraint.softness = context.staticSoftness
		} else {
			contactConstraint.softness = context.contactSoftness
		}
		contactConstraint.friction = contact.friction
		contactConstraint.restitution = contact.restitution
		contactConstraint.rollingResistance = contact.rollingResistance

		// Only sample contact point normal velocity if needed.
		haveRestitution := contact.restitution > 0.0
		hitEvents := (contact.flags & b3SimEnableHitEvent) != 0
		sampleVelocity := haveRestitution || hitEvents
		anyRestitution = anyRestitution || haveRestitution

		vA := Vec3Zero
		wA := Vec3Zero
		vB := Vec3Zero
		wB := Vec3Zero

		if sampleVelocity {
			if indexA != NullIndex {
				vA = states[indexA].linearVelocity
				wA = states[indexA].angularVelocity
			}

			if indexB != NullIndex {
				vB = states[indexB].linearVelocity
				wB = states[indexB].angularVelocity
			}
		}

		manifoldConstraints := manifoldBase[specs[index].manifoldStart:]
		contactConstraint.constraints = manifoldConstraints

		for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
			manifold := &contact.manifolds[manifoldIndex]
			constraint := &manifoldConstraints[manifoldIndex]
			pointCount := manifold.PointCount
			normal := manifold.Normal
			tangent1 := Perp(normal)
			tangent2 := Cross(tangent1, normal)

			constraint.pointCount = pointCount
			constraint.normal = normal
			constraint.tangent1 = tangent1
			constraint.tangent2 = tangent2

			// Stiffer for static contacts to avoid bodies getting pushed through the ground
			constraint.tangentVelocity1 = Dot(contact.tangentVelocity, constraint.tangent1)
			constraint.tangentVelocity2 = Dot(contact.tangentVelocity, constraint.tangent2)

			centerA := Vec3Zero
			centerB := Vec3Zero
			totalFrictionWeight := float32(0.0)

			for pointIndex := 0; pointIndex < pointCount; pointIndex++ {
				cp := &constraint.points[pointIndex]

				// Copy data from manifold point
				mp := &manifold.Points[pointIndex]
				cp.rA = mp.AnchorA
				cp.rB = mp.AnchorB

				s := mp.Separation
				if s > toiRigidSeparationLimit {
					s = MaxFloat(s, separationFloor)
				}

				cp.baseSeparation = s - Dot(Sub(cp.rB, cp.rA), normal)
				cp.normalImpulse = warmStartScale * mp.NormalImpulse
				cp.totalNormalImpulse = 0.0
				cp.restitutionImpulse = 0.0

				rA := cp.rA
				rB := cp.rB

				rnA := Cross(rA, normal)
				rnB := Cross(rB, normal)
				kNormal := mA + mB + Dot(rnA, MulMV(iA, rnA)) + Dot(rnB, MulMV(iB, rnB))
				if kNormal > 0.0 {
					cp.normalMass = 1.0 / kNormal
				} else {
					cp.normalMass = 0.0
				}

				// Only compute the normal velocity terms if needed.
				if sampleVelocity {
					vrA := Add(vA, Cross(wA, rA))
					vrB := Add(vB, Cross(wB, rB))
					vn := Dot(normal, Sub(vrB, vrA))

					cp.relativeVelocity = vn
					if hitEvents {
						mp.NormalVelocity = vn
					} else {
						mp.NormalVelocity = 0.0
					}
				} else {
					cp.relativeVelocity = 0.0
					mp.NormalVelocity = 0.0
				}

				// C0 friction center decay. Needed to prevent spinning top drift (GyroscopicPrecession sample).
				weight := ClampFloat(2.0-float32(s*invTau), MinFrictionWeight, 1.0)
				centerA = MulAdd(centerA, weight, rA)
				centerB = MulAdd(centerB, weight, rB)
				totalFrictionWeight += weight
			}

			invWeight := float32(1.0) / totalFrictionWeight
			centerA = MulSV(invWeight, centerA)
			centerB = MulSV(invWeight, centerB)
			constraint.centerA = centerA
			constraint.centerB = centerB

			for pointIndex := 0; pointIndex < pointCount; pointIndex++ {
				cp := &constraint.points[pointIndex]
				cp.leverArm = Distance(cp.rA, centerA)
			}

			rtA1 := Cross(centerA, tangent1)
			rtA2 := Cross(centerA, tangent2)
			rtB1 := Cross(centerB, tangent1)
			rtB2 := Cross(centerB, tangent2)

			{
				var k b3Matrix2
				k.CX.X = mA + mB + Dot(rtA1, MulMV(iA, rtA1)) + Dot(rtB1, MulMV(iB, rtB1))
				k.CY.Y = mA + mB + Dot(rtA2, MulMV(iA, rtA2)) + Dot(rtB2, MulMV(iB, rtB2))
				kxy := Dot(rtA1, MulMV(iA, rtA2)) + Dot(rtB1, MulMV(iB, rtB2))
				k.CX.Y = kxy
				k.CY.X = kxy

				constraint.tangentMass = b3Invert2(k)
				constraint.frictionImpulse.X = warmStartScale * Dot(manifold.FrictionImpulse, tangent1)
				constraint.frictionImpulse.Y = warmStartScale * Dot(manifold.FrictionImpulse, tangent2)
			}

			{
				k := Dot(normal, MulMV(AddMM(iA, iB), normal))
				if k > 0.0 {
					constraint.twistMass = 1.0 / k
				} else {
					constraint.twistMass = 0.0
				}
				constraint.twistImpulse = warmStartScale * manifold.TwistImpulse
			}

			{
				constraint.rollingImpulse = MulSV(warmStartScale, manifold.RollingImpulse)
			}
		}
	}

	if anyRestitution {
		context.anyRestitution.Store(1)
	}
}

func b3WarmStartContactsOverflow(context *b3StepContext) {
	world := context.world
	color := &world.constraintGraph.colors[b3OverflowIndex]
	awakeSet := b3GetSolverSet(world, b3AwakeSet)
	states := awakeSet.bodyStates.data
	constraints := color.contactConstraints

	// This is a dummy state to represent a static body because static bodies don't have a solver body.
	dummyState := b3IdentityBodyState

	contactCount := color.contacts.count()

	for constraintIndex := 0; constraintIndex < contactCount; constraintIndex++ {
		contactConstraint := &constraints[constraintIndex]

		linearImpulse := Vec3Zero
		angularImpulseA := Vec3Zero
		angularImpulseB := Vec3Zero

		manifoldCount := contactConstraint.manifoldCount
		for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
			constraint := &contactConstraint.constraints[manifoldIndex]

			// Normal impulses
			normal := constraint.normal
			totalNormalImpulse := float32(0.0)
			momentA := Vec3Zero
			momentB := Vec3Zero

			pointCount := constraint.pointCount
			for j := 0; j < pointCount; j++ {
				cp := &constraint.points[j]

				// fixed anchors
				totalNormalImpulse += cp.normalImpulse
				momentA = MulAdd(momentA, cp.normalImpulse, cp.rA)
				momentB = MulAdd(momentB, cp.normalImpulse, cp.rB)
			}

			// Central friction
			frictionImpulse := MulSV(constraint.frictionImpulse.X, constraint.tangent1)
			frictionImpulse = MulAdd(frictionImpulse, constraint.frictionImpulse.Y, constraint.tangent2)

			linearImpulse = Add(linearImpulse, MulAdd(frictionImpulse, totalNormalImpulse, normal))

			// Central twist friction
			twistImpulse := MulSV(constraint.twistImpulse, normal)

			angularA := Add(Add(Cross(momentA, normal), Cross(constraint.centerA, frictionImpulse)), twistImpulse)
			angularB := Add(Add(Cross(momentB, normal), Cross(constraint.centerB, frictionImpulse)), twistImpulse)

			// Rolling resistance
			angularImpulseA = Add(angularImpulseA, Add(angularA, constraint.rollingImpulse))
			angularImpulseB = Add(angularImpulseB, Add(angularB, constraint.rollingImpulse))
		}

		indexA := contactConstraint.indexA
		indexB := contactConstraint.indexB

		stateA := &dummyState
		if indexA != NullIndex {
			stateA = &states[indexA]
		}
		stateB := &dummyState
		if indexB != NullIndex {
			stateB = &states[indexB]
		}

		if (stateA.flags & b3DynamicFlag) != 0 {
			stateA.linearVelocity = MulSub(stateA.linearVelocity, contactConstraint.invMassA, linearImpulse)
			stateA.angularVelocity = Sub(stateA.angularVelocity, MulMV(contactConstraint.invIA, angularImpulseA))
		}

		if (stateB.flags & b3DynamicFlag) != 0 {
			stateB.linearVelocity = MulAdd(stateB.linearVelocity, contactConstraint.invMassB, linearImpulse)
			stateB.angularVelocity = Add(stateB.angularVelocity, MulMV(contactConstraint.invIB, angularImpulseB))
		}
	}
}

// Merged normal and friction loops. This is much more stable for the Jenga stack.
// Solve the non-penetration constraints with the soft bias. No friction and no restitution.
func b3PushContactsOverflow(context *b3StepContext) {
	world := context.world
	color := &world.constraintGraph.colors[b3OverflowIndex]
	contactConstraints := color.contactConstraints
	states := context.states

	// This is a dummy state to represent a static body because static bodies have no solver body.
	dummyState := b3IdentityBodyState

	contactCount := color.contacts.count()

	invH := context.invH
	contactSpeed := context.world.contactSpeed

	for i := 0; i < contactCount; i++ {
		contactConstraint := &contactConstraints[i]
		manifoldCount := contactConstraint.manifoldCount

		indexA := contactConstraint.indexA
		indexB := contactConstraint.indexB

		mA := contactConstraint.invMassA
		iA := contactConstraint.invIA
		mB := contactConstraint.invMassB
		iB := contactConstraint.invIB

		stateA := &dummyState
		if indexA != NullIndex {
			stateA = &states[indexA]
		}
		vA := stateA.linearVelocity
		wA := stateA.angularVelocity
		dqA := stateA.deltaRotation

		stateB := &dummyState
		if indexB != NullIndex {
			stateB = &states[indexB]
		}
		vB := stateB.linearVelocity
		wB := stateB.angularVelocity
		dqB := stateB.deltaRotation

		dp := Sub(stateB.deltaPosition, stateA.deltaPosition)
		softness := contactConstraint.softness

		for j := 0; j < manifoldCount; j++ {
			constraint := &contactConstraint.constraints[j]

			pointCount := constraint.pointCount
			normal := constraint.normal

			for pointIndex := 0; pointIndex < pointCount; pointIndex++ {
				cp := &constraint.points[pointIndex]

				// Fixed anchor points for applying impulses
				rA := cp.rA
				rB := cp.rB

				// compute current separation
				// this is subject to round-off error if the anchor is far from the body center of mass
				ds := Add(dp, Sub(RotateVector(dqB, rB), RotateVector(dqA, rA)))
				s := Dot(ds, normal) + cp.baseSeparation

				var velocityBias float32
				var massScale float32
				var impulseScale float32
				if s > 0.0 {
					// speculative bias is positive
					velocityBias = s * invH
					massScale = 1.0
					impulseScale = 0.0
				} else {
					// overlap bias is negative
					velocityBias = MaxFloat(softness.massScale*softness.biasRate*s, -contactSpeed)
					massScale = softness.massScale
					impulseScale = softness.impulseScale
				}

				// relative normal velocity at contact
				vrA := Add(vA, Cross(wA, rA))
				vrB := Add(vB, Cross(wB, rB))
				vn := Dot(Sub(vrB, vrA), normal)

				// incremental normal impulse
				deltaImpulse := float32(-cp.normalMass*(float32(massScale*vn)+velocityBias)) - float32(impulseScale*cp.normalImpulse)

				// clamp the accumulated impulse
				newImpulse := MaxFloat(cp.normalImpulse+deltaImpulse, 0.0)
				deltaImpulse = newImpulse - cp.normalImpulse
				cp.normalImpulse = newImpulse

				// apply normal impulse
				P := MulSV(deltaImpulse, normal)
				vA = MulSub(vA, mA, P)
				wA = Sub(wA, MulMV(iA, Cross(rA, P)))

				vB = MulAdd(vB, mB, P)
				wB = Add(wB, MulMV(iB, Cross(rB, P)))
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
}

// Solve contacts: normal, friction and rolling resistance.
func b3SolveContactsOverflow(context *b3StepContext) {
	world := context.world
	color := &world.constraintGraph.colors[b3OverflowIndex]
	contactConstraints := color.contactConstraints
	states := context.states

	// This is a dummy state to represent a static body because static bodies have no solver body.
	dummyState := b3IdentityBodyState

	contactCount := color.contacts.count()

	invH := context.invH

	for i := 0; i < contactCount; i++ {
		contactConstraint := &contactConstraints[i]
		manifoldCount := contactConstraint.manifoldCount

		indexA := contactConstraint.indexA
		indexB := contactConstraint.indexB

		mA := contactConstraint.invMassA
		iA := contactConstraint.invIA
		mB := contactConstraint.invMassB
		iB := contactConstraint.invIB

		stateA := &dummyState
		if indexA != NullIndex {
			stateA = &states[indexA]
		}
		vA := stateA.linearVelocity
		wA := stateA.angularVelocity
		dqA := stateA.deltaRotation

		stateB := &dummyState
		if indexB != NullIndex {
			stateB = &states[indexB]
		}
		vB := stateB.linearVelocity
		wB := stateB.angularVelocity
		dqB := stateB.deltaRotation

		dp := Sub(stateB.deltaPosition, stateA.deltaPosition)
		friction := contactConstraint.friction
		rollingResistance := contactConstraint.rollingResistance

		for j := 0; j < manifoldCount; j++ {
			constraint := &contactConstraint.constraints[j]

			pointCount := constraint.pointCount
			normal := constraint.normal

			totalNormalImpulse := float32(0.0)
			totalTwistLimit := float32(0.0)

			for pointIndex := 0; pointIndex < pointCount; pointIndex++ {
				cp := &constraint.points[pointIndex]

				// Fixed anchor points for applying impulses
				rA := cp.rA
				rB := cp.rB

				// compute current separation
				// this is subject to round-off error if the anchor is far from the body center of mass
				ds := Add(dp, Sub(RotateVector(dqB, rB), RotateVector(dqA, rA)))
				s := Dot(ds, normal) + cp.baseSeparation

				// speculative bias, zero when overlapped
				velocityBias := float32(0.0)
				if s > 0.0 {
					velocityBias = s * invH
				}

				// relative normal velocity at contact
				vrA := Add(vA, Cross(wA, rA))
				vrB := Add(vB, Cross(wB, rB))
				vn := Dot(Sub(vrB, vrA), normal)

				// incremental normal impulse
				deltaImpulse := float32(-cp.normalMass * (vn + velocityBias))

				// clamp the accumulated impulse
				newImpulse := MaxFloat(cp.normalImpulse+deltaImpulse, 0.0)
				deltaImpulse = newImpulse - cp.normalImpulse
				cp.normalImpulse = newImpulse
				cp.totalNormalImpulse += newImpulse
				totalNormalImpulse += newImpulse
				totalTwistLimit += float32(cp.leverArm * newImpulse)

				// apply normal impulse
				P := MulSV(deltaImpulse, normal)
				vA = MulSub(vA, mA, P)
				wA = Sub(wA, MulMV(iA, Cross(rA, P)))

				vB = MulAdd(vB, mB, P)
				wB = Add(wB, MulMV(iB, Cross(rB, P)))
			}

			// Central twist friction
			{
				twistSpeed := Dot(constraint.normal, Sub(wB, wA))
				maxImpulse := friction * totalTwistLimit
				deltaImpulse := float32(-constraint.twistMass * twistSpeed)
				oldImpulse := constraint.twistImpulse
				constraint.twistImpulse = ClampFloat(oldImpulse+deltaImpulse, -maxImpulse, maxImpulse)
				deltaImpulse = constraint.twistImpulse - oldImpulse

				wA = Sub(wA, MulMV(iA, MulSV(deltaImpulse, constraint.normal)))
				wB = Add(wB, MulMV(iB, MulSV(deltaImpulse, constraint.normal)))
			}

			// Rolling resistance
			if rollingResistance > 0.0 {
				deltaImpulse := Neg(MulMV(contactConstraint.rollingMass, Sub(wB, wA)))
				oldImpulse := constraint.rollingImpulse
				constraint.rollingImpulse = Add(oldImpulse, deltaImpulse)

				maxImpulse := rollingResistance * totalNormalImpulse
				magSqr := Dot(constraint.rollingImpulse, constraint.rollingImpulse)
				if magSqr > float32(maxImpulse*maxImpulse)+fltEps {
					constraint.rollingImpulse = MulSV(maxImpulse/b3Sqrtf(magSqr), constraint.rollingImpulse)
				}

				deltaImpulse = Sub(constraint.rollingImpulse, oldImpulse)

				wA = Sub(wA, MulMV(iA, deltaImpulse))
				wB = Add(wB, MulMV(iB, deltaImpulse))
			}

			// Central friction
			{
				tangent1 := constraint.tangent1
				tangent2 := constraint.tangent2

				// Fixed anchor points for applying impulses
				rA := constraint.centerA
				rB := constraint.centerB

				// Relative tangent velocity at contact
				vrA := Add(vA, Cross(wA, rA))
				vrB := Add(vB, Cross(wB, rB))
				vr := Sub(vrB, vrA)
				vt := Vec2{
					X: Dot(vr, tangent1) - constraint.tangentVelocity1,
					Y: Dot(vr, tangent2) - constraint.tangentVelocity2,
				}

				// Incremental tangent impulse
				tm := b3MulMV2(constraint.tangentMass, vt)
				deltaImpulse := Vec2{X: -tm.X, Y: -tm.Y}
				newImpulse := Vec2{
					X: constraint.frictionImpulse.X + deltaImpulse.X,
					Y: constraint.frictionImpulse.Y + deltaImpulse.Y,
				}

				maxImpulse := friction * totalNormalImpulse

				// Clamp the accumulated impulse
				lengthSquared := b3Dot2(newImpulse, newImpulse)
				if lengthSquared > maxImpulse*maxImpulse {
					scale := maxImpulse / b3Sqrtf(lengthSquared)
					newImpulse.X *= scale
					newImpulse.Y *= scale
				}
				deltaImpulse = b3Sub2(newImpulse, constraint.frictionImpulse)
				constraint.frictionImpulse = newImpulse

				// Apply delta impulse
				P := Blend2(deltaImpulse.X, tangent1, deltaImpulse.Y, tangent2)
				vA = MulSub(vA, mA, P)
				wA = Sub(wA, MulMV(iA, Cross(rA, P)))
				vB = MulAdd(vB, mB, P)
				wB = Add(wB, MulMV(iB, Cross(rB, P)))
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
}

func b3ApplyRestitutionOverflow(context *b3StepContext) {
	world := context.world
	color := &world.constraintGraph.colors[b3OverflowIndex]
	contactConstraints := color.contactConstraints
	states := context.states

	threshold := world.restitutionThreshold
	invH := context.invH
	propagate := world.enableRestitutionPropagation

	dummyState := b3IdentityBodyState

	contactCount := color.contacts.count()

	for i := 0; i < contactCount; i++ {
		contactConstraint := &contactConstraints[i]
		restitution := contactConstraint.restitution
		if !propagate && restitution == 0.0 {
			continue
		}

		manifoldCount := contactConstraint.manifoldCount

		indexA := contactConstraint.indexA
		indexB := contactConstraint.indexB

		mA := contactConstraint.invMassA
		iA := contactConstraint.invIA
		mB := contactConstraint.invMassB
		iB := contactConstraint.invIB

		stateA := &dummyState
		if indexA != NullIndex {
			stateA = &states[indexA]
		}
		vA := stateA.linearVelocity
		wA := stateA.angularVelocity
		dqA := stateA.deltaRotation

		stateB := &dummyState
		if indexB != NullIndex {
			stateB = &states[indexB]
		}
		vB := stateB.linearVelocity
		wB := stateB.angularVelocity
		dqB := stateB.deltaRotation

		dp := Sub(stateB.deltaPosition, stateA.deltaPosition)

		for j := 0; j < manifoldCount; j++ {
			constraint := &contactConstraint.constraints[j]

			pointCount := constraint.pointCount
			normal := constraint.normal

			for pointIndex := 0; pointIndex < pointCount; pointIndex++ {
				cp := &constraint.points[pointIndex]

				rA := cp.rA
				rB := cp.rB

				// The total normal impulse is 0 for speculative points.
				compressionImpulse := cp.totalNormalImpulse - cp.restitutionImpulse
				armed := restitution > 0.0 && cp.relativeVelocity < -threshold && compressionImpulse > 0.0

				var velocityBias float32
				if armed {
					velocityBias = restitution * cp.relativeVelocity
				} else {
					ds := Add(dp, Sub(RotateVector(dqB, rB), RotateVector(dqA, rA)))
					s := Dot(ds, normal) + cp.baseSeparation

					if s > 0.0 {
						velocityBias = s * invH
					} else {
						velocityBias = 0.0
					}
				}

				vrA := Add(vA, Cross(wA, rA))
				vrB := Add(vB, Cross(wB, rB))
				vn := Dot(Sub(vrB, vrA), normal)

				impulse := float32(-cp.normalMass * (vn + velocityBias))

				newImpulse := MaxFloat(cp.normalImpulse+impulse, 0.0)
				impulse = newImpulse - cp.normalImpulse

				approachImpulse := MinFloat(MaxFloat(-cp.normalMass*vn, 0.0), MaxFloat(impulse, 0.0))

				if armed {
					// Poisson kinetic restitution guarantees no energy gain.
					allowance := float32(restitution*(compressionImpulse+approachImpulse)) - cp.restitutionImpulse
					impulse = MinFloat(impulse, approachImpulse+MaxFloat(allowance, 0.0))
				}

				cp.normalImpulse += impulse
				cp.restitutionImpulse += impulse - approachImpulse
				cp.totalNormalImpulse += impulse

				P := MulSV(impulse, normal)
				vA = MulSub(vA, mA, P)
				wA = Sub(wA, MulMV(iA, Cross(rA, P)))

				vB = MulAdd(vB, mB, P)
				wB = Add(wB, MulMV(iB, Cross(rB, P)))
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
}

func b3StoreImpulsesOverflow(context *b3StepContext) {
	world := context.world

	overflow := &world.constraintGraph.colors[b3OverflowIndex]
	base := overflow.contactConstraints
	contactCount := overflow.contacts.count()

	taskContext := &world.taskContexts.data[0]
	hitEventBitSet := &taskContext.hitEventBitSet
	hasHitEvents := taskContext.hasHitEvents
	negHitThreshold := -world.hitEventThreshold

	for index := 0; index < contactCount; index++ {
		contactConstraint := &base[index]

		// Having this contact pointer simplifies impulse storage
		contact := contactConstraint.contact
		b3Assert(contact != nil, "contact != nil")

		b3Validate(contact.contactId == overflow.contacts.data[index].contactId, "contactId matches spec")

		manifoldCount := contactConstraint.manifoldCount
		b3Assert(manifoldCount == contact.manifoldCount, "manifoldCount matches contact")

		checkHitEvents := (contact.flags & b3SimEnableHitEvent) != 0
		flagged := false

		for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
			manifold := &contact.manifolds[manifoldIndex]
			constraint := &contactConstraint.constraints[manifoldIndex]
			manifold.TwistImpulse = constraint.twistImpulse
			manifold.FrictionImpulse = Blend2(constraint.frictionImpulse.X, constraint.tangent1,
				constraint.frictionImpulse.Y, constraint.tangent2)
			manifold.RollingImpulse = constraint.rollingImpulse

			count := constraint.pointCount
			b3Assert(count == manifold.PointCount, "pointCount matches manifold")
			for pointIndex := 0; pointIndex < count; pointIndex++ {
				cp := &constraint.points[pointIndex]
				mp := &manifold.Points[pointIndex]
				mp.NormalImpulse = cp.normalImpulse
				mp.TotalNormalImpulse = cp.totalNormalImpulse

				if checkHitEvents && !flagged && mp.NormalVelocity < negHitThreshold &&
					mp.TotalNormalImpulse > 0.0 {
					b3SetBit(hitEventBitSet, uint32(contact.contactId))
					hasHitEvents = true
					flagged = true
				}
			}
		}
	}

	taskContext.hasHitEvents = hasHitEvents
}

func b3PrepareContactsConvex(block b3SolverBlock, context *b3StepContext) {
	if context.world.simdWidth == b3SIMDWidth8 {
		b3PrepareContactsConvexW8(block, context)
		return
	}
	b3PrepareContactsConvexW4(block, context)
}

func b3WarmStartContactsConvex(block b3SolverBlock, context *b3StepContext) {
	if context.world.simdWidth == b3SIMDWidth8 {
		b3WarmStartContactsConvexW8(block, context)
		return
	}
	b3WarmStartContactsConvexW4(block, context)
}

func b3PushContactsConvex(block b3SolverBlock, context *b3StepContext) {
	if context.world.simdWidth == b3SIMDWidth8 {
		b3PushContactsConvexW8(block, context)
		return
	}
	b3PushContactsConvexW4(block, context)
}

func b3SolveContactsConvex(block b3SolverBlock, context *b3StepContext) {
	if context.world.simdWidth == b3SIMDWidth8 {
		b3SolveContactsConvexW8(block, context)
		return
	}
	b3SolveContactsConvexW4(block, context)
}

func b3ApplyRestitutionConvex(block b3SolverBlock, context *b3StepContext) {
	if context.world.simdWidth == b3SIMDWidth8 {
		b3ApplyRestitutionConvexW8(block, context)
		return
	}
	b3ApplyRestitutionConvexW4(block, context)
}

func b3StoreImpulsesConvex(block b3SolverBlock, context *b3StepContext, workerIndex int) {
	if context.world.simdWidth == b3SIMDWidth8 {
		b3StoreImpulsesConvexW8(block, context, workerIndex)
		return
	}
	b3StoreImpulsesConvexW4(block, context, workerIndex)
}

func b3GetWideContactConstraintByteCount(simdWidth int) int {
	if simdWidth == b3SIMDWidth8 {
		return b3GetWideContactConstraintByteCountW8()
	}
	return b3GetWideContactConstraintByteCountW4()
}

func b3PrepareContactsMeshWide(block b3SolverBlock, context *b3StepContext) {
	if context.world.simdWidth == b3SIMDWidth8 {
		b3PrepareContactsMeshWideW8(block, context)
		return
	}
	b3PrepareContactsMeshWideW4(block, context)
}

func b3WarmStartContactsMeshWide(block b3SolverBlock, context *b3StepContext) {
	if context.world.simdWidth == b3SIMDWidth8 {
		b3WarmStartContactsMeshWideW8(block, context)
		return
	}
	b3WarmStartContactsMeshWideW4(block, context)
}

func b3PushContactsMeshWide(block b3SolverBlock, context *b3StepContext) {
	if context.world.simdWidth == b3SIMDWidth8 {
		b3PushContactsMeshWideW8(block, context)
		return
	}
	b3PushContactsMeshWideW4(block, context)
}

func b3SolveContactsMeshWide(block b3SolverBlock, context *b3StepContext) {
	if context.world.simdWidth == b3SIMDWidth8 {
		b3SolveContactsMeshWideW8(block, context)
		return
	}
	b3SolveContactsMeshWideW4(block, context)
}

func b3ApplyRestitutionMeshWide(block b3SolverBlock, context *b3StepContext) {
	if context.world.simdWidth == b3SIMDWidth8 {
		b3ApplyRestitutionMeshWideW8(block, context)
		return
	}
	b3ApplyRestitutionMeshWideW4(block, context)
}

func b3StoreImpulsesMeshWide(block b3SolverBlock, context *b3StepContext, workerIndex int) {
	if context.world.simdWidth == b3SIMDWidth8 {
		b3StoreImpulsesMeshWideW8(block, context, workerIndex)
		return
	}
	b3StoreImpulsesMeshWideW4(block, context, workerIndex)
}

func b3GetWideMeshConstraintByteCount(simdWidth int) int {
	if simdWidth == b3SIMDWidth8 {
		return b3GetWideMeshConstraintByteCountW8()
	}
	return b3GetWideMeshConstraintByteCountW4()
}

func b3GetWideMeshManifoldByteCount(simdWidth int) int {
	if simdWidth == b3SIMDWidth8 {
		return b3GetWideMeshManifoldByteCountW8()
	}
	return b3GetWideMeshManifoldByteCountW4()
}
