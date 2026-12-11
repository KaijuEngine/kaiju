// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"math"
	"runtime"
)

// These are useful for solver testing.
const (
	b3SolverIterations        = 1
	b3SolverRelaxIterations   = 1
	b3MaxContinuousSensorHits = 8
)

func b3Pause() {
	runtime.Gosched()
}

// Integrate velocities, apply damping, and gyroscopic torque.
func b3IntegrateVelocitiesTask(block b3SolverBlock, context *b3StepContext) {
	b3Validate(block.startIndex+int(block.count) <= b3GetSolverSet(context.world, b3AwakeSet).bodyStates.count(), "valid body block")

	states := context.states
	sims := context.sims

	gravity := context.world.gravity
	h := context.h

	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		sim := &sims[i]
		state := &states[i]

		v := state.linearVelocity
		w := state.angularVelocity

		// Damping math
		// Differential equation: dv/dt + c * v = 0
		// Solution: v(t) = v0 * exp(-c * t)
		// Time step: v(t + dt) = v0 * exp(-c * (t + dt)) = v0 * exp(-c * t) * exp(-c * dt) = v(t) * exp(-c * dt)
		// v2 = exp(-c * dt) * v1
		// Pade approximation:
		// v2 = v1 * 1 / (1 + c * dt)
		linearDamping := float32(1.0) / (1.0 + h*sim.linearDamping)
		angularDamping := float32(1.0) / (1.0 + h*sim.angularDamping)

		// Gravity scale will be zero for kinematic bodies
		gravityScale := float32(0.0)
		if sim.invMass > 0.0 {
			gravityScale = sim.gravityScale
		}

		linearVelocityDelta := Blend2(h*sim.invMass, sim.force, h*gravityScale, gravity)
		v = MulAdd(linearVelocityDelta, linearDamping, v)

		angularVelocityDelta := MulSV(h, MulMV(sim.invInertiaWorld, sim.torque))
		w = MulAdd(angularVelocityDelta, angularDamping, w)

		// Gyroscopic torque by solving this nonlinear equation using Newton-Raphson.
		// I * (w2 - w1) + h * cross(w2, I * w2) = 0
		// This is all done in local coordinates where the Jacobian is easier to compute.
		// This improves the simulation of long skinny bodies.
		// If the principal inertia values of I are roughly equal (isotropic) then
		// cross(w2, I * w2) ~= 0, so this can be skipped.
		if (sim.flags & b3EnableGyroscopicTorque) != 0 {
			// Get current rotation.
			q0 := sim.transform.Q
			q := MulQuat(state.deltaRotation, q0)

			// Compute local angular velocity
			omega1 := InvRotateVector(q, w)
			omega2 := omega1

			// Symmetric inertia tensor: 6 unique entries (column-major)
			i00 := sim.inertia.CX.X
			i01 := sim.inertia.CY.X
			i02 := sim.inertia.CZ.X
			i11 := sim.inertia.CY.Y
			i12 := sim.inertia.CZ.Y
			i22 := sim.inertia.CZ.Z

			for gyroIteration := 0; gyroIteration < GyroscopicIterations; gyroIteration++ {
				w1 := omega2.X
				w2 := omega2.Y
				w3 := omega2.Z

				// Iw = I * omega2 (shared between residual and Jacobian)
				Iw1 := i00*w1 + i01*w2 + i02*w3
				Iw2 := i01*w1 + i11*w2 + i12*w3
				Iw3 := i02*w1 + i12*w2 + i22*w3

				// Residual: b = I * (omega2 - omega1) + h * cross(omega2, I * omega2)
				dw := Sub(omega2, omega1)
				b := Vec3{
					X: i00*dw.X + i01*dw.Y + i02*dw.Z + h*(w2*Iw3-w3*Iw2),
					Y: i01*dw.X + i11*dw.Y + i12*dw.Z + h*(w3*Iw1-w1*Iw3),
					Z: i02*dw.X + i12*dw.Y + i22*dw.Z + h*(w1*Iw2-w2*Iw1),
				}

				// Jacobian J = I + h * (skew(omega2) * I - skew(I * omega2))
				// Doubled inertia terms above fold into Iw, e.g. row 2 col 1: i00*w3 - i02*w1 - Iw3.
				J := Matrix3{
					CX: Vec3{
						X: i00 + h*(w2*i02-w3*i01),
						Y: i01 + h*(w3*i00-w1*i02-Iw3),
						Z: i02 + h*(w1*i01-w2*i00+Iw2),
					},
					CY: Vec3{
						X: i01 + h*(w2*i12-w3*i11+Iw3),
						Y: i11 + h*(w3*i01-w1*i12),
						Z: i12 + h*(w1*i11-w2*i01-Iw1),
					},
					CZ: Vec3{
						X: i02 + h*(w2*i22-w3*i12-Iw2),
						Y: i12 + h*(w3*i02-w1*i22+Iw1),
						Z: i22 + h*(w1*i12-w2*i02),
					},
				}

				omega2 = Sub(omega2, Solve3(J, b))
			}

			w = RotateVector(q, omega2)
		}

		state.linearVelocity = v
		state.angularVelocity = w
	}
}

func b3IntegratePositionsTask(block b3SolverBlock, context *b3StepContext) {
	b3Validate(block.startIndex+int(block.count) <= b3GetSolverSet(context.world, b3AwakeSet).bodyStates.count(), "valid body block")

	states := context.states
	h := context.h
	maxLinearSpeed := context.maxLinearVelocity
	maxAngularSpeed := MaxRotation * context.invDt
	maxLinearSpeedSquared := maxLinearSpeed * maxLinearSpeed
	maxAngularSpeedSquared := maxAngularSpeed * maxAngularSpeed

	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		state := &states[i]

		v := state.linearVelocity
		w := state.angularVelocity

		// Clamp to max linear speed
		if Dot(v, v) > maxLinearSpeedSquared {
			ratio := maxLinearSpeed / Length(v)
			v = MulSV(ratio, v)
			state.flags |= b3IsSpeedCapped
		}

		// Clamp to max angular speed
		if Dot(w, w) > maxAngularSpeedSquared && (state.flags&b3AllowFastRotation) == 0 {
			ratio := maxAngularSpeed / Length(w)
			w = MulSV(ratio, w)
			state.flags |= b3IsSpeedCapped
		}

		state.linearVelocity = v
		state.angularVelocity = w
		state.deltaPosition = MulAdd(state.deltaPosition, h, v)
		state.deltaRotation = b3IntegrateRotation(state.deltaRotation, MulSV(h, w))
	}
}

func b3PrepareJointsTask(block b3SolverBlock, context *b3StepContext) {
	spans := &context.jointPrepareSpans

	index := block.startIndex
	endIndex := block.startIndex + int(block.count)

	// Find color for start index. Linear search but fast.
	colorIndex := 0
	for spans[colorIndex+1].start <= index {
		colorIndex += 1
	}

	// Loop over block
	for index < endIndex {
		colorStart := spans[colorIndex].start
		colorEndIndex := MinInt(spans[colorIndex+1].start, endIndex)
		joints := spans[colorIndex].joints

		// Loop over color
		for ; index < colorEndIndex; index++ {
			b3Assert(0 <= index-colorStart && index-colorStart < spans[colorIndex].count, "joint span index in range")
			joint := &joints[index-colorStart]
			b3PrepareJoint(joint, context)
		}

		// Advance to next color
		colorIndex += 1
	}
}

func b3WarmStartJointsTask(block b3SolverBlock, context *b3StepContext) {
	color := &context.graph.colors[block.colorIndex]
	joints := color.jointSims.data

	end := block.startIndex + int(block.count)
	for i := block.startIndex; i < end; i++ {
		joint := &joints[i]
		b3WarmStartJoint(joint, context)
	}
}

func b3SolveJointsTask(block b3SolverBlock, context *b3StepContext, useBias bool, workerIndex int) {
	color := &context.graph.colors[block.colorIndex]
	joints := color.jointSims.data

	end := block.startIndex + int(block.count)
	b3Assert(0 <= block.startIndex && end <= color.jointSims.count(), "joint block in range")

	jointStateBitSet := &context.world.taskContexts.data[workerIndex].jointStateBitSet

	for i := block.startIndex; i < end; i++ {
		joint := &joints[i]
		b3SolveJoint(joint, context, useBias)

		if useBias && (joint.forceThreshold < fltMax || joint.torqueThreshold < fltMax) &&
			!b3GetBit(jointStateBitSet, uint32(joint.jointId)) {
			var force, torque float32
			b3GetJointReaction(context.world, joint, context.invH, &force, &torque)

			// Check thresholds. A zero threshold means all awake joints get reported.
			if force >= joint.forceThreshold || torque >= joint.torqueThreshold {
				// Flag this joint for processing.
				b3SetBit(jointStateBitSet, uint32(joint.jointId))
			}
		}
	}
}

type b3ContinuousContext struct {
	world       *b3World
	fastBodySim *b3BodySim
	fastShape   *b3Shape
	centroid1   Vec3
	centroid2   Vec3
	sweep       Sweep
	// World base for re-centering sweeps. Keeps TOI in float precision far from the origin.
	base            Pos
	fraction        float32
	sensorHits      [b3MaxContinuousSensorHits]b3SensorHit
	sensorFractions [b3MaxContinuousSensorHits]float32
	sensorCount     int

	distanceIterations int
	pushBackIterations int
	rootIterations     int
}

// This is called from DynamicTreeQuery for continuous collision.
func b3ContinuousQueryCallback(proxyId int, userData uint64, context any) bool {
	_ = proxyId

	shapeId := int(userData)
	continuousContext := context.(*b3ContinuousContext)

	fastShape := continuousContext.fastShape
	fastBodySim := continuousContext.fastBodySim

	b3Assert(fastShape.sensorIndex == NullIndex, "fastShape.sensorIndex == NullIndex")

	// Skip same shape
	if shapeId == fastShape.id {
		return true
	}

	world := continuousContext.world
	shape := &world.shapes.data[shapeId]

	// Skip same body
	if shape.bodyId == fastShape.bodyId {
		return true
	}

	// Skip sensors unless both shapes want sensor events
	isSensor := shape.sensorIndex != NullIndex
	if isSensor && ((shape.flags&b3EnableSensorEvents) == 0 || (fastShape.flags&b3EnableSensorEvents) == 0) {
		return true
	}

	// Skip filtered shapes
	canCollide := b3ShouldShapesCollide(fastShape.filter, shape.filter)
	if !canCollide {
		return true
	}

	body := &world.bodies.data[shape.bodyId]

	bodySim := b3GetBodySim(world, body)
	b3Assert(body.bodyType == StaticBody || (fastBodySim.flags&b3IsBullet) != 0, "static body or bullet")

	// Skip bullets
	if (body.flags & b3IsBullet) != 0 {
		return true
	}

	// Skip filtered bodies
	fastBody := &world.bodies.data[fastBodySim.bodyId]
	canCollide = b3ShouldBodiesCollide(world, fastBody, body)
	if !canCollide {
		return true
	}

	// Custom user filtering
	if (shape.flags&b3EnableCustomFiltering) != 0 || (fastShape.flags&b3EnableCustomFiltering) != 0 {
		customFilterFcn := world.customFilterFcn
		if customFilterFcn != nil {
			idA := ShapeId{Index1: int32(shape.id + 1), World0: world.worldId, Generation: shape.generation}
			idB := ShapeId{Index1: int32(fastShape.id + 1), World0: world.worldId, Generation: fastShape.generation}
			canCollide = customFilterFcn(idA, idB, world.customFilterContext)
			if !canCollide {
				return true
			}
		}
	}

	// todo does having a sweep on shapeA help with bullets?
	sweepA := b3MakeRelativeSweep(bodySim, continuousContext.base)

	// Time of impact versus shape. Supports all shape types.
	output := b3ShapeTimeOfImpact(shape, fastShape, &sweepA, &continuousContext.sweep, continuousContext.fraction)
	if isSensor {
		// Only accept a sensor hit that is sooner than the current solid hit.
		if output.Fraction <= continuousContext.fraction && continuousContext.sensorCount < b3MaxContinuousSensorHits {
			index := continuousContext.sensorCount

			// The hit shape is a sensor
			sensorHit := b3SensorHit{
				sensorId:  shape.id,
				visitorId: fastShape.id,
			}

			continuousContext.sensorHits[index] = sensorHit
			continuousContext.sensorFractions[index] = output.Fraction
			continuousContext.sensorCount += 1
		}
	} else if 0.0 < output.Fraction && output.Fraction < continuousContext.fraction {
		didHit := true

		if didHit && ((shape.flags&b3EnablePreSolveEvents) != 0 || (fastShape.flags&b3EnablePreSolveEvents) != 0) {
			if world.preSolveFcn != nil {
				shapeIdA := ShapeId{Index1: int32(shape.id + 1), World0: world.worldId, Generation: shape.generation}
				shapeIdB := ShapeId{Index1: int32(fastShape.id + 1), World0: world.worldId, Generation: fastShape.generation}
				point := OffsetPos(continuousContext.base, output.Point)
				didHit = world.preSolveFcn(shapeIdA, shapeIdB, point, output.Normal, world.preSolveContext)
			}
		}

		if didHit {
			continuousContext.fraction = output.Fraction
			continuousContext.distanceIterations = MaxInt(continuousContext.distanceIterations, output.DistanceIterations)
			continuousContext.pushBackIterations = MaxInt(continuousContext.pushBackIterations, output.PushBackIterations)
			continuousContext.rootIterations = MaxInt(continuousContext.rootIterations, output.RootIterations)
		}
	}

	// Continue query
	return true
}

func b3IsShapeFast(shape *b3Shape, centroid1, centroid2 Vec3, rotationChord, safetyFactor float32) bool {
	var radius float32
	switch shape.shapeType {
	case SphereShape:
		radius = shape.sphere.Radius

	case CapsuleShape:
		radius = 0.5*Distance(shape.capsule.Center1, shape.capsule.Center2) + shape.capsule.Radius

	case HullShape:
		farthestPoint := b3FarthestPointOnAABB(shape.hull.AABB, shape.localCentroid)
		radius = Distance(farthestPoint, shape.localCentroid)

	default:
		return true
	}

	minExtent := b3ComputeShapeMinExtent(shape, shape.localCentroid)
	maxMotion := Distance(centroid1, centroid2) + rotationChord*radius
	return maxMotion > safetyFactor*minExtent
}

// Continuous collision of dynamic versus static.
func b3SolveContinuous(world *b3World, bodySimIndex int, taskContext *b3TaskContext, dt float32) {
	awakeSet := b3GetSolverSet(world, b3AwakeSet)
	fastBodySim := &awakeSet.bodySims.data[bodySimIndex]
	b3Validate((fastBodySim.flags&b3IsFast) != 0, "fastBodySim.flags & b3IsFast")

	// Re-center the sweep on the fast body so the TOI and the swept query stay in float precision
	base := fastBodySim.center0

	sweep := b3MakeRelativeSweep(fastBodySim, base)

	var xf1 Transform
	xf1.Q = sweep.Q1
	xf1.P = Sub(sweep.C1, RotateVector(sweep.Q1, sweep.LocalCenter))

	var xf2 Transform
	xf2.Q = sweep.Q2
	xf2.P = Sub(sweep.C2, RotateVector(sweep.Q2, sweep.LocalCenter))

	staticTree := &world.broadPhase.trees[StaticBody]
	kinematicTree := &world.broadPhase.trees[KinematicBody]
	dynamicTree := &world.broadPhase.trees[DynamicBody]
	fastBody := &world.bodies.data[fastBodySim.bodyId]

	context := b3ContinuousContext{
		world:       world,
		sweep:       sweep,
		base:        base,
		fastBodySim: fastBodySim,
		fraction:    1.0,
	}

	isBullet := (fastBodySim.flags & b3IsBullet) != 0
	safetyFactor := fastBody.safetyFactor
	rotationChord := 2.0 * Length(InvMulQuat(sweep.Q1, sweep.Q2).V)

	shapeId := fastBody.headShapeId
	for shapeId != NullIndex {
		fastShape := &world.shapes.data[shapeId]
		shapeId = fastShape.nextShapeId

		context.fastShape = fastShape
		context.centroid1 = TransformPoint(xf1, fastShape.localCentroid)
		context.centroid2 = TransformPoint(xf2, fastShape.localCentroid)

		box1 := fastShape.aabb
		// xf2 is relative to the base, so translate the box back to world space, rounding outward
		box2 := OffsetAABB(b3ComputeShapeAABB(fastShape, xf2), base)

		// Store this to avoid double computation in the case there is no impact event
		fastShape.aabb = box2

		// No continuous collision for meshes
		if fastShape.shapeType == MeshShape || fastShape.shapeType == HeightShape {
			continue
		}

		// No continuous collision for sensors
		if fastShape.sensorIndex != NullIndex {
			continue
		}

		if !isBullet {
			isShapeFast := b3IsShapeFast(fastShape, context.centroid1, context.centroid2, rotationChord, safetyFactor)
			if !isShapeFast {
				continue
			}
		}

		sweptBox := AABBUnion(box1, box2)
		DynamicTreeQuery(staticTree, sweptBox, DefaultMaskBits, false, b3ContinuousQueryCallback, &context)

		if isBullet {
			DynamicTreeQuery(kinematicTree, sweptBox, DefaultMaskBits, false, b3ContinuousQueryCallback, &context)
			DynamicTreeQuery(dynamicTree, sweptBox, DefaultMaskBits, false, b3ContinuousQueryCallback, &context)
		}
	}

	speculativeScalar := SpeculativeDistance()

	if context.fraction < 1.0 {
		// Handle time of impact event. The sweep is relative to the base, so re-add the base
		// to return the advanced pose to world space.
		q := NLerp(sweep.Q1, sweep.Q2, context.fraction)
		c := Lerp(sweep.C1, sweep.C2, context.fraction)
		origin := Sub(c, RotateVector(q, sweep.LocalCenter))

		// Advance body
		transform := WorldTransform{P: OffsetPos(base, origin), Q: q}
		center := OffsetPos(base, c)
		fastBodySim.transform = transform
		fastBodySim.center = center
		fastBodySim.rotation0 = q
		fastBodySim.center0 = center
		fastBodySim.flags |= b3HadTimeOfImpact

		// Timeloss means there is a lost gravity contribution. Other forces and torques are ignored for now.
		fastBodyState := &awakeSet.bodyStates.data[bodySimIndex]
		v := fastBodyState.linearVelocity
		timeLoss := (1.0 - context.fraction) * dt
		dv := MulSV(-timeLoss*fastBodySim.gravityScale, world.gravity)
		fastBodyState.linearVelocity = Add(v, dv)

		// The move event was written before CCD, so correct it with the impact pose
		event := &world.bodyMoveEvents.data[bodySimIndex]
		event.Transform = fastBodySim.transform

		// Prepare AABBs for broad-phase.
		// Even though a body is fast, it may not move much. So the AABB may not need enlargement.
		shapeId = fastBody.headShapeId
		for shapeId != NullIndex {
			shape := &world.shapes.data[shapeId]

			// Must recompute aabb at the interpolated transform
			aabb := b3ComputeFatShapeAABB(shape, transform, speculativeScalar)
			shape.aabb = aabb

			shapeFatAABB := &world.fatAABBs.data[shapeId]
			if !AABBContains(*shapeFatAABB, aabb) {
				*shapeFatAABB = AABBInflate(aabb, shape.aabbMargin)

				// Regular bodies mark the hierarchy as moved using atomic operations.
				// Bullets are handled separately at a later stage.
				if !isBullet {
					b3BroadPhaseMarkProxyMoved(&world.broadPhase, shape.proxyKey, *shapeFatAABB)
				} else {
					fastBodySim.flags |= b3EnlargeBulletBounds
				}
			}

			shapeId = shape.nextShapeId
		}
	} else {
		// No time of impact event

		// Advance body
		fastBodySim.rotation0 = fastBodySim.transform.Q
		fastBodySim.center0 = fastBodySim.center

		// Prepare AABBs for broad-phase
		shapeId = fastBody.headShapeId
		for shapeId != NullIndex {
			shape := &world.shapes.data[shapeId]

			// shape.aabb is still valid from above
			shapeFatAABB := &world.fatAABBs.data[shapeId]
			if !AABBContains(*shapeFatAABB, shape.aabb) {
				*shapeFatAABB = AABBInflate(shape.aabb, shape.aabbMargin)

				if !isBullet {
					b3BroadPhaseMarkProxyMoved(&world.broadPhase, shape.proxyKey, *shapeFatAABB)
				} else {
					fastBodySim.flags |= b3EnlargeBulletBounds
				}
			}

			shapeId = shape.nextShapeId
		}
	}

	// Push sensor hits on the task context for serial processing.
	for i := 0; i < context.sensorCount; i++ {
		// Skip any sensor hits that occurred after a solid hit
		if context.sensorFractions[i] < context.fraction {
			taskContext.sensorHits.push(context.sensorHits[i])
		}
	}

	taskContext.distanceIterations = MaxInt(taskContext.distanceIterations, context.distanceIterations)
	taskContext.pushBackIterations = MaxInt(taskContext.pushBackIterations, context.pushBackIterations)
	taskContext.rootIterations = MaxInt(taskContext.rootIterations, context.rootIterations)
}

// Implements b3ParallelForCallback.
func b3FinalizeBodiesTask(startIndex, endIndex, workerIndex int, context any) {
	stepContext := context.(*b3StepContext)
	world := stepContext.world
	bodies := world.bodies.data
	sims := stepContext.sims
	states := stepContext.states

	b3Assert(endIndex <= world.bodyMoveEvents.count(), "endIndex <= bodyMoveEvents.count")

	enableSleep := world.enableSleep
	enableContinuous := world.enableContinuous
	timeStep := stepContext.dt
	invTimeStep := stepContext.invDt
	worldId := world.worldId

	// The body move event array should already have the correct size
	moveEvents := world.bodyMoveEvents.data

	taskContext := &world.taskContexts.data[workerIndex]
	awakeIslandBitSet := &taskContext.awakeIslandBitSet

	speculativeScalar := SpeculativeDistance()

	for simIndex := startIndex; simIndex < endIndex; simIndex++ {
		state := &states[simIndex]
		sim := &sims[simIndex]

		v := state.linearVelocity
		w := state.angularVelocity
		localOmega := InvRotateVector(sim.transform.Q, w)
		localDeltaRotation := InvRotateVector(sim.transform.Q, state.deltaRotation.V)

		if !IsValidVec3(v) || !IsValidVec3(w) {
			name := b3FindNameWithDefault(&world.names, bodies[sim.bodyId].nameId, "NULL")
			b3Log("unstable: %s", name)
		}

		b3Assert(IsValidVec3(v), "IsValidVec3(v)")
		b3Assert(IsValidVec3(w), "IsValidVec3(w)")

		sim.center = OffsetPos(sim.center, state.deltaPosition)
		sim.transform.Q = NormalizeQuat(MulQuat(state.deltaRotation, sim.transform.Q))

		// Use the velocity of the farthest point on the body to account for rotation.
		velocityArc := b3ModifiedCross(Abs(localOmega), sim.maxExtent)
		maxVelocity := Length(v) + Length(velocityArc)

		// Sleep needs to observe position correction as well as true velocity.
		// q = [sin(theta/2) * v, cos(theta/2)]
		// for small angles abs(theta) ~= 2 * length(sin(theta/2) * v)
		rotationArc := b3ModifiedCross(Abs(localDeltaRotation), sim.maxExtent)
		maxDeltaPosition := Length(state.deltaPosition) + 2.0*Length(rotationArc)

		// Position correction is not as important for sleep as true velocity.
		positionSleepFactor := float32(0.5)
		sleepVelocity := MaxFloat(maxVelocity, positionSleepFactor*invTimeStep*maxDeltaPosition)

		// reset state deltas
		state.deltaPosition = Vec3Zero
		state.deltaRotation = QuatIdentity

		sim.transform.P = OffsetPos(sim.center, Neg(RotateVector(sim.transform.Q, sim.localCenter)))

		// cache miss here, however we need the shape list below
		body := &bodies[sim.bodyId]
		body.bodyMoveIndex = simIndex
		body.sleepVelocity = sleepVelocity

		moveEvents[simIndex].UserData = body.userData
		moveEvents[simIndex].Transform = sim.transform
		moveEvents[simIndex].BodyId = BodyId{Index1: int32(sim.bodyId + 1), World0: worldId, Generation: body.generation}
		moveEvents[simIndex].FellAsleep = false

		// reset applied force and torque
		sim.force = Vec3Zero
		sim.torque = Vec3Zero

		// If you hit this then it means you deferred mass computation but never called BodyApplyMassFromShapes
		// or BodySetMassData.
		b3Assert((body.flags&b3DirtyMass) == 0, "(body.flags & b3DirtyMass) == 0")

		// Clear the transient flags (fast, speed capped, had TOI). These flags are conditionally set
		// as part of the code below.
		body.flags &^= b3BodyTransientFlags
		sim.flags &^= (b3IsFast | b3BodyTransientFlags)

		// The body state flag knows about speed capping (used for debug draw).
		body.flags |= (state.flags & b3IsSpeedCapped)
		state.flags &^= b3BodyTransientFlags

		if !enableSleep || (body.flags&b3EnableSleep) == 0 || sleepVelocity > body.sleepThreshold {
			// Body is not sleepy
			body.sleepTime = 0.0

			safetyFactor := body.safetyFactor
			maxMotion := MaxFloat(maxDeltaPosition, maxVelocity*timeStep)
			if body.bodyType == DynamicBody && enableContinuous && maxMotion > safetyFactor*sim.minExtent {
				// This flag is used for debug draw and contact recycling.
				sim.flags |= b3IsFast

				// Store in fast array for the continuous collision stage
				// This is deterministic because the order of TOI sweeps doesn't matter
				if (sim.flags & b3IsBullet) != 0 {
					bulletIndex := int(stepContext.bulletBodyCount.Add(1) - 1)
					stepContext.bulletBodies[bulletIndex] = simIndex
				} else {
					b3SolveContinuous(world, simIndex, taskContext, timeStep)
				}
			} else {
				// Body is safe to advance
				sim.center0 = sim.center
				sim.rotation0 = sim.transform.Q
			}
		} else {
			// Body is safe to advance and is falling asleep
			sim.center0 = sim.center
			sim.rotation0 = sim.transform.Q
			body.sleepTime += timeStep
		}

		// Update world space inverse inertia tensor.
		rotationMatrix := MakeMatrixFromQuat(sim.transform.Q)
		sim.invInertiaWorld = MulMM(MulMM(rotationMatrix, sim.invInertiaLocal), Transpose(rotationMatrix))

		// Any single body in an island can keep it awake
		island := &world.islands.data[body.islandId]
		if body.sleepTime < TimeToSleep {
			// keep island awake
			islandIndex := island.localIndex
			b3SetBit(awakeIslandBitSet, uint32(islandIndex))
		} else if island.constraintRemoveCount > 0 {
			// Body wants to sleep but its island needs splitting first. Track the sleepiest candidate.
			// Break sleep time ties using the island id to ensure determinism. The cross worker reduction
			// breaks ties the same way.
			if body.sleepTime > taskContext.splitSleepTime ||
				(body.sleepTime == taskContext.splitSleepTime && body.islandId > taskContext.splitIslandId) {
				// pick the sleepiest candidate
				taskContext.splitIslandId = body.islandId
				taskContext.splitSleepTime = body.sleepTime
			}
		}

		// Update shapes AABBs
		// For fast non-bullet bodies the AABB has already been updated in b3SolveContinuous
		// For fast bullet bodies the AABB will be updated at a later stage
		if (sim.flags & b3IsFast) == 0 {
			transform := sim.transform
			shapeId := body.headShapeId
			for shapeId != NullIndex {
				shape := &world.shapes.data[shapeId]

				aabb := b3ComputeFatShapeAABB(shape, transform, speculativeScalar)
				shape.aabb = aabb

				shapeFatAABB := &world.fatAABBs.data[shapeId]
				if !AABBContains(*shapeFatAABB, aabb) {
					*shapeFatAABB = AABBInflate(aabb, shape.aabbMargin)

					// Mark the hierarchy as moved using atomic operations.
					b3BroadPhaseMarkProxyMoved(&world.broadPhase, shape.proxyKey, *shapeFatAABB)
				}

				shapeId = shape.nextShapeId
			}
		}
	}
}

type b3BlockDim struct {
	// number of items per block (except last block)
	size int

	// total number of blocks
	count int
}

// A block is a range of tasks, a start index and count as a sub-array. Each worker receives at
// most M blocks of work. The workers may receive less blocks if there is not sufficient work.
// Each block of work has a minimum number of elements (block size). This in turn may limit the
// number of blocks. If there are many elements then the block size is increased so there are
// still at most M blocks of work per worker. M is a tunable number that has two goals:
// 1. keep M small to reduce overhead
// 2. keep M large enough for other workers to be able to steal work
// The block size is a power of two to make math efficient.
func b3ComputeBlockCount(itemCount, minSize, maxBlockCount int) b3BlockDim {
	var dim b3BlockDim
	if itemCount == 0 {
		return dim
	}

	if itemCount <= minSize*maxBlockCount {
		dim.size = minSize
	} else {
		dim.size = (itemCount + maxBlockCount - 1) / maxBlockCount
	}

	dim.count = (itemCount + dim.size - 1) / dim.size

	b3Assert(dim.count >= 1, "dim.count >= 1")
	b3Assert(dim.size*dim.count >= itemCount, "dim.size * dim.count >= itemCount")

	return dim
}

// Initialize solver blocks for a contiguous range of items. Computes block size internally
// from the same parameters used by b3ComputeBlockCount. The atomic claim counter is zeroed
// so workers can CAS (0, 1) on the first stage that owns these blocks.
func b3InitBlocks(blocks []b3SyncBlock, dim b3BlockDim, itemCount int, blockType b3SolverBlockType, colorIndex uint8) {
	if dim.count == 0 {
		return
	}

	b3Assert(itemCount >= dim.count, "itemCount >= dim.count")

	// Compute the number of elements per block
	blockSize := dim.size

	// Simulation too big
	b3Assert(blockSize <= math.MaxUint16, "blockSize <= math.MaxUint16")

	for i := 0; i < dim.count; i++ {
		blocks[i].block.startIndex = i * blockSize
		blocks[i].block.count = uint16(blockSize)
		blocks[i].block.blockType = blockType
		blocks[i].block.colorIndex = colorIndex
		blocks[i].syncIndex.Store(0)
	}

	// The last block may not be full
	blocks[dim.count-1].block.count = uint16(itemCount - (dim.count-1)*blockSize)

	b3Validate(int(blocks[dim.count-1].block.count) <= blockSize, "last block count <= blockSize")
	b3Validate((dim.count-1)*dim.size+int(blocks[dim.count-1].block.count) == itemCount, "blocks cover itemCount")
}

func b3InitStage(stages []b3SolverStage, stageIndex int, stageType b3SolverStageType, blocks []b3SyncBlock, blockCount int, colorIndex uint8) int {
	stage := &stages[stageIndex]
	stage.stageType = stageType
	stage.blocks = blocks
	stage.blockCount = blockCount
	stage.colorIndex = colorIndex
	stage.completionCount.Store(0)
	return stageIndex + 1
}

// Initialize one stage per color for each iteration. Used for warm start, solve, relax, and restitution.
// All iterations of a given color share the same b3SyncBlock array so the per-block syncIndex
// grows monotonically across stages within that color.
func b3InitColorStages(stages []b3SolverStage, stageIndex int, stageType b3SolverStageType, iterations int, activeColorCount int,
	colorBlocks [][]b3SyncBlock, colorBlockCounts []int, activeColorIndices []int) int {
	for j := 0; j < iterations; j++ {
		for i := 0; i < activeColorCount; i++ {
			stageIndex = b3InitStage(stages, stageIndex, stageType, colorBlocks[i], colorBlockCounts[i], uint8(activeColorIndices[i]))
		}
	}
	return stageIndex
}

func b3ExecuteBlock(stage *b3SolverStage, context *b3StepContext, block b3SolverBlock, workerIndex int) {
	stageType := stage.stageType
	blockType := block.blockType

	switch stageType {
	case b3StagePrepareJoints:
		b3PrepareJointsTask(block, context)

	case b3StagePrepareWideContacts:
		b3PrepareContactsConvex(block, context)

	case b3StagePrepareContacts:
		b3PrepareContactsMeshWide(block, context)

	case b3StageIntegrateVelocities:
		b3IntegrateVelocitiesTask(block, context)

	case b3StageWarmStart:
		if blockType == b3GraphJointBlock {
			b3WarmStartJointsTask(block, context)
		} else if blockType == b3GraphWideContactBlock {
			b3WarmStartContactsConvex(block, context)
		} else {
			b3WarmStartContactsMeshWide(block, context)
		}

	case b3StageSolve:
		if blockType == b3GraphJointBlock {
			useBias := true
			b3SolveJointsTask(block, context, useBias, workerIndex)
		} else if blockType == b3GraphWideContactBlock {
			b3PushContactsConvex(block, context)
		} else {
			b3PushContactsMeshWide(block, context)
		}

	case b3StageIntegratePositions:
		b3IntegratePositionsTask(block, context)

	case b3StageRelax:
		if blockType == b3GraphJointBlock {
			useBias := false
			b3SolveJointsTask(block, context, useBias, workerIndex)
		} else if blockType == b3GraphWideContactBlock {
			b3SolveContactsConvex(block, context)
		} else {
			b3SolveContactsMeshWide(block, context)
		}

	case b3StageRestitution:
		if blockType == b3GraphWideContactBlock {
			b3ApplyRestitutionConvex(block, context)
		} else if blockType == b3GraphContactBlock {
			b3ApplyRestitutionMeshWide(block, context)
		}

	case b3StageStoreWideImpulses:
		b3StoreImpulsesConvex(block, context, workerIndex)

	case b3StageStoreImpulses:
		b3StoreImpulsesMeshWide(block, context, workerIndex)
	}
}

// This staggers the worker start indices so they avoid touching the same solver blocks.
func b3GetWorkerStartIndex(workerIndex, blockCount, workerCount int) int {
	if blockCount <= workerCount {
		if workerIndex < blockCount {
			return workerIndex
		}
		return NullIndex
	}

	blocksPerWorker := blockCount / workerCount
	remainder := blockCount - blocksPerWorker*workerCount
	return blocksPerWorker*workerIndex + MinInt(remainder, workerIndex)
}

// Execute a stage, which is an array of solver blocks, each controlled with an atomic sync index.
// Each worker starts at its home index and sweeps the ring, CAS-claiming any unclaimed blocks.
func b3ExecuteStage(stage *b3SolverStage, context *b3StepContext, previousSyncIndex, syncIndex, workerIndex int) {
	completedCount := 0
	blocks := stage.blocks
	blockCount := stage.blockCount

	startIndex := b3GetWorkerStartIndex(workerIndex, blockCount, context.workerCount)
	if startIndex == NullIndex {
		if workerIndex != context.orchestratorIndex {
			return
		}

		startIndex = 0
	}

	b3Assert(0 <= startIndex && startIndex < blockCount, "0 <= startIndex && startIndex < blockCount")

	blockIndex := startIndex
	for i := 0; i < blockCount; i++ {
		if blocks[blockIndex].syncIndex.CompareAndSwap(int32(previousSyncIndex), int32(syncIndex)) {
			b3Assert(completedCount < blockCount, "completedCount < blockCount")

			// Pass the descriptor by value -- the wrapping b3SyncBlock holds the atomic
			// syncIndex but we only copy .block, so the struct copy never aliases the CAS target.
			b3ExecuteBlock(stage, context, blocks[blockIndex].block, workerIndex)
			completedCount += 1
		}

		blockIndex += 1
		if blockIndex >= blockCount {
			blockIndex = 0
		}
	}

	stage.completionCount.Add(int32(completedCount))
}

// Execute a stage on the orchestrator, whichever solver task claimed that role.
func b3ExecuteMainStage(stage *b3SolverStage, context *b3StepContext, syncBits uint32) {
	blockCount := stage.blockCount
	if blockCount == 0 {
		return
	}

	workerIndex := context.orchestratorIndex

	if blockCount == 1 {
		b3ExecuteBlock(stage, context, stage.blocks[0].block, workerIndex)
	} else {
		context.atomicSyncBits.Store(syncBits)

		syncIndex := int((syncBits >> 16) & 0xFFFF)
		b3Assert(syncIndex > 0, "syncIndex > 0")
		previousSyncIndex := syncIndex - 1

		b3ExecuteStage(stage, context, previousSyncIndex, syncIndex, workerIndex)

		// Spin waiting for thieves to finish
		for int(stage.completionCount.Load()) != blockCount {
			b3Pause()
		}

		stage.completionCount.Store(0)
	}
}

// Parallel solver task.
func b3SolverTask(taskContext any) {
	workerContext := taskContext.(*b3WorkerContext)
	workerIndex := workerContext.workerIndex
	context := workerContext.context
	activeColorCount := context.activeColorCount
	stages := context.stages
	profile := &context.world.profile

	if context.orchestratorClaimed.CompareAndSwap(0, 1) {
		context.orchestratorIndex = workerIndex

		// The orchestrator synchronizes the workers and does work itself.
		//
		// This needs to be a task for the main thread because the user's task system may execute
		// the tasks serially and this is the first task. This single task is able to fully
		// complete all work even if all other workers are blocked.
		//
		// Stages are re-used by loops so that we don't need more stages for large substep counts.
		// The sync indices grow monotonically for the body/graph/constraint groupings because they share solver blocks.
		// The stage index and sync indices are combined into sync bits for atomic synchronization.
		// The workers need to compute the previous sync index for a given stage so that CAS works correctly.

		ticks := GetTicks()

		bodySyncIndex := uint32(1)
		stageIndex := 0

		// Prepare joint constraints
		jointSyncIndex := uint32(1)
		syncBits := (jointSyncIndex << 16) | uint32(stageIndex)
		b3Assert(stages[stageIndex].stageType == b3StagePrepareJoints, "stagePrepareJoints")
		b3ExecuteMainStage(&stages[stageIndex], context, syncBits)
		stageIndex += 1
		jointSyncIndex += 1

		// Prepare convex contact constraints
		convexSyncIndex := uint32(1)
		syncBits = (convexSyncIndex << 16) | uint32(stageIndex)
		b3Assert(stages[stageIndex].stageType == b3StagePrepareWideContacts, "stagePrepareWideContacts")
		b3ExecuteMainStage(&stages[stageIndex], context, syncBits)
		stageIndex += 1
		convexSyncIndex += 1

		// Prepare mesh contact constraints
		meshSyncIndex := uint32(1)
		syncBits = (meshSyncIndex << 16) | uint32(stageIndex)
		b3Assert(stages[stageIndex].stageType == b3StagePrepareContacts, "stagePrepareContacts")
		b3ExecuteMainStage(&stages[stageIndex], context, syncBits)
		stageIndex += 1
		meshSyncIndex += 1

		// Single-threaded overflow work. These constraints don't fit in the graph coloring.
		b3PrepareJointsOverflow(context)
		b3PrepareContactsOverflow(context)

		profile.PrepareConstraints += GetMillisecondsAndReset(&ticks)

		graphSyncIndex := uint32(1)
		subStepCount := context.subStepCount
		for subStepIndex := 0; subStepIndex < subStepCount; subStepIndex++ {
			// stageIndex restarted each iteration
			// syncBits still increases monotonically because the upper bits increase each iteration
			iterationStageIndex := stageIndex

			// Integrate velocities
			syncBits = (bodySyncIndex << 16) | uint32(iterationStageIndex)
			b3Assert(stages[iterationStageIndex].stageType == b3StageIntegrateVelocities, "stageIntegrateVelocities")
			b3ExecuteMainStage(&stages[iterationStageIndex], context, syncBits)
			iterationStageIndex += 1
			bodySyncIndex += 1

			profile.IntegrateVelocities += GetMillisecondsAndReset(&ticks)

			// Warm start constraints
			b3WarmStartJointsOverflow(context)
			b3WarmStartContactsOverflow(context)

			for colorIndex := 0; colorIndex < activeColorCount; colorIndex++ {
				syncBits = (graphSyncIndex << 16) | uint32(iterationStageIndex)
				b3Assert(stages[iterationStageIndex].stageType == b3StageWarmStart, "stageWarmStart")
				b3ExecuteMainStage(&stages[iterationStageIndex], context, syncBits)
				iterationStageIndex += 1
			}
			graphSyncIndex += 1

			profile.WarmStart += GetMillisecondsAndReset(&ticks)

			// Solve constraints
			useBias := true
			for j := 0; j < b3SolverIterations; j++ {
				// Overflow constraints have lower priority. Typically these are dynamic-vs-dynamic.
				b3SolveJointsOverflow(context, useBias)
				b3PushContactsOverflow(context)

				for colorIndex := 0; colorIndex < activeColorCount; colorIndex++ {
					syncBits = (graphSyncIndex << 16) | uint32(iterationStageIndex)
					b3Assert(stages[iterationStageIndex].stageType == b3StageSolve, "stageSolve")
					b3ExecuteMainStage(&stages[iterationStageIndex], context, syncBits)
					iterationStageIndex += 1
				}
				graphSyncIndex += 1
			}

			profile.SolveImpulses += GetMillisecondsAndReset(&ticks)

			// Integrate positions
			b3Assert(stages[iterationStageIndex].stageType == b3StageIntegratePositions, "stageIntegratePositions")
			syncBits = (bodySyncIndex << 16) | uint32(iterationStageIndex)
			b3ExecuteMainStage(&stages[iterationStageIndex], context, syncBits)
			iterationStageIndex += 1
			bodySyncIndex += 1

			profile.IntegratePositions += GetMillisecondsAndReset(&ticks)

			// Relax constraints
			useBias = false
			for j := 0; j < b3SolverRelaxIterations; j++ {
				b3SolveJointsOverflow(context, useBias)
				b3SolveContactsOverflow(context)

				for colorIndex := 0; colorIndex < activeColorCount; colorIndex++ {
					syncBits = (graphSyncIndex << 16) | uint32(iterationStageIndex)
					b3Assert(stages[iterationStageIndex].stageType == b3StageRelax, "stageRelax")
					b3ExecuteMainStage(&stages[iterationStageIndex], context, syncBits)
					iterationStageIndex += 1
				}
				graphSyncIndex += 1
			}

			profile.RelaxImpulses += GetMillisecondsAndReset(&ticks)
		}

		// Advance the stage according to the sub-stepping tasks just completed:
		// integrate velocities / warm start / solve / integrate positions / relax
		stageIndex += 1 + activeColorCount + b3SolverIterations*activeColorCount + 1 + b3SolverRelaxIterations*activeColorCount

		restitutionIterations := context.world.restitutionIterations
		if restitutionIterations > 0 && context.anyRestitution.Load() != 0 {
			for j := 0; j < restitutionIterations; j++ {
				b3ApplyRestitutionOverflow(context)

				iterationStageIndex := stageIndex
				for colorIndex := 0; colorIndex < activeColorCount; colorIndex++ {
					syncBits = (graphSyncIndex << 16) | uint32(iterationStageIndex)
					b3Assert(stages[iterationStageIndex].stageType == b3StageRestitution, "stageRestitution")
					b3ExecuteMainStage(&stages[iterationStageIndex], context, syncBits)
					iterationStageIndex += 1
				}
				graphSyncIndex += 1
			}

			profile.Restitution += GetMillisecondsAndReset(&ticks)
		}

		stageIndex += activeColorCount

		// Store impulses
		b3StoreImpulsesOverflow(context)

		syncBits = (convexSyncIndex << 16) | uint32(stageIndex)
		b3Assert(stages[stageIndex].stageType == b3StageStoreWideImpulses, "stageStoreWideImpulses")
		b3ExecuteMainStage(&stages[stageIndex], context, syncBits)
		stageIndex += 1

		syncBits = (meshSyncIndex << 16) | uint32(stageIndex)
		b3Assert(stages[stageIndex].stageType == b3StageStoreImpulses, "stageStoreImpulses")
		b3ExecuteMainStage(&stages[stageIndex], context, syncBits)
		stageIndex += 1

		profile.StoreImpulses += GetMillisecondsAndReset(&ticks)

		// Signal workers to finish
		context.atomicSyncBits.Store(math.MaxUint32)

		b3Assert(stageIndex == context.stageCount, "stageIndex == context.stageCount")
		return
	}

	// Worker spins and waits for work
	lastSyncBits := uint32(0)
	for {
		// Spin until main thread changes the sync bits.
		var syncBits uint32
		spinCount := 0
		for {
			syncBits = context.atomicSyncBits.Load()
			if syncBits != lastSyncBits {
				break
			}
			if spinCount > 5 {
				Yield()
				spinCount = 0
			} else {
				b3Pause()
				b3Pause()
				spinCount += 1
			}
		}

		if syncBits == math.MaxUint32 {
			// sentinel hit
			break
		}

		stageIndex := int(syncBits & 0xFFFF)
		b3Assert(stageIndex < context.stageCount, "stageIndex < context.stageCount")

		syncIndex := int((syncBits >> 16) & 0xFFFF)
		b3Assert(syncIndex > 0, "syncIndex > 0")

		previousSyncIndex := syncIndex - 1

		stage := &stages[stageIndex]
		b3ExecuteStage(stage, context, previousSyncIndex, syncIndex, workerIndex)

		lastSyncBits = syncBits
	}
}

func b3BulletBodyTask(startIndex, endIndex, workerIndex int, context any) {
	stepContext := context.(*b3StepContext)
	taskContext := &stepContext.world.taskContexts.data[workerIndex]

	b3Assert(startIndex <= endIndex, "startIndex <= endIndex")

	for i := startIndex; i < endIndex; i++ {
		simIndex := stepContext.bulletBodies[i]
		b3SolveContinuous(stepContext.world, simIndex, taskContext, stepContext.dt)
	}
}

// Solve with graph coloring.
func b3BeginSolve(world *b3World, stepContext *b3StepContext) bool {
	simdShift := 2
	if world.simdWidth == b3SIMDWidth8 {
		simdShift = 3
	}

	// Only count steps that advance the simulation
	world.stepIndex += 1

	awakeSet := b3GetSolverSet(world, b3AwakeSet)
	awakeBodyCount := awakeSet.bodySims.count()
	if awakeBodyCount == 0 {
		return false
	}

	stepContext.awakeBodyCount = awakeBodyCount

	// Solve constraints using graph coloring
	{
		setupTicks := GetTicks()

		// Prepare buffers for continuous collision (fast bodies)
		stepContext.bulletBodyCount.Store(0)
		stepContext.bulletBodies = make([]int, awakeBodyCount)

		graph := &world.constraintGraph
		colors := &graph.colors

		stepContext.sims = awakeSet.bodySims.data
		stepContext.states = awakeSet.bodyStates.data

		// prepare for move events
		world.bodyMoveEvents.resize(awakeBodyCount)

		workerCount := world.workerCount

		// Target 4 blocks per worker to allow work stealing
		maxBlockCount := 4 * workerCount

		// Body blocks are for parallel iteration over bodies directly (integration, update transforms)
		minBodiesPerBlock := 32
		bodyDim := b3ComputeBlockCount(awakeBodyCount, minBodiesPerBlock, maxBlockCount)

		const minContactsPerBlock = 4
		const minJointsPerBlock = 4

		// Configure blocks for tasks parallel-for each active graph color.
		// The blocks are a mix of convex contact, mesh contact, and joint blocks.
		var activeColorIndices [GraphColorCount]int
		var colorWideContactCounts [GraphColorCount]int
		var colorMeshContactCounts [GraphColorCount]int
		var colorMeshGroupCounts [GraphColorCount]int
		var colorJointCounts [GraphColorCount]int
		var graphWideContactDims [GraphColorCount]b3BlockDim
		var graphMeshContactDims [GraphColorCount]b3BlockDim
		var graphJointDims [GraphColorCount]b3BlockDim
		graphBlockCount := 0

		// c is the active color index
		wideContactCount := 0
		meshContactCount := 0
		meshGroupCount := 0
		jointCount := 0
		c := 0
		for i := 0; i < GraphColorCount-1; i++ {
			color := &colors[i]
			colorConvexContactCount := color.convexContacts.count()
			colorMeshContactCount := color.contacts.count()
			colorJointCount := color.jointSims.count()

			if colorConvexContactCount+colorMeshContactCount+colorJointCount == 0 {
				continue
			}

			activeColorIndices[c] = i

			// Ceiling for wide constraint count
			colorWideConstraintCount := 0
			if colorConvexContactCount > 0 {
				colorWideConstraintCount = ((colorConvexContactCount - 1) >> simdShift) + 1
			}
			wideContactCount += colorWideConstraintCount
			colorWideContactCounts[c] = colorWideConstraintCount

			colorMeshContactCounts[c] = colorMeshContactCount
			meshContactCount += colorMeshContactCount

			colorMeshGroupCount := 0
			if colorMeshContactCount > 0 {
				colorMeshGroupCount = ((colorMeshContactCount - 1) >> simdShift) + 1
			}
			colorMeshGroupCounts[c] = colorMeshGroupCount
			meshGroupCount += colorMeshGroupCount

			colorJointCounts[c] = colorJointCount
			jointCount += colorJointCount

			// Solver block dimensions
			graphWideContactDims[c] = b3ComputeBlockCount(colorWideConstraintCount, minContactsPerBlock, maxBlockCount)
			graphMeshContactDims[c] = b3ComputeBlockCount(colorMeshGroupCount, minContactsPerBlock, maxBlockCount)
			graphJointDims[c] = b3ComputeBlockCount(colorJointCount, minJointsPerBlock, maxBlockCount)
			graphBlockCount += graphWideContactDims[c].count + graphMeshContactDims[c].count + graphJointDims[c].count

			c += 1
		}
		activeColorCount := c

		// Prepare and store run as one flat parallel-for over the entire wide constraint range,
		// partitioned into uniformly sized blocks. Color info is consulted inside the task via
		// a small span array, so blocks do not need to honor color boundaries here.
		convexPrepareDim := b3ComputeBlockCount(wideContactCount, minContactsPerBlock, maxBlockCount)
		meshPrepareDim := b3ComputeBlockCount(meshGroupCount, minContactsPerBlock, maxBlockCount)
		jointPrepareDim := b3ComputeBlockCount(jointCount, minJointsPerBlock, maxBlockCount)

		var wideConstraints []b3ConvexConstraintWideW4
		var wideConstraintsW8 []b3ConvexConstraintWideW8
		if world.simdWidth == b3SIMDWidth8 {
			wideConstraintsW8 = make([]b3ConvexConstraintWideW8, wideContactCount)
		} else {
			wideConstraints = make([]b3ConvexConstraintWideW4, wideContactCount)
		}
		meshLaneOrder := make([]int, meshContactCount)
		meshManifoldStarts := make([]int, meshGroupCount+1)

		// Sort mesh contacts by manifold count so that contacts with more manifolds are solved
		// together keeping the SIMD lanes fuller and less ragged.
		meshSlotCount := 0
		{
			maxManifoldCount := 0
			for i := 0; i < activeColorCount; i++ {
				color := &colors[activeColorIndices[i]]
				specs := color.contacts.data
				colorContactCount := colorMeshContactCounts[i]
				for j := 0; j < colorContactCount; j++ {
					maxManifoldCount = MaxInt(maxManifoldCount, int(specs[j].manifoldCount))
				}
			}

			bucketStarts := make([]int, maxManifoldCount+1)

			orderBase := 0
			groupBase := 0
			for i := 0; i < activeColorCount; i++ {
				color := &colors[activeColorIndices[i]]
				colorContactCount := colorMeshContactCounts[i]
				if colorContactCount == 0 {
					continue
				}

				specs := color.contacts.data
				order := meshLaneOrder[orderBase : orderBase+colorContactCount]

				for k := 0; k <= maxManifoldCount; k++ {
					bucketStarts[k] = 0
				}

				for j := 0; j < colorContactCount; j++ {
					bucketStarts[specs[j].manifoldCount] += 1
				}

				start := 0
				for k := maxManifoldCount; k >= 0; k-- {
					count := bucketStarts[k]
					bucketStarts[k] = start
					start += count
				}

				for j := 0; j < colorContactCount; j++ {
					mc := specs[j].manifoldCount
					order[bucketStarts[mc]] = j
					bucketStarts[mc] += 1
				}

				colorMeshGroupCount := colorMeshGroupCounts[i]
				for g := 0; g < colorMeshGroupCount; g++ {
					slotCount := int(specs[order[g<<simdShift]].manifoldCount)
					meshManifoldStarts[groupBase+g] = meshSlotCount
					meshSlotCount += slotCount
				}

				orderBase += colorContactCount
				groupBase += colorMeshGroupCount
			}

			b3Assert(orderBase == meshContactCount, "orderBase == meshContactCount")
			b3Assert(groupBase == meshGroupCount, "groupBase == meshGroupCount")
			meshManifoldStarts[meshGroupCount] = meshSlotCount
		}

		var wideMeshConstraints []b3ContactConstraintWideW4
		var wideMeshManifolds []b3ContactManifoldWideW4
		var wideMeshConstraintsW8 []b3ContactConstraintWideW8
		var wideMeshManifoldsW8 []b3ContactManifoldWideW8
		if world.simdWidth == b3SIMDWidth8 {
			wideMeshConstraintsW8 = make([]b3ContactConstraintWideW8, meshGroupCount)
			wideMeshManifoldsW8 = make([]b3ContactManifoldWideW8, meshSlotCount)
		} else {
			wideMeshConstraints = make([]b3ContactConstraintWideW4, meshGroupCount)
			wideMeshManifolds = make([]b3ContactManifoldWideW4, meshSlotCount)
		}

		overflow := &colors[b3OverflowIndex]
		overflowCount := overflow.contacts.count()
		overflowManifoldCount := 0
		for i := 0; i < overflowCount; i++ {
			overflow.contacts.data[i].manifoldStart = overflowManifoldCount
			overflowManifoldCount += int(overflow.contacts.data[i].manifoldCount)
		}

		overflow.contactConstraints = make([]b3ContactConstraint, overflowCount)
		overflow.manifoldConstraints = make([]b3ManifoldConstraint, overflowManifoldCount)

		// Build the span table for the flat prepare/store parallel-for while slicing the
		// wide constraint buffers across colors. One entry per active color plus a sentinel
		// at wideContactCount.
		widePrepareSpans := &stepContext.widePrepareSpans
		meshPrepareSpans := &stepContext.meshPrepareSpans
		jointPrepareSpans := &stepContext.jointPrepareSpans

		// Distribute transient constraints to each graph color and prepare spans
		{
			wideBase := 0
			contactBase := 0
			meshGroupBase := 0
			jointBase := 0
			for i := 0; i < activeColorCount; i++ {
				j := activeColorIndices[i]
				color := &colors[j]

				colorConvexContactCount := color.convexContacts.count()
				widePrepareSpans[i].start = wideBase
				widePrepareSpans[i].count = colorConvexContactCount
				widePrepareSpans[i].contacts = color.convexContacts.data

				if colorConvexContactCount == 0 {
					color.wideConstraints = nil
					color.wideConstraintsW8 = nil
					color.wideConstraintCount = 0
				} else {
					colorContactCountW := ((colorConvexContactCount - 1) >> simdShift) + 1
					if world.simdWidth == b3SIMDWidth8 {
						color.wideConstraints = nil
						color.wideConstraintsW8 = wideConstraintsW8[wideBase : wideBase+colorContactCountW]
					} else {
						color.wideConstraints = wideConstraints[wideBase : wideBase+colorContactCountW]
						color.wideConstraintsW8 = nil
					}
					color.wideConstraintCount = colorContactCountW
					wideBase += colorContactCountW
				}

				colorContactCount := color.contacts.count()
				meshPrepareSpans[i].start = meshGroupBase
				meshPrepareSpans[i].count = colorContactCount
				meshPrepareSpans[i].contacts = color.contacts.data
				if colorContactCount == 0 {
					meshPrepareSpans[i].order = nil
					color.wideMeshConstraints = nil
					color.wideMeshManifolds = nil
					color.wideMeshConstraintsW8 = nil
					color.wideMeshManifoldsW8 = nil
					color.wideMeshManifoldStarts = nil
					color.wideMeshConstraintCount = 0
				} else {
					colorMeshGroupCount := colorMeshGroupCounts[i]
					meshPrepareSpans[i].order = meshLaneOrder[contactBase : contactBase+colorContactCount]
					color.wideMeshManifoldStarts = meshManifoldStarts[meshGroupBase : meshGroupBase+colorMeshGroupCount+1]
					mStart := meshManifoldStarts[meshGroupBase]
					mEnd := meshManifoldStarts[meshGroupBase+colorMeshGroupCount]
					if world.simdWidth == b3SIMDWidth8 {
						color.wideMeshConstraints = nil
						color.wideMeshManifolds = nil
						color.wideMeshConstraintsW8 = wideMeshConstraintsW8[meshGroupBase : meshGroupBase+colorMeshGroupCount]
						color.wideMeshManifoldsW8 = wideMeshManifoldsW8[mStart:mEnd]
					} else {
						color.wideMeshConstraints = wideMeshConstraints[meshGroupBase : meshGroupBase+colorMeshGroupCount]
						color.wideMeshManifolds = wideMeshManifolds[mStart:mEnd]
						color.wideMeshConstraintsW8 = nil
						color.wideMeshManifoldsW8 = nil
					}
					color.wideMeshConstraintCount = colorMeshGroupCount
					meshGroupBase += colorMeshGroupCount
					contactBase += colorContactCount
				}

				jointPrepareSpans[i].start = jointBase
				jointPrepareSpans[i].count = color.jointSims.count()
				jointPrepareSpans[i].joints = color.jointSims.data
				jointBase += color.jointSims.count()
			}

			// Sentinels
			widePrepareSpans[activeColorCount].start = wideContactCount
			widePrepareSpans[activeColorCount].count = 0
			widePrepareSpans[activeColorCount].contacts = nil
			b3Assert(wideBase == wideContactCount, "wideBase == wideContactCount")

			meshPrepareSpans[activeColorCount].start = meshGroupCount
			meshPrepareSpans[activeColorCount].count = 0
			meshPrepareSpans[activeColorCount].contacts = nil
			meshPrepareSpans[activeColorCount].order = nil
			b3Assert(contactBase == meshContactCount, "contactBase == meshContactCount")
			b3Assert(meshGroupBase == meshGroupCount, "meshGroupBase == meshGroupCount")

			jointPrepareSpans[activeColorCount].start = jointCount
			jointPrepareSpans[activeColorCount].count = 0
			jointPrepareSpans[activeColorCount].joints = nil
			b3Assert(jointBase == jointCount, "jointBase == jointCount")
		}

		stageCount := 0

		// b3StagePrepareJoints
		stageCount += 1
		// b3StagePrepareWideContacts
		stageCount += 1
		// b3StagePrepareContacts
		stageCount += 1
		// b3StageIntegrateVelocities
		stageCount += 1
		// b3StageWarmStart
		stageCount += activeColorCount
		// b3StageSolve
		stageCount += b3SolverIterations * activeColorCount
		// b3StageIntegratePositions
		stageCount += 1
		// b3StageRelax
		stageCount += b3SolverRelaxIterations * activeColorCount
		// b3StageRestitution
		stageCount += activeColorCount
		// b3StageStoreWideImpulses
		stageCount += 1
		// b3StageStoreImpulses
		stageCount += 1

		stages := make([]b3SolverStage, stageCount)
		bodyBlocks := make([]b3SyncBlock, bodyDim.count)
		convexBlocks := make([]b3SyncBlock, convexPrepareDim.count)
		meshBlocks := make([]b3SyncBlock, meshPrepareDim.count)
		jointBlocks := make([]b3SyncBlock, jointPrepareDim.count)
		graphBlocks := make([]b3SyncBlock, graphBlockCount)

		// Prepare body blocks
		b3InitBlocks(bodyBlocks, bodyDim, awakeBodyCount, b3BodyBlock, math.MaxUint8)

		// Prepare blocks as a single flat parallel-for over the whole constraint range.
		// The task walks spans to decode flat slot indices back to per-color arrays.
		b3InitBlocks(convexBlocks, convexPrepareDim, wideContactCount, b3WideContactBlock, math.MaxUint8)
		b3InitBlocks(meshBlocks, meshPrepareDim, meshGroupCount, b3ContactBlock, math.MaxUint8)
		b3InitBlocks(jointBlocks, jointPrepareDim, jointCount, b3JointBlock, math.MaxUint8)

		// Prepare graph work blocks. Each color gets joint blocks followed by contact blocks.
		var graphColorBlocks [GraphColorCount][]b3SyncBlock
		var graphBlockCounts [GraphColorCount]int
		baseGraphBlock := 0
		for i := 0; i < activeColorCount; i++ {
			colorStart := baseGraphBlock
			colorIndex := uint8(activeColorIndices[i])

			b3InitBlocks(graphBlocks[baseGraphBlock:], graphJointDims[i], colorJointCounts[i], b3GraphJointBlock, colorIndex)
			baseGraphBlock += graphJointDims[i].count

			b3InitBlocks(graphBlocks[baseGraphBlock:], graphWideContactDims[i], colorWideContactCounts[i], b3GraphWideContactBlock, colorIndex)
			baseGraphBlock += graphWideContactDims[i].count

			b3InitBlocks(graphBlocks[baseGraphBlock:], graphMeshContactDims[i], colorMeshGroupCounts[i], b3GraphContactBlock, colorIndex)
			baseGraphBlock += graphMeshContactDims[i].count

			colorBlockCount := graphJointDims[i].count + graphWideContactDims[i].count + graphMeshContactDims[i].count
			graphBlockCounts[i] = colorBlockCount
			graphColorBlocks[i] = graphBlocks[colorStart : colorStart+colorBlockCount]
		}

		b3Assert(baseGraphBlock == graphBlockCount, "baseGraphBlock == graphBlockCount")

		stageIndex := 0
		stageIndex = b3InitStage(stages, stageIndex, b3StagePrepareJoints, jointBlocks, jointPrepareDim.count, math.MaxUint8)
		stageIndex = b3InitStage(stages, stageIndex, b3StagePrepareWideContacts, convexBlocks, convexPrepareDim.count, math.MaxUint8)
		stageIndex = b3InitStage(stages, stageIndex, b3StagePrepareContacts, meshBlocks, meshPrepareDim.count, math.MaxUint8)
		stageIndex = b3InitStage(stages, stageIndex, b3StageIntegrateVelocities, bodyBlocks, bodyDim.count, math.MaxUint8)
		stageIndex = b3InitColorStages(stages, stageIndex, b3StageWarmStart, 1, activeColorCount,
			graphColorBlocks[:], graphBlockCounts[:], activeColorIndices[:])
		stageIndex = b3InitColorStages(stages, stageIndex, b3StageSolve, b3SolverIterations, activeColorCount,
			graphColorBlocks[:], graphBlockCounts[:], activeColorIndices[:])
		stageIndex = b3InitStage(stages, stageIndex, b3StageIntegratePositions, bodyBlocks, bodyDim.count, math.MaxUint8)
		stageIndex = b3InitColorStages(stages, stageIndex, b3StageRelax, b3SolverRelaxIterations, activeColorCount,
			graphColorBlocks[:], graphBlockCounts[:], activeColorIndices[:])
		stageIndex = b3InitColorStages(stages, stageIndex, b3StageRestitution, 1, activeColorCount,
			graphColorBlocks[:], graphBlockCounts[:], activeColorIndices[:])
		stageIndex = b3InitStage(stages, stageIndex, b3StageStoreWideImpulses, convexBlocks, convexPrepareDim.count, math.MaxUint8)
		stageIndex = b3InitStage(stages, stageIndex, b3StageStoreImpulses, meshBlocks, meshPrepareDim.count, math.MaxUint8)

		b3Assert(stageIndex == stageCount, "stageIndex == stageCount")
		b3Assert(workerCount <= MaxWorkers, "workerCount <= MaxWorkers")

		stepContext.graph = graph
		stepContext.activeColorCount = activeColorCount
		stepContext.workerCount = workerCount
		stepContext.stageCount = stageCount
		stepContext.stages = stages
		stepContext.bodyBlocks = bodyBlocks
		stepContext.convexBlocks = convexBlocks
		stepContext.meshBlocks = meshBlocks
		stepContext.jointBlocks = jointBlocks
		stepContext.graphBlocks = graphBlocks
		stepContext.wideConstraints = wideConstraints
		stepContext.wideConstraintsW8 = wideConstraintsW8
		stepContext.wideContactCount = wideContactCount
		stepContext.wideMeshConstraints = wideMeshConstraints
		stepContext.wideMeshManifolds = wideMeshManifolds
		stepContext.wideMeshConstraintsW8 = wideMeshConstraintsW8
		stepContext.wideMeshManifoldsW8 = wideMeshManifoldsW8
		stepContext.wideMeshManifoldStarts = meshManifoldStarts
		stepContext.meshLaneOrder = meshLaneOrder
		stepContext.orchestratorIndex = NullIndex
		stepContext.atomicSyncBits.Store(0)
		stepContext.orchestratorClaimed.Store(0)

		world.profile.SolverSetup = GetMillisecondsAndReset(&setupTicks)

		stepContext.constraintTicks = GetTicks()

		jointIdCapacity := b3GetIdCapacity(&world.jointIdPool)
		contactIdCapacity := b3GetIdCapacity(&world.contactIdPool)
		for i := 0; i < workerCount; i++ {
			taskContext := &world.taskContexts.data[i]
			b3SetBitCountAndClear(&taskContext.jointStateBitSet, uint32(jointIdCapacity))
			b3SetBitCountAndClear(&taskContext.hitEventBitSet, uint32(contactIdCapacity))
			taskContext.hasHitEvents = false
		}

		// Split an awake island. This modifies:
		// - world island array and solver set
		// - island indices on bodies, contacts, and joints
		// Squeezed in here because it may be expensive and this is a safe place to put it.
		// Note: cannot split islands in parallel with FinalizeBodies.
		if world.splitIslandId != NullIndex {
			b3AddTask(stepContext, TaskIslandSplit, b3SplitIslandTask, world)
		}

		for i := 0; i < workerCount; i++ {
			workerContext := &stepContext.workerContexts[i]
			workerContext.context = stepContext
			workerContext.workerIndex = i

			b3AddTask(stepContext, TaskSolver, b3SolverTask, workerContext)
		}
	}

	return true
}

func b3BeginFinalize(world *b3World, stepContext *b3StepContext) {
	world.splitIslandId = NullIndex
	world.profile.Constraints = GetMilliseconds(stepContext.constraintTicks)

	stepContext.transformTicks = GetTicks()

	awakeSet := b3GetSolverSet(world, b3AwakeSet)
	awakeBodyCount := stepContext.awakeBodyCount
	b3Assert(awakeBodyCount == awakeSet.bodySims.count(), "awakeBodyCount == awakeSet.bodySims.count()")

	// Prepare the island bit set used in body finalization.
	awakeIslandCount := awakeSet.islandSims.count()
	for i := 0; i < world.workerCount; i++ {
		taskContext := &world.taskContexts.data[i]
		taskContext.sensorHits.clear()
		b3SetBitCountAndClear(&taskContext.awakeIslandBitSet, uint32(awakeIslandCount))
		taskContext.splitIslandId = NullIndex
		taskContext.splitSleepTime = 0.0
	}

	b3ValidateNoMoved(&world.broadPhase)

	// Finalize bodies. Must happen after the constraint solver and after island splitting.
	b3StageParallelFor(world, TaskFinalize, b3FinalizeBodiesTask, awakeBodyCount, 8, stepContext)
}

func b3BeginBullets(world *b3World, stepContext *b3StepContext) {
	overflow := &world.constraintGraph.colors[b3OverflowIndex]
	overflow.manifoldConstraints = nil
	overflow.contactConstraints = nil

	stepContext.graphBlocks = nil
	stepContext.jointBlocks = nil
	stepContext.meshBlocks = nil
	stepContext.convexBlocks = nil
	stepContext.bodyBlocks = nil
	stepContext.stages = nil
	stepContext.wideMeshConstraints = nil
	stepContext.wideMeshManifolds = nil
	stepContext.wideMeshConstraintsW8 = nil
	stepContext.wideMeshManifoldsW8 = nil
	stepContext.wideMeshManifoldStarts = nil
	stepContext.meshLaneOrder = nil
	stepContext.wideConstraints = nil
	stepContext.wideConstraintsW8 = nil

	world.profile.Transforms = GetMilliseconds(stepContext.transformTicks)

	// Report joint events
	{
		jointEventTicks := GetTicks()

		// Gather bits for all joints that have force/torque events
		jointStateBitSet := &world.taskContexts.data[0].jointStateBitSet
		for i := 1; i < world.workerCount; i++ {
			b3InPlaceUnion(jointStateBitSet, &world.taskContexts.data[i].jointStateBitSet)
		}

		{
			wordCount := jointStateBitSet.blockCount
			bits := jointStateBitSet.bits

			jointArray := world.joints.data
			worldIndex0 := world.worldId

			for k := uint32(0); k < wordCount; k++ {
				word := bits[k]
				for word != 0 {
					ctz := b3CTZ64(word)
					jointId := int(64*k + ctz)

					b3Assert(jointId < world.joints.capacity(), "jointId < world.joints.capacity()")

					joint := &jointArray[jointId]

					b3Assert(joint.setIndex == b3AwakeSet, "joint.setIndex == b3AwakeSet")

					event := JointEvent{
						JointId: JointId{
							Index1:     int32(jointId + 1),
							World0:     worldIndex0,
							Generation: joint.generation,
						},
						UserData: joint.userData,
					}

					world.jointEvents.push(event)

					// Clear the smallest set bit
					word = word & (word - 1)
				}
			}
		}

		world.profile.JointEvents = GetMilliseconds(jointEventTicks)
	}

	// Report hit events
	{
		hitTicks := GetTicks()

		b3Assert(world.contactHitEvents.count() == 0, "world.contactHitEvents.count() == 0")

		// Fast path: if no worker flagged any hit-event candidates during StoreImpulses, skip entirely.
		anyHitEvents := false
		for i := 0; i < world.workerCount; i++ {
			if world.taskContexts.data[i].hasHitEvents {
				anyHitEvents = true
				break
			}
		}

		if anyHitEvents {
			// Union per-worker bits into worker 0's bit set.
			hitEventBitSet := &world.taskContexts.data[0].hitEventBitSet
			for i := 1; i < world.workerCount; i++ {
				if world.taskContexts.data[i].hasHitEvents {
					b3InPlaceUnion(hitEventBitSet, &world.taskContexts.data[i].hitEventBitSet)
				}
			}

			threshold := world.hitEventThreshold
			contactArray := world.contacts.data
			worldId := world.worldId

			wordCount := hitEventBitSet.blockCount
			bits := hitEventBitSet.bits
			for k := uint32(0); k < wordCount; k++ {
				word := bits[k]
				for word != 0 {
					ctz := b3CTZ64(word)
					contactId := int(64*k + ctz)

					contact := &contactArray[contactId]
					b3Assert(contact.setIndex == b3AwakeSet && contact.colorIndex != NullIndex, "awake contact in graph")

					shapeA := &world.shapes.data[contact.shapeIdA]
					shapeB := &world.shapes.data[contact.shapeIdB]
					bodyA := &world.bodies.data[shapeA.bodyId]
					bodyB := &world.bodies.data[shapeB.bodyId]
					simA := b3GetBodySim(world, bodyA)
					simB := b3GetBodySim(world, bodyB)
					midCenter := LerpPosition(simA.center, simB.center, 0.5)

					event := ContactHitEvent{
						ApproachSpeed: threshold,
					}

					found := false
					triangleIndex := 0
					manifoldCount := contact.manifoldCount
					for i := 0; i < manifoldCount; i++ {
						manifold := &contact.manifolds[i]
						pointCount := manifold.PointCount
						for p := 0; p < pointCount; p++ {
							mp := &manifold.Points[p]
							approachSpeed := -mp.NormalVelocity

							// Need to check total impulse because the point may be speculative and not colliding
							if approachSpeed > event.ApproachSpeed && mp.TotalNormalImpulse > 0.0 {
								event.ApproachSpeed = approachSpeed
								event.Point = OffsetPos(midCenter, Lerp(mp.AnchorA, mp.AnchorB, 0.5))
								event.Normal = manifold.Normal
								triangleIndex = mp.TriangleIndex
								found = true
							}
						}
					}

					if found {
						event.ShapeIdA = ShapeId{Index1: int32(shapeA.id + 1), World0: worldId, Generation: shapeA.generation}
						event.ShapeIdB = ShapeId{Index1: int32(shapeB.id + 1), World0: worldId, Generation: shapeB.generation}

						event.ContactId = ContactId{
							Index1:     int32(contact.contactId + 1),
							World0:     worldId,
							Padding:    0,
							Generation: contact.generation,
						}

						// shapeB is never a compound today (asserted in b3CreateContact), so the
						// childIndex argument is irrelevant for it. shapeA carries the compound.
						event.UserMaterialIdA = b3GetShapeUserMaterialId(shapeA, contact.childIndex, triangleIndex)
						event.UserMaterialIdB = b3GetShapeUserMaterialId(shapeB, 0, triangleIndex)

						world.contactHitEvents.push(event)
					}

					// Clear the smallest set bit
					word = word & (word - 1)
				}
			}
		}

		world.profile.HitEvents = GetMilliseconds(hitTicks)
	}

	{
		refitTicks := GetTicks()

		b3DynamicTreeRefit(&world.broadPhase.trees[KinematicBody])
		b3DynamicTreeRefit(&world.broadPhase.trees[DynamicBody])

		b3ValidateBroadPhase(&world.broadPhase)

		world.profile.Refit = GetMilliseconds(refitTicks)
	}

	bulletBodyCount := int(stepContext.bulletBodyCount.Load())
	if bulletBodyCount > 0 {
		stepContext.bulletTicks = GetTicks()

		// Fast bullet bodies
		// Note: a bullet body may be moving slow
		minRange := 8
		b3StageParallelFor(world, TaskContinuous, b3BulletBodyTask, bulletBodyCount, minRange, stepContext)
	}
}

func b3EndBullets(world *b3World, stepContext *b3StepContext) {
	awakeSet := b3GetSolverSet(world, b3AwakeSet)

	bulletBodyCount := int(stepContext.bulletBodyCount.Load())
	if bulletBodyCount > 0 {
		// Serially enlarge broad-phase proxies for bullet shapes
		broadPhase := &world.broadPhase
		dynamicTree := &broadPhase.trees[DynamicBody]

		// Fast array access is important here
		bodyArray := world.bodies.data
		bodySimArray := awakeSet.bodySims.data
		shapeArray := world.shapes.data

		// Serially enlarge broad-phase proxies for bullet shapes
		bulletBodySimIndices := stepContext.bulletBodies

		// This loop has non-deterministic order but it shouldn't affect the result
		for i := 0; i < bulletBodyCount; i++ {
			bulletBodySim := &bodySimArray[bulletBodySimIndices[i]]
			if (bulletBodySim.flags & b3EnlargeBulletBounds) == 0 {
				continue
			}

			// Clear flag
			bulletBodySim.flags &^= b3EnlargeBulletBounds

			bodyId := bulletBodySim.bodyId
			b3Assert(0 <= bodyId && bodyId < world.bodies.count(), "valid bullet bodyId")
			bulletBody := &bodyArray[bodyId]

			shapeId := bulletBody.headShapeId
			for shapeId != NullIndex {
				shape := &shapeArray[shapeId]

				proxyKey := shape.proxyKey
				proxyId := b3ProxyId(proxyKey)
				b3Validate(b3ProxyType(proxyKey) == DynamicBody, "bullet proxy must be dynamic")

				treeAABB := DynamicTreeGetAABB(dynamicTree, proxyId)
				shapeFatAABB := world.fatAABBs.data[shapeId]

				if !AABBContains(treeAABB, shapeFatAABB) {
					DynamicTreeEnlargeProxy(dynamicTree, proxyId, shapeFatAABB)
				}

				shapeId = shape.nextShapeId
			}
		}

		world.profile.Bullets = GetMilliseconds(stepContext.bulletTicks)
	}

	stepContext.bulletBodies = nil
	stepContext.bulletBodyCount.Store(0)

	// Report sensor hits. This may include bullets sensor hits.
	{
		sensorHitTicks := GetTicks()

		workerCount := world.workerCount
		b3Assert(workerCount == world.taskContexts.count(), "workerCount == world.taskContexts.count()")

		for i := 0; i < workerCount; i++ {
			taskContext := &world.taskContexts.data[i]
			hitCount := taskContext.sensorHits.count()
			hits := taskContext.sensorHits.data

			for j := 0; j < hitCount; j++ {
				hit := hits[j]
				sensorShape := &world.shapes.data[hit.sensorId]
				visitor := &world.shapes.data[hit.visitorId]

				sensor := &world.sensors.data[sensorShape.sensorIndex]
				shapeRef := b3Visitor{
					shapeId:    hit.visitorId,
					generation: visitor.generation,
				}
				sensor.hits.push(shapeRef)
			}
		}

		world.profile.SensorHits = GetMilliseconds(sensorHitTicks)
	}

	// Island sleeping
	// This must be done last because putting islands to sleep invalidates the enlarged body bits.
	if world.enableSleep {
		sleepTicks := GetTicks()

		// Collect split island candidate for the next time step. No need to split if sleeping is disabled.
		b3Assert(world.splitIslandId == NullIndex, "world.splitIslandId == NullIndex")
		splitSleepTimer := float32(0.0)
		for i := 0; i < world.workerCount; i++ {
			taskContext := &world.taskContexts.data[i]
			if taskContext.splitIslandId != NullIndex && taskContext.splitSleepTime >= splitSleepTimer {
				b3Assert(taskContext.splitSleepTime > 0.0, "taskContext.splitSleepTime > 0.0")

				// Tie breaking for determinism. Largest island id wins. Needed due to work stealing.
				if taskContext.splitSleepTime == splitSleepTimer && taskContext.splitIslandId < world.splitIslandId {
					continue
				}

				world.splitIslandId = taskContext.splitIslandId
				splitSleepTimer = taskContext.splitSleepTime
			}
		}

		awakeIslandBitSet := &world.taskContexts.data[0].awakeIslandBitSet
		for i := 1; i < world.workerCount; i++ {
			b3InPlaceUnion(awakeIslandBitSet, &world.taskContexts.data[i].awakeIslandBitSet)
		}

		// Need to process in reverse because this moves islands to sleeping solver sets.
		islands := awakeSet.islandSims.data
		count := awakeSet.islandSims.count()
		for islandIndex := count - 1; islandIndex >= 0; islandIndex-- {
			if b3GetBit(awakeIslandBitSet, uint32(islandIndex)) {
				// this island is still awake
				continue
			}

			island := &islands[islandIndex]
			islandId := island.islandId

			b3TrySleepIsland(world, islandId)
		}

		b3ValidateSolverSets(world)

		world.profile.SleepIslands = GetMilliseconds(sleepTicks)
	}
}
