// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"math"
	"testing"
)

// One sub-test per joint type. Each creates the joint, exercises the shared
// Joint* API plus every type-specific accessor, then steps to make sure the
// joint solves without tripping a validation assert.

type jointFixture struct {
	worldId  WorldId
	groundId BodyId
	bodyId   BodyId
}

// Static ground plus a dynamic box, anchored so a point-coincident joint starts
// satisfied. Gravity is off so the body stays put across the handful of steps
// each sub-test takes.
func createJointFixture() jointFixture {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3Zero

	var f jointFixture
	f.worldId = CreateWorld(&worldDef)

	groundDef := DefaultBodyDef()
	f.groundId = CreateBody(f.worldId, &groundDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{X: 0.0, Y: 4.0, Z: 0.0}
	f.bodyId = CreateBody(f.worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0
	box := MakeCubeHull(0.5)
	CreateHullShape(f.bodyId, &shapeDef, &box.Base)

	return f
}

// Place the joint anchor at the dynamic body so both local frames map to the
// same world point.
func setCommonFrames(base *JointDef, f *jointFixture) {
	base.BodyIdA = f.groundId
	base.BodyIdB = f.bodyId
	base.LocalFrameA.P = Vec3{X: 0.0, Y: 4.0, Z: 0.0}
	base.LocalFrameB.P = Vec3{X: 0.0, Y: 0.0, Z: 0.0}
}

// Step a few times, destroy the joint, then the world. Destroying the joint
// explicitly also covers DestroyJoint and stale-handle detection.
func finishJoint(t *testing.T, jointId JointId, worldId WorldId) {
	t.Helper()
	for i := 0; i < 8; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	DestroyJoint(jointId, true)
	testEnsure(t, !JointIsValid(jointId), "!JointIsValid(jointId)")

	DestroyWorld(worldId)
}

// Exercise the API shared by every joint type. Frames are saved and restored so
// the caller's setup survives.
func exerciseJointBase(t *testing.T, jointId JointId, worldId WorldId, bodyIdA, bodyIdB BodyId, expectedType JointType) {
	t.Helper()
	testEnsure(t, JointIsValid(jointId), "JointIsValid(jointId)")
	testEnsure(t, JointGetType(jointId) == expectedType, "JointGetType == expectedType")
	testEnsure(t, JointGetBodyA(jointId) == bodyIdA, "JointGetBodyA == bodyIdA")
	testEnsure(t, JointGetBodyB(jointId) == bodyIdB, "JointGetBodyB == bodyIdB")

	gotWorld := JointGetWorld(jointId)
	testEnsure(t, gotWorld.Index1 == worldId.Index1 && gotWorld.Generation == worldId.Generation, "JointGetWorld matches")

	originalA := JointGetLocalFrameA(jointId)
	originalB := JointGetLocalFrameB(jointId)

	frameA := Transform{P: Vec3{X: 0.1, Y: 0.2, Z: 0.3}, Q: QuatIdentity}
	JointSetLocalFrameA(jointId, frameA)
	gotA := JointGetLocalFrameA(jointId)
	testEnsure(t, gotA.P.X == frameA.P.X && gotA.P.Y == frameA.P.Y && gotA.P.Z == frameA.P.Z, "LocalFrameA roundtrip")

	frameB := Transform{P: Vec3{X: -0.4, Y: 0.5, Z: -0.6}, Q: QuatIdentity}
	JointSetLocalFrameB(jointId, frameB)
	gotB := JointGetLocalFrameB(jointId)
	testEnsure(t, gotB.P.X == frameB.P.X && gotB.P.Y == frameB.P.Y && gotB.P.Z == frameB.P.Z, "LocalFrameB roundtrip")

	JointSetCollideConnected(jointId, true)
	testEnsure(t, JointGetCollideConnected(jointId), "CollideConnected true")
	JointSetCollideConnected(jointId, false)
	testEnsure(t, !JointGetCollideConnected(jointId), "CollideConnected false")

	userData := 42
	JointSetUserData(jointId, &userData)
	testEnsure(t, JointGetUserData(jointId) == &userData, "UserData roundtrip")

	JointSetConstraintTuning(jointId, 90.0, 3.0)
	hertz, dampingRatio := JointGetConstraintTuning(jointId)
	testEnsure(t, hertz == 90.0, "hertz == 90.0")
	testEnsure(t, dampingRatio == 3.0, "dampingRatio == 3.0")

	JointSetForceThreshold(jointId, 100.0)
	testEnsure(t, JointGetForceThreshold(jointId) == 100.0, "ForceThreshold == 100.0")

	JointSetTorqueThreshold(jointId, 200.0)
	testEnsure(t, JointGetTorqueThreshold(jointId) == 200.0, "TorqueThreshold == 200.0")

	JointWakeBodies(jointId)

	// No stable value to assert before the first step, call for coverage
	_ = JointGetConstraintForce(jointId)
	_ = JointGetConstraintTorque(jointId)
	_ = JointGetLinearSeparation(jointId)

	// Wheel joint angular separation is an unimplemented todo in joint.c that
	// asserts. Every other type computes it.
	if expectedType != WheelJoint {
		_ = JointGetAngularSeparation(jointId)
	}

	JointSetLocalFrameA(jointId, originalA)
	JointSetLocalFrameB(jointId, originalB)
}

func testMotionLockJoint(t *testing.T) {
	f := createJointFixture()

	def := DefaultMotionLockJointDef()
	setCommonFrames(&def.Base, &f)
	def.LockLinearY = true
	def.LockAngularXY = true
	jointId := CreateMotionLockJoint(f.worldId, &def)

	exerciseJointBase(t, jointId, f.worldId, f.groundId, f.bodyId, MotionLockJoint)

	testEnsure(t, !MotionLockJointIsLinearLockEnabled(jointId, 0), "!linearLock 0")
	testEnsure(t, MotionLockJointIsLinearLockEnabled(jointId, 1), "linearLock 1")
	testEnsure(t, !MotionLockJointIsLinearLockEnabled(jointId, 2), "!linearLock 2")
	testEnsure(t, MotionLockJointIsAngularLockEnabled(jointId), "angularLock")

	MotionLockJointEnableLinearLock(jointId, 0, true)
	MotionLockJointEnableLinearLock(jointId, 2, true)
	testEnsure(t, MotionLockJointIsLinearLockEnabled(jointId, 0), "linearLock 0 enabled")
	testEnsure(t, MotionLockJointIsLinearLockEnabled(jointId, 2), "linearLock 2 enabled")

	MotionLockJointEnableAngularLock(jointId, false)
	testEnsure(t, !MotionLockJointIsAngularLockEnabled(jointId), "angularLock disabled")

	finishJoint(t, jointId, f.worldId)
}

type motionLockScene struct {
	worldId  WorldId
	groundId BodyId
	bodyId   BodyId
	jointId  JointId
}

var kLockOrigin = Vec3{X: 1.0, Y: 4.0, Z: -2.0}

// A box under gravity locked to the ground. An anchor at the center of mass takes the decoupled path.
func createMotionLockScene(def MotionLockJointDef, localAnchor Vec3) motionLockScene {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3{X: 0.0, Y: -10.0, Z: 0.0}

	var s motionLockScene
	s.worldId = CreateWorld(&worldDef)

	groundDef := DefaultBodyDef()
	s.groundId = CreateBody(s.worldId, &groundDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{X: kLockOrigin.X, Y: kLockOrigin.Y, Z: kLockOrigin.Z}
	bodyDef.EnableSleep = false
	s.bodyId = CreateBody(s.worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	box := MakeBoxHull(0.5, 0.25, 1.0)
	CreateHullShape(s.bodyId, &shapeDef, &box.Base)

	def.Base.BodyIdA = s.groundId
	def.Base.BodyIdB = s.bodyId
	def.Base.LocalFrameA.P = Add(kLockOrigin, localAnchor)
	def.Base.LocalFrameB.P = localAnchor
	s.jointId = CreateMotionLockJoint(s.worldId, &def)
	return s
}

func stepJointScene(worldId WorldId, count int) {
	for i := 0; i < count; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}
}

// Every combination of linear locks holds its axes against gravity and a push while the free axes move.
func testMotionLockJointLinear(t *testing.T) {
	push := Vec3{X: 2.0, Y: 3.0, Z: -1.0}

	for mask := 1; mask < 8; mask++ {
		def := DefaultMotionLockJointDef()
		def.LockLinearX = (mask & 1) != 0
		def.LockLinearY = (mask & 2) != 0
		def.LockLinearZ = (mask & 4) != 0

		s := createMotionLockScene(def, Vec3Zero)
		BodySetLinearVelocity(s.bodyId, push)
		stepJointScene(s.worldId, 60)

		p := BodyGetPosition(s.bodyId)
		delta := Vec3{X: p.X - kLockOrigin.X, Y: p.Y - kLockOrigin.Y, Z: p.Z - kLockOrigin.Z}

		if def.LockLinearX {
			testEnsure(t, AbsFloat(delta.X) < 0.01, "locked X held")
		} else {
			testEnsure(t, AbsFloat(delta.X) > 1.0, "free X moved")
		}
		if def.LockLinearY {
			testEnsure(t, AbsFloat(delta.Y) < 0.01, "locked Y held")
		} else {
			testEnsure(t, AbsFloat(delta.Y) > 1.0, "free Y moved")
		}
		if def.LockLinearZ {
			testEnsure(t, AbsFloat(delta.Z) < 0.01, "locked Z held")
		} else {
			testEnsure(t, AbsFloat(delta.Z) > 0.5, "free Z moved")
		}
		testEnsure(t, JointGetLinearSeparation(s.jointId) < 0.01, "linear separation < 0.01")

		DestroyWorld(s.worldId)
	}
}

// An anchor off the center of mass couples the rows. The point lock becomes a pendulum pivot.
func testMotionLockJointCoupled(t *testing.T) {
	def := DefaultMotionLockJointDef()
	def.LockLinearX = true
	def.LockLinearY = true
	def.LockLinearZ = true

	s := createMotionLockScene(def, Vec3{X: 0.5, Y: 0.0, Z: 0.5})
	stepJointScene(s.worldId, 120)

	testEnsure(t, JointGetLinearSeparation(s.jointId) < 0.01, "linear separation < 0.01")
	testEnsure(t, IsValidVec3(BodyGetLinearVelocity(s.bodyId)), "valid linear velocity")

	MotionLockJointEnableLinearLock(s.jointId, 1, false)
	stepJointScene(s.worldId, 60)
	testEnsure(t, JointGetLinearSeparation(s.jointId) < 0.01, "linear separation after unlock < 0.01")

	DestroyWorld(s.worldId)
}

// The rotation lock keeps the body z axis on the world z axis while spin about it stays free.
func testMotionLockJointRotation(t *testing.T) {
	def := DefaultMotionLockJointDef()
	def.LockLinearX = true
	def.LockLinearY = true
	def.LockLinearZ = true
	def.LockAngularXY = true

	s := createMotionLockScene(def, Vec3Zero)
	BodySetAngularVelocity(s.bodyId, Vec3{X: 3.0, Y: -2.0, Z: 4.0})
	stepJointScene(s.worldId, 60)

	w := BodyGetAngularVelocity(s.bodyId)
	testEnsure(t, AbsFloat(w.X) < 0.01, "|w.X| < 0.01")
	testEnsure(t, AbsFloat(w.Y) < 0.01, "|w.Y| < 0.01")
	testEnsure(t, AbsFloat(w.Z) > 1.0, "|w.Z| > 1.0")

	axisZ := RotateVector(BodyGetRotation(s.bodyId), Vec3AxisZ)
	testEnsure(t, axisZ.Z > 0.999, "axisZ.Z > 0.999")
	testEnsure(t, JointGetAngularSeparation(s.jointId) < 0.01, "angular separation < 0.01")

	DestroyWorld(s.worldId)
}

// Issue 211: a heavy sphere resting on a light platform held by a point lock and a rotation lock.
// The lock rows iterate with the contact, so the platform supports the sphere like a static body.
func testMotionLockJointPlatform(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3{X: 0.0, Y: -20.0, Z: 0.0}
	worldId := CreateWorld(&worldDef)

	groundDef := DefaultBodyDef()
	groundId := CreateBody(worldId, &groundDef)

	platformDef := DefaultBodyDef()
	platformDef.Type = DynamicBody
	platformDef.EnableSleep = false
	platformId := CreateBody(worldId, &platformDef)

	shapeDef := DefaultShapeDef()
	box := MakeBoxHull(2.0, 0.05, 0.5)
	CreateHullShape(platformId, &shapeDef, &box.Base)

	massData := BodyGetMassData(platformId)
	massData.Inertia = MulSM(1.0/massData.Mass, massData.Inertia)
	massData.Mass = 1.0
	BodySetMassData(platformId, massData)

	lockDef := DefaultMotionLockJointDef()
	lockDef.Base.BodyIdA = groundId
	lockDef.Base.BodyIdB = platformId
	lockDef.LockLinearX = true
	lockDef.LockLinearY = true
	lockDef.LockLinearZ = true
	lockDef.LockAngularXY = true
	CreateMotionLockJoint(worldId, &lockDef)

	sphereDef := DefaultBodyDef()
	sphereDef.Type = DynamicBody
	sphereDef.Position = Pos{X: 0.0, Y: 0.65, Z: 0.0}
	sphereDef.EnableSleep = false
	sphereId := CreateBody(worldId, &sphereDef)

	sphere := Sphere{Center: Vec3Zero, Radius: 0.5}
	CreateSphereShape(sphereId, &shapeDef, &sphere)

	massData = BodyGetMassData(sphereId)
	massData.Inertia = MulSM(10.0/massData.Mass, massData.Inertia)
	massData.Mass = 10.0
	BodySetMassData(sphereId, massData)

	for i := 0; i < 200; i++ {
		WorldStep(worldId, 1.0/50.0, 4)
	}

	gap := BodyGetPosition(sphereId).Y - 0.55
	testEnsure(t, AbsFloat(gap) < 0.02, "|gap| < 0.02")

	DestroyWorld(worldId)
}

// A revolute pivot off the center of mass plus a full point lock at the center is redundant. The two
// constraints share the load through iteration instead of forming one singular block.
func testMotionLockJointRedundant(t *testing.T) {
	def := DefaultMotionLockJointDef()
	def.LockLinearX = true
	def.LockLinearY = true
	def.LockLinearZ = true

	s := createMotionLockScene(def, Vec3Zero)

	revoluteDef := DefaultRevoluteJointDef()
	revoluteDef.Base.BodyIdA = s.groundId
	revoluteDef.Base.BodyIdB = s.bodyId
	revoluteDef.Base.LocalFrameA.P = Vec3{X: kLockOrigin.X - 0.5, Y: kLockOrigin.Y, Z: kLockOrigin.Z}
	revoluteDef.Base.LocalFrameB.P = Vec3{X: -0.5, Y: 0.0, Z: 0.0}
	CreateRevoluteJoint(s.worldId, &revoluteDef)

	stepJointScene(s.worldId, 120)

	testEnsure(t, Length(BodyGetLinearVelocity(s.bodyId)) < 0.1, "|v| < 0.1")
	testEnsure(t, Length(BodyGetAngularVelocity(s.bodyId)) < 0.1, "|w| < 0.1")
	testEnsure(t, JointGetLinearSeparation(s.jointId) < 0.01, "linear separation < 0.01")

	DestroyWorld(s.worldId)
}

func runFarMotionLock(localAnchorB Vec3, lockZ bool) float32 {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	groundDef := DefaultBodyDef()
	groundId := CreateBody(worldId, &groundDef)

	const far float32 = 1.0e7
	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{X: far - localAnchorB.X, Y: far - localAnchorB.Y, Z: far - localAnchorB.Z}
	bodyId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	box := MakeBoxHull(0.5, 0.5, 0.5)
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	def := DefaultMotionLockJointDef()
	def.Base.BodyIdA = groundId
	def.Base.BodyIdB = bodyId
	def.Base.LocalFrameA.P = Vec3{X: far, Y: far, Z: far}
	def.Base.LocalFrameB.P = localAnchorB
	def.LockLinearX = true
	def.LockLinearY = true
	def.LockLinearZ = lockZ
	jointId := CreateMotionLockJoint(worldId, &def)

	var maxSeparation float32
	for i := 0; i < 240; i++ {
		push := 20.0 * float32(math.Sin(0.05*float64(i)))
		BodyApplyForceToCenter(bodyId, Vec3{X: push, Y: 0.0, Z: push}, true)
		WorldStep(worldId, 1.0/60.0, 4)
		maxSeparation = MaxFloat(maxSeparation, JointGetLinearSeparation(jointId))
	}

	DestroyWorld(worldId)
	return maxSeparation
}

func testMotionLockJointFar(t *testing.T) {
	if !IsDoublePrecision() {
		return
	}
	testEnsure(t, runFarMotionLock(Vec3Zero, false) < 1.0e-3, "far lock XY")
	testEnsure(t, runFarMotionLock(Vec3{X: 0.5, Y: 0.5, Z: 0.5}, true) < 1.0e-3, "far lock XYZ")
}

func testParallelJoint(t *testing.T) {
	f := createJointFixture()

	def := DefaultParallelJointDef()
	setCommonFrames(&def.Base, &f)
	def.Hertz = 2.0
	def.DampingRatio = 0.5
	def.MaxTorque = 100.0
	jointId := CreateParallelJoint(f.worldId, &def)

	exerciseJointBase(t, jointId, f.worldId, f.groundId, f.bodyId, ParallelJoint)

	ParallelJointSetSpringHertz(jointId, 5.0)
	testEnsure(t, ParallelJointGetSpringHertz(jointId) == 5.0, "SpringHertz == 5.0")

	ParallelJointSetSpringDampingRatio(jointId, 0.7)
	testEnsure(t, ParallelJointGetSpringDampingRatio(jointId) == 0.7, "SpringDampingRatio == 0.7")

	ParallelJointSetMaxTorque(jointId, 250.0)
	testEnsure(t, ParallelJointGetMaxTorque(jointId) == 250.0, "MaxTorque == 250.0")

	finishJoint(t, jointId, f.worldId)
}

func testDistanceJoint(t *testing.T) {
	f := createJointFixture()

	def := DefaultDistanceJointDef()
	setCommonFrames(&def.Base, &f)
	def.Length = 2.0
	jointId := CreateDistanceJoint(f.worldId, &def)

	exerciseJointBase(t, jointId, f.worldId, f.groundId, f.bodyId, DistanceJoint)

	DistanceJointSetLength(jointId, 3.0)
	testEnsure(t, DistanceJointGetLength(jointId) == 3.0, "Length == 3.0")

	DistanceJointEnableSpring(jointId, true)
	testEnsure(t, DistanceJointIsSpringEnabled(jointId), "SpringEnabled")

	DistanceJointSetSpringForceRange(jointId, -50.0, 75.0)
	lowerForce, upperForce := DistanceJointGetSpringForceRange(jointId)
	testEnsure(t, lowerForce == -50.0 && upperForce == 75.0, "SpringForceRange")

	DistanceJointSetSpringHertz(jointId, 4.0)
	testEnsure(t, DistanceJointGetSpringHertz(jointId) == 4.0, "SpringHertz == 4.0")

	DistanceJointSetSpringDampingRatio(jointId, 0.6)
	testEnsure(t, DistanceJointGetSpringDampingRatio(jointId) == 0.6, "SpringDampingRatio == 0.6")

	DistanceJointEnableLimit(jointId, true)
	testEnsure(t, DistanceJointIsLimitEnabled(jointId), "LimitEnabled")

	DistanceJointSetLengthRange(jointId, 1.0, 5.0)
	testEnsure(t, DistanceJointGetMinLength(jointId) == 1.0, "MinLength == 1.0")
	testEnsure(t, DistanceJointGetMaxLength(jointId) == 5.0, "MaxLength == 5.0")

	_ = DistanceJointGetCurrentLength(jointId)

	DistanceJointEnableMotor(jointId, true)
	testEnsure(t, DistanceJointIsMotorEnabled(jointId), "MotorEnabled")

	DistanceJointSetMotorSpeed(jointId, 1.5)
	testEnsure(t, DistanceJointGetMotorSpeed(jointId) == 1.5, "MotorSpeed == 1.5")

	DistanceJointSetMaxMotorForce(jointId, 25.0)
	testEnsure(t, DistanceJointGetMaxMotorForce(jointId) == 25.0, "MaxMotorForce == 25.0")

	_ = DistanceJointGetMotorForce(jointId)

	finishJoint(t, jointId, f.worldId)
}

func testFilterJoint(t *testing.T) {
	f := createJointFixture()

	// The filter joint has no type-specific API. It only disables collision and
	// keeps both bodies in the same island.
	def := DefaultFilterJointDef()
	def.Base.BodyIdA = f.groundId
	def.Base.BodyIdB = f.bodyId
	jointId := CreateFilterJoint(f.worldId, &def)

	exerciseJointBase(t, jointId, f.worldId, f.groundId, f.bodyId, FilterJoint)

	finishJoint(t, jointId, f.worldId)
}

func testMotorJoint(t *testing.T) {
	f := createJointFixture()

	def := DefaultMotorJointDef()
	setCommonFrames(&def.Base, &f)
	jointId := CreateMotorJoint(f.worldId, &def)

	exerciseJointBase(t, jointId, f.worldId, f.groundId, f.bodyId, MotorJoint)

	linearVelocity := Vec3{X: 1.0, Y: 2.0, Z: 3.0}
	MotorJointSetLinearVelocity(jointId, linearVelocity)
	gotLinear := MotorJointGetLinearVelocity(jointId)
	testEnsure(t, gotLinear.X == 1.0 && gotLinear.Y == 2.0 && gotLinear.Z == 3.0, "MotorJoint LinearVelocity")

	angularVelocity := Vec3{X: 0.1, Y: 0.2, Z: 0.3}
	MotorJointSetAngularVelocity(jointId, angularVelocity)
	gotAngular := MotorJointGetAngularVelocity(jointId)
	testEnsure(t, gotAngular.X == 0.1 && gotAngular.Y == 0.2 && gotAngular.Z == 0.3, "MotorJoint AngularVelocity")

	MotorJointSetMaxVelocityForce(jointId, 500.0)
	testEnsure(t, MotorJointGetMaxVelocityForce(jointId) == 500.0, "MaxVelocityForce == 500.0")

	MotorJointSetMaxVelocityTorque(jointId, 600.0)
	testEnsure(t, MotorJointGetMaxVelocityTorque(jointId) == 600.0, "MaxVelocityTorque == 600.0")

	MotorJointSetLinearHertz(jointId, 3.0)
	testEnsure(t, MotorJointGetLinearHertz(jointId) == 3.0, "LinearHertz == 3.0")

	MotorJointSetLinearDampingRatio(jointId, 0.8)
	testEnsure(t, MotorJointGetLinearDampingRatio(jointId) == 0.8, "LinearDampingRatio == 0.8")

	MotorJointSetAngularHertz(jointId, 4.0)
	testEnsure(t, MotorJointGetAngularHertz(jointId) == 4.0, "AngularHertz == 4.0")

	MotorJointSetAngularDampingRatio(jointId, 0.9)
	testEnsure(t, MotorJointGetAngularDampingRatio(jointId) == 0.9, "AngularDampingRatio == 0.9")

	MotorJointSetMaxSpringForce(jointId, 700.0)
	testEnsure(t, MotorJointGetMaxSpringForce(jointId) == 700.0, "MaxSpringForce == 700.0")

	MotorJointSetMaxSpringTorque(jointId, 800.0)
	testEnsure(t, MotorJointGetMaxSpringTorque(jointId) == 800.0, "MaxSpringTorque == 800.0")

	finishJoint(t, jointId, f.worldId)
}

func testMoverJoint(t *testing.T) {
	f := createJointFixture()

	def := DefaultMoverJointDef()
	setCommonFrames(&def.Base, &f)
	jointId := CreateMoverJoint(f.worldId, &def)

	exerciseJointBase(t, jointId, f.worldId, f.groundId, f.bodyId, MoverJoint)

	velocity := Vec3{X: 1.0, Y: 2.0, Z: -3.0}
	MoverJointSetLinearVelocity(jointId, velocity)
	gotVelocity := MoverJointGetLinearVelocity(jointId)
	testEnsure(t, gotVelocity.X == 1.0 && gotVelocity.Y == 2.0 && gotVelocity.Z == -3.0, "MoverJoint LinearVelocity")

	// The y axis has no force budget, so it must stay at rest while x and z reach the target
	const maxForce float32 = 1000.0
	MoverJointSetMaxVelocityForce(jointId, maxForce)
	gotForce := MoverJointGetMaxVelocityForce(jointId)
	testEnsure(t, gotForce == 1000.0, "MaxVelocityForce == 1000.0")

	for i := 0; i < 30; i++ {
		WorldStep(f.worldId, 1.0/60.0, 4)
	}

	v := BodyGetLinearVelocity(f.bodyId)
	testEnsureSmall(t, v.X-1.0, 1.0e-4, "v.X - 1.0")
	testEnsureSmall(t, v.Y, 1.0e-4, "v.Y")
	testEnsureSmall(t, v.Z+3.0, 1.0e-4, "v.Z + 3.0")

	w := BodyGetAngularVelocity(f.bodyId)
	testEnsure(t, w.X == 0.0 && w.Y == 0.0 && w.Z == 0.0, "angular velocity zero")

	finishJoint(t, jointId, f.worldId)
}

// A box held up by a pogo spring under gravity should settle at the rest length
func testPogoJoint(t *testing.T) {
	f := createJointFixture()
	WorldSetGravity(f.worldId, Vec3{X: 0.0, Y: -10.0, Z: 0.0})

	const restLength float32 = 2.0
	mass := BodyGetMass(f.bodyId)

	def := DefaultPogoJointDef()
	def.Base.BodyIdA = f.groundId
	def.Base.BodyIdB = f.bodyId
	def.Base.LocalFrameA.P = Vec3{X: 0.0, Y: 1.0, Z: 0.0}
	def.Base.LocalFrameB.P = Vec3{X: 0.0, Y: 0.0, Z: 0.0}
	def.Normal = Vec3AxisY
	def.RestLength = restLength
	def.Hertz = 2.0
	def.DampingRatio = 1.0
	def.MaxCompressionForce = 100.0 * 10.0 * mass
	def.MaxTensionForce = 100.0 * 10.0 * mass
	jointId := CreatePogoJoint(f.worldId, &def)

	exerciseJointBase(t, jointId, f.worldId, f.groundId, f.bodyId, PogoJoint)

	PogoJointSetRestLength(jointId, restLength)
	testEnsure(t, PogoJointGetRestLength(jointId) == restLength, "RestLength")

	PogoJointSetSpringHertz(jointId, 3.0)
	testEnsure(t, PogoJointGetSpringHertz(jointId) == 3.0, "SpringHertz == 3.0")

	PogoJointSetSpringDampingRatio(jointId, 0.9)
	testEnsure(t, PogoJointGetSpringDampingRatio(jointId) == 0.9, "SpringDampingRatio == 0.9")

	maxTension := 50.0 * 10.0 * mass
	PogoJointSetMaxTensionForce(jointId, maxTension)
	testEnsure(t, PogoJointGetMaxTensionForce(jointId) == maxTension, "MaxTensionForce")

	maxCompression := 60.0 * 10.0 * mass
	PogoJointSetMaxCompressionForce(jointId, maxCompression)
	testEnsure(t, PogoJointGetMaxCompressionForce(jointId) == maxCompression, "MaxCompressionForce")

	normal := Normalize(Vec3{X: 0.2, Y: 1.0, Z: 0.0})
	PogoJointSetNormal(jointId, normal)
	gotNormal := PogoJointGetNormal(jointId)
	testEnsure(t, gotNormal.X == normal.X && gotNormal.Y == normal.Y && gotNormal.Z == normal.Z, "Normal roundtrip")
	PogoJointSetNormal(jointId, Vec3AxisY)

	// Starts stretched by one meter
	testEnsureSmall(t, PogoJointGetCurrentLength(jointId)-3.0, 1.0e-5, "initial pogo length")

	for i := 0; i < 300; i++ {
		WorldStep(f.worldId, 1.0/60.0, 4)
	}

	testEnsureSmall(t, PogoJointGetCurrentLength(jointId)-restLength, 0.01, "settled pogo length")
	testEnsureSmall(t, BodyGetLinearVelocity(f.bodyId).Y, 0.01, "settled pogo vy")

	// Holding the weight takes an impulse of m * g * h each sub-step
	testEnsureSmall(t, PogoJointGetImpulse(jointId)-mass*10.0/240.0, 0.001*mass, "pogo impulse")

	force := JointGetConstraintForce(jointId)
	testEnsureSmall(t, force.Y-mass*10.0, 0.1*mass, "pogo force.Y")

	finishJoint(t, jointId, f.worldId)
}

func testPrismaticJoint(t *testing.T) {
	f := createJointFixture()

	def := DefaultPrismaticJointDef()
	setCommonFrames(&def.Base, &f)
	jointId := CreatePrismaticJoint(f.worldId, &def)

	exerciseJointBase(t, jointId, f.worldId, f.groundId, f.bodyId, PrismaticJoint)

	PrismaticJointEnableSpring(jointId, true)
	testEnsure(t, PrismaticJointIsSpringEnabled(jointId), "SpringEnabled")

	PrismaticJointSetSpringHertz(jointId, 5.0)
	testEnsure(t, PrismaticJointGetSpringHertz(jointId) == 5.0, "SpringHertz == 5.0")

	PrismaticJointSetSpringDampingRatio(jointId, 0.5)
	testEnsure(t, PrismaticJointGetSpringDampingRatio(jointId) == 0.5, "SpringDampingRatio == 0.5")

	PrismaticJointSetTargetTranslation(jointId, 1.0)
	testEnsure(t, PrismaticJointGetTargetTranslation(jointId) == 1.0, "TargetTranslation == 1.0")

	PrismaticJointEnableLimit(jointId, true)
	testEnsure(t, PrismaticJointIsLimitEnabled(jointId), "LimitEnabled")

	PrismaticJointSetLimits(jointId, -2.0, 2.0)
	testEnsure(t, PrismaticJointGetLowerLimit(jointId) == -2.0, "LowerLimit == -2.0")
	testEnsure(t, PrismaticJointGetUpperLimit(jointId) == 2.0, "UpperLimit == 2.0")

	PrismaticJointEnableMotor(jointId, true)
	testEnsure(t, PrismaticJointIsMotorEnabled(jointId), "MotorEnabled")

	PrismaticJointSetMotorSpeed(jointId, 1.5)
	testEnsure(t, PrismaticJointGetMotorSpeed(jointId) == 1.5, "MotorSpeed == 1.5")

	PrismaticJointSetMaxMotorForce(jointId, 30.0)
	testEnsure(t, PrismaticJointGetMaxMotorForce(jointId) == 30.0, "MaxMotorForce == 30.0")

	_ = PrismaticJointGetMotorForce(jointId)
	_ = PrismaticJointGetTranslation(jointId)
	_ = PrismaticJointGetSpeed(jointId)

	finishJoint(t, jointId, f.worldId)
}

func testRevoluteJoint(t *testing.T) {
	f := createJointFixture()

	def := DefaultRevoluteJointDef()
	setCommonFrames(&def.Base, &f)
	jointId := CreateRevoluteJoint(f.worldId, &def)

	exerciseJointBase(t, jointId, f.worldId, f.groundId, f.bodyId, RevoluteJoint)

	RevoluteJointEnableSpring(jointId, true)
	testEnsure(t, RevoluteJointIsSpringEnabled(jointId), "SpringEnabled")

	RevoluteJointSetSpringHertz(jointId, 5.0)
	testEnsure(t, RevoluteJointGetSpringHertz(jointId) == 5.0, "SpringHertz == 5.0")

	RevoluteJointSetSpringDampingRatio(jointId, 0.5)
	testEnsure(t, RevoluteJointGetSpringDampingRatio(jointId) == 0.5, "SpringDampingRatio == 0.5")

	RevoluteJointSetTargetAngle(jointId, 0.5)
	testEnsure(t, RevoluteJointGetTargetAngle(jointId) == 0.5, "TargetAngle == 0.5")

	_ = RevoluteJointGetAngle(jointId)

	RevoluteJointEnableLimit(jointId, true)
	testEnsure(t, RevoluteJointIsLimitEnabled(jointId), "LimitEnabled")

	RevoluteJointSetLimits(jointId, -1.0, 1.0)
	testEnsure(t, RevoluteJointGetLowerLimit(jointId) == -1.0, "LowerLimit == -1.0")
	testEnsure(t, RevoluteJointGetUpperLimit(jointId) == 1.0, "UpperLimit == 1.0")

	RevoluteJointEnableMotor(jointId, true)
	testEnsure(t, RevoluteJointIsMotorEnabled(jointId), "MotorEnabled")

	RevoluteJointSetMotorSpeed(jointId, 2.0)
	testEnsure(t, RevoluteJointGetMotorSpeed(jointId) == 2.0, "MotorSpeed == 2.0")

	RevoluteJointSetMaxMotorTorque(jointId, 40.0)
	testEnsure(t, RevoluteJointGetMaxMotorTorque(jointId) == 40.0, "MaxMotorTorque == 40.0")

	_ = RevoluteJointGetMotorTorque(jointId)

	finishJoint(t, jointId, f.worldId)
}

func testSphericalJoint(t *testing.T) {
	f := createJointFixture()

	def := DefaultSphericalJointDef()
	setCommonFrames(&def.Base, &f)
	jointId := CreateSphericalJoint(f.worldId, &def)

	exerciseJointBase(t, jointId, f.worldId, f.groundId, f.bodyId, SphericalJoint)

	SphericalJointEnableConeLimit(jointId, true)
	testEnsure(t, SphericalJointIsConeLimitEnabled(jointId), "ConeLimitEnabled")

	SphericalJointSetConeLimit(jointId, 0.5)
	testEnsure(t, SphericalJointGetConeLimit(jointId) == 0.5, "ConeLimit == 0.5")

	_ = SphericalJointGetConeAngle(jointId)

	SphericalJointEnableTwistLimit(jointId, true)
	testEnsure(t, SphericalJointIsTwistLimitEnabled(jointId), "TwistLimitEnabled")

	SphericalJointSetTwistLimits(jointId, -0.5, 0.5)
	testEnsure(t, SphericalJointGetLowerTwistLimit(jointId) == -0.5, "LowerTwistLimit == -0.5")
	testEnsure(t, SphericalJointGetUpperTwistLimit(jointId) == 0.5, "UpperTwistLimit == 0.5")

	_ = SphericalJointGetTwistAngle(jointId)

	SphericalJointEnableSpring(jointId, true)
	testEnsure(t, SphericalJointIsSpringEnabled(jointId), "SpringEnabled")

	SphericalJointSetSpringHertz(jointId, 5.0)
	testEnsure(t, SphericalJointGetSpringHertz(jointId) == 5.0, "SpringHertz == 5.0")

	SphericalJointSetSpringDampingRatio(jointId, 0.5)
	testEnsure(t, SphericalJointGetSpringDampingRatio(jointId) == 0.5, "SpringDampingRatio == 0.5")

	// 90 degrees about z, a unit quaternion that round-trips through storage
	targetRotation := Quat{V: Vec3{X: 0.0, Y: 0.0, Z: 0.7071068}, S: 0.7071068}
	SphericalJointSetTargetRotation(jointId, targetRotation)
	gotRotation := SphericalJointGetTargetRotation(jointId)
	testEnsureSmall(t, gotRotation.V.X-targetRotation.V.X, 1.0e-5, "TargetRotation V.X")
	testEnsureSmall(t, gotRotation.V.Y-targetRotation.V.Y, 1.0e-5, "TargetRotation V.Y")
	testEnsureSmall(t, gotRotation.V.Z-targetRotation.V.Z, 1.0e-5, "TargetRotation V.Z")
	testEnsureSmall(t, gotRotation.S-targetRotation.S, 1.0e-5, "TargetRotation S")

	SphericalJointEnableMotor(jointId, true)
	testEnsure(t, SphericalJointIsMotorEnabled(jointId), "MotorEnabled")

	motorVelocity := Vec3{X: 0.1, Y: 0.2, Z: 0.3}
	SphericalJointSetMotorVelocity(jointId, motorVelocity)
	gotMotorVelocity := SphericalJointGetMotorVelocity(jointId)
	testEnsure(t, gotMotorVelocity.X == 0.1 && gotMotorVelocity.Y == 0.2 && gotMotorVelocity.Z == 0.3, "MotorVelocity roundtrip")

	SphericalJointSetMaxMotorTorque(jointId, 50.0)
	testEnsure(t, SphericalJointGetMaxMotorTorque(jointId) == 50.0, "MaxMotorTorque == 50.0")

	_ = SphericalJointGetMotorTorque(jointId)

	finishJoint(t, jointId, f.worldId)
}

func testSphericalMotorFrame(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3Zero
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = KinematicBody
	bodyDef.AngularVelocity = Vec3{X: 0.0, Y: 2.0, Z: 0.0}
	bodyIdA := CreateBody(worldId, &bodyDef)

	bodyDef.Type = DynamicBody
	bodyDef.AngularVelocity = Vec3Zero
	bodyIdB := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	box := MakeCubeHull(0.5)
	CreateHullShape(bodyIdB, &shapeDef, &box.Base)

	motorVelocity := Vec3{X: 1.0, Y: 0.0, Z: 0.0}
	jointDef := DefaultSphericalJointDef()
	jointDef.Base.BodyIdA = bodyIdA
	jointDef.Base.BodyIdB = bodyIdB
	jointDef.EnableMotor = true
	jointDef.MaxMotorTorque = 1000.0
	jointDef.MotorVelocity = motorVelocity
	jointId := CreateSphericalJoint(worldId, &jointDef)

	for i := 0; i < 120; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	relativeVelocity := Sub(BodyGetAngularVelocity(bodyIdB), BodyGetAngularVelocity(bodyIdA))
	localVelocity := InvRotateVector(BodyGetRotation(bodyIdA), relativeVelocity)
	testEnsureSmall(t, localVelocity.X-motorVelocity.X, 0.02, "localVelocity.X")
	testEnsureSmall(t, localVelocity.Y-motorVelocity.Y, 0.02, "localVelocity.Y")
	testEnsureSmall(t, localVelocity.Z-motorVelocity.Z, 0.02, "localVelocity.Z")

	testEnsure(t, JointIsValid(jointId), "JointIsValid(jointId)")
	DestroyWorld(worldId)
}

func testWeldJoint(t *testing.T) {
	f := createJointFixture()

	def := DefaultWeldJointDef()
	setCommonFrames(&def.Base, &f)
	jointId := CreateWeldJoint(f.worldId, &def)

	exerciseJointBase(t, jointId, f.worldId, f.groundId, f.bodyId, WeldJoint)

	WeldJointSetLinearHertz(jointId, 3.0)
	testEnsure(t, WeldJointGetLinearHertz(jointId) == 3.0, "LinearHertz == 3.0")

	WeldJointSetLinearDampingRatio(jointId, 0.5)
	testEnsure(t, WeldJointGetLinearDampingRatio(jointId) == 0.5, "LinearDampingRatio == 0.5")

	WeldJointSetAngularHertz(jointId, 4.0)
	testEnsure(t, WeldJointGetAngularHertz(jointId) == 4.0, "AngularHertz == 4.0")

	WeldJointSetAngularDampingRatio(jointId, 0.7)
	testEnsure(t, WeldJointGetAngularDampingRatio(jointId) == 0.7, "AngularDampingRatio == 0.7")

	finishJoint(t, jointId, f.worldId)
}

func testWheelJoint(t *testing.T) {
	f := createJointFixture()

	def := DefaultWheelJointDef()
	setCommonFrames(&def.Base, &f)
	jointId := CreateWheelJoint(f.worldId, &def)

	exerciseJointBase(t, jointId, f.worldId, f.groundId, f.bodyId, WheelJoint)

	WheelJointEnableSuspension(jointId, true)
	testEnsure(t, WheelJointIsSuspensionEnabled(jointId), "SuspensionEnabled")

	WheelJointSetSuspensionHertz(jointId, 5.0)
	testEnsure(t, WheelJointGetSuspensionHertz(jointId) == 5.0, "SuspensionHertz == 5.0")

	WheelJointSetSuspensionDampingRatio(jointId, 0.5)
	testEnsure(t, WheelJointGetSuspensionDampingRatio(jointId) == 0.5, "SuspensionDampingRatio == 0.5")

	WheelJointEnableSuspensionLimit(jointId, true)
	testEnsure(t, WheelJointIsSuspensionLimitEnabled(jointId), "SuspensionLimitEnabled")

	WheelJointSetSuspensionLimits(jointId, -1.0, 1.0)
	testEnsure(t, WheelJointGetLowerSuspensionLimit(jointId) == -1.0, "LowerSuspensionLimit == -1.0")
	testEnsure(t, WheelJointGetUpperSuspensionLimit(jointId) == 1.0, "UpperSuspensionLimit == 1.0")

	WheelJointEnableSpinMotor(jointId, true)
	testEnsure(t, WheelJointIsSpinMotorEnabled(jointId), "SpinMotorEnabled")

	WheelJointSetSpinMotorSpeed(jointId, 6.0)
	testEnsure(t, WheelJointGetSpinMotorSpeed(jointId) == 6.0, "SpinMotorSpeed == 6.0")

	WheelJointSetMaxSpinTorque(jointId, 35.0)
	testEnsure(t, WheelJointGetMaxSpinTorque(jointId) == 35.0, "MaxSpinTorque == 35.0")

	_ = WheelJointGetSpinSpeed(jointId)
	_ = WheelJointGetSpinTorque(jointId)

	WheelJointEnableSteering(jointId, true)
	testEnsure(t, WheelJointIsSteeringEnabled(jointId), "SteeringEnabled")

	WheelJointSetSteeringHertz(jointId, 7.0)
	testEnsure(t, WheelJointGetSteeringHertz(jointId) == 7.0, "SteeringHertz == 7.0")

	WheelJointSetSteeringDampingRatio(jointId, 0.8)
	testEnsure(t, WheelJointGetSteeringDampingRatio(jointId) == 0.8, "SteeringDampingRatio == 0.8")

	WheelJointSetMaxSteeringTorque(jointId, 45.0)
	testEnsure(t, WheelJointGetMaxSteeringTorque(jointId) == 45.0, "MaxSteeringTorque == 45.0")

	WheelJointEnableSteeringLimit(jointId, true)
	testEnsure(t, WheelJointIsSteeringLimitEnabled(jointId), "SteeringLimitEnabled")

	WheelJointSetSteeringLimits(jointId, -0.6, 0.6)
	testEnsure(t, WheelJointGetLowerSteeringLimit(jointId) == -0.6, "LowerSteeringLimit == -0.6")
	testEnsure(t, WheelJointGetUpperSteeringLimit(jointId) == 0.6, "UpperSteeringLimit == 0.6")

	WheelJointSetTargetSteeringAngle(jointId, 0.25)
	testEnsure(t, WheelJointGetTargetSteeringAngle(jointId) == 0.25, "TargetSteeringAngle == 0.25")

	_ = WheelJointGetSteeringAngle(jointId)
	_ = WheelJointGetSteeringTorque(jointId)

	finishJoint(t, jointId, f.worldId)
}

// The body starts at -3 radians with a spring target of +3. The short way crosses pi and never
// comes near zero. The long way sweeps through zero.
func checkSpringShortWay(t *testing.T, jType JointType) {
	t.Helper()
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3Zero
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	groundId := CreateBody(worldId, &bodyDef)

	axis := Vec3AxisX
	if jType == RevoluteJoint {
		axis = Vec3AxisZ
	}
	bodyDef.Type = DynamicBody
	bodyDef.Rotation = MakeQuatFromAxisAngle(axis, -3.0)
	bodyId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	box := MakeBoxHull(0.5, 0.1, 0.1)
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	var jointId JointId
	if jType == RevoluteJoint {
		def := DefaultRevoluteJointDef()
		def.Base.BodyIdA = groundId
		def.Base.BodyIdB = bodyId
		def.EnableSpring = true
		def.Hertz = 2.0
		def.DampingRatio = 1.0
		def.TargetAngle = 3.0
		jointId = CreateRevoluteJoint(worldId, &def)
	} else {
		def := DefaultWheelJointDef()
		def.Base.BodyIdA = groundId
		def.Base.BodyIdB = bodyId
		def.EnableSteering = true
		def.SteeringHertz = 2.0
		def.SteeringDampingRatio = 1.0
		def.MaxSteeringTorque = 1000.0
		def.TargetSteeringAngle = 3.0
		jointId = CreateWheelJoint(worldId, &def)
	}

	getAngle := func() float32 {
		if jType == RevoluteJoint {
			return RevoluteJointGetAngle(jointId)
		}
		return WheelJointGetSteeringAngle(jointId)
	}

	startAngle := getAngle()
	testEnsureSmall(t, startAngle+3.0, 0.01, "startAngle + 3.0")

	closestToZero := PI
	angle := startAngle
	for i := 0; i < 180; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
		angle = getAngle()
		closestToZero = MinFloat(closestToZero, AbsFloat(angle))
	}

	testEnsure(t, closestToZero > 2.5, "closestToZero > 2.5")
	testEnsureSmall(t, angle-3.0, 0.05, "settled angle - 3.0")

	DestroyWorld(worldId)
}

func testRevoluteSpringShortWay(t *testing.T) {
	checkSpringShortWay(t, RevoluteJoint)
}

func testWheelSteeringShortWay(t *testing.T) {
	checkSpringShortWay(t, WheelJoint)
}

func setHeldFrames(base *JointDef, groundId, bodyId BodyId, origin, anchor Vec3, q Quat) {
	base.BodyIdA = groundId
	base.BodyIdB = bodyId
	base.LocalFrameA = Transform{P: Add(origin, anchor), Q: q}
	base.LocalFrameB = Transform{P: anchor, Q: q}
}

// A box held still under gravity by one joint. The force at the anchor carries the weight and the
// torque cancels the moment of that force about the center of mass.
func checkHeldWeight(t *testing.T, jType JointType, anchorOffset float32) {
	t.Helper()
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3{X: 0.0, Y: -10.0, Z: 0.0}
	worldId := CreateWorld(&worldDef)

	groundDef := DefaultBodyDef()
	groundId := CreateBody(worldId, &groundDef)

	origin := Vec3{X: 0.0, Y: 4.0, Z: 0.0}
	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{X: origin.X, Y: origin.Y, Z: origin.Z}
	bodyDef.EnableSleep = false
	bodyId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	box := MakeBoxHull(0.5, 0.25, 1.0)
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	// Yaw keeps the frame x and z axes level, so neither a slider nor a free spin axis takes gravity
	q := MakeQuatFromAxisAngle(Vec3AxisY, 0.5)
	anchor := RotateVector(q, Vec3{X: 0.0, Y: 0.0, Z: anchorOffset})

	var jointId JointId
	switch jType {
	case MotionLockJoint:
		def := DefaultMotionLockJointDef()
		setHeldFrames(&def.Base, groundId, bodyId, origin, anchor, q)
		def.LockLinearX = true
		def.LockLinearY = true
		def.LockLinearZ = true
		def.LockAngularXY = true
		jointId = CreateMotionLockJoint(worldId, &def)

	case PrismaticJoint:
		def := DefaultPrismaticJointDef()
		setHeldFrames(&def.Base, groundId, bodyId, origin, anchor, q)
		jointId = CreatePrismaticJoint(worldId, &def)

	case RevoluteJoint:
		def := DefaultRevoluteJointDef()
		setHeldFrames(&def.Base, groundId, bodyId, origin, anchor, q)
		jointId = CreateRevoluteJoint(worldId, &def)

	case SphericalJoint:
		def := DefaultSphericalJointDef()
		setHeldFrames(&def.Base, groundId, bodyId, origin, anchor, q)
		jointId = CreateSphericalJoint(worldId, &def)

	case WeldJoint:
		def := DefaultWeldJointDef()
		setHeldFrames(&def.Base, groundId, bodyId, origin, anchor, q)
		jointId = CreateWeldJoint(worldId, &def)

	case WheelJoint:
		def := DefaultWheelJointDef()
		setHeldFrames(&def.Base, groundId, bodyId, origin, anchor, q)
		jointId = CreateWheelJoint(worldId, &def)

	default:
		t.Fatalf("unexpected joint type %v", jType)
	}

	for i := 0; i < 120; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	weight := 10.0 * BodyGetMass(bodyId)
	expectedForce := Vec3{X: 0.0, Y: weight, Z: 0.0}
	expectedTorque := Neg(Cross(anchor, expectedForce))

	force := JointGetConstraintForce(jointId)
	torque := JointGetConstraintTorque(jointId)
	testEnsureSmall(t, Length(Sub(force, expectedForce)), 0.02*weight, "constraint force")
	testEnsureSmall(t, Length(Sub(torque, expectedTorque)), 0.02*weight, "constraint torque")

	torqueLength := Length(expectedTorque)
	JointSetForceThreshold(jointId, fltMax)
	JointSetTorqueThreshold(jointId, 1.1*torqueLength+0.05*weight)
	WorldStep(worldId, 1.0/60.0, 4)
	testEnsure(t, len(WorldGetJointEvents(worldId).JointEvents) == 0, "no joint event below threshold")

	if torqueLength > 0.1*weight {
		JointSetTorqueThreshold(jointId, 0.9*torqueLength)
		WorldStep(worldId, 1.0/60.0, 4)
		events := WorldGetJointEvents(worldId)
		testEnsure(t, len(events.JointEvents) == 1 && events.JointEvents[0].JointId == jointId, "joint event emitted")
	}

	JointSetTorqueThreshold(jointId, fltMax)

	// A body that cannot rotate needs no angular impulse, so none may linger for warm starting
	BodySetFixedRotation(bodyId, true)
	WorldStep(worldId, 1.0/60.0, 4)

	force = JointGetConstraintForce(jointId)
	torque = JointGetConstraintTorque(jointId)
	testEnsureSmall(t, Length(Sub(force, expectedForce)), 0.02*weight, "fixed-rotation force")
	testEnsure(t, Length(torque) == 0.0, "fixed-rotation torque == 0")

	DestroyWorld(worldId)
}

func testConstraintForceAndTorque(t *testing.T) {
	offsetTypes := []JointType{
		MotionLockJoint, PrismaticJoint, RevoluteJoint, WeldJoint, WheelJoint,
	}

	for _, jt := range offsetTypes {
		checkHeldWeight(t, jt, 0.0)
		checkHeldWeight(t, jt, 0.5)
	}

	// A ball joint cannot hold a moment, so its anchor sits at the center of mass
	checkHeldWeight(t, SphericalJoint, 0.0)
}

// Issue #117: a joint created with collideConnected false must clear contacts
// that already exist between the two bodies.
func testCreateJointClearsContacts(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3Zero
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody

	bodyDef.Position = Pos{X: 0.0, Y: 0.0, Z: 0.0}
	bodyIdA := CreateBody(worldId, &bodyDef)

	// Overlapping so a touching contact forms
	bodyDef.Position = Pos{X: 0.5, Y: 0.0, Z: 0.0}
	bodyIdB := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0
	box := MakeBoxHull(0.5, 0.5, 0.5)
	CreateHullShape(bodyIdA, &shapeDef, &box.Base)
	CreateHullShape(bodyIdB, &shapeDef, &box.Base)

	WorldStep(worldId, 1.0/60.0, 4)
	testEnsure(t, BodyGetContactCapacity(bodyIdA) > 0, "contacts created")

	jointDef := DefaultRevoluteJointDef()
	jointDef.Base.BodyIdA = bodyIdA
	jointDef.Base.BodyIdB = bodyIdB
	jointDef.Base.CollideConnected = false
	CreateRevoluteJoint(worldId, &jointDef)

	testEnsure(t, BodyGetContactCapacity(bodyIdA) == 0, "bodyA contacts cleared")
	testEnsure(t, BodyGetContactCapacity(bodyIdB) == 0, "bodyB contacts cleared")

	WorldStep(worldId, 1.0/60.0, 4)
	testEnsure(t, BodyGetContactCapacity(bodyIdA) == 0, "contacts stay cleared")

	DestroyWorld(worldId)
}

// Issue #164: a joint with no dynamic body lives in the static set even when one body is an awake
// kinematic. Disabling and enabling that body has to respect this, whether the joint was created
// that way or got there through body type changes.
func testNonDynamicJointDisable(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3Zero
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyIdA := CreateBody(worldId, &bodyDef)
	bodyDef.Position = Pos{X: 2.0, Y: 0.0, Z: 0.0}
	bodyIdB := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	box := MakeCubeHull(0.5)
	CreateHullShape(bodyIdA, &shapeDef, &box.Base)
	CreateHullShape(bodyIdB, &shapeDef, &box.Base)

	jointDef := DefaultWeldJointDef()
	jointDef.Base.BodyIdA = bodyIdA
	jointDef.Base.BodyIdB = bodyIdB
	weldId := CreateWeldJoint(worldId, &jointDef)

	BodySetType(bodyIdA, StaticBody)
	BodySetType(bodyIdB, KinematicBody)
	WorldStep(worldId, 1.0/60.0, 4)

	BodyDisable(bodyIdB)
	WorldStep(worldId, 1.0/60.0, 4)
	BodyEnable(bodyIdB)
	WorldStep(worldId, 1.0/60.0, 4)
	testEnsure(t, JointIsValid(weldId), "weldId valid")

	BodySetType(bodyIdB, DynamicBody)
	WorldStep(worldId, 1.0/60.0, 4)
	testEnsure(t, JointIsAwake(weldId), "weldId awake")

	// Created directly between a static and a kinematic body
	bodyDef.Type = KinematicBody
	bodyDef.Position = Pos{X: 4.0, Y: 0.0, Z: 0.0}
	bodyIdC := CreateBody(worldId, &bodyDef)
	CreateHullShape(bodyIdC, &shapeDef, &box.Base)

	revoluteDef := DefaultRevoluteJointDef()
	revoluteDef.Base.BodyIdA = bodyIdA
	revoluteDef.Base.BodyIdB = bodyIdC
	revoluteId := CreateRevoluteJoint(worldId, &revoluteDef)

	BodyDisable(bodyIdC)
	BodyEnable(bodyIdC)
	WorldStep(worldId, 1.0/60.0, 4)
	testEnsure(t, !JointIsAwake(revoluteId), "!JointIsAwake(revoluteId)")

	DestroyWorld(worldId)
}

const (
	releaseMotorSpringForce = iota
	releaseMotorLinearHertz
	releaseMotorVelocityForce
	releaseMotorSpringTorque
	releaseMotorAngularHertz
	releaseMotorVelocityTorque
	releaseDistanceHertz
	releaseDistanceLimit
	releaseParallelTorque
	releaseCaseCount
)

func createReleaseJoint(f *jointFixture, releaseCase int) JointId {
	switch releaseCase {
	case releaseMotorSpringForce, releaseMotorLinearHertz:
		def := DefaultMotorJointDef()
		setCommonFrames(&def.Base, f)
		def.LinearHertz = 5.0
		def.LinearDampingRatio = 1.0
		def.MaxSpringForce = 1000.0
		return CreateMotorJoint(f.worldId, &def)

	case releaseMotorVelocityForce:
		def := DefaultMotorJointDef()
		setCommonFrames(&def.Base, f)
		def.MaxVelocityForce = 1000.0
		return CreateMotorJoint(f.worldId, &def)

	case releaseMotorSpringTorque, releaseMotorAngularHertz:
		def := DefaultMotorJointDef()
		setCommonFrames(&def.Base, f)
		def.AngularHertz = 5.0
		def.AngularDampingRatio = 1.0
		def.MaxSpringTorque = 1000.0
		return CreateMotorJoint(f.worldId, &def)

	case releaseMotorVelocityTorque:
		def := DefaultMotorJointDef()
		setCommonFrames(&def.Base, f)
		def.MaxVelocityTorque = 1000.0
		return CreateMotorJoint(f.worldId, &def)

	case releaseDistanceHertz, releaseDistanceLimit:
		def := DefaultDistanceJointDef()
		def.Base.BodyIdA = f.groundId
		def.Base.BodyIdB = f.bodyId
		def.Base.LocalFrameA.P = Vec3{X: 0.0, Y: 6.0, Z: 0.0}
		def.Length = 2.0
		def.EnableSpring = true
		if releaseCase == releaseDistanceHertz {
			def.Hertz = 5.0
			def.DampingRatio = 1.0
		} else {
			def.EnableLimit = true
			def.MaxLength = 2.0
		}
		return CreateDistanceJoint(f.worldId, &def)

	default:
		def := DefaultParallelJointDef()
		setCommonFrames(&def.Base, f)
		def.Hertz = 5.0
		def.DampingRatio = 1.0
		def.MaxTorque = 1000.0
		return CreateParallelJoint(f.worldId, &def)
	}
}

func releaseJoint(jointId JointId, releaseCase int) {
	switch releaseCase {
	case releaseMotorSpringForce:
		MotorJointSetMaxSpringForce(jointId, 0.0)
	case releaseMotorLinearHertz:
		MotorJointSetLinearHertz(jointId, 0.0)
	case releaseMotorVelocityForce:
		MotorJointSetMaxVelocityForce(jointId, 0.0)
	case releaseMotorSpringTorque:
		MotorJointSetMaxSpringTorque(jointId, 0.0)
	case releaseMotorAngularHertz:
		MotorJointSetAngularHertz(jointId, 0.0)
	case releaseMotorVelocityTorque:
		MotorJointSetMaxVelocityTorque(jointId, 0.0)
	case releaseDistanceHertz:
		DistanceJointSetSpringHertz(jointId, 0.0)
	case releaseDistanceLimit:
		DistanceJointEnableLimit(jointId, false)
	default:
		ParallelJointSetMaxTorque(jointId, 0.0)
	}
}

// A joint term that is switched off must let go of a loaded body, not keep warm starting the impulse that held it
func testJointReleasesLoad(t *testing.T) {
	for releaseCase := 0; releaseCase < releaseCaseCount; releaseCase++ {
		f := createJointFixture()
		jointId := createReleaseJoint(&f, releaseCase)

		angular := releaseCase == releaseMotorSpringTorque || releaseCase == releaseMotorAngularHertz ||
			releaseCase == releaseMotorVelocityTorque || releaseCase == releaseParallelTorque

		// Unit cube, so 1 kg and 1/6 kg m^2
		force := Vec3{X: 0.0, Y: -10.0, Z: 0.0}
		torque := Vec3Zero
		if angular {
			force = Vec3Zero
			torque = Vec3{X: 1.0, Y: 0.0, Z: 0.0}
		}

		for i := 0; i < 120; i++ {
			if i == 60 {
				v := BodyGetLinearVelocity(f.bodyId)
				w := BodyGetAngularVelocity(f.bodyId)
				testEnsure(t, Length(v) < 0.1 && Length(w) < 0.1, "body held before release")
				releaseJoint(jointId, releaseCase)
			}

			BodyApplyForceToCenter(f.bodyId, force, true)
			BodyApplyTorque(f.bodyId, torque, true)
			WorldStep(f.worldId, 1.0/60.0, 4)
		}

		// Free motion after one second is 10 m/s and 6 rad/s
		if angular {
			w := BodyGetAngularVelocity(f.bodyId)
			testEnsure(t, w.X > 5.0, "w.X > 5.0 after angular release")
		} else {
			v := BodyGetLinearVelocity(f.bodyId)
			testEnsure(t, v.Y < -9.0, "v.Y < -9.0 after linear release")
		}

		DestroyWorld(f.worldId)
	}
}

// Issue #208. Joints to one kinematic body share graph colors, so a multithreaded warm start or solve must never
// store to the kinematic body. Only ThreadSanitizer sees the race itself; this checks the kinematic body is untouched.
func testKinematicJointFan(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = 8
	worldId := CreateWorld(&worldDef)

	anchorVelocity := Vec3{X: 1.0, Y: 0.0, Z: 0.0}
	anchorDef := DefaultBodyDef()
	anchorDef.Type = KinematicBody
	anchorDef.LinearVelocity = anchorVelocity
	anchorId := CreateBody(worldId, &anchorDef)

	shapeDef := DefaultShapeDef()
	sphere := Sphere{Center: Vec3{X: 0.0, Y: 0.0, Z: 0.0}, Radius: 0.25}

	const jointTypeCount = 4
	const bodyCount = 128

	for i := 0; i < bodyCount; i++ {
		// Spaced so the spheres never touch, only joints
		p := Vec3{X: float32(i % 16), Y: 2.0 + float32(i/16), Z: 0.0}

		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{X: p.X, Y: p.Y, Z: p.Z}
		bodyId := CreateBody(worldId, &bodyDef)
		CreateSphereShape(bodyId, &shapeDef, &sphere)

		switch i % jointTypeCount {
		case 0:
			def := DefaultMotorJointDef()
			def.Base.BodyIdA = anchorId
			def.Base.BodyIdB = bodyId
			def.Base.LocalFrameA.P = p
			def.LinearHertz = 4.0
			def.LinearDampingRatio = 0.7
			def.MaxSpringForce = 1000.0
			def.MaxVelocityForce = 100.0
			CreateMotorJoint(worldId, &def)

		case 1:
			def := DefaultSphericalJointDef()
			def.Base.BodyIdA = anchorId
			def.Base.BodyIdB = bodyId
			def.Base.LocalFrameA.P = p
			CreateSphericalJoint(worldId, &def)

		case 2:
			def := DefaultWeldJointDef()
			def.Base.BodyIdA = anchorId
			def.Base.BodyIdB = bodyId
			def.Base.LocalFrameA.P = p
			CreateWeldJoint(worldId, &def)

		default:
			def := DefaultDistanceJointDef()
			def.Base.BodyIdA = anchorId
			def.Base.BodyIdB = bodyId
			def.Base.LocalFrameA.P = p
			def.Length = 0.5
			def.EnableSpring = true
			def.Hertz = 2.0
			def.DampingRatio = 0.5
			CreateDistanceJoint(worldId, &def)
		}
	}

	for i := 0; i < 20; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	v := BodyGetLinearVelocity(anchorId)
	w := BodyGetAngularVelocity(anchorId)
	testEnsure(t, v.X == anchorVelocity.X && v.Y == anchorVelocity.Y && v.Z == anchorVelocity.Z, "anchor linear velocity untouched")
	testEnsure(t, w.X == 0.0 && w.Y == 0.0 && w.Z == 0.0, "anchor angular velocity zero")

	DestroyWorld(worldId)
}

func TestJoint(t *testing.T) {
	t.Run("TestMotionLockJoint", testMotionLockJoint)
	t.Run("TestMotionLockJointLinear", testMotionLockJointLinear)
	t.Run("TestMotionLockJointCoupled", testMotionLockJointCoupled)
	t.Run("TestMotionLockJointRotation", testMotionLockJointRotation)
	t.Run("TestMotionLockJointPlatform", testMotionLockJointPlatform)
	t.Run("TestMotionLockJointRedundant", testMotionLockJointRedundant)
	t.Run("TestMotionLockJointFar", testMotionLockJointFar)
	t.Run("TestParallelJoint", testParallelJoint)
	t.Run("TestDistanceJoint", testDistanceJoint)
	t.Run("TestFilterJoint", testFilterJoint)
	t.Run("TestMotorJoint", testMotorJoint)
	t.Run("TestMoverJoint", testMoverJoint)
	t.Run("TestPogoJoint", testPogoJoint)
	t.Run("TestPrismaticJoint", testPrismaticJoint)
	t.Run("TestRevoluteJoint", testRevoluteJoint)
	t.Run("TestSphericalJoint", testSphericalJoint)
	t.Run("TestSphericalMotorFrame", testSphericalMotorFrame)
	t.Run("TestWeldJoint", testWeldJoint)
	t.Run("TestWheelJoint", testWheelJoint)
	t.Run("TestRevoluteSpringShortWay", testRevoluteSpringShortWay)
	t.Run("TestWheelSteeringShortWay", testWheelSteeringShortWay)
	t.Run("TestConstraintForceAndTorque", testConstraintForceAndTorque)
	t.Run("TestCreateJointClearsContacts", testCreateJointClearsContacts)
	t.Run("TestNonDynamicJointDisable", testNonDynamicJointDisable)
	t.Run("TestJointReleasesLoad", testJointReleasesLoad)
	t.Run("TestKinematicJointFan", testKinematicJointFan)
}
