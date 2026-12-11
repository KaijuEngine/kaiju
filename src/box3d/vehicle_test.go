// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"encoding/binary"
	"fmt"
	"math"
	"testing"
)

// Port of test/test_vehicle.c.

const vehicleGoldenHash = uint32(0x57199EB0)

func createVehicleWorld(workerCount int) WorldId {
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = uint32(workerCount)
	return CreateWorld(&worldDef)
}

func createVehicleGround(worldId WorldId, slope float32) BodyId {
	bodyDef := DefaultBodyDef()
	bodyDef.Rotation = MakeQuatFromAxisAngle(Vec3AxisZ, -float32(math.Atan(float64(slope))))
	groundId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	box := MakeOffsetBoxHull(200.0, 1.0, 200.0, Vec3{0.0, -1.0, 0.0})
	CreateHullShape(groundId, &shapeDef, &box.Base)
	return groundId
}

func createTestWagon(worldId WorldId, slope float32) testWagon {
	def := getDefaultWagonDef()
	def.position = Pos{0.0, 0.1, 0.0}
	def.rotation = MakeQuatFromAxisAngle(Vec3AxisZ, -float32(math.Atan(float64(slope))))
	return createWagon(worldId, &def)
}

func stepTestWagon(worldId WorldId, wagon *testWagon, input wagonInput) {
	const timeStep float32 = 1.0 / 60.0
	updateWagon(wagon, input, timeStep)
	WorldStep(worldId, timeStep, 4)
	updateWagonResults(wagon, timeStep)
}

func wagonAllGrounded(wagon *testWagon) bool {
	for i := 0; i < int(wagonWheelCount); i++ {
		if !wagon.wheels[i].grounded || wagon.wheels[i].normalForce <= 0.0 {
			return false
		}
	}
	return true
}

func tireJointApiTest(t *testing.T) {
	worldId := createVehicleWorld(1)
	groundId := createVehicleGround(worldId, 0.0)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{0.0, 1.0, 0.0}
	bodyId := CreateBody(worldId, &bodyDef)
	shapeDef := DefaultShapeDef()
	box := MakeBoxHull(0.5, 0.5, 0.5)
	CreateHullShape(bodyId, &shapeDef, &box.Base)

	def := DefaultTireJointDef()
	def.Base.BodyIdA = groundId
	def.Base.BodyIdB = bodyId
	def.Base.LocalFrameB.Q = MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)
	def.Base.CollideConnected = true
	jointId := CreateTireJoint(worldId, &def)

	testEnsure(t, JointIsValid(jointId), "JointIsValid(jointId)")
	testEnsure(t, JointGetType(jointId) == TireJoint, "JointGetType(jointId) == TireJoint")

	tilted := Normalize(Vec3{0.1, 1.0, 0.0})
	TireJointSetContact(jointId, Vec3{0.2, 0.0, 0.0}, tilted)
	p1EnsureSmall(t, Length(Sub(TireJointGetNormal(jointId), tilted)), 1.0e-6, "TireJointGetNormal matches tilted")
	testEnsure(t, JointGetLocalFrameA(jointId).P.X == 0.2, "LocalFrameA.P.X == 0.2")

	TireJointSetBrakeForce(jointId, 50.0)
	testEnsure(t, TireJointGetBrakeForce(jointId) == 50.0, "TireJointGetBrakeForce == 50.0")

	for i := 0; i < 60; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	testEnsure(t, IsValidVec3(JointGetConstraintForce(jointId)), "IsValidVec3(JointGetConstraintForce)")

	DestroyJoint(jointId, false)
	testEnsure(t, !JointIsValid(jointId), "!JointIsValid(jointId)")

	DestroyWorld(worldId)
}

func settleFlatTest(t *testing.T) {
	worldId := createVehicleWorld(1)
	createVehicleGround(worldId, 0.0)
	wagon := createTestWagon(worldId, 0.0)

	input := wagonInput{gait: wagonHalt, steer: 0.0, brake: true}
	grounded := false
	sleepStep := -1
	for i := 0; i < 10*60 && sleepStep < 0; i++ {
		stepTestWagon(worldId, &wagon, input)
		if BodyIsAwake(wagon.chassisId) {
			grounded = wagonAllGrounded(&wagon)
		} else {
			sleepStep = i
		}
	}

	t.Logf("  settle flat: grounded %v, sleep step %d", grounded, sleepStep)
	testEnsure(t, grounded, "wagon grounded")
	testEnsure(t, sleepStep >= 0, "wagon slept")

	destroyWagon(&wagon)
	DestroyWorld(worldId)
}

func slopeSleepTest(t *testing.T) {
	worldId := createVehicleWorld(1)
	createVehicleGround(worldId, 0.1)
	wagon := createTestWagon(worldId, 0.1)

	input := wagonInput{gait: wagonHalt, steer: 0.0, brake: true}
	sleepStep := -1
	for i := 0; i < 10*60 && sleepStep < 0; i++ {
		stepTestWagon(worldId, &wagon, input)
		if !BodyIsAwake(wagon.chassisId) {
			sleepStep = i
		}
	}

	t.Logf("  slope sleep: sleep step %d", sleepStep)
	testEnsure(t, sleepStep >= 0, "wagon slept on slope")

	destroyWagon(&wagon)
	DestroyWorld(worldId)
}

func vehicleHashBytes(hash uint32, bytes []byte) uint32 {
	for i := 0; i < len(bytes); i++ {
		hash = (hash ^ uint32(bytes[i])) * 16777619
	}
	return hash
}

func vehicleHashTransform(hash uint32, xf WorldTransform) uint32 {
	var b [28]byte
	le := binary.LittleEndian
	le.PutUint32(b[0:4], math.Float32bits(xf.P.X))
	le.PutUint32(b[4:8], math.Float32bits(xf.P.Y))
	le.PutUint32(b[8:12], math.Float32bits(xf.P.Z))
	le.PutUint32(b[12:16], math.Float32bits(xf.Q.V.X))
	le.PutUint32(b[16:20], math.Float32bits(xf.Q.V.Y))
	le.PutUint32(b[20:24], math.Float32bits(xf.Q.V.Z))
	le.PutUint32(b[24:28], math.Float32bits(xf.Q.S))
	return vehicleHashBytes(hash, b[:])
}

func vehicleHashVec3(hash uint32, v Vec3) uint32 {
	var b [12]byte
	le := binary.LittleEndian
	le.PutUint32(b[0:4], math.Float32bits(v.X))
	le.PutUint32(b[4:8], math.Float32bits(v.Y))
	le.PutUint32(b[8:12], math.Float32bits(v.Z))
	return vehicleHashBytes(hash, b[:])
}

func runVehicleDeterminismScene(workerCount int) uint32 {
	worldId := createVehicleWorld(workerCount)
	createVehicleGround(worldId, 0.0)

	{
		bodyDef := DefaultBodyDef()
		bodyDef.Position = Pos{60.0, 0.05, -5.0}
		curbId := CreateBody(worldId, &bodyDef)
		shapeDef := DefaultShapeDef()
		box := MakeBoxHull(50.0, 0.05, 5.0)
		CreateHullShape(curbId, &shapeDef, &box.Base)
	}

	for i := 0; i < 3; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{4.0 + float32(1.5*float32(i)), 0.08, 0.725}
		boxId := CreateBody(worldId, &bodyDef)
		shapeDef := DefaultShapeDef()
		shapeDef.Density = 150.0
		box := MakeBoxHull(0.3, 0.08, 0.3)
		CreateHullShape(boxId, &shapeDef, &box.Base)
	}

	wagon := createTestWagon(worldId, 0.0)

	input := wagonInput{gait: wagonTrot, steer: 0.0, brake: false}
	hash := uint32(2166136261)
	for i := 0; i < 8*60; i++ {
		if i < 240 {
			input.steer = 0.05
		} else {
			input.steer = -0.05
		}
		stepTestWagon(worldId, &wagon, input)

		transform := BodyGetTransform(wagon.chassisId)
		v := BodyGetLinearVelocity(wagon.chassisId)
		w := BodyGetAngularVelocity(wagon.chassisId)
		hash = vehicleHashTransform(hash, transform)
		hash = vehicleHashVec3(hash, v)
		hash = vehicleHashVec3(hash, w)
	}

	destroyWagon(&wagon)
	DestroyWorld(worldId)
	return hash
}

func vehicleMultithreadedDeterminismTest(t *testing.T) {
	reference := runVehicleDeterminismScene(1)
	t.Logf("  determinism: workers 1 hash 0x%08X", reference)
	testEnsure(t, reference == vehicleGoldenHash, fmt.Sprintf("vehicle hash 0x%08X == 0x%08X", reference, vehicleGoldenHash))

	for workerCount := 2; workerCount <= 4; workerCount++ {
		hash := runVehicleDeterminismScene(workerCount)
		t.Logf("  determinism: workers %d hash 0x%08X", workerCount, hash)
		testEnsure(t, hash == reference, fmt.Sprintf("workers %d hash 0x%08X == 0x%08X", workerCount, hash, reference))
	}

	testEnsure(t, runVehicleDeterminismScene(1) == reference, "repeat run matches reference")
}

func TestVehicle(t *testing.T) {
	t.Run("TireJointApi", tireJointApiTest)
	t.Run("SettleFlat", settleFlatTest)
	t.Run("SlopeSleep", slopeSleepTest)
	t.Run("MultithreadedDeterminism", vehicleMultithreadedDeterminismTest)
}
