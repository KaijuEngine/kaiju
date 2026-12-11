// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "math"

// Port of shared/wagon.h and shared/wagon.c, usable by both vehicle_test.go and recording_test.go.

type wagonGait int

const (
	wagonBack wagonGait = iota
	wagonHalt
	wagonWalk
	wagonTrot
	wagonCanter
	wagonGallop
	wagonGaitCount
)

type wagonWheelIndex int

const (
	wagonFrontLeft wagonWheelIndex = iota
	wagonFrontRight
	wagonRearLeft
	wagonRearRight
	wagonWheelCount
)

const wagonRingCount = 12

type wagonTuning struct {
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
	draft                  [wagonGaitCount]float32
	holdback               float32
	strainDraft            float32
	strainSpeed            float32
	strainDuration         float32
	strainRecovery         float32
	gaitSpeed              [wagonGaitCount]float32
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

type wagonDef struct {
	position     Pos
	rotation     Quat
	mass         float32
	categoryBits uint64
	tuning       wagonTuning
}

type wagonInput struct {
	gait  wagonGait
	steer float32
	brake bool
}

type wagonWheel struct {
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

type testWagon struct {
	worldId          WorldId
	chassisId        BodyId
	categoryBits     uint64
	tuning           wagonTuning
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
	wheels           [wagonWheelCount]wagonWheel
	rollAnchorId     BodyId
	rollJointId      JointId
	rollUp           Vec3
	rollTorque       float32
	gait             wagonGait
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

func getDefaultWagonTuning() wagonTuning {
	var tuning wagonTuning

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
	tuning.draft[wagonBack] = 0.1
	tuning.draft[wagonHalt] = 0.0
	tuning.draft[wagonWalk] = 0.1
	tuning.draft[wagonTrot] = 0.15
	tuning.draft[wagonCanter] = 0.2
	tuning.draft[wagonGallop] = 0.25
	tuning.holdback = 0.15

	tuning.strainDraft = 0.6
	tuning.strainSpeed = 0.5
	tuning.strainDuration = 3.0
	tuning.strainRecovery = 6.0

	tuning.gaitSpeed[wagonBack] = -1.0
	tuning.gaitSpeed[wagonHalt] = 0.0
	tuning.gaitSpeed[wagonWalk] = 1.6
	tuning.gaitSpeed[wagonTrot] = 4.0
	tuning.gaitSpeed[wagonCanter] = 7.0
	tuning.gaitSpeed[wagonGallop] = 12.0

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

func getDefaultWagonDef() wagonDef {
	return wagonDef{
		position:     Pos{0.0, 0.0, 0.0},
		rotation:     QuatIdentity,
		mass:         700.0,
		categoryBits: 0x4000000000000000,
		tuning:       getDefaultWagonTuning(),
	}
}

func getWagonKingboltInternal(wagon *testWagon) Pos {
	return BodyGetWorldPoint(wagon.chassisId, wagon.kingbolt)
}

func getWagonHeadingInternal(wagon *testWagon) Vec3 {
	q := BodyGetRotation(wagon.chassisId)
	heading := RotateVector(MulQuat(q, MakeQuatFromAxisAngle(Vec3AxisY, wagon.steer)), Vec3AxisX)
	heading.Y = 0.0
	return Normalize(heading)
}

func castWagonHoof(wagon *testWagon, point Pos, up Vec3) (Pos, bool) {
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

func wagonSpringToward(value, rate *float32, target, hertz, dampingRatio, timeStep float32) {
	if timeStep == 0.0 || hertz <= 0.0 {
		*value = target
		*rate = 0.0
		return
	}

	omega := 2.0 * PI * hertz
	h := timeStep
	*rate = (*rate + float32(h*omega*omega*(target-*value))) /
		(1.0 + float32(2.0*dampingRatio*omega*h) + float32(omega*omega*h*h))
	*value += float32(h * *rate)
}

func updateWagonHorse(wagon *testWagon, timeStep float32) {
	up := Normalize(Neg(WorldGetGravity(wagon.worldId)))
	kingbolt := getWagonKingboltInternal(wagon)
	heading := getWagonHeadingInternal(wagon)
	maxSine := float32(math.Sin(float64(wagon.maxShaftPitch)))

	pitch := wagon.targetShaftPitch
	groundHeight := -wagon.tugHeight
	fore, hind := groundHeight, groundHeight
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
			hooves[i], grounded[i] = castWagonHoof(wagon, feet[i], up)
			if grounded[i] {
				heights[i] = Dot(SubPos(hooves[i], kingbolt), up)
			} else {
				heights[i] = 0.0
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
		groundHeight = float32(0.5 * (fore + hind))

		sine := ClampFloat((groundHeight+wagon.tugHeight)/wagon.tugDistance, -maxSine, maxSine)
		pitch = float32(math.Asin(float64(sine)))
	}

	tuning := &wagon.tuning
	wagon.targetShaftPitch = pitch
	wagonSpringToward(&wagon.shaftPitch, &wagon.shaftPitchRate, pitch, tuning.horsePitchHertz,
		tuning.horsePitchDampingRatio, timeStep)
	pitch = ClampFloat(wagon.shaftPitch, -wagon.maxShaftPitch, wagon.maxShaftPitch)
	wagon.shaftDirection = Blend2(float32(math.Cos(float64(pitch))), heading, float32(math.Sin(float64(pitch))), up)

	reach := float32(wagon.tugDistance * float32(math.Cos(float64(pitch))))
	rootHeight := float32(wagon.tugDistance*float32(math.Sin(float64(pitch)))) - wagon.tugHeight
	root := OffsetPos(kingbolt, MulAdd(MulSV(reach, heading), rootHeight, up))

	yaw := float32(math.Atan2(float64(-heading.Z), float64(heading.X)))
	bodyPitch := float32(math.Atan2(float64(fore-hind), float64(2.0*wagon.halfStride)))
	wagonSpringToward(&wagon.horsePitch, &wagon.horsePitchRate, bodyPitch, tuning.horsePitchHertz,
		tuning.horsePitchDampingRatio, timeStep)
	q := MulQuat(MakeQuatFromAxisAngle(Vec3AxisY, yaw),
		MakeQuatFromAxisAngle(Vec3AxisZ, wagon.horsePitch))
	wagon.horseTransform = WorldTransform{P: root, Q: q}

	for i := 0; i < 2; i++ {
		side := float32(-1.0)
		height := hind
		if i == 0 {
			side = 1.0
			height = fore
		}
		wagon.hooves[i] = OffsetPos(kingbolt, MulAdd(MulSV(reach+float32(side*wagon.halfStride), heading), height, up))
		wagon.hoofGrounded[i] = grounded[i]
	}
}

func makeWagonWheelFrame(steer float32) Quat {
	upright := MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)
	return MulQuat(MakeQuatFromAxisAngle(Vec3AxisY, steer), upright)
}

func getWagonWheelMount(wagon *testWagon, wheel *wagonWheel, steer float32) Vec3 {
	if !wheel.steered {
		return wheel.baseMount
	}

	arm := Sub(wheel.baseMount, wagon.kingbolt)
	arm.Y = 0.0
	turned := RotateVector(MakeQuatFromAxisAngle(Vec3AxisY, steer), arm)
	return Vec3{wagon.kingbolt.X + turned.X, wheel.baseMount.Y, wagon.kingbolt.Z + turned.Z}
}

func createWagon(worldId WorldId, def *wagonDef) testWagon {
	var wagon testWagon
	wagon.worldId = worldId
	wagon.categoryBits = def.categoryBits
	wagon.tuning = def.tuning
	wagon.halfTrack = 0.725
	wagon.shaftLength = 2.75

	wagon.tugDistance = 1.65
	wagon.tugHeight = 1.1
	wagon.halfStride = 0.7
	wagon.maxShaftPitch = 0.25 * PI
	wagon.gait = wagonHalt
	wagon.brake = true

	const rearRadius float32 = 0.55
	const frontRadius float32 = 0.45
	const halfWidth float32 = 0.04
	travel := def.tuning.suspensionTravel

	const bedHalfLength float32 = 1.6
	const bedHalfHeight float32 = 0.2
	const bedHalfWidth float32 = 0.6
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

	const axleRadius float32 = 0.08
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
	const rearAxle float32 = -1.0
	wagon.wheelbase = wagon.kingbolt.X - rearAxle

	for i := 0; i < int(wagonWheelCount); i++ {
		wheel := &wagon.wheels[i]
		front := i == int(wagonFrontLeft) || i == int(wagonFrontRight)
		side := float32(1.0)
		if i == int(wagonFrontLeft) || i == int(wagonRearLeft) {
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

	updateWagonHorse(&wagon, 0.0)

	return wagon
}

func destroyWagonRollJoint(wagon *testWagon) {
	if BodyIsValid(wagon.rollAnchorId) {
		DestroyBody(wagon.rollAnchorId)
	}
	wagon.rollAnchorId = NullBodyId
	wagon.rollJointId = NullJointId
	wagon.rollTorque = 0.0
}

func destroyWagon(wagon *testWagon) {
	destroyWagonRollJoint(wagon)

	if BodyIsValid(wagon.chassisId) {
		DestroyBody(wagon.chassisId)
	}

	*wagon = testWagon{}
}

func setWagonTuning(wagon *testWagon, tuning *wagonTuning) {
	wagon.tuning = *tuning
	wagon.tuningChanged = true
}

func getWagonHeading(wagon *testWagon) Vec3 {
	return getWagonHeadingInternal(wagon)
}

func getWagonKingbolt(wagon *testWagon) Pos {
	return getWagonKingboltInternal(wagon)
}

func getWagonTug(wagon *testWagon) Pos {
	return OffsetPos(getWagonKingboltInternal(wagon), MulSV(wagon.tugDistance, wagon.shaftDirection))
}

type wheelCastContext struct {
	shapeId  ShapeId
	point    Pos
	normal   Vec3
	fraction float32
	up       Vec3
	minUpDot float32
	hit      bool
}

func wheelCastFcn(shapeId ShapeId, point Pos, normal Vec3, fraction float32, userMaterialId uint64, triangleIndex int, childIndex int, context any) float32 {
	_, _, _ = userMaterialId, triangleIndex, childIndex
	wheelContext := context.(*wheelCastContext)
	wheelContext.shapeId = shapeId
	wheelContext.point = point
	wheelContext.normal = normal
	wheelContext.fraction = fraction
	wheelContext.hit = true
	return fraction
}

type wheelContact struct {
	hit        bool
	overlapped bool
	groundId   BodyId
	point      Pos
	normal     Vec3
}

func castWagonWheel(wagon *testWagon, wheel *wagonWheel, transform WorldTransform, steer float32) wheelContact {
	up := RotateVector(transform.Q, Vec3AxisY)
	wheelRotation := MulQuat(transform.Q, MakeQuatFromAxisAngle(Vec3AxisY, steer))
	forward := RotateVector(wheelRotation, Vec3AxisX)

	ringRadius := wheel.radius - wheel.halfWidth
	var points [wagonRingCount]Vec3

	deltaAngle := 2.0 * PI / float32(wagonRingCount)
	cs := ComputeCosSin(deltaAngle)
	radial := Vec2{X: ringRadius, Y: 0.0}

	for i := 0; i < wagonRingCount; i++ {
		p := Blend2(radial.X, up, radial.Y, forward)
		points[i] = p

		radial = Vec2{
			X: float32(cs.Cosine*radial.X) - float32(cs.Sine*radial.Y),
			Y: float32(cs.Sine*radial.X) + float32(cs.Cosine*radial.Y),
		}
	}

	proxy := ShapeProxy{Points: points[:], Radius: wheel.halfWidth}

	lift := float32(0.5 * wheel.radius)
	travel := wagon.tuning.suspensionTravel
	reach := lift + travel + 0.05

	mount := getWagonWheelMount(wagon, wheel, steer)
	origin := TransformWorldPoint(transform, MulAdd(mount, lift, Vec3AxisY))

	filter := DefaultQueryFilter()
	filter.CategoryBits = wagon.categoryBits
	filter.MaskBits = ^wagon.categoryBits

	context := wheelCastContext{
		up:       up,
		minUpDot: float32(math.Cos(float64(wagon.tuning.maxGroundAngle))),
		fraction: 1.0,
	}

	WorldCastShape(wagon.worldId, origin, &proxy, MulSV(-reach, up), filter, wheelCastFcn, &context)

	var contact wheelContact
	if !context.hit {
		return contact
	}

	overlapped := context.fraction <= 0.0
	normal := context.normal
	point := context.point
	if !overlapped {
		axle := Cross(forward, up)
		hub := OffsetPos(origin, MulSV(-context.fraction*reach, up))
		toHub := SubPos(hub, point)
		toHub = MulSub(toHub, Dot(toHub, axle), axle)
		var distance float32
		inPlane := GetLengthAndNormalize(&distance, toHub)
		lean := Dot(normal, axle)
		upright := b3Sqrtf(MaxFloat(0.0, 1.0-float32(lean*lean)))
		if distance > 0.5*wheel.radius {
			normal = Blend2(upright, inPlane, lean, axle)
		}

		contactRadius := float32(ringRadius*upright) + wheel.halfWidth
		point = OffsetPos(hub, MulSV(-contactRadius, normal))
	}

	wall := Dot(normal, up) < context.minUpDot
	if !overlapped && !wall {
		contact.hit = true
		contact.groundId = ShapeGetBody(context.shapeId)
		contact.point = point
		contact.normal = normal
		return contact
	}

	contact.overlapped = overlapped

	rayOrigin := TransformWorldPoint(transform, MulAdd(mount, lift+wheel.radius, Vec3AxisY))
	rayTranslation := MulSV(-(reach + 2.0*wheel.radius), up)
	ray := WorldCastRayClosest(wagon.worldId, rayOrigin, rayTranslation, filter)
	if ray.Hit && ray.Fraction > 0.0 && Dot(ray.Normal, up) >= context.minUpDot {
		contact.hit = true
		contact.groundId = ShapeGetBody(ray.ShapeId)
		contact.point = ray.Point
		contact.normal = ray.Normal
	}

	return contact
}

func destroyWagonWheelJoint(wheel *wagonWheel) {
	if JointIsValid(wheel.jointId) {
		DestroyJoint(wheel.jointId, false)
	}
	wheel.jointId = NullJointId
	wheel.groundId = NullBodyId
}

func updateWagonWheelJoint(wagon *testWagon, wheel *wagonWheel, contact wheelContact, steer, brakeForce float32) {
	valid := JointIsValid(wheel.jointId)
	if valid && !wagon.tuningChanged && wheel.groundId == contact.groundId {
		localPoint := BodyGetLocalPoint(contact.groundId, contact.point)
		TireJointSetContact(wheel.jointId, localPoint, contact.normal)

		if wheel.steered && wheel.jointSteer != steer {
			frameB := Transform{P: getWagonWheelMount(wagon, wheel, steer), Q: makeWagonWheelFrame(steer)}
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
		destroyWagonWheelJoint(wheel)
	}

	tuning := &wagon.tuning
	def.Base.BodyIdA = contact.groundId
	def.Base.BodyIdB = wagon.chassisId
	def.Base.LocalFrameA.P = BodyGetLocalPoint(contact.groundId, contact.point)
	def.Base.LocalFrameB = Transform{P: getWagonWheelMount(wagon, wheel, steer), Q: makeWagonWheelFrame(steer)}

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

func updateWagonRollJoint(wagon *testWagon, transform WorldTransform) {
	tuning := &wagon.tuning
	if tuning.maxRollTorque <= 0.0 || tuning.rollHertz <= 0.0 {
		destroyWagonRollJoint(wagon)
		return
	}

	groundUp := Vec3Zero
	for i := 0; i < int(wagonWheelCount); i++ {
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

func updateWagon(wagon *testWagon, input wagonInput, timeStep float32) {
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

	moving := input.gait != wagonHalt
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

	for i := 0; i < int(wagonWheelCount); i++ {
		wheel := &wagon.wheels[i]
		wheelSteer := float32(0.0)
		if wheel.steered {
			wheelSteer = steer
		}
		brakeForce := float32(0.0)
		if braking && wheel.braked {
			brakeForce = tuning.brakeForce * wagon.weight
		}

		contact := castWagonWheel(wagon, wheel, transform, wheelSteer)
		wheel.grounded = contact.hit
		if contact.overlapped {
			wagon.overlapCastCount++
		}

		if !contact.hit {
			destroyWagonWheelJoint(wheel)
			continue
		}

		wheel.contactPoint = contact.point
		wheel.contactNormal = contact.normal
		updateWagonWheelJoint(wagon, wheel, contact, wheelSteer, brakeForce)
	}

	updateWagonRollJoint(wagon, transform)

	wagon.tuningChanged = false

	updateWagonHorse(wagon, timeStep)

	heading := wagon.shaftDirection
	kingbolt := getWagonKingboltInternal(wagon)
	wagon.speed = Dot(BodyGetWorldPointVelocity(wagon.chassisId, kingbolt), heading)
	wagon.draftForce = 0.0

	target := tuning.gaitSpeed[input.gait]
	stalled := moving && target > 0.0 && wagon.speed < tuning.strainSpeed
	straining := stalled && !wagon.strainSpent && tuning.strainDuration > 0.0
	if straining {
		wagon.strainTime += timeStep
		wagon.strainSpent = wagon.strainTime >= tuning.strainDuration
	} else {
		recoveryRate := fltMax
		if tuning.strainRecovery > 0.0 {
			recoveryRate = tuning.strainDuration / tuning.strainRecovery
		}
		wagon.strainTime = MaxFloat(wagon.strainTime-float32(recoveryRate*timeStep), 0.0)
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
		draft += float32(wagon.strain * MaxFloat(tuning.strainDraft-draft, 0.0))
		force := wagon.mass * tuning.draftGain * (target - wagon.speed)
		force = ClampFloat(force, -tuning.holdback*wagon.weight, draft*wagon.weight)
		wagon.draftForce = force
		BodyApplyForce(wagon.chassisId, MulSV(force, heading), kingbolt, true)
	}
}

func updateWagonResults(wagon *testWagon, timeStep float32) {
	awake := BodyIsAwake(wagon.chassisId)
	transform := BodyGetTransform(wagon.chassisId)

	wagon.rollTorque = 0.0
	if JointIsValid(wagon.rollJointId) {
		wagon.rollTorque = Length(JointGetConstraintTorque(wagon.rollJointId))
	}

	for i := 0; i < int(wagonWheelCount); i++ {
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
			wheel.spinAngle = UnwindAngle(wheel.spinAngle + float32(wheel.spinSpeed*timeStep))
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
		mount := getWagonWheelMount(wagon, wheel, steer)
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
		wheel.spinAngle = UnwindAngle(wheel.spinAngle + float32(wheel.spinSpeed*timeStep))
	}
}

func getWagonWheelTransform(wagon *testWagon, wheelIndex int) WorldTransform {
	wheel := &wagon.wheels[wheelIndex]
	transform := BodyGetTransform(wagon.chassisId)
	steer := float32(0.0)
	if wheel.steered {
		steer = wagon.steer
	}
	mount := getWagonWheelMount(wagon, wheel, steer)
	hub := MulSub(mount, wheel.suspensionLength, Vec3AxisY)

	q := MulQuat(transform.Q, MakeQuatFromAxisAngle(Vec3AxisY, steer))
	q = MulQuat(q, MakeQuatFromAxisAngle(Vec3AxisZ, wheel.spinAngle))
	q = MulQuat(q, MakeQuatFromAxisAngle(Vec3AxisX, 0.5*PI))

	return WorldTransform{P: TransformWorldPoint(transform, hub), Q: q}
}
