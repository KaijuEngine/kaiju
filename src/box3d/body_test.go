// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"fmt"
	"testing"
)

func sphereBodyMass(centers []Vec3, radius, density float32) MassData {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	shapeDef.Density = density

	for i := 0; i < len(centers); i++ {
		sphere := Sphere{Center: centers[i], Radius: radius}
		CreateSphereShape(bodyId, &shapeDef, &sphere)
	}

	BodyApplyMassFromShapes(bodyId)
	massData := BodyGetMassData(bodyId)

	DestroyWorld(worldId)
	return massData
}

func farSingleSphereMass(t *testing.T) {
	radius := float32(0.5)
	density := float32(1.0)
	center := Vec3{100.0, -50.0, 75.0}
	md := sphereBodyMass([]Vec3{center}, radius, density)

	mass := density * (4.0 / 3.0) * PI * radius * radius * radius
	central := 0.4 * mass * radius * radius

	testEnsureSmall(t, md.Mass-mass, 1e-4, "md.Mass - mass")

	testEnsureSmall(t, md.Center.X-center.X, 1e-3, "md.Center.X - center.X")
	testEnsureSmall(t, md.Center.Y-center.Y, 1e-3, "md.Center.Y - center.Y")
	testEnsureSmall(t, md.Center.Z-center.Z, 1e-3, "md.Center.Z - center.Z")

	testEnsureSmall(t, md.Inertia.CX.X-central, 1e-3, "md.Inertia.CX.X - central")
	testEnsureSmall(t, md.Inertia.CY.Y-central, 1e-3, "md.Inertia.CY.Y - central")
	testEnsureSmall(t, md.Inertia.CZ.Z-central, 1e-3, "md.Inertia.CZ.Z - central")

	testEnsureSmall(t, md.Inertia.CY.X, 1e-3, "md.Inertia.CY.X")
	testEnsureSmall(t, md.Inertia.CZ.X, 1e-3, "md.Inertia.CZ.X")
	testEnsureSmall(t, md.Inertia.CZ.Y, 1e-3, "md.Inertia.CZ.Y")
}

func farCubeSphereMass(t *testing.T) {
	radius := float32(0.5)
	density := float32(1.0)
	h := float32(1.0)
	p := Vec3{100.0, 100.0, 100.0}

	var centers [8]Vec3
	k := 0
	for sx := -1; sx <= 1; sx += 2 {
		for sy := -1; sy <= 1; sy += 2 {
			for sz := -1; sz <= 1; sz += 2 {
				centers[k] = Vec3{
					X: p.X + float32(sx)*h,
					Y: p.Y + float32(sy)*h,
					Z: p.Z + float32(sz)*h,
				}
				k++
			}
		}
	}

	md := sphereBodyMass(centers[:], radius, density)

	mass := density * (4.0 / 3.0) * PI * radius * radius * radius
	totalMass := 8.0 * mass

	diag := 8.0*0.4*mass*radius*radius + 16.0*mass*h*h

	testEnsureSmall(t, md.Mass-totalMass, 1e-3, "md.Mass - totalMass")

	testEnsureSmall(t, md.Center.X-p.X, 1e-2, "md.Center.X - p.X")
	testEnsureSmall(t, md.Center.Y-p.Y, 1e-2, "md.Center.Y - p.Y")
	testEnsureSmall(t, md.Center.Z-p.Z, 1e-2, "md.Center.Z - p.Z")

	testEnsureSmall(t, md.Inertia.CX.X-diag, 1e-2, "md.Inertia.CX.X - diag")
	testEnsureSmall(t, md.Inertia.CY.Y-diag, 1e-2, "md.Inertia.CY.Y - diag")
	testEnsureSmall(t, md.Inertia.CZ.Z-diag, 1e-2, "md.Inertia.CZ.Z - diag")

	testEnsureSmall(t, md.Inertia.CY.X, 1e-2, "md.Inertia.CY.X")
	testEnsureSmall(t, md.Inertia.CZ.X, 1e-2, "md.Inertia.CZ.X")
	testEnsureSmall(t, md.Inertia.CZ.Y, 1e-2, "md.Inertia.CZ.Y")
}

func deferredMassExtents(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody

	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0
	shapeDef.UpdateBodyMass = false

	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}

	applyId := CreateBody(worldId, &bodyDef)
	CreateSphereShape(applyId, &shapeDef, &sphere)

	world := b3GetWorld(int(applyId.World0))
	applyBody := b3GetBodyFullId(world, applyId)
	applySim := b3GetBodySim(world, applyBody)

	testEnsure(t, (applyBody.flags&b3DirtyMass) != 0, "(applyBody.flags & b3DirtyMass) != 0")
	testEnsure(t, applySim.minExtent == Huge(), "applySim.minExtent == Huge()")

	BodyApplyMassFromShapes(applyId)
	testEnsure(t, (applyBody.flags&b3DirtyMass) == 0, "(applyBody.flags & b3DirtyMass) == 0")
	testEnsure(t, applySim.minExtent < Huge(), "applySim.minExtent < Huge()")

	massId := CreateBody(worldId, &bodyDef)
	CreateSphereShape(massId, &shapeDef, &sphere)

	massBody := b3GetBodyFullId(world, massId)
	massSim := b3GetBodySim(world, massBody)
	testEnsure(t, (massBody.flags&b3DirtyMass) != 0, "(massBody.flags & b3DirtyMass) != 0")

	inertia := Matrix3{
		CX: Vec3{0.2, 0.0, 0.0},
		CY: Vec3{0.0, 0.2, 0.0},
		CZ: Vec3{0.0, 0.0, 0.2},
	}
	massData := MassData{Mass: 2.0, Center: Vec3{0.0, 0.0, 0.0}, Inertia: inertia}
	BodySetMassData(massId, massData)

	testEnsure(t, (massBody.flags&b3DirtyMass) == 0, "(massBody.flags & b3DirtyMass) == 0")
	testEnsure(t, massSim.minExtent < Huge(), "massSim.minExtent < Huge()")

	DestroyWorld(worldId)
}

var kDiagInertia = Matrix3{
	CX: Vec3{2.0, 0.0, 0.0},
	CY: Vec3{0.0, 4.0, 0.0},
	CZ: Vec3{0.0, 0.0, 8.0},
}

func hasGyroscopicTorque(bodyId BodyId) bool {
	world := b3GetWorld(int(bodyId.World0))
	body := b3GetBodyFullId(world, bodyId)
	return (body.flags & b3EnableGyroscopicTorque) != 0
}

func setMassDataRoundTrip(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{5.0, -3.0, 2.0}
	bodyId := CreateBody(worldId, &bodyDef)

	center := Vec3{0.1, 0.2, 0.3}
	massData := MassData{Mass: 3.0, Center: center, Inertia: kDiagInertia}
	BodySetMassData(bodyId, massData)

	testEnsureSmall(t, BodyGetMass(bodyId)-3.0, 1e-6, "BodyGetMass - 3.0")
	testEnsureSmall(t, BodyGetInverseMass(bodyId)-1.0/3.0, 1e-6, "BodyGetInverseMass - 1/3")

	md := BodyGetMassData(bodyId)
	testEnsureSmall(t, md.Mass-3.0, 1e-6, "md.Mass - 3.0")
	testEnsureSmall(t, md.Center.X-center.X, 1e-6, "md.Center.X - center.X")
	testEnsureSmall(t, md.Center.Y-center.Y, 1e-6, "md.Center.Y - center.Y")
	testEnsureSmall(t, md.Center.Z-center.Z, 1e-6, "md.Center.Z - center.Z")
	testEnsureSmall(t, md.Inertia.CX.X-2.0, 1e-6, "md.Inertia.CX.X - 2.0")
	testEnsureSmall(t, md.Inertia.CY.Y-4.0, 1e-6, "md.Inertia.CY.Y - 4.0")
	testEnsureSmall(t, md.Inertia.CZ.Z-8.0, 1e-6, "md.Inertia.CZ.Z - 8.0")

	localCenter := BodyGetLocalCenter(bodyId)
	testEnsureSmall(t, localCenter.X-center.X, 1e-6, "localCenter.X - center.X")
	testEnsureSmall(t, localCenter.Y-center.Y, 1e-6, "localCenter.Y - center.Y")
	testEnsureSmall(t, localCenter.Z-center.Z, 1e-6, "localCenter.Z - center.Z")

	localInertia := BodyGetLocalRotationalInertia(bodyId)
	testEnsureSmall(t, localInertia.CX.X-2.0, 1e-6, "localInertia.CX.X - 2.0")
	testEnsureSmall(t, localInertia.CY.Y-4.0, 1e-6, "localInertia.CY.Y - 4.0")
	testEnsureSmall(t, localInertia.CZ.Z-8.0, 1e-6, "localInertia.CZ.Z - 8.0")

	invWorld := BodyGetWorldInverseRotationalInertia(bodyId)
	testEnsureSmall(t, invWorld.CX.X-0.5, 1e-5, "invWorld.CX.X - 0.5")
	testEnsureSmall(t, invWorld.CY.Y-0.25, 1e-5, "invWorld.CY.Y - 0.25")
	testEnsureSmall(t, invWorld.CZ.Z-0.125, 1e-5, "invWorld.CZ.Z - 0.125")
	testEnsureSmall(t, invWorld.CY.X, 1e-5, "invWorld.CY.X")
	testEnsureSmall(t, invWorld.CZ.X, 1e-5, "invWorld.CZ.X")
	testEnsureSmall(t, invWorld.CX.Y, 1e-5, "invWorld.CX.Y")
	testEnsureSmall(t, invWorld.CZ.Y, 1e-5, "invWorld.CZ.Y")
	testEnsureSmall(t, invWorld.CX.Z, 1e-5, "invWorld.CX.Z")
	testEnsureSmall(t, invWorld.CY.Z, 1e-5, "invWorld.CY.Z")

	worldCenter := BodyGetWorldCenter(bodyId)
	testEnsureSmall(t, worldCenter.X-(5.0+center.X), 1e-5, "worldCenter.X")
	testEnsureSmall(t, worldCenter.Y-(-3.0+center.Y), 1e-5, "worldCenter.Y")
	testEnsureSmall(t, worldCenter.Z-(2.0+center.Z), 1e-5, "worldCenter.Z")

	DestroyWorld(worldId)
}

func setMassDataWorldInertiaRotated(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Rotation = MakeQuatFromAxisAngle(Vec3AxisZ, 0.5*PI)
	bodyId := CreateBody(worldId, &bodyDef)

	massData := MassData{Mass: 1.0, Center: Vec3{0.0, 0.0, 0.0}, Inertia: kDiagInertia}
	BodySetMassData(bodyId, massData)

	localInertia := BodyGetLocalRotationalInertia(bodyId)
	testEnsureSmall(t, localInertia.CX.X-2.0, 1e-6, "localInertia.CX.X - 2.0")
	testEnsureSmall(t, localInertia.CY.Y-4.0, 1e-6, "localInertia.CY.Y - 4.0")
	testEnsureSmall(t, localInertia.CZ.Z-8.0, 1e-6, "localInertia.CZ.Z - 8.0")

	invWorld := BodyGetWorldInverseRotationalInertia(bodyId)
	testEnsureSmall(t, invWorld.CX.X-0.25, 1e-4, "invWorld.CX.X - 0.25")
	testEnsureSmall(t, invWorld.CY.Y-0.5, 1e-4, "invWorld.CY.Y - 0.5")
	testEnsureSmall(t, invWorld.CZ.Z-0.125, 1e-4, "invWorld.CZ.Z - 0.125")
	testEnsureSmall(t, invWorld.CY.X, 1e-4, "invWorld.CY.X")
	testEnsureSmall(t, invWorld.CZ.X, 1e-4, "invWorld.CZ.X")
	testEnsureSmall(t, invWorld.CX.Y, 1e-4, "invWorld.CX.Y")
	testEnsureSmall(t, invWorld.CZ.Y, 1e-4, "invWorld.CZ.Y")
	testEnsureSmall(t, invWorld.CX.Z, 1e-4, "invWorld.CX.Z")
	testEnsureSmall(t, invWorld.CY.Z, 1e-4, "invWorld.CY.Z")

	DestroyWorld(worldId)
}

func setMassDataFixedRotation(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.FixedRotation = true
	bodyId := CreateBody(worldId, &bodyDef)

	massData := MassData{Mass: 5.0, Center: Vec3{0.0, 0.0, 0.0}, Inertia: kDiagInertia}
	BodySetMassData(bodyId, massData)

	testEnsureSmall(t, BodyGetMass(bodyId)-5.0, 1e-6, "BodyGetMass - 5.0")
	testEnsureSmall(t, BodyGetInverseMass(bodyId)-0.2, 1e-6, "BodyGetInverseMass - 0.2")

	localInertia := BodyGetLocalRotationalInertia(bodyId)
	testEnsureSmall(t, localInertia.CX.X-2.0, 1e-6, "localInertia.CX.X - 2.0")
	testEnsureSmall(t, localInertia.CY.Y-4.0, 1e-6, "localInertia.CY.Y - 4.0")
	testEnsureSmall(t, localInertia.CZ.Z-8.0, 1e-6, "localInertia.CZ.Z - 8.0")

	invWorld := BodyGetWorldInverseRotationalInertia(bodyId)
	testEnsureSmall(t, invWorld.CX.X, 1e-6, "invWorld.CX.X")
	testEnsureSmall(t, invWorld.CY.Y, 1e-6, "invWorld.CY.Y")
	testEnsureSmall(t, invWorld.CZ.Z, 1e-6, "invWorld.CZ.Z")

	md := BodyGetMassData(bodyId)
	testEnsureSmall(t, md.Inertia.CX.X-2.0, 1e-6, "md.Inertia.CX.X - 2.0")
	testEnsureSmall(t, md.Inertia.CY.Y-4.0, 1e-6, "md.Inertia.CY.Y - 4.0")
	testEnsureSmall(t, md.Inertia.CZ.Z-8.0, 1e-6, "md.Inertia.CZ.Z - 8.0")

	testEnsure(t, hasGyroscopicTorque(bodyId) == false, "hasGyroscopicTorque(bodyId) == false")

	BodySetFixedRotation(bodyId, false)
	testEnsure(t, BodyIsFixedRotation(bodyId) == false, "BodyIsFixedRotation(bodyId) == false")

	testEnsureSmall(t, BodyGetMass(bodyId)-5.0, 1e-6, "BodyGetMass - 5.0")

	invWorld = BodyGetWorldInverseRotationalInertia(bodyId)
	testEnsureSmall(t, invWorld.CX.X-0.5, 1e-6, "invWorld.CX.X - 0.5")
	testEnsureSmall(t, invWorld.CY.Y-0.25, 1e-6, "invWorld.CY.Y - 0.25")
	testEnsureSmall(t, invWorld.CZ.Z-0.125, 1e-6, "invWorld.CZ.Z - 0.125")

	md = BodyGetMassData(bodyId)
	testEnsureSmall(t, md.Inertia.CX.X-2.0, 1e-6, "md.Inertia.CX.X - 2.0")
	testEnsureSmall(t, md.Inertia.CY.Y-4.0, 1e-6, "md.Inertia.CY.Y - 4.0")
	testEnsureSmall(t, md.Inertia.CZ.Z-8.0, 1e-6, "md.Inertia.CZ.Z - 8.0")

	testEnsure(t, hasGyroscopicTorque(bodyId), "hasGyroscopicTorque(bodyId)")

	BodySetFixedRotation(bodyId, true)
	testEnsure(t, BodyIsFixedRotation(bodyId), "BodyIsFixedRotation(bodyId)")

	invWorld = BodyGetWorldInverseRotationalInertia(bodyId)
	testEnsureSmall(t, invWorld.CX.X, 1e-6, "invWorld.CX.X")
	testEnsureSmall(t, invWorld.CY.Y, 1e-6, "invWorld.CY.Y")
	testEnsureSmall(t, invWorld.CZ.Z, 1e-6, "invWorld.CZ.Z")
	testEnsure(t, hasGyroscopicTorque(bodyId) == false, "hasGyroscopicTorque(bodyId) == false")

	DestroyWorld(worldId)
}

func fixedRotationRejectsSpin(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3Zero
	worldId := CreateWorld(&worldDef)

	shapeDef := DefaultShapeDef()
	box := MakeCubeHull(0.5)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.FixedRotation = true
	bodyDef.AngularVelocity = Vec3{0.0, 5.0, 0.0}
	dynamicId := CreateBody(worldId, &bodyDef)
	CreateHullShape(dynamicId, &shapeDef, &box.Base)

	testEnsure(t, Length(BodyGetAngularVelocity(dynamicId)) == 0.0, "dynamic angular velocity == 0")

	bodyDef.Type = KinematicBody
	bodyDef.AngularVelocity = Vec3Zero
	bodyDef.Position = Pos{4.0, 0.0, 0.0}
	kinematicId := CreateBody(worldId, &bodyDef)
	CreateHullShape(kinematicId, &shapeDef, &box.Base)

	target := WorldTransform{
		P: Pos{4.0, 1.0, 0.0},
		Q: MakeQuatFromAxisAngle(Vec3AxisY, 1.0),
	}
	BodySetTargetTransform(kinematicId, target, 1.0/60.0, true)
	testEnsure(t, Length(BodyGetAngularVelocity(kinematicId)) == 0.0, "kinematic angular velocity == 0")
	testEnsure(t, Length(BodyGetLinearVelocity(kinematicId)) > 0.0, "kinematic linear velocity > 0")

	BodySetType(kinematicId, DynamicBody)
	testEnsure(t, Length(BodyGetAngularVelocity(kinematicId)) == 0.0, "converted dynamic angular velocity == 0")

	for i := 0; i < 10; i++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	testEnsure(t, Length(BodyGetRotation(dynamicId).V) == 0.0, "dynamic rotation.V == 0")
	testEnsure(t, Length(BodyGetRotation(kinematicId).V) == 0.0, "kinematic rotation.V == 0")

	DestroyWorld(worldId)
}

func setMassDataZeroMass(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyId := CreateBody(worldId, &bodyDef)

	massData := MassData{Mass: 0.0, Center: Vec3{0.0, 0.0, 0.0}, Inertia: Mat3Zero}
	BodySetMassData(bodyId, massData)

	testEnsureSmall(t, BodyGetInverseMass(bodyId), 1e-6, "BodyGetInverseMass")

	localInertia := BodyGetLocalRotationalInertia(bodyId)
	testEnsureSmall(t, localInertia.CX.X, 1e-6, "localInertia.CX.X")
	testEnsureSmall(t, localInertia.CY.Y, 1e-6, "localInertia.CY.Y")
	testEnsureSmall(t, localInertia.CZ.Z, 1e-6, "localInertia.CZ.Z")

	invWorld := BodyGetWorldInverseRotationalInertia(bodyId)
	testEnsureSmall(t, invWorld.CX.X, 1e-6, "invWorld.CX.X")
	testEnsureSmall(t, invWorld.CY.Y, 1e-6, "invWorld.CY.Y")
	testEnsureSmall(t, invWorld.CZ.Z, 1e-6, "invWorld.CZ.Z")

	DestroyWorld(worldId)
}

func setMassDataConsistentVelocity(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{7.0, 1.0, -4.0}
	bodyId := CreateBody(worldId, &bodyDef)

	omega := Vec3{1.0, 2.0, 4.0}
	BodySetLinearVelocity(bodyId, Vec3{1.0, -2.0, 3.0})
	BodySetAngularVelocity(bodyId, omega)

	center := Vec3{0.5, 0.25, 0.125}
	massData := MassData{Mass: 3.0, Center: center, Inertia: kDiagInertia}
	BodySetMassData(bodyId, massData)

	v := BodyGetLinearVelocity(bodyId)
	testEnsureSmall(t, v.X-(1.0-0.75), 1e-6, "v.X")
	testEnsureSmall(t, v.Y-(-2.0+1.875), 1e-6, "v.Y")
	testEnsureSmall(t, v.Z-(3.0-0.75), 1e-6, "v.Z")

	w := BodyGetAngularVelocity(bodyId)
	testEnsureSmall(t, w.X-omega.X, 1e-6, "w.X")
	testEnsureSmall(t, w.Y-omega.Y, 1e-6, "w.Y")
	testEnsureSmall(t, w.Z-omega.Z, 1e-6, "w.Z")

	DestroyWorld(worldId)
}

func shapeExtents(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0

	bodyDef := DefaultBodyDef()
	bodyDef.Type = KinematicBody

	capsuleId := CreateBody(worldId, &bodyDef)
	capsule := Capsule{Center1: Vec3{-2.0, 0.0, 0.0}, Center2: Vec3{-1.0, 0.0, 0.0}, Radius: 0.2}
	CreateCapsuleShape(capsuleId, &shapeDef, &capsule)

	maxExtent := BodyGetMaxExtent(capsuleId)
	testEnsureSmall(t, maxExtent.X-2.2, 1e-5, "capsule maxExtent.X")
	testEnsureSmall(t, maxExtent.Y-0.2, 1e-5, "capsule maxExtent.Y")
	testEnsureSmall(t, maxExtent.Z-0.2, 1e-5, "capsule maxExtent.Z")
	testEnsureSmall(t, BodyGetMinExtent(capsuleId)-0.2, 1e-5, "capsule minExtent")

	sphereId := CreateBody(worldId, &bodyDef)
	sphere := Sphere{Center: Vec3{1.0, 2.0, 3.0}, Radius: 0.5}
	CreateSphereShape(sphereId, &shapeDef, &sphere)

	maxExtent = BodyGetMaxExtent(sphereId)
	testEnsureSmall(t, maxExtent.X-1.5, 1e-5, "sphere maxExtent.X")
	testEnsureSmall(t, maxExtent.Y-2.5, 1e-5, "sphere maxExtent.Y")
	testEnsureSmall(t, maxExtent.Z-3.5, 1e-5, "sphere maxExtent.Z")
	testEnsureSmall(t, BodyGetMinExtent(sphereId)-0.5, 1e-5, "sphere minExtent")

	bodyDef.Type = DynamicBody
	cubeId := CreateBody(worldId, &bodyDef)
	cube := MakeCubeHull(0.5)
	CreateHullShape(cubeId, &shapeDef, &cube.Base)
	offsetSphere := Sphere{Center: Vec3{1.0, 0.0, 0.0}, Radius: 0.2}
	CreateSphereShape(cubeId, &shapeDef, &offsetSphere)

	localCenter := BodyGetLocalCenter(cubeId)
	testEnsure(t, 0.0 < localCenter.X && localCenter.X < 0.5, "0 < localCenter.X < 0.5")

	maxExtent = BodyGetMaxExtent(cubeId)
	testEnsureSmall(t, maxExtent.X-(1.2-localCenter.X), 1e-5, "cube maxExtent.X")
	testEnsureSmall(t, maxExtent.Y-0.5, 1e-5, "cube maxExtent.Y")
	testEnsureSmall(t, maxExtent.Z-0.5, 1e-5, "cube maxExtent.Z")
	testEnsureSmall(t, BodyGetMinExtent(cubeId)-0.2, 1e-5, "cube minExtent")

	originExtent := BodyGetMaxExtentOrigin(cubeId)
	testEnsureSmall(t, originExtent.X-1.2, 1e-5, "originExtent.X")
	testEnsureSmall(t, originExtent.Y-0.5, 1e-5, "originExtent.Y")
	testEnsureSmall(t, originExtent.Z-0.5, 1e-5, "originExtent.Z")

	vertices := []Vec3{
		{-3.0, 0.0, -1.0}, {-2.0, 0.0, 1.0}, {-1.0, 0.0, -1.0},
		{1.0, 0.0, -1.0}, {2.0, 0.0, 1.0}, {3.0, 0.0, -1.0},
	}
	indices := []int32{0, 1, 2, 3, 4, 5}
	meshDef := MeshDef{
		Vertices: vertices,
		Indices:  indices,
	}
	mesh := CreateMesh(&meshDef, nil)

	meshId := CreateBody(worldId, &bodyDef)
	CreateSphereShape(meshId, &shapeDef, &offsetSphere)
	CreateMeshShape(meshId, &shapeDef, mesh, Vec3{1.0, 1.0, 1.0})

	localCenter = BodyGetLocalCenter(meshId)
	testEnsureSmall(t, localCenter.X-1.0, 1e-5, "mesh localCenter.X")

	maxExtent = BodyGetMaxExtent(meshId)
	testEnsureSmall(t, maxExtent.X-4.0, 1e-4, "mesh maxExtent.X")
	testEnsureSmall(t, maxExtent.Y-0.2, 1e-4, "mesh maxExtent.Y")
	testEnsureSmall(t, maxExtent.Z-1.0, 1e-4, "mesh maxExtent.Z")
	testEnsureSmall(t, BodyGetMinExtent(meshId)-0.2, 1e-5, "mesh minExtent")

	DestroyWorld(worldId)
	DestroyMesh(mesh)
}

func compoundInertiaConsistency(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Rotation = MakeQuatFromAxisAngle(Normalize(Vec3{0.3, -0.8, 0.5}), 1.3)
	bodyId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	boxA := MakeOffsetBoxHull(0.5, 0.25, 0.5, Vec3{1.0, 1.0, 0.0})
	boxB := MakeOffsetBoxHull(0.3, 0.6, 0.2, Vec3{-0.8, -0.4, 0.3})
	CreateHullShape(bodyId, &shapeDef, &boxA.Base)
	CreateHullShape(bodyId, &shapeDef, &boxB.Base)
	BodyApplyMassFromShapes(bodyId)

	local := BodyGetLocalRotationalInertia(bodyId)
	testEnsure(t, AbsFloat(local.CY.X) > 0.1, "AbsFloat(local.CY.X) > 0.1")

	r := MakeMatrixFromQuat(bodyDef.Rotation)
	world := MulMM(MulMM(r, local), Transpose(r))
	invWorld := BodyGetWorldInverseRotationalInertia(bodyId)
	product := MulMM(invWorld, world)

	testEnsureSmall(t, product.CX.X-1.0, 1.0e-4, "product.CX.X - 1")
	testEnsureSmall(t, product.CY.Y-1.0, 1.0e-4, "product.CY.Y - 1")
	testEnsureSmall(t, product.CZ.Z-1.0, 1.0e-4, "product.CZ.Z - 1")
	testEnsureSmall(t, product.CX.Y, 1.0e-4, "product.CX.Y")
	testEnsureSmall(t, product.CX.Z, 1.0e-4, "product.CX.Z")
	testEnsureSmall(t, product.CY.X, 1.0e-4, "product.CY.X")
	testEnsureSmall(t, product.CY.Z, 1.0e-4, "product.CY.Z")
	testEnsureSmall(t, product.CZ.X, 1.0e-4, "product.CZ.X")
	testEnsureSmall(t, product.CZ.Y, 1.0e-4, "product.CZ.Y")

	q2 := MakeQuatFromAxisAngle(Normalize(Vec3{-1.0, 0.2, 0.4}), -2.1)
	BodySetTransform(bodyId, BodyGetPosition(bodyId), q2)
	r = MakeMatrixFromQuat(q2)
	world = MulMM(MulMM(r, local), Transpose(r))
	invWorld = BodyGetWorldInverseRotationalInertia(bodyId)
	product = MulMM(invWorld, world)
	testEnsureSmall(t, product.CX.X-1.0, 1.0e-4, "q2 product.CX.X - 1")
	testEnsureSmall(t, product.CY.Y-1.0, 1.0e-4, "q2 product.CY.Y - 1")
	testEnsureSmall(t, product.CZ.Z-1.0, 1.0e-4, "q2 product.CZ.Z - 1")
	testEnsureSmall(t, product.CY.X, 1.0e-4, "q2 product.CY.X")
	testEnsureSmall(t, product.CZ.Y, 1.0e-4, "q2 product.CZ.Y")

	DestroyWorld(worldId)
}

func createSpinningHullBody(worldId WorldId, x float32, hull *HullData) BodyId {
	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position.X = x
	bodyDef.Rotation = MakeQuatFromAxisAngle(Normalize(Vec3{0.3, -0.8, 0.5}), 1.3)
	bodyDef.AngularVelocity = Vec3{1.0, -2.0, 3.0}
	bodyId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	CreateHullShape(bodyId, &shapeDef, hull)
	return bodyId
}

func isotropicInertiaTolerance(t *testing.T) {
	w0 := Vec3{1.0, -2.0, 3.0}

	rock := CreateRock(0.5)
	complexHull := CreateComplexHull(0.5)
	cube := MakeCubeHull(0.5)
	cubeTransform := Transform{
		P: Vec3Zero,
		Q: MakeQuatFromAxisAngle(Normalize(Vec3{1.0, 2.0, 3.0}), 0.7),
	}
	rotatedCube := MakeTransformedBoxHull(0.5, 0.5, 0.5, cubeTransform)
	plank := MakeBoxHull(0.5, 1.0, 0.25)

	{
		worldDef := DefaultWorldDef()
		worldDef.Gravity = Vec3Zero
		worldId := CreateWorld(&worldDef)

		rockId := createSpinningHullBody(worldId, 0.0, rock)
		complexId := createSpinningHullBody(worldId, 5.0, complexHull)
		cubeId := createSpinningHullBody(worldId, 10.0, &cube.Base)
		rotatedCubeId := createSpinningHullBody(worldId, 15.0, &rotatedCube.Base)
		plankId := createSpinningHullBody(worldId, 20.0, &plank.Base)

		testEnsure(t, hasGyroscopicTorque(rockId) == false, "rock gyro off")
		testEnsure(t, hasGyroscopicTorque(complexId) == false, "complex gyro off")
		testEnsure(t, hasGyroscopicTorque(cubeId) == false, "cube gyro off")
		testEnsure(t, hasGyroscopicTorque(rotatedCubeId) == false, "rotatedCube gyro off")
		testEnsure(t, hasGyroscopicTorque(plankId), "plank gyro on")

		for i := 0; i < 10; i++ {
			WorldStep(worldId, 1.0/60.0, 4)
		}

		w := BodyGetAngularVelocity(rockId)
		testEnsure(t, w.X == w0.X && w.Y == w0.Y && w.Z == w0.Z, "rock w == w0")
		w = BodyGetAngularVelocity(complexId)
		testEnsure(t, w.X == w0.X && w.Y == w0.Y && w.Z == w0.Z, "complex w == w0")
		w = BodyGetAngularVelocity(rotatedCubeId)
		testEnsure(t, w.X == w0.X && w.Y == w0.Y && w.Z == w0.Z, "rotatedCube w == w0")
		w = BodyGetAngularVelocity(plankId)
		testEnsure(t, Length(Sub(w, w0)) > 0.01, "plank precessed")

		BodySetFixedRotation(plankId, true)
		testEnsure(t, hasGyroscopicTorque(plankId) == false, "plank fixedRotation gyro off")

		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position.X = 25.0
		bodyDef.AngularVelocity = w0
		emptyId := CreateBody(worldId, &bodyDef)
		testEnsure(t, hasGyroscopicTorque(emptyId) == false, "empty gyro off")

		bodyDef.Position.X = 30.0
		deferredId := CreateBody(worldId, &bodyDef)
		shapeDef := DefaultShapeDef()
		shapeDef.UpdateBodyMass = false
		CreateHullShape(deferredId, &shapeDef, &plank.Base)
		testEnsure(t, hasGyroscopicTorque(deferredId) == false, "deferred gyro off")

		BodyApplyMassFromShapes(deferredId)
		testEnsure(t, hasGyroscopicTorque(deferredId), "deferred after ApplyMass gyro on")

		DestroyWorld(worldId)
	}

	{
		worldDef := DefaultWorldDef()
		worldDef.Gravity = Vec3Zero
		worldDef.IsotropicInertiaTolerance = 0.0
		worldId := CreateWorld(&worldDef)

		rockId := createSpinningHullBody(worldId, 0.0, rock)
		cubeId := createSpinningHullBody(worldId, 10.0, &cube.Base)

		testEnsure(t, hasGyroscopicTorque(rockId), "rock gyro on with tol 0")
		testEnsure(t, hasGyroscopicTorque(cubeId) == false, "cube gyro off with tol 0")

		for i := 0; i < 10; i++ {
			WorldStep(worldId, 1.0/60.0, 4)
		}

		w := BodyGetAngularVelocity(rockId)
		testEnsure(t, Length(Sub(w, w0)) > 0.001, "rock precessed with tol 0")

		DestroyWorld(worldId)
	}

	DestroyHull(rock)
	DestroyHull(complexHull)
}

func staleMoveIndexSleep(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	const count = 16

	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
	var bodyIds [count]BodyId
	for i := 0; i < count; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{2.0 * float32(i), 10.0, 0.0}
		bodyIds[i] = CreateBody(worldId, &bodyDef)
		shapeDef := DefaultShapeDef()
		CreateSphereShape(bodyIds[i], &shapeDef, &sphere)
	}

	WorldStep(worldId, 1.0/60.0, 4)

	BodyDisable(bodyIds[0])
	WorldStep(worldId, 1.0/60.0, 4)
	BodyEnable(bodyIds[0])
	BodySetAwake(bodyIds[0], false)
	testEnsure(t, BodyIsAwake(bodyIds[0]) == false, "bodyIds[0] asleep")

	events := WorldGetBodyEvents(worldId)
	testEnsure(t, len(events.MoveEvents) == count-1, fmt.Sprintf("moveCount %d == %d", len(events.MoveEvents), count-1))
	for i := 0; i < len(events.MoveEvents); i++ {
		testEnsure(t, events.MoveEvents[i].FellAsleep == false, "moveEvent fellAsleep == false")
	}

	BodyDisable(bodyIds[15])
	WorldStep(worldId, 1.0/60.0, 4)
	BodyEnable(bodyIds[15])
	BodySetAwake(bodyIds[15], false)
	testEnsure(t, BodyIsAwake(bodyIds[15]) == false, "bodyIds[15] asleep")

	WorldStep(worldId, 1.0/60.0, 4)
	WorldStep(worldId, 0.0, 4)
	BodySetAwake(bodyIds[1], false)
	testEnsure(t, BodyIsAwake(bodyIds[1]) == false, "bodyIds[1] asleep")
	testEnsure(t, len(WorldGetBodyEvents(worldId).MoveEvents) == 0, "moveCount == 0 after zero step")

	DestroyWorld(worldId)
}

func TestBody(t *testing.T) {
	t.Run("StaleMoveIndexSleep", staleMoveIndexSleep)
	t.Run("FarSingleSphereMass", farSingleSphereMass)
	t.Run("FarCubeSphereMass", farCubeSphereMass)
	t.Run("DeferredMassExtents", deferredMassExtents)
	t.Run("SetMassDataRoundTrip", setMassDataRoundTrip)
	t.Run("SetMassDataWorldInertiaRotated", setMassDataWorldInertiaRotated)
	t.Run("SetMassDataFixedRotation", setMassDataFixedRotation)
	t.Run("FixedRotationRejectsSpin", fixedRotationRejectsSpin)
	t.Run("SetMassDataZeroMass", setMassDataZeroMass)
	t.Run("SetMassDataConsistentVelocity", setMassDataConsistentVelocity)
	t.Run("ShapeExtents", shapeExtents)
	t.Run("CompoundInertiaConsistency", compoundInertiaConsistency)
	t.Run("IsotropicInertiaTolerance", isotropicInertiaTolerance)
}
