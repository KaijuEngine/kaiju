// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"bytes"
	"encoding/binary"
	"math"
	"path/filepath"
	"testing"
)

// ---- Private wagon helper for TireJointReplay (avoids symbol conflict with wagon_test.go) ----

type recWagonGait int

const (
	recWagonBack recWagonGait = iota
	recWagonHalt
	recWagonWalk
	recWagonTrot
	recWagonCanter
	recWagonGallop
	recWagonGaitCount
)

type recWagonWheelIndex int

const (
	recWagonFrontLeft recWagonWheelIndex = iota
	recWagonFrontRight
	recWagonRearLeft
	recWagonRearRight
	recWagonWheelCount
)

const recWagonRingCount = 12

type recWagonTuning struct {
	suspensionTravel       float32
	suspensionRestLength   float32
	suspensionHertz        float32
	suspensionDampingRatio float32
	bumpDampingRatio       float32
	maxSuspensionForce     float32
	bumpStopHertz          float32
	bumpStopDampingRatio   float32
	lateralFriction        float32
	rollingFriction        float32
	rollingResistance      float32
	brakeForce             float32
	tireForceHeight        float32
	draftGain              float32
	draft                  [recWagonGaitCount]float32
	holdback               float32
	strainDraft            float32
	strainSpeed            float32
	strainDuration         float32
	strainRecovery         float32
	gaitSpeed              [recWagonGaitCount]float32
	maxSteer               float32
	steerRate              float32
	maxLateralAcceleration float32
	maxGroundAngle         float32
	rollHertz              float32
	rollDampingRatio       float32
	maxRollTorque          float32
	horsePitchHertz        float32
	horsePitchDampingRatio float32
}

type recWagonDef struct {
	position     Pos
	rotation     Quat
	mass         float32
	categoryBits uint64
	tuning       recWagonTuning
}

type recWagonInput struct {
	gait  recWagonGait
	steer float32
	brake bool
}

type recWagonWheel struct {
	radius           float32
	halfWidth        float32
	steered          bool
	braked           bool
	baseMount        Vec3
	jointId          JointId
	groundId         BodyId
	jointSteer       float32
	jointBrake       float32
	grounded         bool
	contactPoint     Pos
	contactNormal    Vec3
	suspensionLength float32
	normalForce      float32
	lateralForce     float32
	rollingForce     float32
	saturated        bool
	spinAngle        float32
	spinSpeed        float32
}

type recWagon struct {
	worldId          WorldId
	chassisId        BodyId
	categoryBits     uint64
	tuning           recWagonTuning
	tuningChanged    bool
	mass             float32
	weight           float32
	kingbolt         Vec3
	halfTrack        float32
	wheelbase        float32
	shaftLength      float32
	axleRadius       float32
	tugDistance      float32
	tugHeight        float32
	halfStride       float32
	maxShaftPitch    float32
	wheels           [recWagonWheelCount]recWagonWheel
	rollAnchorId     BodyId
	rollJointId      JointId
	rollUp           Vec3
	rollTorque       float32
	gait             recWagonGait
	brake            bool
	steer            float32
	steerLimit       float32
	speed            float32
	draftForce       float32
	strain           float32
	strainTime       float32
	strainSpent      bool
	overlapCastCount int
	shaftPitch       float32
	shaftPitchRate   float32
	targetShaftPitch float32
	shaftDirection   Vec3
	horsePitch       float32
	horsePitchRate   float32
	horseTransform   WorldTransform
	hooves           [2]Pos
	hoofGrounded     [2]bool
}

func recDefaultWagonTuning() recWagonTuning {
	var tuning recWagonTuning
	tuning.suspensionTravel = 0.2
	tuning.suspensionRestLength = 0.30
	tuning.suspensionHertz = 2.0
	tuning.suspensionDampingRatio = 1.0
	tuning.bumpDampingRatio = 0.15
	tuning.maxSuspensionForce = 1.0
	tuning.bumpStopHertz = 5.0
	tuning.bumpStopDampingRatio = 1.0
	tuning.lateralFriction = 0.55
	tuning.rollingFriction = 0.55
	tuning.rollingResistance = 0.02
	tuning.brakeForce = 0.5
	tuning.tireForceHeight = 0.0
	tuning.draftGain = 5.0
	tuning.draft[recWagonBack] = 0.1
	tuning.draft[recWagonHalt] = 0.0
	tuning.draft[recWagonWalk] = 0.1
	tuning.draft[recWagonTrot] = 0.15
	tuning.draft[recWagonCanter] = 0.2
	tuning.draft[recWagonGallop] = 0.25
	tuning.holdback = 0.15
	tuning.strainDraft = 0.6
	tuning.strainSpeed = 0.5
	tuning.strainDuration = 3.0
	tuning.strainRecovery = 6.0
	tuning.gaitSpeed[recWagonBack] = -1.0
	tuning.gaitSpeed[recWagonHalt] = 0.0
	tuning.gaitSpeed[recWagonWalk] = 1.6
	tuning.gaitSpeed[recWagonTrot] = 4.0
	tuning.gaitSpeed[recWagonCanter] = 7.0
	tuning.gaitSpeed[recWagonGallop] = 12.0
	tuning.maxSteer = 0.25 * PI
	tuning.maxLateralAcceleration = 0.35
	tuning.steerRate = PI / 6.0
	tuning.maxGroundAngle = 85.0 * PI / 180.0
	tuning.rollHertz = 1.0
	tuning.rollDampingRatio = 1.0
	tuning.maxRollTorque = 1.0
	tuning.horsePitchHertz = 3.0
	tuning.horsePitchDampingRatio = 1.0
	return tuning
}

func recDefaultWagonDef() recWagonDef {
	return recWagonDef{
		position:     Pos{0, 0, 0},
		rotation:     QuatIdentity,
		mass:         700.0,
		categoryBits: 0x4000000000000000,
		tuning:       recDefaultWagonTuning(),
	}
}

func recWagonGetKingbolt(wagon *recWagon) Pos {
	return BodyGetWorldPoint(wagon.chassisId, wagon.kingbolt)
}

func recWagonGetHeading(wagon *recWagon) Vec3 {
	q := BodyGetRotation(wagon.chassisId)
	heading := RotateVector(MulQuat(q, MakeQuatFromAxisAngle(Vec3AxisY, wagon.steer)), Vec3AxisX)
	heading.Y = 0.0
	return Normalize(heading)
}

func recWagonCastHoof(wagon *recWagon, point Pos, up Vec3) (Pos, bool) {
	filter := DefaultQueryFilter()
	filter.CategoryBits = wagon.categoryBits
	filter.MaskBits = ^wagon.categoryBits

	above := 2.0 * wagon.tugHeight
	below := 2.0*wagon.tugHeight + wagon.tugDistance
	origin := OffsetPos(point, MulSV(above, up))
	ray := WorldCastRayClosest(wagon.worldId, origin, MulSV(-(above+below), up), filter)
	if !ray.Hit || ray.Fraction <= 0.0 {
		return Pos{}, false
	}
	return ray.Point, true
}

func recWagonSpringToward(value, rate *float32, target, hertz, dampingRatio, timeStep float32) {
	if timeStep == 0.0 || hertz <= 0.0 {
		*value = target
		*rate = 0.0
		return
	}
	omega := 2.0 * PI * hertz
	h := timeStep
	*rate = (*rate + h*omega*omega*(target-*value)) / (1.0 + 2.0*dampingRatio*omega*h + omega*omega*h*h)
	*value += h * *rate
}

func recWagonUpdateHorse(wagon *recWagon, timeStep float32) {
	up := Normalize(Neg(WorldGetGravity(wagon.worldId)))
	kingbolt := recWagonGetKingbolt(wagon)
	heading := recWagonGetHeading(wagon)
	maxSine := float32(math.Sin(float64(wagon.maxShaftPitch)))

	pitch := wagon.targetShaftPitch
	groundHeight := -wagon.tugHeight
	fore := groundHeight
	hind := groundHeight
	var hooves [2]Pos
	var grounded [2]bool

	for iteration := 0; iteration < 3; iteration++ {
		reach := wagon.tugDistance * float32(math.Cos(float64(pitch)))
		under := OffsetPos(kingbolt, MulSV(reach, heading))
		feet := [2]Pos{
			OffsetPos(under, MulSV(wagon.halfStride, heading)),
			OffsetPos(under, MulSV(-wagon.halfStride, heading)),
		}
		var heights [2]float32
		for i := 0; i < 2; i++ {
			hooves[i], grounded[i] = recWagonCastHoof(wagon, feet[i], up)
			if grounded[i] {
				heights[i] = Dot(SubPos(hooves[i], kingbolt), up)
			}
		}
		if !grounded[0] && !grounded[1] {
			break
		}
		if grounded[0] {
			fore = heights[0]
		} else {
			fore = heights[1]
		}
		if grounded[1] {
			hind = heights[1]
		} else {
			hind = heights[0]
		}
		groundHeight = 0.5 * (fore + hind)
		sine := ClampFloat((groundHeight+wagon.tugHeight)/wagon.tugDistance, -maxSine, maxSine)
		pitch = float32(math.Asin(float64(sine)))
	}

	tuning := &wagon.tuning
	wagon.targetShaftPitch = pitch
	recWagonSpringToward(&wagon.shaftPitch, &wagon.shaftPitchRate, pitch, tuning.horsePitchHertz, tuning.horsePitchDampingRatio, timeStep)
	pitch = ClampFloat(wagon.shaftPitch, -wagon.maxShaftPitch, wagon.maxShaftPitch)
	wagon.shaftDirection = Blend2(float32(math.Cos(float64(pitch))), heading, float32(math.Sin(float64(pitch))), up)

	reach := wagon.tugDistance * float32(math.Cos(float64(pitch)))
	rootHeight := wagon.tugDistance*float32(math.Sin(float64(pitch))) - wagon.tugHeight
	root := OffsetPos(kingbolt, MulAdd(MulSV(reach, heading), rootHeight, up))

	yaw := float32(math.Atan2(float64(-heading.Z), float64(heading.X)))
	bodyPitch := float32(math.Atan2(float64(fore-hind), float64(2.0*wagon.halfStride)))
	recWagonSpringToward(&wagon.horsePitch, &wagon.horsePitchRate, bodyPitch, tuning.horsePitchHertz, tuning.horsePitchDampingRatio, timeStep)
	q := MulQuat(MakeQuatFromAxisAngle(Vec3AxisY, yaw), MakeQuatFromAxisAngle(Vec3AxisZ, wagon.horsePitch))
	wagon.horseTransform = WorldTransform{P: root, Q: q}

	for i := 0; i < 2; i++ {
		side := float32(1.0)
		height := fore
		if i == 1 {
			side = -1.0
			height = hind
		}
		wagon.hooves[i] = OffsetPos(kingbolt, MulAdd(MulSV(reach+side*wagon.halfStride, heading), height, up))
		wagon.hoofGrounded[i] = grounded[i]
	}
}

func recWagonMakeWheelFrame(steer float32) Quat {
	upright := MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)
	return MulQuat(MakeQuatFromAxisAngle(Vec3AxisY, steer), upright)
}

func recWagonGetWheelMount(wagon *recWagon, wheel *recWagonWheel, steer float32) Vec3 {
	if !wheel.steered {
		return wheel.baseMount
	}
	arm := Sub(wheel.baseMount, wagon.kingbolt)
	arm.Y = 0.0
	turned := RotateVector(MakeQuatFromAxisAngle(Vec3AxisY, steer), arm)
	return Vec3{X: wagon.kingbolt.X + turned.X, Y: wheel.baseMount.Y, Z: wagon.kingbolt.Z + turned.Z}
}

func recCreateWagon(worldId WorldId, def *recWagonDef) recWagon {
	var wagon recWagon
	wagon.worldId = worldId
	wagon.categoryBits = def.categoryBits
	wagon.tuning = def.tuning
	wagon.halfTrack = 0.725
	wagon.shaftLength = 2.75
	wagon.tugDistance = 1.65
	wagon.tugHeight = 1.1
	wagon.halfStride = 0.7
	wagon.maxShaftPitch = 0.25 * PI
	wagon.gait = recWagonHalt
	wagon.brake = true

	rearRadius := float32(0.55)
	frontRadius := float32(0.45)
	halfWidth := float32(0.04)
	travel := def.tuning.suspensionTravel

	bedHalfLength := float32(1.6)
	bedHalfHeight := float32(0.2)
	bedHalfWidth := float32(0.6)
	bedCenter := Vec3{-0.1, 1.15, 0.0}

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = def.position
	bodyDef.Rotation = def.rotation
	bodyDef.Name = "wagon"
	wagon.chassisId = CreateBody(worldId, &bodyDef)
	wagon.rollAnchorId = NullBodyId
	wagon.rollJointId = NullJointId

	volume := 8.0 * bedHalfLength * bedHalfHeight * bedHalfWidth
	shapeDef := DefaultShapeDef()
	shapeDef.Density = def.mass / volume
	shapeDef.Filter.CategoryBits = def.categoryBits
	bed := MakeOffsetBoxHull(bedHalfLength, bedHalfHeight, bedHalfWidth, bedCenter)
	CreateHullShape(wagon.chassisId, &shapeDef, &bed.Base)

	axleRadius := float32(0.08)
	axleHalfLength := wagon.halfTrack + halfWidth
	axleDef := DefaultShapeDef()
	axleDef.Density = 0.0
	axleDef.Filter.CategoryBits = def.categoryBits
	axleX := [2]float32{1.0, -1.0}
	axleY := [2]float32{frontRadius + travel, rearRadius + travel}
	for i := 0; i < 2; i++ {
		axle := Capsule{
			Center1: Vec3{axleX[i], axleY[i], -axleHalfLength},
			Center2: Vec3{axleX[i], axleY[i], axleHalfLength},
			Radius:  axleRadius,
		}
		CreateCapsuleShape(wagon.chassisId, &axleDef, &axle)
	}
	wagon.axleRadius = axleRadius

	massData := BodyGetMassData(wagon.chassisId)
	massData.Center = Vec3{-0.1, 0.8, 0.0}
	BodySetMassData(wagon.chassisId, massData)

	wagon.mass = BodyGetMass(wagon.chassisId)
	gravity := WorldGetGravity(worldId)
	wagon.weight = wagon.mass * Length(gravity)

	wagon.kingbolt = Vec3{1.0, frontRadius + travel, 0.0}
	rearAxle := float32(-1.0)
	wagon.wheelbase = wagon.kingbolt.X - rearAxle

	for i := recWagonWheelIndex(0); i < recWagonWheelCount; i++ {
		wheel := &wagon.wheels[i]
		front := i == recWagonFrontLeft || i == recWagonFrontRight
		side := float32(1.0)
		if i == recWagonFrontLeft || i == recWagonRearLeft {
			side = -1.0
		}
		if front {
			wheel.radius = frontRadius
		} else {
			wheel.radius = rearRadius
		}
		wheel.halfWidth = halfWidth
		wheel.steered = front
		wheel.braked = !front
		x := rearAxle
		if front {
			x = wagon.kingbolt.X
		}
		wheel.baseMount = Vec3{x, wheel.radius + travel, side * wagon.halfTrack}
		wheel.jointId = NullJointId
		wheel.groundId = NullBodyId
		wheel.suspensionLength = travel
	}

	recWagonUpdateHorse(&wagon, 0.0)
	return wagon
}

func recWagonDestroyRollJoint(wagon *recWagon) {
	if BodyIsValid(wagon.rollAnchorId) {
		DestroyBody(wagon.rollAnchorId)
	}
	wagon.rollAnchorId = NullBodyId
	wagon.rollJointId = NullJointId
	wagon.rollTorque = 0.0
}

func recDestroyWagon(wagon *recWagon) {
	recWagonDestroyRollJoint(wagon)
	if BodyIsValid(wagon.chassisId) {
		DestroyBody(wagon.chassisId)
	}
	*wagon = recWagon{}
}

type recWheelCastContext struct {
	shapeId  ShapeId
	point    Pos
	normal   Vec3
	fraction float32
	up       Vec3
	minUpDot float32
	hit      bool
}

func recWheelCastFcn(shapeId ShapeId, point Pos, normal Vec3, fraction float32, userMaterialId uint64,
	triangleIndex, childIndex int, context any) float32 {
	ctx := context.(*recWheelCastContext)
	ctx.shapeId = shapeId
	ctx.point = point
	ctx.normal = normal
	ctx.fraction = fraction
	ctx.hit = true
	return fraction
}

type recWheelContact struct {
	hit        bool
	overlapped bool
	groundId   BodyId
	point      Pos
	normal     Vec3
}

func recWagonCastWheel(wagon *recWagon, wheel *recWagonWheel, transform WorldTransform, steer float32) recWheelContact {
	up := RotateVector(transform.Q, Vec3AxisY)
	wheelRotation := MulQuat(transform.Q, MakeQuatFromAxisAngle(Vec3AxisY, steer))
	forward := RotateVector(wheelRotation, Vec3AxisX)

	ringRadius := wheel.radius - wheel.halfWidth
	var points [recWagonRingCount]Vec3
	deltaAngle := 2.0 * PI / float32(recWagonRingCount)
	cs := ComputeCosSin(deltaAngle)
	radial := Vec2{ringRadius, 0.0}
	for i := 0; i < recWagonRingCount; i++ {
		points[i] = Blend2(radial.X, up, radial.Y, forward)
		radial = Vec2{
			X: cs.Cosine*radial.X - cs.Sine*radial.Y,
			Y: cs.Sine*radial.X + cs.Cosine*radial.Y,
		}
	}

	proxy := ShapeProxy{Points: points[:], Radius: wheel.halfWidth}

	lift := 0.5 * wheel.radius
	travel := wagon.tuning.suspensionTravel
	reach := lift + travel + 0.05

	mount := recWagonGetWheelMount(wagon, wheel, steer)
	origin := TransformWorldPoint(transform, MulAdd(mount, lift, Vec3AxisY))

	filter := DefaultQueryFilter()
	filter.CategoryBits = wagon.categoryBits
	filter.MaskBits = ^wagon.categoryBits

	ctx := recWheelCastContext{
		up:       up,
		minUpDot: float32(math.Cos(float64(wagon.tuning.maxGroundAngle))),
		fraction: 1.0,
	}

	WorldCastShape(wagon.worldId, origin, &proxy, MulSV(-reach, up), filter, recWheelCastFcn, &ctx)

	var contact recWheelContact
	if !ctx.hit {
		return contact
	}

	overlapped := ctx.fraction <= 0.0
	normal := ctx.normal
	point := ctx.point
	if !overlapped {
		axle := Cross(forward, up)
		hub := OffsetPos(origin, MulSV(-ctx.fraction*reach, up))
		toHub := SubPos(hub, point)
		toHub = MulSub(toHub, Dot(toHub, axle), axle)
		var distance float32
		inPlane := GetLengthAndNormalize(&distance, toHub)
		lean := Dot(normal, axle)
		upright := float32(math.Sqrt(float64(MaxFloat(0.0, 1.0-lean*lean))))
		if distance > 0.5*wheel.radius {
			normal = Blend2(upright, inPlane, lean, axle)
		}
		contactRadius := ringRadius*upright + wheel.halfWidth
		point = OffsetPos(hub, MulSV(-contactRadius, normal))
	}

	wall := Dot(normal, up) < ctx.minUpDot
	if !overlapped && !wall {
		contact.hit = true
		contact.groundId = ShapeGetBody(ctx.shapeId)
		contact.point = point
		contact.normal = normal
		return contact
	}

	contact.overlapped = overlapped
	rayOrigin := TransformWorldPoint(transform, MulAdd(mount, lift+wheel.radius, Vec3AxisY))
	rayTranslation := MulSV(-(reach + 2.0*wheel.radius), up)
	ray := WorldCastRayClosest(wagon.worldId, rayOrigin, rayTranslation, filter)
	if ray.Hit && ray.Fraction > 0.0 && Dot(ray.Normal, up) >= ctx.minUpDot {
		contact.hit = true
		contact.groundId = ShapeGetBody(ray.ShapeId)
		contact.point = ray.Point
		contact.normal = ray.Normal
	}
	return contact
}

func recWagonDestroyWheelJoint(wheel *recWagonWheel) {
	if JointIsValid(wheel.jointId) {
		DestroyJoint(wheel.jointId, false)
	}
	wheel.jointId = NullJointId
	wheel.groundId = NullBodyId
}

func recWagonUpdateWheelJoint(wagon *recWagon, wheel *recWagonWheel, contact recWheelContact, steer, brakeForce float32) {
	valid := JointIsValid(wheel.jointId)
	if valid && !wagon.tuningChanged && wheel.groundId == contact.groundId {
		localPoint := BodyGetLocalPoint(contact.groundId, contact.point)
		TireJointSetContact(wheel.jointId, localPoint, contact.normal)
		if wheel.steered && wheel.jointSteer != steer {
			frameB := Transform{P: recWagonGetWheelMount(wagon, wheel, steer), Q: recWagonMakeWheelFrame(steer)}
			JointSetLocalFrameB(wheel.jointId, frameB)
			wheel.jointSteer = steer
		}
		if wheel.jointBrake != brakeForce {
			TireJointSetBrakeForce(wheel.jointId, brakeForce)
			wheel.jointBrake = brakeForce
		}
		return
	}

	def := DefaultTireJointDef()
	if valid {
		def.SuspensionImpulse = TireJointGetSuspensionImpulse(wheel.jointId)
		def.StopImpulse = TireJointGetStopImpulse(wheel.jointId)
		def.LateralImpulse = TireJointGetLateralImpulse(wheel.jointId)
		def.RollingImpulse = TireJointGetRollingImpulse(wheel.jointId)
		recWagonDestroyWheelJoint(wheel)
	}

	tuning := &wagon.tuning
	def.Base.BodyIdA = contact.groundId
	def.Base.BodyIdB = wagon.chassisId
	def.Base.LocalFrameA.P = BodyGetLocalPoint(contact.groundId, contact.point)
	def.Base.LocalFrameB = Transform{P: recWagonGetWheelMount(wagon, wheel, steer), Q: recWagonMakeWheelFrame(steer)}
	def.Base.CollideConnected = true
	def.Normal = contact.normal
	def.Radius = wheel.radius
	def.HalfWidth = wheel.halfWidth
	def.MaxSuspensionLength = tuning.suspensionTravel
	def.RestLength = tuning.suspensionRestLength
	def.SuspensionHertz = tuning.suspensionHertz
	def.SuspensionDampingRatio = tuning.suspensionDampingRatio
	def.BumpDampingRatio = tuning.bumpDampingRatio
	def.MaxSuspensionForce = tuning.maxSuspensionForce * wagon.weight
	def.BumpStopHertz = tuning.bumpStopHertz
	def.BumpStopDampingRatio = tuning.bumpStopDampingRatio
	def.LateralFriction = tuning.lateralFriction
	def.RollingFriction = tuning.rollingFriction
	def.RollingResistance = tuning.rollingResistance
	def.BrakeForce = brakeForce
	def.TireForceHeight = tuning.tireForceHeight

	wheel.jointId = CreateTireJoint(wagon.worldId, &def)
	wheel.groundId = contact.groundId
	wheel.jointSteer = steer
	wheel.jointBrake = brakeForce
}

func recWagonUpdateRollJoint(wagon *recWagon, transform WorldTransform) {
	tuning := &wagon.tuning
	if tuning.maxRollTorque <= 0.0 || tuning.rollHertz <= 0.0 {
		recWagonDestroyRollJoint(wagon)
		return
	}

	groundUp := Vec3Zero
	for i := recWagonWheelIndex(0); i < recWagonWheelCount; i++ {
		if wagon.wheels[i].grounded {
			groundUp = Add(groundUp, wagon.wheels[i].contactNormal)
		}
	}
	if LengthSquared(groundUp) == 0.0 {
		groundUp = Neg(WorldGetGravity(wagon.worldId))
	}

	forward := RotateVector(transform.Q, Vec3AxisX)
	var length float32
	up := GetLengthAndNormalize(&length, MulSub(groundUp, Dot(groundUp, forward), forward))
	if length < 0.1 {
		up = wagon.rollUp
	}

	maxTorque := tuning.maxRollTorque * wagon.weight * wagon.halfTrack

	if !JointIsValid(wagon.rollJointId) {
		bodyDef := DefaultBodyDef()
		bodyDef.Position = transform.P
		bodyDef.Name = "wagon roll anchor"
		wagon.rollAnchorId = CreateBody(wagon.worldId, &bodyDef)

		def := DefaultParallelJointDef()
		def.Base.BodyIdA = wagon.rollAnchorId
		def.Base.BodyIdB = wagon.chassisId
		def.Base.LocalFrameA.Q = ComputeQuatBetweenUnitVectors(Vec3AxisZ, up)
		def.Base.LocalFrameB.P = BodyGetMassData(wagon.chassisId).Center
		def.Base.LocalFrameB.Q = MakeQuatFromAxisAngle(Vec3AxisX, -0.5*PI)
		def.Hertz = tuning.rollHertz
		def.DampingRatio = tuning.rollDampingRatio
		def.MaxTorque = maxTorque
		wagon.rollJointId = CreateParallelJoint(wagon.worldId, &def)
		wagon.rollUp = up
		return
	}

	if wagon.tuningChanged {
		ParallelJointSetSpringHertz(wagon.rollJointId, tuning.rollHertz)
		ParallelJointSetSpringDampingRatio(wagon.rollJointId, tuning.rollDampingRatio)
		ParallelJointSetMaxTorque(wagon.rollJointId, maxTorque)
	}

	if Dot(up, wagon.rollUp) < 0.99999 {
		frameA := Transform{P: Vec3Zero, Q: ComputeQuatBetweenUnitVectors(Vec3AxisZ, up)}
		JointSetLocalFrameA(wagon.rollJointId, frameA)
		wagon.rollUp = up
	}
}

func recUpdateWagon(wagon *recWagon, input recWagonInput, timeStep float32) {
	tuning := &wagon.tuning

	forward := RotateVector(BodyGetRotation(wagon.chassisId), Vec3AxisX)
	forwardSpeed := Dot(BodyGetLinearVelocity(wagon.chassisId), forward)
	lateralLimit := tuning.maxLateralAcceleration * Length(WorldGetGravity(wagon.worldId))
	maxSteer := tuning.maxSteer
	speedSquared := forwardSpeed * forwardSpeed
	if speedSquared*float32(math.Tan(float64(maxSteer))) > wagon.wheelbase*lateralLimit {
		maxSteer = float32(math.Atan(float64(wagon.wheelbase * lateralLimit / speedSquared)))
	}
	wagon.steerLimit = maxSteer

	targetSteer := ClampFloat(input.steer, -maxSteer, maxSteer)
	maxTurn := tuning.steerRate * timeStep
	steer := wagon.steer + ClampFloat(targetSteer-wagon.steer, -maxTurn, maxTurn)

	moving := input.gait != recWagonHalt
	steering := steer != wagon.steer
	braking := input.brake

	if !BodyIsAwake(wagon.chassisId) {
		if !moving && !steering && braking == wagon.brake && !wagon.tuningChanged {
			wagon.gait = input.gait
			return
		}
		BodySetAwake(wagon.chassisId, true)
	}

	wagon.gait = input.gait
	wagon.brake = braking
	wagon.steer = steer

	transform := BodyGetTransform(wagon.chassisId)

	for i := recWagonWheelIndex(0); i < recWagonWheelCount; i++ {
		wheel := &wagon.wheels[i]
		wheelSteer := float32(0.0)
		if wheel.steered {
			wheelSteer = steer
		}
		brakeForce := float32(0.0)
		if braking && wheel.braked {
			brakeForce = tuning.brakeForce * wagon.weight
		}

		contact := recWagonCastWheel(wagon, wheel, transform, wheelSteer)
		wheel.grounded = contact.hit
		if contact.overlapped {
			wagon.overlapCastCount++
		}

		if !contact.hit {
			recWagonDestroyWheelJoint(wheel)
			continue
		}

		wheel.contactPoint = contact.point
		wheel.contactNormal = contact.normal
		recWagonUpdateWheelJoint(wagon, wheel, contact, wheelSteer, brakeForce)
	}

	recWagonUpdateRollJoint(wagon, transform)
	wagon.tuningChanged = false
	recWagonUpdateHorse(wagon, timeStep)

	heading := wagon.shaftDirection
	kingbolt := recWagonGetKingbolt(wagon)
	wagon.speed = Dot(BodyGetWorldPointVelocity(wagon.chassisId, kingbolt), heading)
	wagon.draftForce = 0.0

	target := tuning.gaitSpeed[input.gait]
	stalled := moving && target > 0.0 && wagon.speed < tuning.strainSpeed
	straining := stalled && !wagon.strainSpent && tuning.strainDuration > 0.0
	if straining {
		wagon.strainTime += timeStep
		wagon.strainSpent = wagon.strainTime >= tuning.strainDuration
	} else {
		recoveryRate := float32(math.MaxFloat32)
		if tuning.strainRecovery > 0.0 {
			recoveryRate = tuning.strainDuration / tuning.strainRecovery
		}
		wagon.strainTime = MaxFloat(wagon.strainTime-recoveryRate*timeStep, 0.0)
		wagon.strainSpent = wagon.strainSpent && wagon.strainTime > 0.0
	}

	strainRate := 2.0 * timeStep
	strainTarget := float32(0.0)
	if straining {
		strainTarget = 1.0
	}
	wagon.strain += ClampFloat(strainTarget-wagon.strain, -strainRate, strainRate)

	if moving {
		draft := tuning.draft[input.gait]
		draft += wagon.strain * MaxFloat(tuning.strainDraft-draft, 0.0)
		force := wagon.mass * tuning.draftGain * (target - wagon.speed)
		force = ClampFloat(force, -tuning.holdback*wagon.weight, draft*wagon.weight)
		wagon.draftForce = force
		BodyApplyForce(wagon.chassisId, MulSV(force, heading), kingbolt, true)
	}
}

func recUpdateWagonResults(wagon *recWagon, timeStep float32) {
	awake := BodyIsAwake(wagon.chassisId)
	transform := BodyGetTransform(wagon.chassisId)

	wagon.rollTorque = 0.0
	if JointIsValid(wagon.rollJointId) {
		wagon.rollTorque = Length(JointGetConstraintTorque(wagon.rollJointId))
	}

	for i := recWagonWheelIndex(0); i < recWagonWheelCount; i++ {
		wheel := &wagon.wheels[i]
		if !JointIsValid(wheel.jointId) {
			wheel.jointId = NullJointId
			wheel.groundId = NullBodyId
			wheel.grounded = false
			wheel.normalForce = 0.0
			wheel.lateralForce = 0.0
			wheel.rollingForce = 0.0
			wheel.saturated = false
			wheel.suspensionLength = wagon.tuning.suspensionTravel
			wheel.spinAngle = UnwindAngle(wheel.spinAngle + wheel.spinSpeed*timeStep)
			continue
		}

		length := TireJointGetSuspensionLength(wheel.jointId)
		wheel.suspensionLength = ClampFloat(length, 0.0, wagon.tuning.suspensionTravel)
		wheel.normalForce = TireJointGetNormalForce(wheel.jointId)
		wheel.lateralForce = TireJointGetLateralForce(wheel.jointId)
		wheel.rollingForce = TireJointGetRollingForce(wheel.jointId)
		wheel.saturated = TireJointIsSaturated(wheel.jointId)

		if !awake {
			wheel.spinSpeed = 0.0
			continue
		}

		steer := float32(0.0)
		if wheel.steered {
			steer = wagon.steer
		}
		mount := recWagonGetWheelMount(wagon, wheel, steer)
		hub := TransformWorldPoint(transform, MulSub(mount, wheel.suspensionLength, Vec3AxisY))
		wheelRotation := MulQuat(transform.Q, MakeQuatFromAxisAngle(Vec3AxisY, steer))
		forward := RotateVector(wheelRotation, Vec3AxisX)
		groundSpeed := Dot(BodyGetWorldPointVelocity(wagon.chassisId, hub), forward)

		locked := wheel.saturated && wagon.brake && wheel.braked
		if locked {
			wheel.spinSpeed = 0.0
		} else {
			wheel.spinSpeed = -groundSpeed / wheel.radius
		}
		wheel.spinAngle = UnwindAngle(wheel.spinAngle + wheel.spinSpeed*timeStep)
	}
}

// ---- Test callbacks & helpers ----

type recDebugShapeCounters struct {
	created   int
	destroyed int
}

func recTestCreateDebugShape(debugShape *DebugShape, userContext any) any {
	counters := userContext.(*recDebugShapeCounters)
	counters.created++
	return userContext
}

func recTestDestroyDebugShape(userShape any, userContext any) {
	counters := userContext.(*recDebugShapeCounters)
	counters.destroyed++
}

func recTestDrawShape(userShape any, transform WorldTransform, color HexColor, context any) {
}

func recTestDrawWorld(worldId WorldId) {
	draw := DefaultDebugDraw()
	draw.DrawShapeFcn = recTestDrawShape
	draw.DrawShapes = true
	const big float32 = 1.0e6
	draw.DrawingBounds = AABB{LowerBound: Vec3{-big, -big, -big}, UpperBound: Vec3{big, big, big}}
	WorldDraw(worldId, &draw, DefaultMaskBits)
}

func recQueryReplayOverlapFcn(shapeId ShapeId, context any) bool {
	return true
}

func recQueryReplayCastFcn(shapeId ShapeId, point Pos, normal Vec3, fraction float32,
	userMaterialId uint64, triangleIndex, childIndex int, context any) float32 {
	return fraction
}

func recCompoundHitCastFcn(shapeId ShapeId, point Pos, normal Vec3, fraction float32,
	userMaterialId uint64, triangleIndex, childIndex int, context any) float32 {
	if ShapeGetType(shapeId) == CompoundShape {
		*(context.(*bool)) = true
	}
	return 1.0
}

func recQueryReplayPlaneFcn(shapeId ShapeId, planes []PlaneResult, context any) bool {
	return true
}

func recQueryReplayMoverFilterFcn(shapeId ShapeId, context any) bool {
	return true
}

func recReplaySafetyFactor(player *RecPlayer, name string) float32 {
	count := RecPlayerGetBodyCount(player)
	for i := 0; i < count; i++ {
		bodyId := RecPlayerGetBodyId(player, i)
		if BodyIsValid(bodyId) && BodyGetName(bodyId) == name {
			return BodyGetSafetyFactor(bodyId)
		}
	}
	return -1.0
}

func recValidateReplayAtWidth(rec *Recording, width int) bool {
	b3SetSIMDWidth(width)
	valid := ValidateReplay(RecordingGetData(rec), 1)
	b3SetSIMDWidth(0)
	return valid
}

// ---- Subtests ----

func recTestSphereRoundTrip(t *testing.T) {
	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	WorldStartRecording(worldId, rec)
	WorldSetGravity(worldId, Vec3{0.0, -10.0, 0.0})

	groundDef := DefaultBodyDef()
	groundDef.Type = StaticBody
	groundId := CreateBody(worldId, &groundDef)

	groundBox := MakeBoxHull(50.0, 1.0, 50.0)
	groundShapeDef := DefaultShapeDef()
	CreateHullShape(groundId, &groundShapeDef, &groundBox.Base)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{0.0, 5.0, 0.0}
	bodyId := CreateBody(worldId, &bodyDef)

	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
	sphereDef := DefaultShapeDef()
	sphereDef.Density = 1.0
	CreateSphereShape(bodyId, &sphereDef, &sphere)

	timeStep := float32(1.0 / 60.0)
	subStepCount := 4
	for i := 0; i < 30; i++ {
		WorldStep(worldId, timeStep, subStepCount)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	testEnsure(t, ValidateReplay(RecordingGetData(rec), 1), "ValidateReplay")
	DestroyRecording(rec)
}

func recTestHullDedup(t *testing.T) {
	pts := []Vec3{
		{-1.0, -1.0, -1.0}, {1.0, -1.0, -1.0}, {1.0, 1.0, -1.0},
		{-1.0, 1.0, -1.0}, {-1.0, -1.0, 1.0}, {1.0, -1.0, 1.0},
		{1.0, 1.0, 1.0}, {-1.0, 1.0, 1.0},
	}
	hull := CreateHull(pts, 8)
	testEnsure(t, hull != nil, "CreateHull != nil")

	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	WorldStartRecording(worldId, rec)

	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0

	for i := 0; i < 3; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{float32(i * 3), 5.0, 0.0}
		bodyId := CreateBody(worldId, &bodyDef)
		CreateHullShape(bodyId, &shapeDef, hull)
	}

	timeStep := float32(1.0 / 60.0)
	for i := 0; i < 5; i++ {
		WorldStep(worldId, timeStep, 4)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)
	DestroyHull(hull)

	testEnsure(t, ValidateReplay(RecordingGetData(rec), 1), "ValidateReplay")

	data := RecordingGetData(rec)
	sz := RecordingGetSize(rec)
	testEnsure(t, sz >= 48, "sz >= 48")

	regOff := binary.LittleEndian.Uint64(data[32:40])
	testEnsure(t, regOff != 0 && int(regOff)+4 <= sz, "valid registryOffset")

	entryCount := binary.LittleEndian.Uint32(data[regOff : regOff+4])
	testEnsure(t, entryCount == 1, "entryCount == 1")

	DestroyRecording(rec)
}

func recTestCrossWidthReplay(t *testing.T) {
	b3SetSIMDWidth(0)
	nativeWidth := b3GetSIMDWidth()
	if nativeWidth == 4 {
		t.Log("subtest skipped: CrossWidthReplay, native SIMD width is 4")
		return
	}

	const hullCount = 6
	var hulls [hullCount]*HullData
	hulls[0] = CreateRock(0.5)
	hulls[1] = CreateComplexHull(0.5)
	hulls[2] = CreateCylinder(0.8, 0.4, 0.0, 8)
	hulls[3] = CreateCone(0.8, 0.5, 0.2, 7)

	seed := uint32(12345)
	for hullIndex := 4; hullIndex < hullCount; hullIndex++ {
		var points [20]Vec3
		for i := 0; i < 20; i++ {
			var v [3]float32
			for k := 0; k < 3; k++ {
				seed = seed*1664525 + 1013904223
				scale := float32(1.0)
				if k == 1 {
					scale = 0.6
				}
				v[k] = (float32(seed>>8)/float32(1<<24) - 0.5) * scale
			}
			points[i] = Vec3{v[0], v[1], v[2]}
		}
		hulls[hullIndex] = CreateHull(points[:], 20)
	}

	rec := CreateRecording(0)
	b3SetSIMDWidth(nativeWidth)

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldStartRecording(worldId, rec)

	groundDef := DefaultBodyDef()
	groundDef.Type = StaticBody
	groundId := CreateBody(worldId, &groundDef)
	groundBox := MakeBoxHull(20.0, 1.0, 20.0)
	groundShape := DefaultShapeDef()
	CreateHullShape(groundId, &groundShape, &groundBox.Base)

	dynamicShape := DefaultShapeDef()
	dynamicShape.Density = 1.0

	for i := 0; i < 18; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.4*float32(i%3) - 0.4, 1.5 + 0.9*float32(i), 0.3 * float32(i%2)}
		bodyDef.Rotation = MakeQuatFromAxisAngle(Vec3{0.0, 1.0, 0.0}, 0.37*float32(i))
		bodyId := CreateBody(worldId, &bodyDef)
		CreateHullShape(bodyId, &dynamicShape, hulls[i%hullCount])
	}

	timeStep := float32(1.0 / 60.0)
	for i := 0; i < 120; i++ {
		WorldStep(worldId, timeStep, 4)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)
	b3SetSIMDWidth(0)

	narrowOk := recValidateReplayAtWidth(rec, 4)
	nativeOk := recValidateReplayAtWidth(rec, nativeWidth)

	DestroyRecording(rec)
	for i := 0; i < hullCount; i++ {
		DestroyHull(hulls[i])
	}

	testEnsure(t, narrowOk, "narrow width replay")
	testEnsure(t, nativeOk, "native width replay")
}

func recTestMidStreamNoContacts(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldSetGravity(worldId, Vec3{0.0, -10.0, 0.0})

	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0

	for i := 0; i < 4; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{float32(i * 10), 50.0, 0.0}
		bodyId := CreateBody(worldId, &bodyDef)
		CreateSphereShape(bodyId, &shapeDef, &sphere)
	}

	timeStep := float32(1.0 / 60.0)
	subStepCount := 4
	for i := 0; i < 10; i++ {
		WorldStep(worldId, timeStep, subStepCount)
	}

	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")
	WorldStartRecording(worldId, rec)

	for i := 0; i < 30; i++ {
		WorldStep(worldId, timeStep, subStepCount)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	testEnsure(t, ValidateReplay(RecordingGetData(rec), 1), "ValidateReplay")
	DestroyRecording(rec)
}

func recTestMidStreamContacts(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldSetGravity(worldId, Vec3{0.0, -10.0, 0.0})

	{
		groundDef := DefaultBodyDef()
		groundDef.Type = StaticBody
		groundId := CreateBody(worldId, &groundDef)
		groundBox := MakeBoxHull(50.0, 1.0, 50.0)
		groundShape := DefaultShapeDef()
		CreateHullShape(groundId, &groundShape, &groundBox.Base)
	}

	dynamicShape := DefaultShapeDef()
	dynamicShape.Density = 1.0

	for i := 0; i < 3; i++ {
		box := MakeBoxHull(0.5, 0.5, 0.5)
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{float32(i*2) - 2.0, 5.0, 0.0}
		bodyId := CreateBody(worldId, &bodyDef)
		CreateHullShape(bodyId, &dynamicShape, &box.Base)
	}

	timeStep := float32(1.0 / 60.0)
	subStepCount := 4
	for i := 0; i < 60; i++ {
		WorldStep(worldId, timeStep, subStepCount)
	}

	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")
	WorldStartRecording(worldId, rec)

	for i := 0; i < 30; i++ {
		WorldStep(worldId, timeStep, subStepCount)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	testEnsure(t, ValidateReplay(RecordingGetData(rec), 1), "ValidateReplay")
	DestroyRecording(rec)
}

func recTestScrubBackward(t *testing.T) {
	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldSetGravity(worldId, Vec3{0.0, -10.0, 0.0})
	WorldStartRecording(worldId, rec)

	{
		groundDef := DefaultBodyDef()
		groundDef.Type = StaticBody
		groundId := CreateBody(worldId, &groundDef)
		groundBox := MakeBoxHull(20.0, 1.0, 20.0)
		groundShape := DefaultShapeDef()
		CreateHullShape(groundId, &groundShape, &groundBox.Base)
	}

	boxShape := DefaultShapeDef()
	boxShape.Density = 1.0
	for i := 0; i < 4; i++ {
		box := MakeBoxHull(0.5, 0.5, 0.5)
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, 2.0 + float32(i)*1.5, 0.0}
		bodyId := CreateBody(worldId, &bodyDef)
		CreateHullShape(bodyId, &boxShape, &box.Base)
	}

	timeStep := float32(1.0 / 60.0)
	subStepCount := 4
	totalFrames := 80
	for i := 0; i < totalFrames; i++ {
		WorldStep(worldId, timeStep, subStepCount)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	data := RecordingGetData(rec)
	player := CreatePlayer(data, 1)
	testEnsure(t, player != nil, "CreatePlayer != nil")
	testEnsure(t, RecPlayerGetFrameCount(player) == totalFrames, "frameCount == totalFrames")

	hashes := make([]uint64, totalFrames+1)
	for !RecPlayerIsAtEnd(player) {
		RecPlayerStepFrame(player)
		f := RecPlayerGetFrame(player)
		if f <= totalFrames {
			wid := RecPlayerGetWorldId(player)
			w := b3GetWorldFromId(wid)
			hashes[f] = b3HashWorldState(w)
		}
	}
	testEnsure(t, RecPlayerGetFrame(player) == totalFrames, "reached totalFrames")
	testEnsure(t, !RecPlayerHasDiverged(player), "no divergence")

	seekTargets := []int{totalFrames, totalFrames / 2, 5, totalFrames - 1, 0, 1}
	for _, target := range seekTargets {
		RecPlayerSeekFrame(player, target)
		testEnsure(t, RecPlayerGetFrame(player) == target, "seek frame matches target")
		testEnsure(t, !RecPlayerHasDiverged(player), "no divergence after seek")
		if target > 0 {
			wid := RecPlayerGetWorldId(player)
			w := b3GetWorldFromId(wid)
			got := b3HashWorldState(w)
			testEnsure(t, got == hashes[target], "hash matches recorded hash at target")
		}
	}

	DestroyPlayer(player)
	DestroyRecording(rec)
}

func recTestSeekWithHull(t *testing.T) {
	pts := []Vec3{
		{-1.0, -1.0, -1.0}, {1.0, -1.0, -1.0}, {1.0, 1.0, -1.0},
		{-1.0, 1.0, -1.0}, {-1.0, -1.0, 1.0}, {1.0, -1.0, 1.0},
		{1.0, 1.0, 1.0}, {-1.0, 1.0, 1.0},
	}
	hull := CreateHull(pts, 8)
	testEnsure(t, hull != nil, "CreateHull != nil")

	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldSetGravity(worldId, Vec3{0.0, -10.0, 0.0})
	WorldStartRecording(worldId, rec)

	{
		groundDef := DefaultBodyDef()
		groundDef.Type = StaticBody
		groundId := CreateBody(worldId, &groundDef)
		groundBox := MakeBoxHull(20.0, 1.0, 20.0)
		gs := DefaultShapeDef()
		CreateHullShape(groundId, &gs, &groundBox.Base)
	}

	sd := DefaultShapeDef()
	sd.Density = 1.0
	for i := 0; i < 3; i++ {
		bd := DefaultBodyDef()
		bd.Type = DynamicBody
		bd.Position = Pos{float32(i*4) - 4.0, 5.0, 0.0}
		bodyId := CreateBody(worldId, &bd)
		CreateHullShape(bodyId, &sd, hull)
	}

	timeStep := float32(1.0 / 60.0)
	totalFrames := 40
	for i := 0; i < totalFrames; i++ {
		WorldStep(worldId, timeStep, 4)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)
	DestroyHull(hull)

	player := CreatePlayer(RecordingGetData(rec), 1)
	testEnsure(t, player != nil, "CreatePlayer != nil")

	for !RecPlayerIsAtEnd(player) {
		RecPlayerStepFrame(player)
	}
	testEnsure(t, !RecPlayerHasDiverged(player), "no divergence")

	midFrame := totalFrames / 2
	RecPlayerSeekFrame(player, midFrame)
	testEnsure(t, RecPlayerGetFrame(player) == midFrame, "seek to midFrame")
	testEnsure(t, !RecPlayerHasDiverged(player), "no divergence after mid seek")

	RecPlayerSeekFrame(player, 0)
	testEnsure(t, RecPlayerGetFrame(player) == 0, "seek to 0")

	DestroyPlayer(player)
	DestroyRecording(rec)
}

func recTestDebugShapeCallbacks(t *testing.T) {
	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	WorldStartRecording(worldId, rec)
	WorldSetGravity(worldId, Vec3{0.0, -10.0, 0.0})

	groundDef := DefaultBodyDef()
	groundDef.Type = StaticBody
	groundId := CreateBody(worldId, &groundDef)
	groundBox := MakeBoxHull(20.0, 1.0, 20.0)
	groundShape := DefaultShapeDef()
	CreateHullShape(groundId, &groundShape, &groundBox.Base)

	box := MakeBoxHull(0.5, 0.5, 0.5)
	boxShape := DefaultShapeDef()
	boxShape.Density = 1.0
	for i := 0; i < 4; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, 1.0 + 1.1*float32(i), 0.0}
		bodyId := CreateBody(worldId, &bodyDef)
		CreateHullShape(bodyId, &boxShape, &box.Base)
	}

	totalFrames := 30
	for i := 0; i < totalFrames; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}
	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	path := filepath.Join(t.TempDir(), "replay_test.b3rec")
	testEnsure(t, SaveRecordingToFile(rec, path), "SaveRecordingToFile")
	loaded := LoadRecordingFromFile(path)
	testEnsure(t, loaded != nil, "LoadRecordingFromFile != nil")

	player := CreatePlayer(RecordingGetData(loaded), 1)
	testEnsure(t, player != nil, "CreatePlayer != nil")

	var counters recDebugShapeCounters
	RecPlayerSetDebugShapeCallbacks(player, recTestCreateDebugShape, recTestDestroyDebugShape, &counters)
	testEnsure(t, RecPlayerGetFrame(player) == 0, "rewound to frame 0")

	for !RecPlayerIsAtEnd(player) {
		RecPlayerStepFrame(player)
	}
	recTestDrawWorld(RecPlayerGetWorldId(player))
	testEnsure(t, counters.created >= 5, "created >= 5")
	testEnsure(t, !RecPlayerHasDiverged(player), "no divergence")

	createdBefore := counters.created
	RecPlayerSeekFrame(player, 0)
	RecPlayerSeekFrame(player, totalFrames)
	recTestDrawWorld(RecPlayerGetWorldId(player))
	testEnsure(t, counters.created > createdBefore, "more creates fired after seek")

	DestroyPlayer(player)
	testEnsure(t, counters.created == counters.destroyed, "created == destroyed")

	DestroyRecording(loaded)
	DestroyRecording(rec)
}

func recTestPlayerAccessors(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldSetGravity(worldId, Vec3{0.0, -10.0, 0.0})

	groundDef := DefaultBodyDef()
	groundDef.Type = StaticBody
	groundId := CreateBody(worldId, &groundDef)
	groundBox := MakeBoxHull(20.0, 1.0, 20.0)
	groundShape := DefaultShapeDef()
	CreateHullShape(groundId, &groundShape, &groundBox.Base)

	const dynamicCount = 4
	boxShape := DefaultShapeDef()
	boxShape.Density = 1.0
	for i := 0; i < dynamicCount; i++ {
		box := MakeBoxHull(0.5, 0.5, 0.5)
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, 2.0 + float32(i)*1.5, 0.0}
		bodyId := CreateBody(worldId, &bodyDef)
		CreateHullShape(bodyId, &boxShape, &box.Base)
	}

	timeStep := float32(1.0 / 60.0)
	subStepCount := 4

	for i := 0; i < 10; i++ {
		WorldStep(worldId, timeStep, subStepCount)
	}

	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")
	WorldStartRecording(worldId, rec)

	totalFrames := 80
	for i := 0; i < totalFrames; i++ {
		WorldStep(worldId, timeStep, subStepCount)
	}
	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	player := CreatePlayer(RecordingGetData(rec), 1)
	testEnsure(t, player != nil, "CreatePlayer != nil")

	info := RecPlayerGetInfo(player)
	testEnsure(t, info.FrameCount == totalFrames, "info.FrameCount")
	testEnsure(t, info.SubStepCount == subStepCount, "info.SubStepCount")
	testEnsure(t, info.TimeStep > 0.0, "info.TimeStep > 0")
	extent := Sub(info.Bounds.UpperBound, info.Bounds.LowerBound)
	testEnsure(t, extent.X > 0.0 && extent.Y > 0.0 && extent.Z > 0.0, "non-degenerate bounds")

	testEnsure(t, RecPlayerGetBodyCount(player) == 1+dynamicCount, "body count")
	ground := RecPlayerGetBodyId(player, 0)
	testEnsure(t, BodyIsValid(ground), "ground valid")
	testEnsure(t, BodyGetType(ground) == StaticBody, "ground is static")
	for i := 1; i <= dynamicCount; i++ {
		id := RecPlayerGetBodyId(player, i)
		testEnsure(t, BodyIsValid(id), "dynamic body valid")
		testEnsure(t, BodyGetType(id) == DynamicBody, "dynamic body type")
	}
	testEnsure(t, RecPlayerGetBodyId(player, 1+dynamicCount) == NullBodyId, "out of range body is null")

	RecPlayerSeekFrame(player, totalFrames)
	testEnsure(t, !RecPlayerHasDiverged(player), "no divergence")
	testEnsure(t, RecPlayerGetDivergeFrame(player) == -1, "divergeFrame == -1")

	before := RecPlayerGetBodyId(player, 2)
	RecPlayerSeekFrame(player, totalFrames/2)
	RecPlayerSeekFrame(player, totalFrames)
	after := RecPlayerGetBodyId(player, 2)
	testEnsure(t, before == after, "body ordinal survives seek")

	testEnsure(t, RecPlayerGetKeyframeMinInterval(player) == 16, "default min interval == 16")
	RecPlayerSetKeyframePolicy(player, 256*1024*1024, 8)
	testEnsure(t, RecPlayerGetKeyframeMinInterval(player) == 8, "min interval == 8")
	testEnsure(t, RecPlayerGetKeyframeInterval(player) == 8, "interval == 8")
	testEnsure(t, RecPlayerGetKeyframeBudget(player) == 256*1024*1024, "budget == 256MiB")
	testEnsure(t, RecPlayerGetKeyframeBytes(player) == 0, "keyframeBytes == 0 after policy change")

	DestroyPlayer(player)
	DestroyRecording(rec)
}

func recTestKeyframeHandleReuse(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldSetGravity(worldId, Vec3{0.0, -10.0, 0.0})

	groundDef := DefaultBodyDef()
	groundDef.Type = StaticBody
	groundId := CreateBody(worldId, &groundDef)
	groundBox := MakeBoxHull(20.0, 1.0, 20.0)
	groundShape := DefaultShapeDef()
	CreateHullShape(groundId, &groundShape, &groundBox.Base)

	const dynamicCount = 5
	box := MakeBoxHull(0.5, 0.5, 0.5)
	boxShape := DefaultShapeDef()
	boxShape.Density = 1.0
	for i := 0; i < dynamicCount; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, 1.0 + 1.1*float32(i), 0.0}
		bodyId := CreateBody(worldId, &bodyDef)
		CreateHullShape(bodyId, &boxShape, &box.Base)
	}
	shapeCount := 1 + dynamicCount

	for i := 0; i < 10; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")
	WorldStartRecording(worldId, rec)

	totalFrames := 80
	for i := 0; i < totalFrames; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}
	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	player := CreatePlayer(RecordingGetData(rec), 1)
	testEnsure(t, player != nil, "CreatePlayer != nil")

	var counters recDebugShapeCounters
	RecPlayerSetDebugShapeCallbacks(player, recTestCreateDebugShape, recTestDestroyDebugShape, &counters)

	RecPlayerSeekFrame(player, totalFrames)
	recTestDrawWorld(RecPlayerGetWorldId(player))
	testEnsure(t, !RecPlayerHasDiverged(player), "no divergence")
	testEnsure(t, counters.created == shapeCount, "created == shapeCount")

	createdAfterFirstDraw := counters.created
	seekTargets := []int{40, 70, 20, 60, 8, 75}
	for _, target := range seekTargets {
		RecPlayerSeekFrame(player, target)
		recTestDrawWorld(RecPlayerGetWorldId(player))
	}
	testEnsure(t, counters.created == createdAfterFirstDraw, "no new handles built per restore")

	DestroyPlayer(player)
	testEnsure(t, counters.created == counters.destroyed, "created == destroyed")
	DestroyRecording(rec)
}

func recTestQueryReplay(t *testing.T) {
	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldSetGravity(worldId, Vec3{0.0, -10.0, 0.0})

	groundDef := DefaultBodyDef()
	groundDef.Type = StaticBody
	groundId := CreateBody(worldId, &groundDef)
	groundBox := MakeBoxHull(20.0, 1.0, 20.0)
	groundShape := DefaultShapeDef()
	CreateHullShape(groundId, &groundShape, &groundBox.Base)

	for i := 0; i < 4; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{float32(i) - 1.5, 3.0, 0.0}
		bodyId := CreateBody(worldId, &bodyDef)
		sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
		sphereDef := DefaultShapeDef()
		sphereDef.Density = 1.0
		CreateSphereShape(bodyId, &sphereDef, &sphere)
	}

	WorldStartRecording(worldId, rec)

	filter := DefaultQueryFilter()
	const totalFrames = 30
	for i := 0; i < totalFrames; i++ {
		origin := Pos{0.0, 6.0, 0.0}
		translation := Vec3{0.0, -8.0, 0.0}
		aabb := AABB{LowerBound: Vec3{-5.0, -1.0, -5.0}, UpperBound: Vec3{5.0, 6.0, 5.0}}
		proxyPts := []Vec3{{0.0, 0.0, 0.0}}
		proxy := ShapeProxy{Points: proxyPts, Radius: 0.5}
		mover := Capsule{Center1: Vec3{0.0, 0.0, 0.0}, Center2: Vec3{0.0, 1.0, 0.0}, Radius: 0.3}

		WorldOverlapAABB(worldId, aabb, filter, recQueryReplayOverlapFcn, nil)
		WorldOverlapShape(worldId, origin, &proxy, filter, recQueryReplayOverlapFcn, nil)
		WorldCastRay(worldId, origin, translation, filter, recQueryReplayCastFcn, nil)
		WorldCastRayClosest(worldId, origin, translation, filter)
		WorldCastShape(worldId, origin, &proxy, translation, filter, recQueryReplayCastFcn, nil)
		WorldCastMover(worldId, origin, &mover, translation, filter, recQueryReplayMoverFilterFcn, nil)
		WorldCollideMover(worldId, origin, &mover, filter, recQueryReplayPlaneFcn, nil)

		WorldStep(worldId, 1.0/60.0, 4)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	testEnsure(t, ValidateReplay(RecordingGetData(rec), 1), "ValidateReplay")

	player := CreatePlayer(RecordingGetData(rec), 1)
	testEnsure(t, player != nil, "CreatePlayer != nil")

	RecPlayerSeekFrame(player, 15)
	testEnsure(t, !RecPlayerHasDiverged(player), "no divergence")
	testEnsure(t, RecPlayerGetFrameQueryCount(player) == 7, "7 queries recorded")

	first := RecPlayerGetFrameQuery(player, 0)
	testEnsure(t, first.Type == RecQueryOverlapAABB, "first query is OverlapAABB")

	sawCastRay := false
	for qi := 0; qi < RecPlayerGetFrameQueryCount(player); qi++ {
		info := RecPlayerGetFrameQuery(player, qi)
		if info.Type == RecQueryCastRay {
			sawCastRay = true
			testEnsure(t, info.HitCount > 0, "CastRay hitCount > 0")
		}
	}
	testEnsure(t, sawCastRay, "sawCastRay")

	DestroyPlayer(player)
	DestroyRecording(rec)
}

func recTestTaggedQuery(t *testing.T) {
	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	groundDef := DefaultBodyDef()
	groundDef.Type = StaticBody
	groundId := CreateBody(worldId, &groundDef)
	groundBox := MakeBoxHull(20.0, 1.0, 20.0)
	groundShape := DefaultShapeDef()
	CreateHullShape(groundId, &groundShape, &groundBox.Base)

	WorldStartRecording(worldId, rec)

	bullet53 := DefaultQueryFilter()
	bullet53.Id = 53
	bullet53.Name = "bullet"

	bullet54 := DefaultQueryFilter()
	bullet54.Id = 54
	bullet54.Name = "bullet"

	untagged := DefaultQueryFilter()

	key53 := b3HashQueryTag(53, "bullet")
	key54 := b3HashQueryTag(54, "bullet")
	testEnsure(t, key53 != 0 && key54 != 0 && key53 != key54, "distinct non-zero tag keys")

	const totalFrames = 10
	for i := 0; i < totalFrames; i++ {
		origin := Pos{0.0, 6.0, 0.0}
		translation := Vec3{0.0, -8.0, 0.0}
		aabb := AABB{LowerBound: Vec3{-5.0, -1.0, -5.0}, UpperBound: Vec3{5.0, 6.0, 5.0}}

		WorldCastRay(worldId, origin, translation, bullet53, recQueryReplayCastFcn, nil)
		WorldCastRay(worldId, origin, translation, bullet54, recQueryReplayCastFcn, nil)
		WorldOverlapAABB(worldId, aabb, untagged, recQueryReplayOverlapFcn, nil)

		WorldStep(worldId, 1.0/60.0, 4)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	testEnsure(t, ValidateReplay(RecordingGetData(rec), 1), "ValidateReplay")

	path := filepath.Join(t.TempDir(), "tagged_query_test.b3rec")
	testEnsure(t, SaveRecordingToFile(rec, path), "SaveRecordingToFile")
	loaded := LoadRecordingFromFile(path)
	testEnsure(t, loaded != nil, "LoadRecordingFromFile != nil")

	player := CreatePlayer(RecordingGetData(loaded), 1)
	testEnsure(t, player != nil, "CreatePlayer != nil")

	RecPlayerSeekFrame(player, 5)
	testEnsure(t, !RecPlayerHasDiverged(player), "no divergence")
	testEnsure(t, RecPlayerGetFrameQueryCount(player) == 3, "3 queries")

	var saw53, saw54, sawUntagged bool
	for qi := 0; qi < RecPlayerGetFrameQueryCount(player); qi++ {
		info := RecPlayerGetFrameQuery(player, qi)
		if info.Key == key53 {
			saw53 = true
			testEnsure(t, info.Id == 53 && info.Name == "bullet", "tag 53")
		} else if info.Key == key54 {
			saw54 = true
			testEnsure(t, info.Id == 54 && info.Name == "bullet", "tag 54")
		} else {
			sawUntagged = true
			testEnsure(t, info.Key == 0 && info.Id == 0 && info.Name == "", "untagged query")
		}
	}
	testEnsure(t, saw53 && saw54 && sawUntagged, "saw all three query tags")

	DestroyPlayer(player)
	DestroyRecording(loaded)
	DestroyRecording(rec)
}

func recTestEmptyWorldRoundTrip(t *testing.T) {
	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	WorldStartRecording(worldId, rec)
	WorldSetGravity(worldId, Vec3{0.0, -10.0, 0.0})

	for i := 0; i < 10; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	data := RecordingGetData(rec)
	hdr := b3UnpackRecHeader(data[:b3RecHeaderSize])
	testEnsure(t, hdr.snapshotSize > 0, "hdr.snapshotSize > 0")

	testEnsure(t, ValidateReplay(data, 1), "ValidateReplay")

	player := CreatePlayer(data, 1)
	testEnsure(t, player != nil, "CreatePlayer != nil")

	worldKey := StoreWorldId(RecPlayerGetWorldId(player))
	for !RecPlayerIsAtEnd(player) {
		RecPlayerStepFrame(player)
	}
	RecPlayerRestart(player)
	testEnsure(t, StoreWorldId(RecPlayerGetWorldId(player)) == worldKey, "worldId survives restart")
	testEnsure(t, RecPlayerGetFrame(player) == 0, "frame == 0 after restart")
	testEnsure(t, !RecPlayerHasDiverged(player), "no divergence")

	DestroyPlayer(player)
	DestroyRecording(rec)
}

func recTestAllOps(t *testing.T) {
	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = 1
	worldId := CreateWorld(&worldDef)
	testEnsure(t, WorldIsValid(worldId), "WorldIsValid")

	WorldStartRecording(worldId, rec)

	// Static ground with a box-hull shape
	groundDef := DefaultBodyDef()
	groundDef.Type = StaticBody
	groundId := CreateBody(worldId, &groundDef)
	testEnsure(t, BodyIsValid(groundId), "groundId valid")
	groundBox := MakeBoxHull(50.0, 1.0, 50.0)
	groundShapeDef := DefaultShapeDef()
	groundShapeId := CreateHullShape(groundId, &groundShapeDef, &groundBox.Base)
	testEnsure(t, ShapeIsValid(groundShapeId), "groundShapeId valid")

	// Dynamic body with a sphere shape.
	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{0.0, 5.0, 0.0}
	bodyDef.Name = "testBodyWithVeryLongNameThatIsAVeryLongNameLength"
	bodyId := CreateBody(worldId, &bodyDef)
	testEnsure(t, BodyIsValid(bodyId), "bodyId valid")

	sphereShapeDef := DefaultShapeDef()
	sphereShapeDef.Density = 1.0
	sphereShapeDef.Name = "sphereNameThatExceedsTheLimit"
	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
	sphereShapeId := CreateSphereShape(bodyId, &sphereShapeDef, &sphere)
	testEnsure(t, ShapeIsValid(sphereShapeId), "sphereShapeId valid")

	// Capsule shape on a second dynamic body
	capsuleBodyDef := DefaultBodyDef()
	capsuleBodyDef.Type = DynamicBody
	capsuleBodyDef.Position = Pos{3.0, 5.0, 0.0}
	capsuleBodyId := CreateBody(worldId, &capsuleBodyDef)
	testEnsure(t, BodyIsValid(capsuleBodyId), "capsuleBodyId valid")

	capsuleShapeDef := DefaultShapeDef()
	capsuleShapeDef.Density = 1.0
	capsule := Capsule{Center1: Vec3{0.0, -0.4, 0.0}, Center2: Vec3{0.0, 0.4, 0.0}, Radius: 0.25}
	capsuleShapeId := CreateCapsuleShape(capsuleBodyId, &capsuleShapeDef, &capsule)
	testEnsure(t, ShapeIsValid(capsuleShapeId), "capsuleShapeId valid")

	// Custom hull shape on a third dynamic body
	hullPts := []Vec3{
		{-0.5, -0.5, -0.5}, {0.5, -0.5, -0.5}, {0.5, 0.5, -0.5},
		{-0.5, 0.5, -0.5}, {-0.5, -0.5, 0.5}, {0.5, -0.5, 0.5},
		{0.5, 0.5, 0.5}, {-0.5, 0.5, 0.5},
	}
	customHull := CreateHull(hullPts, 8)
	testEnsure(t, customHull != nil, "customHull != nil")

	hullBodyDef := DefaultBodyDef()
	hullBodyDef.Type = DynamicBody
	hullBodyDef.Position = Pos{-3.0, 5.0, 0.0}
	hullBodyId := CreateBody(worldId, &hullBodyDef)
	testEnsure(t, BodyIsValid(hullBodyId), "hullBodyId valid")

	hullShapeDef := DefaultShapeDef()
	hullShapeDef.Density = 1.0
	hullShapeId := CreateHullShape(hullBodyId, &hullShapeDef, customHull)
	testEnsure(t, ShapeIsValid(hullShapeId), "hullShapeId valid")

	// Box hull shape on a fourth dynamic body
	boxBodyDef := DefaultBodyDef()
	boxBodyDef.Type = DynamicBody
	boxBodyDef.Position = Pos{6.0, 5.0, 0.0}
	boxBodyId := CreateBody(worldId, &boxBodyDef)
	testEnsure(t, BodyIsValid(boxBodyId), "boxBodyId valid")

	boxShapeDef := DefaultShapeDef()
	boxShapeDef.Density = 2.0
	boxHull := MakeBoxHull(0.5, 0.5, 0.5)
	boxShapeId := CreateHullShape(boxBodyId, &boxShapeDef, &boxHull.Base)
	testEnsure(t, ShapeIsValid(boxShapeId), "boxShapeId valid")

	// Transformed hull shape on a fifth dynamic body
	xformBodyDef := DefaultBodyDef()
	xformBodyDef.Type = DynamicBody
	xformBodyDef.Position = Pos{12.0, 5.0, 0.0}
	xformBodyId := CreateBody(worldId, &xformBodyDef)
	testEnsure(t, BodyIsValid(xformBodyId), "xformBodyId valid")
	xformShapeDef := DefaultShapeDef()
	xformShapeDef.Density = 1.0
	xformXf := Transform{
		P: Vec3{0.1, 0.2, -0.1},
		Q: MakeQuatFromAxisAngle(Vec3{0.0, 1.0, 0.0}, 0.4),
	}
	xformShapeId := CreateTransformedHullShape(xformBodyId, &xformShapeDef, customHull, xformXf, Vec3{1.25, 0.75, 1.5})
	testEnsure(t, ShapeIsValid(xformShapeId), "xformShapeId valid")

	// Mesh, height field, and compound static shapes
	meshBodyDef := DefaultBodyDef()
	meshBodyDef.Type = StaticBody
	meshBodyDef.Position = Pos{20.0, 0.0, 0.0}
	meshBodyId := CreateBody(worldId, &meshBodyDef)
	meshData := CreateGridMesh(3, 3, 2.0, 0, false)
	testEnsure(t, meshData != nil, "meshData != nil")
	swapMeshData := CreateGridMesh(4, 4, 1.5, 0, false)
	testEnsure(t, swapMeshData != nil, "swapMeshData != nil")
	meshShapeDef := DefaultShapeDef()
	meshShapeId := CreateMeshShape(meshBodyId, &meshShapeDef, meshData, Vec3{1.0, 1.0, 1.0})
	testEnsure(t, ShapeIsValid(meshShapeId), "meshShapeId valid")

	hfBodyDef := DefaultBodyDef()
	hfBodyDef.Type = StaticBody
	hfBodyDef.Position = Pos{-20.0, 0.0, 0.0}
	hfBodyId := CreateBody(worldId, &hfBodyDef)
	hf := CreateGrid(4, 4, Vec3{2.0, 1.0, 2.0}, false)
	testEnsure(t, hf != nil, "hf != nil")
	hfShapeDef := DefaultShapeDef()
	CreateHeightFieldShape(hfBodyId, &hfShapeDef, hf)

	compoundBodyDef := DefaultBodyDef()
	compoundBodyDef.Type = StaticBody
	compoundBodyDef.Position = Pos{30.0, 0.0, 0.0}
	compoundBodyId := CreateBody(worldId, &compoundBodyDef)
	compSphere := CompoundSphereDef{
		Sphere:   Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 1.0},
		Material: DefaultSurfaceMaterial(),
	}

	compoundMeshData := CreateGridMesh(1, 5, 1.0, 5, false)
	testEnsure(t, compoundMeshData != nil, "compoundMeshData != nil")
	testEnsure(t, compoundMeshData.MaterialCount == 5, "compoundMeshData.MaterialCount == 5")
	compoundMeshMaterials := make([]SurfaceMaterial, 5)
	for i := 0; i < 5; i++ {
		compoundMeshMaterials[i] = DefaultSurfaceMaterial()
	}
	compMesh := CompoundMeshDef{
		MeshData:  compoundMeshData,
		Transform: TransformIdentity,
		Scale:     Vec3{1.0, 1.0, 1.0},
		Materials: compoundMeshMaterials,
	}

	compoundDef := CompoundDef{
		Spheres: []CompoundSphereDef{compSphere},
		Meshes:  []CompoundMeshDef{compMesh},
	}
	compound := CreateCompound(&compoundDef)
	testEnsure(t, compound != nil, "compound != nil")
	compoundShapeDef := DefaultShapeDef()
	CreateBakedCompoundShape(compoundBodyId, &compoundShapeDef, compound)

	// Throwaway shape to exercise DestroyShape
	tmpSphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.1}
	tmpShapeId := CreateSphereShape(capsuleBodyId, &capsuleShapeDef, &tmpSphere)
	DestroyShape(tmpShapeId, true)

	// Shape mutators
	ShapeSetFriction(boxShapeId, 0.3)
	ShapeSetRestitution(capsuleShapeId, 0.5)
	ShapeSetDensity(boxShapeId, 3.0, true)
	surfMat := DefaultSurfaceMaterial()
	surfMat.Friction = 0.7
	surfMat.Restitution = 0.1
	ShapeSetSurfaceMaterial(capsuleShapeId, surfMat)
	shapeFilter := DefaultFilter()
	shapeFilter.CategoryBits = 0x2
	ShapeSetFilter(boxShapeId, shapeFilter, false)
	ShapeEnableSensorEvents(capsuleShapeId, true)
	ShapeEnableContactEvents(capsuleShapeId, true)
	ShapeEnableHitEvents(boxShapeId, true)
	ShapeEnablePreSolveEvents(boxShapeId, true)
	ShapeApplyWind(capsuleShapeId, Vec3{1.0, 0.0, 0.0}, 0.1, 0.0, 10.0, true)
	newSphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.45}
	ShapeSetSphere(sphereShapeId, &newSphere)
	newCapsule := Capsule{Center1: Vec3{0.0, -0.3, 0.0}, Center2: Vec3{0.0, 0.3, 0.0}, Radius: 0.3}
	ShapeSetCapsule(capsuleShapeId, &newCapsule)
	ShapeSetName(boxShapeId, "box")

	swapHull := MakeBoxHull(0.3, 0.7, 0.4)
	ShapeSetHull(boxShapeId, &swapHull.Base)
	ShapeSetHull(boxShapeId, &swapHull.Base)
	ShapeSetMesh(meshShapeId, swapMeshData, Vec3{1.0, 1.0, 1.0})
	ShapeSetMeshMaterial(meshShapeId, surfMat, 0)

	// Body mutators
	BodySetTransform(bodyId, Pos{1.0, 6.0, 0.0}, QuatIdentity)
	BodySetLinearVelocity(bodyId, Vec3{0.5, 0.0, 0.0})
	BodySetAngularVelocity(bodyId, Vec3{0.0, 0.25, 0.0})
	BodySetName(bodyId, "renamedBody")
	BodySetLinearDamping(bodyId, 0.1)
	BodySetAngularDamping(bodyId, 0.05)
	BodySetGravityScale(bodyId, 0.9)
	BodySetSleepThreshold(bodyId, 0.02)
	BodyEnableSleep(bodyId, false)
	BodySetBullet(bodyId, true)
	BodyEnableContactRecycling(bodyId, false)
	BodyEnableHitEvents(bodyId, true)
	BodySetFixedRotation(bodyId, true)
	massData := MassData{
		Mass:    2.0,
		Center:  Vec3{0.0, 0.0, 0.0},
		Inertia: Mat3Identity,
	}
	BodySetMassData(bodyId, massData)
	BodyApplyMassFromShapes(bodyId)
	BodySetType(capsuleBodyId, KinematicBody)
	BodySetType(capsuleBodyId, DynamicBody)
	BodySetAwake(bodyId, true)

	// Kinematic body to exercise SetTargetTransform
	kinematicDef := DefaultBodyDef()
	kinematicDef.Type = KinematicBody
	kinematicDef.Position = Pos{-6.0, 5.0, 0.0}
	kinematicId := CreateBody(worldId, &kinematicDef)
	kinBox := MakeBoxHull(0.4, 0.4, 0.4)
	kinShapeDef := DefaultShapeDef()
	CreateHullShape(kinematicId, &kinShapeDef, &kinBox.Base)
	kinTarget := WorldTransform{P: Pos{-5.0, 5.0, 0.0}, Q: QuatIdentity}
	BodySetTargetTransform(kinematicId, kinTarget, 1.0/60.0, true)

	// Body to exercise Disable/Enable
	disableDef := DefaultBodyDef()
	disableDef.Type = DynamicBody
	disableDef.Position = Pos{9.0, 5.0, 0.0}
	disableDef.Name = "dropBody"
	disableId := CreateBody(worldId, &disableDef)
	disableSphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.3}
	CreateSphereShape(disableId, &sphereShapeDef, &disableSphere)
	BodyDisable(disableId)
	BodyEnable(disableId)
	BodySetSafetyFactor(disableId, 0.25)

	// Fast body with non-default safety factor
	fastDef := DefaultBodyDef()
	fastDef.Type = DynamicBody
	fastDef.Position = Pos{-14.0, 30.0, 0.0}
	fastDef.LinearVelocity = Vec3{0.0, -8.0, 0.0}
	fastDef.SafetyFactor = 0.1
	fastDef.Name = "fastBody"
	fastId := CreateBody(worldId, &fastDef)
	testEnsure(t, BodyGetSafetyFactor(fastId) == 0.1, "fastId safetyFactor == 0.1")
	fastBox := MakeBoxHull(0.5, 0.5, 0.5)
	CreateHullShape(fastId, &sphereShapeDef, &fastBox.Base)

	// Force/impulse/torque
	BodyApplyForce(bodyId, Vec3{0.0, 50.0, 0.0}, Pos{1.0, 6.0, 0.0}, true)
	BodyApplyForceToCenter(bodyId, Vec3{5.0, 0.0, 0.0}, true)
	BodyApplyTorque(bodyId, Vec3{0.0, 1.0, 0.0}, true)
	BodyApplyLinearImpulse(bodyId, Vec3{0.1, 0.0, 0.0}, Pos{1.0, 6.0, 0.0}, true)
	BodyApplyLinearImpulseToCenter(bodyId, Vec3{0.0, 0.1, 0.0}, true)
	BodyApplyAngularImpulse(bodyId, Vec3{0.0, 0.05, 0.0}, true)

	// Joint bodies
	var jb [9]BodyId
	for i := 0; i < 9; i++ {
		jbd := DefaultBodyDef()
		jbd.Type = DynamicBody
		jbd.Position = Pos{-8.0 + float32(i)*2.0, 10.0, 0.0}
		jb[i] = CreateBody(worldId, &jbd)
		js := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.25}
		jsd := DefaultShapeDef()
		jsd.Density = 1.0
		CreateSphereShape(jb[i], &jsd, &js)
	}

	// Revolute joint
	revDef := DefaultRevoluteJointDef()
	revDef.Base.BodyIdA = jb[0]
	revDef.Base.BodyIdB = jb[1]
	revDef.Base.LocalFrameA.P = Vec3{1.0, 0.0, 0.0}
	revDef.Base.LocalFrameB.P = Vec3{-1.0, 0.0, 0.0}
	revId := CreateRevoluteJoint(worldId, &revDef)
	testEnsure(t, JointIsValid(revId), "revId valid")
	RevoluteJointEnableLimit(revId, true)
	RevoluteJointSetLimits(revId, -1.0, 1.0)
	RevoluteJointEnableMotor(revId, true)
	RevoluteJointSetMotorSpeed(revId, 0.5)
	RevoluteJointSetMaxMotorTorque(revId, 10.0)
	RevoluteJointEnableSpring(revId, true)
	RevoluteJointSetSpringHertz(revId, 2.0)
	RevoluteJointSetSpringDampingRatio(revId, 0.5)
	RevoluteJointSetTargetAngle(revId, 0.25)
	JointSetLocalFrameA(revId, Transform{P: Vec3{1.0, 0.0, 0.0}, Q: QuatIdentity})
	JointSetLocalFrameB(revId, Transform{P: Vec3{-1.0, 0.0, 0.0}, Q: QuatIdentity})
	JointSetConstraintTuning(revId, 60.0, 2.0)
	JointSetForceThreshold(revId, 100.0)
	JointSetTorqueThreshold(revId, 50.0)
	JointSetCollideConnected(revId, false)
	JointWakeBodies(revId)

	// Distance joint
	distDef := DefaultDistanceJointDef()
	distDef.Base.BodyIdA = jb[1]
	distDef.Base.BodyIdB = jb[2]
	distDef.Length = 2.0
	distId := CreateDistanceJoint(worldId, &distDef)
	DistanceJointSetLength(distId, 2.2)
	DistanceJointEnableSpring(distId, true)
	DistanceJointSetSpringHertz(distId, 3.0)
	DistanceJointSetSpringDampingRatio(distId, 0.4)
	DistanceJointSetSpringForceRange(distId, -50.0, 50.0)
	DistanceJointEnableLimit(distId, true)
	DistanceJointSetLengthRange(distId, 1.0, 4.0)
	DistanceJointEnableMotor(distId, true)
	DistanceJointSetMotorSpeed(distId, 0.3)
	DistanceJointSetMaxMotorForce(distId, 5.0)

	// Filter joint + throwaway joint
	filterDef := DefaultFilterJointDef()
	filterDef.Base.BodyIdA = jb[2]
	filterDef.Base.BodyIdB = jb[3]
	filterId := CreateFilterJoint(worldId, &filterDef)
	testEnsure(t, JointIsValid(filterId), "filterId valid")

	tmpJointDef := DefaultDistanceJointDef()
	tmpJointDef.Base.BodyIdA = jb[0]
	tmpJointDef.Base.BodyIdB = jb[8]
	tmpJointDef.Length = 5.0
	tmpJointId := CreateDistanceJoint(worldId, &tmpJointDef)
	DestroyJoint(tmpJointId, true)

	// Motor joint
	motorDef := DefaultMotorJointDef()
	motorDef.Base.BodyIdA = jb[3]
	motorDef.Base.BodyIdB = jb[4]
	motorId := CreateMotorJoint(worldId, &motorDef)
	MotorJointSetLinearVelocity(motorId, Vec3{0.1, 0.0, 0.0})
	MotorJointSetAngularVelocity(motorId, Vec3{0.0, 0.2, 0.0})
	MotorJointSetMaxVelocityForce(motorId, 10.0)
	MotorJointSetMaxVelocityTorque(motorId, 10.0)
	MotorJointSetLinearHertz(motorId, 2.0)
	MotorJointSetLinearDampingRatio(motorId, 0.5)
	MotorJointSetAngularHertz(motorId, 2.0)
	MotorJointSetAngularDampingRatio(motorId, 0.5)
	MotorJointSetMaxSpringForce(motorId, 20.0)
	MotorJointSetMaxSpringTorque(motorId, 20.0)

	// Prismatic joint
	prisDef := DefaultPrismaticJointDef()
	prisDef.Base.BodyIdA = jb[4]
	prisDef.Base.BodyIdB = jb[5]
	prisId := CreatePrismaticJoint(worldId, &prisDef)
	PrismaticJointEnableSpring(prisId, true)
	PrismaticJointSetSpringHertz(prisId, 2.0)
	PrismaticJointSetSpringDampingRatio(prisId, 0.5)
	PrismaticJointSetTargetTranslation(prisId, 0.1)
	PrismaticJointEnableLimit(prisId, true)
	PrismaticJointSetLimits(prisId, -1.0, 1.0)
	PrismaticJointEnableMotor(prisId, true)
	PrismaticJointSetMotorSpeed(prisId, 0.2)
	PrismaticJointSetMaxMotorForce(prisId, 8.0)

	// Spherical joint
	sphDef := DefaultSphericalJointDef()
	sphDef.Base.BodyIdA = jb[5]
	sphDef.Base.BodyIdB = jb[6]
	sphId := CreateSphericalJoint(worldId, &sphDef)
	SphericalJointEnableConeLimit(sphId, true)
	SphericalJointSetConeLimit(sphId, 0.5)
	SphericalJointEnableTwistLimit(sphId, true)
	SphericalJointSetTwistLimits(sphId, -0.3, 0.3)
	SphericalJointEnableSpring(sphId, true)
	SphericalJointSetSpringHertz(sphId, 3.0)
	SphericalJointSetSpringDampingRatio(sphId, 0.5)
	SphericalJointSetTargetRotation(sphId, QuatIdentity)
	SphericalJointEnableMotor(sphId, true)
	SphericalJointSetMotorVelocity(sphId, Vec3{0.0, 0.1, 0.0})
	SphericalJointSetMaxMotorTorque(sphId, 5.0)

	// Weld joint
	weldDef := DefaultWeldJointDef()
	weldDef.Base.BodyIdA = jb[6]
	weldDef.Base.BodyIdB = jb[7]
	weldId := CreateWeldJoint(worldId, &weldDef)
	WeldJointSetLinearHertz(weldId, 5.0)
	WeldJointSetLinearDampingRatio(weldId, 0.6)
	WeldJointSetAngularHertz(weldId, 5.0)
	WeldJointSetAngularDampingRatio(weldId, 0.6)

	// Wheel joint
	wheelDef := DefaultWheelJointDef()
	wheelDef.Base.BodyIdA = jb[7]
	wheelDef.Base.BodyIdB = jb[8]
	wheelId := CreateWheelJoint(worldId, &wheelDef)
	WheelJointEnableSuspension(wheelId, true)
	WheelJointSetSuspensionHertz(wheelId, 4.0)
	WheelJointSetSuspensionDampingRatio(wheelId, 0.7)
	WheelJointEnableSuspensionLimit(wheelId, true)
	WheelJointSetSuspensionLimits(wheelId, -0.5, 0.5)
	WheelJointEnableSpinMotor(wheelId, true)
	WheelJointSetSpinMotorSpeed(wheelId, 1.0)
	WheelJointSetMaxSpinTorque(wheelId, 6.0)
	WheelJointEnableSteering(wheelId, true)
	WheelJointSetSteeringHertz(wheelId, 2.0)
	WheelJointSetSteeringDampingRatio(wheelId, 0.5)
	WheelJointSetMaxSteeringTorque(wheelId, 3.0)
	WheelJointEnableSteeringLimit(wheelId, true)
	WheelJointSetSteeringLimits(wheelId, -0.5, 0.5)
	WheelJointSetTargetSteeringAngle(wheelId, 0.1)

	// Parallel joint
	parallelDef := DefaultParallelJointDef()
	parallelDef.Base.BodyIdA = groundId
	parallelDef.Base.BodyIdB = bodyId
	parallelId := CreateParallelJoint(worldId, &parallelDef)
	ParallelJointSetSpringHertz(parallelId, 2.0)
	ParallelJointSetSpringDampingRatio(parallelId, 0.5)
	ParallelJointSetMaxTorque(parallelId, 20.0)

	// MotionLock joint
	motionLockDef := DefaultMotionLockJointDef()
	motionLockDef.Base.BodyIdA = groundId
	motionLockDef.Base.BodyIdB = jb[0]
	motionLockDef.LockLinearZ = true
	motionLockDef.LockAngularXY = true
	motionLockId := CreateMotionLockJoint(worldId, &motionLockDef)
	MotionLockJointEnableLinearLock(motionLockId, 0, true)
	MotionLockJointEnableAngularLock(motionLockId, false)
	MotionLockJointEnableAngularLock(motionLockId, true)

	// Dynamic mover + pogo joint
	moverBodyDef := DefaultBodyDef()
	moverBodyDef.Type = DynamicBody
	moverBodyDef.Position = Pos{-20.0, 3.0, 0.0}
	moverBodyDef.FixedRotation = true
	moverBodyId := CreateBody(worldId, &moverBodyDef)
	moverShapeDef := DefaultShapeDef()
	moverShapeDef.Density = 1.0
	moverShapeDef.BaseMaterial.Friction = 0.0
	moverCapsule := Capsule{Center1: Vec3{0.0, -0.5, 0.0}, Center2: Vec3{0.0, 0.5, 0.0}, Radius: 0.3}
	CreateCapsuleShape(moverBodyId, &moverShapeDef, &moverCapsule)

	moverDef := DefaultMoverJointDef()
	moverDef.Base.BodyIdA = groundId
	moverDef.Base.BodyIdB = moverBodyId
	moverDef.Base.CollideConnected = true
	moverDef.LinearVelocity = Vec3{1.0, 0.0, 0.5}
	moverDef.MaxForce = 0.5
	moverJointId := CreateMoverJoint(worldId, &moverDef)

	pogoDef := DefaultPogoJointDef()
	pogoDef.Base.BodyIdA = groundId
	pogoDef.Base.BodyIdB = moverBodyId
	pogoDef.Base.LocalFrameA.P = Vec3{-20.0, 1.0, 0.0}
	pogoDef.Base.LocalFrameB.P = moverCapsule.Center1
	pogoDef.Base.CollideConnected = true
	pogoDef.RestLength = 1.0
	pogoDef.Hertz = 5.0
	pogoDef.DampingRatio = 0.8
	pogoDef.MaxCompressionForce = 1000.0
	pogoDef.MaxTensionForce = 1000.0
	pogoJointId := CreatePogoJoint(worldId, &pogoDef)
	PogoJointSetRestLength(pogoJointId, 0.9)
	PogoJointSetSpringHertz(pogoJointId, 4.0)
	PogoJointSetSpringDampingRatio(pogoJointId, 0.7)
	PogoJointSetNormal(pogoJointId, Normalize(Vec3{0.2, 1.0, 0.0}))
	PogoJointSetMaxTensionForce(pogoJointId, 800.0)
	PogoJointSetMaxCompressionForce(pogoJointId, 900.0)

	// World config mutators
	WorldSetGravity(worldId, Vec3{0.0, -9.8, 0.0})
	WorldEnableSleeping(worldId, true)
	WorldEnableContinuous(worldId, false)
	WorldEnableWarmStarting(worldId, true)
	WorldEnableSpeculative(worldId, true)
	WorldSetRestitutionThreshold(worldId, 1.5)
	WorldSetRestitutionIterations(worldId, 3)
	WorldEnableRestitutionPropagation(worldId, true)
	WorldSetHitEventThreshold(worldId, 2.0)
	WorldSetContactTuning(worldId, 30.0, 10.0, 3.0)
	WorldSetContactRecycleDistance(worldId, 0.05)
	WorldSetMaximumLinearSpeed(worldId, 100.0)
	WorldRebuildStaticTree(worldId)

	WorldSetIsotropicInertiaTolerance(worldId, 1.0)
	{
		rodDef := DefaultBodyDef()
		rodDef.Type = DynamicBody
		rodDef.Position = Pos{40.0, 10.0, 0.0}
		rodDef.GravityScale = 0.0
		rodDef.AngularVelocity = Vec3{1.0, 5.0, 0.5}
		rodId := CreateBody(worldId, &rodDef)
		rod := MakeBoxHull(0.1, 1.0, 0.1)
		rodShapeDef := DefaultShapeDef()
		CreateHullShape(rodId, &rodShapeDef, &rod.Base)
	}

	explosion := DefaultExplosionDef()
	explosion.Position = Pos{0.0, 5.0, 0.0}
	explosion.Radius = 3.0
	explosion.Falloff = 1.0
	explosion.ImpulsePerArea = 2.0
	WorldExplode(worldId, &explosion)

	// Pre-step queries
	qfilter := DefaultQueryFilter()
	qaabb := AABB{LowerBound: Vec3{-10.0, -5.0, -10.0}, UpperBound: Vec3{10.0, 15.0, 10.0}}
	WorldOverlapAABB(worldId, qaabb, qfilter, recQueryReplayOverlapFcn, nil)
	qorigin := Pos{0.0, 15.0, 0.0}
	proxyPts := []Vec3{{0.0, 0.0, 0.0}}
	proxy := ShapeProxy{Points: proxyPts, Radius: 0.5}
	WorldOverlapShape(worldId, qorigin, &proxy, qfilter, recQueryReplayOverlapFcn, nil)
	qTranslation := Vec3{0.0, -20.0, 0.0}
	WorldCastRay(worldId, qorigin, qTranslation, qfilter, recQueryReplayCastFcn, nil)
	WorldCastRayClosest(worldId, qorigin, qTranslation, qfilter)
	WorldCastShape(worldId, qorigin, &proxy, qTranslation, qfilter, recQueryReplayCastFcn, nil)
	mover := Capsule{Center1: Vec3{0.0, 0.0, 0.0}, Center2: Vec3{0.0, 1.0, 0.0}, Radius: 0.3}
	WorldCastMover(worldId, qorigin, &mover, qTranslation, qfilter, recQueryReplayMoverFilterFcn, nil)
	WorldCollideMover(worldId, qorigin, &mover, qfilter, recQueryReplayPlaneFcn, nil)

	timeStep := float32(1.0 / 60.0)
	subStepCount := 4
	for i := 0; i < 12; i++ {
		if i == 6 {
			BodyApplyLinearImpulseToCenter(capsuleBodyId, Vec3{2.0, 0.0, 0.0}, true)
			BodySetGravityScale(bodyId, 1.0)
			BodySetSafetyFactor(fastId, 0.4)
			MoverJointSetMaxVelocityForce(moverJointId, 60.0)
		}

		if i >= 6 {
			pogoDef.Impulse = PogoJointGetImpulse(pogoJointId)
			pogoDef.Velocity = PogoJointGetCurrentSpeed(pogoJointId)
			pogoDef.Base.LocalFrameA.P = BodyGetLocalPoint(groundId, BodyGetPosition(moverBodyId))
			pogoDef.Base.LocalFrameA.P.Y = 1.0
			DestroyJoint(pogoJointId, false)
			pogoJointId = CreatePogoJoint(worldId, &pogoDef)
			MoverJointSetLinearVelocity(moverJointId, Vec3{-0.5, 0.0, 1.0})
		}

		if i == 3 {
			WorldOverlapAABB(worldId, qaabb, qfilter, recQueryReplayOverlapFcn, nil)
			WorldCastRay(worldId, qorigin, qTranslation, qfilter, recQueryReplayCastFcn, nil)
		}

		WorldStep(worldId, timeStep, subStepCount)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	DestroyHull(customHull)
	DestroyMesh(meshData)
	DestroyMesh(swapMeshData)
	DestroyHeightField(hf)
	DestroyCompound(compound)
	DestroyMesh(compoundMeshData)

	recData := RecordingGetData(rec)
	recSize := RecordingGetSize(rec)
	testEnsure(t, recSize > 0, "recSize > 0")

	testEnsure(t, ValidateReplay(recData, 1), "ValidateReplay(1)")
	testEnsure(t, ValidateReplay(recData, 4), "ValidateReplay(4)")

	recPath := filepath.Join(t.TempDir(), "recording_allops_test.b3rec")
	testEnsure(t, SaveRecordingToFile(rec, recPath), "SaveRecordingToFile")
	loaded := LoadRecordingFromFile(recPath)
	testEnsure(t, loaded != nil, "LoadRecordingFromFile != nil")
	testEnsure(t, ValidateReplay(RecordingGetData(loaded), 1), "ValidateReplay(loaded)")
	DestroyRecording(loaded)

	{
		player := CreatePlayer(recData, 1)
		testEnsure(t, player != nil, "CreatePlayer != nil")

		RecPlayerSetKeyframePolicy(player, RecPlayerGetKeyframeBudget(player), 4)

		info := RecPlayerGetInfo(player)
		recExtents := Sub(info.Bounds.UpperBound, info.Bounds.LowerBound)
		testEnsure(t, recExtents.X > 0.0 && recExtents.Y > 0.0, "recExtents > 0")

		dd := DefaultDebugDraw()
		dd.DrawShapeFcn = recTestDrawShape
		dd.DrawShapes = true
		dd.DrawingBounds = AABB{LowerBound: Vec3{-1.0e6, -1.0e6, -1.0e6}, UpperBound: Vec3{1.0e6, 1.0e6, 1.0e6}}

		frames := 0
		for RecPlayerStepFrame(player) {
			if frames%2 == 0 {
				RecPlayerDrawFrameQueries(player, &dd, -1, -1)
			}
			frames++
		}
		testEnsure(t, frames == 12, "frames == 12")
		testEnsure(t, RecPlayerGetFrame(player) == 12, "GetFrame == 12")
		testEnsure(t, RecPlayerIsAtEnd(player), "IsAtEnd")
		testEnsure(t, !RecPlayerHasDiverged(player), "no divergence")
		testEnsure(t, RecPlayerGetKeyframeBytes(player) > 0, "keyframeBytes > 0")

		seekTargets := []int{6, 9}
		for _, target := range seekTargets {
			RecPlayerSeekFrame(player, target)
			testEnsure(t, RecPlayerGetFrame(player) == target, "seek target")

			hitCompound := false
			WorldCastRay(RecPlayerGetWorldId(player), Pos{30.0, 10.0, 0.0}, Vec3{0.0, -20.0, 0.0},
				DefaultQueryFilter(), recCompoundHitCastFcn, &hitCompound)
			testEnsure(t, hitCompound, "hitCompound after seek")
		}
		for RecPlayerStepFrame(player) {
		}
		testEnsure(t, RecPlayerGetFrame(player) == 12, "GetFrame == 12 after re-step")
		testEnsure(t, !RecPlayerHasDiverged(player), "no divergence after re-step")
		testEnsure(t, WorldIsValid(RecPlayerGetWorldId(player)), "world still valid after end")

		RecPlayerRestart(player)
		testEnsure(t, RecPlayerGetFrame(player) == 0, "frame == 0 after restart")
		testEnsure(t, !RecPlayerIsAtEnd(player), "not at end after restart")

		frames2 := 0
		for RecPlayerStepFrame(player) {
			frames2++
		}
		testEnsure(t, frames2 == 12, "frames2 == 12")
		testEnsure(t, !RecPlayerHasDiverged(player), "no divergence on second run")

		DestroyPlayer(player)
	}

	{
		player := CreatePlayer(recData, 1)
		testEnsure(t, player != nil, "CreatePlayer != nil")

		testEnsure(t, RecPlayerStepFrame(player), "step frame 0")
		testEnsure(t, recReplaySafetyFactor(player, "fastBody") == 0.1, "fastBody safetyFactor == 0.1")
		testEnsure(t, recReplaySafetyFactor(player, "dropBody") == 0.25, "dropBody safetyFactor == 0.25")

		for RecPlayerStepFrame(player) {
		}
		testEnsure(t, recReplaySafetyFactor(player, "fastBody") == 0.4, "fastBody safetyFactor == 0.4")

		DestroyPlayer(player)
	}

	DestroyRecording(rec)
}

func recTestTransformedHullRoundTrip(t *testing.T) {
	pts := []Vec3{
		{-1.0, -1.0, -1.0}, {1.0, -1.0, -1.0}, {1.0, 1.0, -1.0},
		{-1.0, 1.0, -1.0}, {-1.0, -1.0, 1.0}, {1.0, -1.0, 1.0},
		{1.0, 1.0, 1.0}, {-1.0, 1.0, 1.0},
	}
	hull := CreateHull(pts, 8)
	testEnsure(t, hull != nil, "CreateHull != nil")

	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldStartRecording(worldId, rec)

	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0

	xf := Transform{
		P: Vec3{0.25, 0.0, -0.5},
		Q: MakeQuatFromAxisAngle(Vec3{0.0, 0.0, 1.0}, 0.3),
	}
	scl := Vec3{1.5, 0.5, 2.0}
	for i := 0; i < 3; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{float32(i * 3), 5.0, 0.0}
		bodyId := CreateBody(worldId, &bodyDef)
		sid := CreateTransformedHullShape(bodyId, &shapeDef, hull, xf, scl)
		testEnsure(t, ShapeIsValid(sid), "transformed hull shape valid")
	}

	{
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, 10.0, 0.0}
		bodyId := CreateBody(worldId, &bodyDef)
		sid := CreateHullShape(bodyId, &shapeDef, hull)
		testEnsure(t, ShapeIsValid(sid), "plain hull shape valid")
	}

	for i := 0; i < 20; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)
	DestroyHull(hull)

	testEnsure(t, ValidateReplay(RecordingGetData(rec), 1), "ValidateReplay(1)")
	testEnsure(t, ValidateReplay(RecordingGetData(rec), 4), "ValidateReplay(4)")
	DestroyRecording(rec)
}

func recTestReservedHeaderBytes(t *testing.T) {
	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldStartRecording(worldId, rec)
	WorldSetGravity(worldId, Vec3{0.0, -10.0, 0.0})

	bd := DefaultBodyDef()
	bd.Type = DynamicBody
	bd.Position = Pos{0.0, 5.0, 0.0}
	bodyId := CreateBody(worldId, &bd)
	s := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
	sd := DefaultShapeDef()
	sd.Density = 1.0
	CreateSphereShape(bodyId, &sd, &s)

	for i := 0; i < 10; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	recData := RecordingGetData(rec)
	testEnsure(t, len(recData) >= b3RecHeaderSize, "recSize >= b3RecHeaderSize")

	patched := append([]byte(nil), recData...)
	patched[11] = 0xAB
	patched[16] = 0xCD
	patched[17] = 0xEF
	patched[18] = 0x12
	patched[19] = 0x34
	patched[20] = 0x56
	patched[21] = 0x78
	patched[22] = 0x9A
	patched[23] = 0xBC
	testEnsure(t, ValidateReplay(patched, 1), "ValidateReplay with patched reserved bytes")

	DestroyRecording(rec)
}

func recTestCorruptCompound(t *testing.T) {
	sphereDef := CompoundSphereDef{
		Sphere:   Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 1.0},
		Material: DefaultSurfaceMaterial(),
	}
	compoundDef := CompoundDef{
		Spheres: []CompoundSphereDef{sphereDef},
	}
	compound := CreateCompound(&compoundDef)
	testEnsure(t, compound != nil, "CreateCompound != nil")
	encodedCompoundSize := len(b3EncodeCompoundBlob(compound))

	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldStartRecording(worldId, rec)

	bd := DefaultBodyDef()
	groundId := CreateBody(worldId, &bd)
	sd := DefaultShapeDef()
	CreateBakedCompoundShape(groundId, &sd, compound)

	bd.Type = DynamicBody
	bd.Position = Pos{0.0, 3.0, 0.0}
	bodyId := CreateBody(worldId, &bd)
	s := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
	CreateSphereShape(bodyId, &sd, &s)

	for i := 0; i < 10; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)
	DestroyCompound(compound)

	recData := RecordingGetData(rec)
	testEnsure(t, ValidateReplay(recData, 1), "ValidateReplay baseline")

	var versionBytes [8]byte
	binary.LittleEndian.PutUint64(versionBytes[:], CompoundVersion)
	blobOffset := -1
	for i := 5; i+8 <= len(recData); i++ {
		if bytes.Equal(recData[i:i+8], versionBytes[:]) && recData[i-5] == uint8(b3GeometryCompound) {
			blobOffset = i
			break
		}
	}
	testEnsure(t, blobOffset > 0, "found compound blob in registry")
	testEnsure(t, recData[blobOffset-5] == uint8(b3GeometryCompound), "entry kind is compound")
	storedByteCount := int(binary.LittleEndian.Uint32(recData[blobOffset-4 : blobOffset]))
	testEnsure(t, storedByteCount == encodedCompoundSize, "storedByteCount matches encoded compound size")

	patched := make([]byte, len(recData))

	copy(patched, recData)
	patched[blobOffset] ^= 0xFF
	testEnsure(t, !ValidateReplay(patched, 1), "corrupt version rejected")

	copy(patched, recData)
	binary.LittleEndian.PutUint32(patched[blobOffset-4:blobOffset], 8)
	testEnsure(t, CreatePlayer(patched, 1) == nil, "short byteCount rejected")

	copy(patched, recData)
	binary.LittleEndian.PutUint32(patched[blobOffset-4:blobOffset], 0)
	testEnsure(t, CreatePlayer(patched, 1) == nil, "zero byteCount rejected")

	copy(patched, recData)
	patched[blobOffset-5] = uint8(b3GeometryMesh)
	testEnsure(t, !ValidateReplay(patched, 1), "wrong kind rejected")

	DestroyRecording(rec)
}

func recTestGeometryHashCollision(t *testing.T) {
	const n = 16
	const sharedHash uint64 = 0xABCD1234

	var reg b3GeometryRegistry
	blobA := bytes.Repeat([]byte{0xAA}, n)
	blobB := bytes.Repeat([]byte{0xBB}, n)

	idA := b3InternGeometry(&reg, b3GeometryHull, sharedHash, blobA)
	idB := b3InternGeometry(&reg, b3GeometryHull, sharedHash, blobB)
	testEnsure(t, idA != idB, "idA != idB")
	testEnsure(t, len(reg.entries) == 2, "entries == 2")

	blobA2 := bytes.Repeat([]byte{0xAA}, n)
	testEnsure(t, b3InternGeometry(&reg, b3GeometryHull, sharedHash, blobA2) == idA, "re-intern A == idA")
	testEnsure(t, len(reg.entries) == 2, "entries still 2")

	blobB2 := bytes.Repeat([]byte{0xBB}, n)
	testEnsure(t, b3InternGeometry(&reg, b3GeometryHull, sharedHash, blobB2) == idB, "re-intern B == idB")
	testEnsure(t, len(reg.entries) == 2, "entries still 2")

	b3FreeRegistry(&reg)

	var seeded b3GeometryRegistry
	slot0 := bytes.Repeat([]byte{0xAA}, n)
	slot1 := bytes.Repeat([]byte{0xBB}, n)
	slot2 := bytes.Repeat([]byte{0xAA}, n)
	testEnsure(t, b3AppendGeometry(&seeded, b3GeometryHull, sharedHash, slot0) == 0, "append slot 0")
	testEnsure(t, b3AppendGeometry(&seeded, b3GeometryHull, sharedHash, slot1) == 1, "append slot 1")
	testEnsure(t, b3AppendGeometry(&seeded, b3GeometryHull, sharedHash, slot2) == 2, "append slot 2")

	live := bytes.Repeat([]byte{0xAA}, n)
	resolved := b3InternGeometry(&seeded, b3GeometryHull, sharedHash, live)
	testEnsure(t, len(seeded.entries) == 3, "no growth")
	testEnsure(t, resolved == 0 || resolved == 2, "resolved to valid slot")
	testEnsure(t, seeded.entries[resolved].byteCount == n, "byteCount == n")
	testEnsure(t, bytes.Equal(seeded.entries[resolved].bytes, slot0), "bytes match slot0")

	b3FreeRegistry(&seeded)
}

func recTestStagedStepCreationPose(t *testing.T) {
	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldSetGravity(worldId, Vec3{0.0, -10.0, 0.0})
	WorldStartRecording(worldId, rec)

	timeStep := float32(1.0 / 60.0)
	subStepCount := 4

	const leadFrames = 3
	for i := 0; i < leadFrames; i++ {
		WorldStep(worldId, timeStep, subStepCount)
	}

	spawn := Pos{1.0, 20.0, -2.0}
	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = spawn
	bodyId := CreateBody(worldId, &bodyDef)

	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0
	CreateSphereShape(bodyId, &shapeDef, &sphere)

	BodyApplyLinearImpulseToCenter(bodyId, Vec3{5.0, 0.0, 0.0}, true)

	const creationFrame = leadFrames + 1
	WorldStep(worldId, timeStep, subStepCount)

	const totalFrames = creationFrame + 3
	for i := creationFrame; i < totalFrames; i++ {
		WorldStep(worldId, timeStep, subStepCount)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	data := RecordingGetData(rec)

	atomic := CreatePlayer(data, 1)
	testEnsure(t, atomic != nil, "atomic player != nil")
	var atomicPose Pos
	for !RecPlayerIsAtEnd(atomic) {
		RecPlayerStepFrame(atomic)
		if RecPlayerGetFrame(atomic) == creationFrame {
			id := RecPlayerGetBodyId(atomic, 0)
			testEnsure(t, BodyIsValid(id), "atomic body valid")
			atomicPose = BodyGetPosition(id)
		}
	}
	testEnsure(t, RecPlayerGetFrame(atomic) == totalFrames, "atomic reached totalFrames")
	testEnsure(t, !RecPlayerHasDiverged(atomic), "atomic no divergence")
	testEnsure(t, atomicPose.X-spawn.X > 0.01, "impulse moved body")
	atomicHash := b3HashWorldState(b3GetWorldFromId(RecPlayerGetWorldId(atomic)))
	DestroyPlayer(atomic)

	staged := CreatePlayer(data, 1)
	testEnsure(t, staged != nil, "staged player != nil")
	for !RecPlayerIsAtEnd(staged) {
		RecPlayerSubStepFrame(staged)
		if RecPlayerIsAtPreStep(staged) {
			break
		}
	}
	testEnsure(t, RecPlayerIsAtPreStep(staged), "staged is at pre-step")
	testEnsure(t, RecPlayerGetFrame(staged) == creationFrame-1, "frame == creationFrame - 1")

	stagedId := RecPlayerGetBodyId(staged, 0)
	testEnsure(t, BodyIsValid(stagedId), "staged body valid")
	parkPose := BodyGetPosition(stagedId)
	testEnsureSmall(t, parkPose.X-spawn.X, 1.0e-4, "parkPose.X")
	testEnsureSmall(t, parkPose.Y-spawn.Y, 1.0e-4, "parkPose.Y")
	testEnsureSmall(t, parkPose.Z-spawn.Z, 1.0e-4, "parkPose.Z")

	RecPlayerSubStepFrame(staged)
	testEnsure(t, RecPlayerGetFrame(staged) == creationFrame, "advanced to creationFrame")
	testEnsure(t, !RecPlayerIsAtPreStep(staged), "not at pre-step")

	for !RecPlayerIsAtEnd(staged) {
		RecPlayerSubStepFrame(staged)
	}
	testEnsure(t, RecPlayerGetFrame(staged) == totalFrames, "staged reached totalFrames")
	testEnsure(t, !RecPlayerHasDiverged(staged), "staged no divergence")
	stagedHash := b3HashWorldState(b3GetWorldFromId(RecPlayerGetWorldId(staged)))
	testEnsure(t, stagedHash == atomicHash, "stagedHash == atomicHash")

	DestroyPlayer(staged)
	DestroyRecording(rec)
}

func recTestShapeNameReplay(t *testing.T) {
	names := [3]string{
		"def",
		"set",
		"abcdefghijklmnopqrstuvwxyz",
	}

	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	WorldStartRecording(worldId, rec)

	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}

	for i := 0; i < 3; i++ {
		bd := DefaultBodyDef()
		bd.Type = DynamicBody
		bd.Position = Pos{3.0 * float32(i), 5.0, 0.0}
		body := CreateBody(worldId, &bd)

		sd := DefaultShapeDef()
		sd.Density = 1.0
		if i != 1 {
			sd.Name = names[i]
		}
		shape := CreateSphereShape(body, &sd, &sphere)
		if i == 1 {
			ShapeSetName(shape, names[i])
		}
	}

	for i := 0; i < 4; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	player := CreatePlayer(RecordingGetData(rec), 1)
	testEnsure(t, player != nil, "CreatePlayer != nil")
	for RecPlayerStepFrame(player) {
	}
	testEnsure(t, !RecPlayerHasDiverged(player), "no divergence")

	for i := 0; i < 3; i++ {
		body := RecPlayerGetBodyId(player, i)
		testEnsure(t, BodyIsValid(body), "body valid")
		var shapes [1]ShapeId
		testEnsure(t, BodyGetShapes(body, shapes[:]) == 1, "1 shape on body")
		got := ShapeGetName(shapes[0])
		testEnsure(t, got == names[i], "shape name matches")
	}

	DestroyPlayer(player)
	DestroyRecording(rec)
}

func recRunGeometryMutatorScene(rec *Recording, mutate bool, meshA, meshB *MeshData, swapHull *HullData, swapFriction float32) uint64 {
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = 1
	worldId := CreateWorld(&worldDef)

	if rec != nil {
		WorldStartRecording(worldId, rec)
	}

	meshMaterials := []SurfaceMaterial{DefaultSurfaceMaterial(), DefaultSurfaceMaterial()}
	meshMaterials[1].Friction = 0.05

	meshBodyDef := DefaultBodyDef()
	meshBodyDef.Type = StaticBody
	meshBodyId := CreateBody(worldId, &meshBodyDef)

	meshShapeDef := DefaultShapeDef()
	meshShapeDef.Materials = meshMaterials
	meshShapeId := CreateMeshShape(meshBodyId, &meshShapeDef, meshA, Vec3{1.0, 1.0, 1.0})

	boxBodyDef := DefaultBodyDef()
	boxBodyDef.Type = DynamicBody
	boxBodyDef.Position = Pos{-2.0, 2.0, 0.0}
	boxBodyDef.LinearVelocity = Vec3{4.0, 0.0, 0.0}
	boxBodyId := CreateBody(worldId, &boxBodyDef)

	box := MakeBoxHull(0.5, 0.5, 0.5)
	boxShapeDef := DefaultShapeDef()
	boxShapeDef.Density = 1.0
	boxShapeId := CreateHullShape(boxBodyId, &boxShapeDef, &box.Base)

	timeStep := float32(1.0 / 60.0)
	for i := 0; i < 10; i++ {
		WorldStep(worldId, timeStep, 4)
	}

	if mutate {
		ShapeSetHull(boxShapeId, swapHull)
		ShapeSetMesh(meshShapeId, meshB, Vec3{1.0, 1.0, 1.0})
		grippy := DefaultSurfaceMaterial()
		grippy.Friction = swapFriction
		ShapeSetMeshMaterial(meshShapeId, grippy, 1)
	}

	for i := 0; i < 30; i++ {
		WorldStep(worldId, timeStep, 4)
	}

	hash := b3HashWorldState(b3GetWorldFromId(worldId))

	if rec != nil {
		WorldStopRecording(worldId)
	}
	DestroyWorld(worldId)
	return hash
}

func recTestGeometryMutatorReplay(t *testing.T) {
	meshA := CreateGridMesh(8, 8, 2.0, 2, false)
	testEnsure(t, meshA != nil, "meshA != nil")
	meshB := CreateGridMesh(12, 12, 1.5, 2, false)
	testEnsure(t, meshB != nil, "meshB != nil")
	testEnsure(t, meshA.TriangleCount != meshB.TriangleCount, "meshA != meshB triangleCount")

	swapHull := MakeBoxHull(0.25, 1.5, 0.25)
	const swapFriction float32 = 0.95

	controlHash := recRunGeometryMutatorScene(nil, false, meshA, meshB, &swapHull.Base, swapFriction)

	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")
	mutatedHash := recRunGeometryMutatorScene(rec, true, meshA, meshB, &swapHull.Base, swapFriction)
	testEnsure(t, mutatedHash != controlHash, "mutatedHash != controlHash")

	data := RecordingGetData(rec)
	testEnsure(t, len(data) > 0, "size > 0")
	testEnsure(t, ValidateReplay(data, 1), "ValidateReplay(1)")
	testEnsure(t, ValidateReplay(data, 4), "ValidateReplay(4)")

	player := CreatePlayer(data, 1)
	testEnsure(t, player != nil, "CreatePlayer != nil")
	for RecPlayerStepFrame(player) {
	}
	testEnsure(t, !RecPlayerHasDiverged(player), "no divergence")

	replayMeshBody := RecPlayerGetBodyId(player, 0)
	replayBoxBody := RecPlayerGetBodyId(player, 1)
	testEnsure(t, BodyIsValid(replayMeshBody) && BodyIsValid(replayBoxBody), "replay bodies valid")

	var replayMeshShapes [1]ShapeId
	testEnsure(t, BodyGetShapes(replayMeshBody, replayMeshShapes[:]) == 1, "1 mesh shape")
	var replayBoxShapes [1]ShapeId
	testEnsure(t, BodyGetShapes(replayBoxBody, replayBoxShapes[:]) == 1, "1 box shape")

	replayHull := ShapeGetHull(replayBoxShapes[0])
	testEnsure(t, replayHull != nil, "replayHull != nil")
	testEnsure(t, replayHull.Hash == swapHull.Base.Hash, "replayHull hash matches")

	replayMesh := ShapeGetMesh(replayMeshShapes[0])
	testEnsure(t, replayMesh.Data != nil, "replayMesh.Data != nil")
	testEnsure(t, replayMesh.Data.Hash == meshB.Hash, "replayMesh hash matches")
	testEnsure(t, replayMesh.Data.TriangleCount == meshB.TriangleCount, "replayMesh triangleCount matches")

	replayMaterial := ShapeGetMeshSurfaceMaterial(replayMeshShapes[0], 1)
	testEnsure(t, replayMaterial.Friction == swapFriction, "replayMaterial friction matches")

	DestroyPlayer(player)
	DestroyRecording(rec)
	DestroyMesh(meshA)
	DestroyMesh(meshB)
}

func recTestSleepAfterRestore(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
	var bodyIds [16]BodyId
	for i := 0; i < 16; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{2.0 * float32(i), 10.0, 0.0}
		bodyIds[i] = CreateBody(worldId, &bodyDef)
		shapeDef := DefaultShapeDef()
		CreateSphereShape(bodyIds[i], &shapeDef, &sphere)
	}

	WorldStep(worldId, 1.0/60.0, 4)

	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")
	WorldStartRecording(worldId, rec)
	BodySetAwake(bodyIds[15], false)
	WorldStep(worldId, 1.0/60.0, 4)
	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	testEnsure(t, ValidateReplay(RecordingGetData(rec), 1), "ValidateReplay")
	DestroyRecording(rec)
}

func recTestTireJointReplay(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = 1
	worldId := CreateWorld(&worldDef)

	for i := 0; i < 2; i++ {
		groundDef := DefaultBodyDef()
		x := float32(55.0)
		if i == 0 {
			x = -45.0
		}
		groundDef.Position = Pos{x, -1.0, 0.0}
		groundId := CreateBody(worldId, &groundDef)
		shapeDef := DefaultShapeDef()
		box := MakeBoxHull(50.0, 1.0, 50.0)
		CreateHullShape(groundId, &shapeDef, &box.Base)
	}

	wagonDef := recDefaultWagonDef()
	wagonDef.position = Pos{1.0, 0.1, 0.0}
	wagon := recCreateWagon(worldId, &wagonDef)

	rec := CreateRecording(0)
	testEnsure(t, rec != nil, "CreateRecording != nil")
	WorldStartRecording(worldId, rec)

	timeStep := float32(1.0 / 60.0)
	stepCount := 300
	firstGround := NullBodyId
	groundChanged := false
	input := recWagonInput{gait: recWagonTrot, steer: 0.0, brake: false}
	for i := 0; i < stepCount; i++ {
		if i < 120 {
			input.steer = 0.1
		} else {
			input.steer = -0.1
		}
		if i >= 240 {
			input.gait = recWagonHalt
			input.brake = true
		}

		recUpdateWagon(&wagon, input, timeStep)
		WorldStep(worldId, timeStep, 4)
		recUpdateWagonResults(&wagon, timeStep)

		groundId := wagon.wheels[recWagonRearLeft].groundId
		if firstGround == NullBodyId {
			firstGround = groundId
		}
		if groundId != NullBodyId && groundId != firstGround {
			groundChanged = true
		}
	}

	testEnsure(t, firstGround != NullBodyId, "firstGround non-null")
	testEnsure(t, groundChanged, "groundChanged")
	testEnsure(t, TireJointGetBrakeForce(wagon.wheels[recWagonRearLeft].jointId) > 0.0, "brakeForce > 0")

	WorldStopRecording(worldId)
	recDestroyWagon(&wagon)
	DestroyWorld(worldId)

	data := RecordingGetData(rec)
	testEnsure(t, len(data) > 0, "size > 0")
	testEnsure(t, ValidateReplay(data, 1), "ValidateReplay(1)")
	testEnsure(t, ValidateReplay(data, 4), "ValidateReplay(4)")

	player := CreatePlayer(data, 1)
	testEnsure(t, player != nil, "CreatePlayer != nil")
	RecPlayerSetKeyframePolicy(player, RecPlayerGetKeyframeBudget(player), 30)
	for RecPlayerStepFrame(player) {
	}
	testEnsure(t, RecPlayerGetFrame(player) == stepCount, "GetFrame == stepCount")
	testEnsure(t, !RecPlayerHasDiverged(player), "no divergence")

	seekTargets := []int{95, 200, 250}
	for _, target := range seekTargets {
		RecPlayerSeekFrame(player, target)
		testEnsure(t, RecPlayerGetFrame(player) == target, "seek target")
		for RecPlayerStepFrame(player) {
		}
		testEnsure(t, !RecPlayerHasDiverged(player), "no divergence after seek")
	}

	DestroyPlayer(player)
	DestroyRecording(rec)
}

func TestRecording(t *testing.T) {
	t.Run("SleepAfterRestore", recTestSleepAfterRestore)
	t.Run("GeometryHashCollision", recTestGeometryHashCollision)
	t.Run("ShapeNameReplay", recTestShapeNameReplay)
	t.Run("SphereRoundTrip", recTestSphereRoundTrip)
	t.Run("EmptyWorldRoundTrip", recTestEmptyWorldRoundTrip)
	t.Run("HullDedup", recTestHullDedup)
	t.Run("MidStreamNoContacts", recTestMidStreamNoContacts)
	t.Run("MidStreamContacts", recTestMidStreamContacts)
	t.Run("CrossWidthReplay", recTestCrossWidthReplay)
	t.Run("StagedStepCreationPose", recTestStagedStepCreationPose)
	t.Run("ScrubBackward", recTestScrubBackward)
	t.Run("SeekWithHull", recTestSeekWithHull)
	t.Run("DebugShapeCallbacks", recTestDebugShapeCallbacks)
	t.Run("PlayerAccessors", recTestPlayerAccessors)
	t.Run("KeyframeHandleReuse", recTestKeyframeHandleReuse)
	t.Run("QueryReplay", recTestQueryReplay)
	t.Run("TaggedQuery", recTestTaggedQuery)
	t.Run("TransformedHullRoundTrip", recTestTransformedHullRoundTrip)
	t.Run("GeometryMutatorReplay", recTestGeometryMutatorReplay)
	t.Run("AllOps", recTestAllOps)
	t.Run("TireJointReplay", recTestTireJointReplay)
	t.Run("ReservedHeaderBytes", recTestReservedHeaderBytes)
	t.Run("CorruptCompound", recTestCorruptCompound)
}
