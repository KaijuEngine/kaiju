// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "testing"

const (
	restTimeStep              float32 = 1.0 / 60.0
	restSubStepCount          int     = 4
	restRestitutionIterations int     = 4
	restImpactSpeed           float32 = 5.0
)

func restMakeWorld(gravityY float32) WorldId {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3{0.0, gravityY, 0.0}
	worldDef.EnableSleep = false
	return CreateWorld(&worldDef)
}

func restMakeWorldIterations(gravityY float32, restitutionIterations int) WorldId {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3{0.0, gravityY, 0.0}
	worldDef.EnableSleep = false
	worldDef.RestitutionIterations = restitutionIterations
	return CreateWorld(&worldDef)
}

func restMakeGround(worldId WorldId, restitution float32) {
	bodyDef := DefaultBodyDef()
	bodyDef.Position = Pos{0.0, -1.0, 0.0}
	groundId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	shapeDef.BaseMaterial.Friction = 0.0
	shapeDef.BaseMaterial.Restitution = restitution
	box := MakeBoxHull(40.0, 1.0, 40.0)
	CreateHullShape(groundId, &shapeDef, &box.Base)
}

func restMakeBall(worldId WorldId, x, y, velocityY, restitution float32) BodyId {
	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{x, y, 0.0}
	bodyDef.LinearVelocity = Vec3{0.0, velocityY, 0.0}
	bodyId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	shapeDef.BaseMaterial.Friction = 0.0
	shapeDef.BaseMaterial.Restitution = restitution
	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
	CreateSphereShape(bodyId, &shapeDef, &sphere)
	return bodyId
}

func measureHeadOn(restitution, densityB float32) (ratio float32, momentumError float32) {
	worldId := restMakeWorld(0.0)

	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0
	shapeDef.BaseMaterial.Friction = 0.0
	shapeDef.BaseMaterial.Restitution = restitution

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{-1.0, 0.0, 0.0}
	bodyDef.LinearVelocity = Vec3{0.5 * restImpactSpeed, 0.0, 0.0}
	idA := CreateBody(worldId, &bodyDef)
	CreateSphereShape(idA, &shapeDef, &sphere)

	bodyDef.Position = Pos{1.0, 0.0, 0.0}
	bodyDef.LinearVelocity = Vec3{-0.5 * restImpactSpeed, 0.0, 0.0}
	idB := CreateBody(worldId, &bodyDef)
	shapeDef.Density = densityB
	CreateSphereShape(idB, &shapeDef, &sphere)

	massA := BodyGetMass(idA)
	massB := BodyGetMass(idB)
	momentum0 := massA*BodyGetLinearVelocity(idA).X + massB*BodyGetLinearVelocity(idB).X

	for i := 0; i < 120; i++ {
		WorldStep(worldId, restTimeStep, restSubStepCount)
	}

	vA := BodyGetLinearVelocity(idA).X
	vB := BodyGetLinearVelocity(idB).X
	momentum1 := massA*vA + massB*vB

	DestroyWorld(worldId)

	momentumError = (momentum1 - momentum0) / (massA + massB)
	ratio = (vB - vA) / restImpactSpeed
	return ratio, momentumError
}

func measureGroundBounce(restitution, gap float32) float32 {
	worldId := restMakeWorld(0.0)
	restMakeGround(worldId, 0.0)

	ballId := restMakeBall(worldId, 0.0, 0.5+gap, -restImpactSpeed, restitution)

	for i := 0; i < 60; i++ {
		WorldStep(worldId, restTimeStep, restSubStepCount)
	}

	speed := BodyGetLinearVelocity(ballId).Y
	DestroyWorld(worldId)
	return speed / restImpactSpeed
}

func measureSupportedBounce(restitution float32, supportCount int, propagate bool) float32 {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3Zero
	worldDef.EnableSleep = false
	worldDef.EnableRestitutionPropagation = propagate
	worldDef.RestitutionIterations = restRestitutionIterations
	worldId := CreateWorld(&worldDef)
	restMakeGround(worldId, 0.0)

	for i := 0; i < supportCount; i++ {
		restMakeBall(worldId, 0.0, 0.5+1.0*float32(i), 0.0, 0.0)
	}

	y := 0.5 + 1.0*float32(supportCount) + 0.5*restImpactSpeed*restTimeStep
	ballId := restMakeBall(worldId, 0.0, y, -restImpactSpeed, restitution)

	for i := 0; i < 60; i++ {
		WorldStep(worldId, restTimeStep, restSubStepCount)
	}

	speed := BodyGetLinearVelocity(ballId).Y
	DestroyWorld(worldId)
	return speed / restImpactSpeed
}

func measureFlatBounce(restitution float32, subStepCount int) (ratio float32, spin float32) {
	worldId := restMakeWorldIterations(0.0, restRestitutionIterations)
	restMakeGround(worldId, 0.0)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{0.0, 0.25 + 0.5*restImpactSpeed*restTimeStep, 0.0}
	bodyDef.LinearVelocity = Vec3{0.0, -restImpactSpeed, 0.0}
	boxId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0
	shapeDef.BaseMaterial.Friction = 0.0
	shapeDef.BaseMaterial.Restitution = restitution
	box := MakeBoxHull(1.0, 0.25, 1.0)
	CreateHullShape(boxId, &shapeDef, &box.Base)

	for i := 0; i < 60; i++ {
		WorldStep(worldId, restTimeStep, subStepCount)
	}

	speed := BodyGetLinearVelocity(boxId).Y
	spin = Length(BodyGetAngularVelocity(boxId))
	DestroyWorld(worldId)
	return speed / restImpactSpeed, spin
}

func measureDrop(dropHeight float32, apexes []float32) int {
	worldId := restMakeWorld(-10.0)
	restMakeGround(worldId, 0.0)

	ballId := restMakeBall(worldId, 0.0, dropHeight, 0.0, 1.0)

	apexCount := 0
	var previousSpeed float32

	for i := 0; i < 4000 && apexCount < len(apexes); i++ {
		WorldStep(worldId, restTimeStep, restSubStepCount)

		speed := BodyGetLinearVelocity(ballId).Y
		if previousSpeed > 0.0 && speed <= 0.0 {
			apexes[apexCount] = BodyGetPosition(ballId).Y
			apexCount++
		}
		previousSpeed = speed
	}

	DestroyWorld(worldId)
	return apexCount
}

func headOnTest(t *testing.T) {
	restitutions := []float32{0.0, 0.25, 0.5, 0.75, 1.0}
	densities := []float32{1.0, 10.0, 100.0}
	const tolerance float32 = 0.02

	failed := false

	for _, density := range densities {
		var worstError float32
		var worstMomentum float32

		for _, e := range restitutions {
			measured, momentumError := measureHeadOn(e, density)

			errVal := AbsFloat(measured - e)
			if errVal > worstError {
				worstError = errVal
			}

			if AbsFloat(momentumError) > AbsFloat(worstMomentum) {
				worstMomentum = momentumError
			}

			if errVal > tolerance {
				t.Logf("    head on density %.0f e %.2f -> %.4f", density, e, measured)
				failed = true
			}
		}

		t.Logf("    head on density %6.1f worst error %.4f momentum drift %.2e", density, worstError, worstMomentum)

		if AbsFloat(worstMomentum) > 1.0e-4 {
			failed = true
		}
	}

	testEnsure(t, !failed, "HeadOnTest failed")
}

func phaseTest(t *testing.T) {
	restitutions := []float32{0.25, 0.5, 0.9}
	const sampleCount = 16
	const tolerance float32 = 0.05

	failed := false

	for _, e := range restitutions {
		minimum := fltMax
		maximum := -fltMax
		var sum float32

		for i := 0; i < sampleCount; i++ {
			gap := (float32(i) / float32(sampleCount)) * restImpactSpeed * restTimeStep
			measured := measureGroundBounce(e, gap)
			minimum = MinFloat(minimum, measured)
			maximum = MaxFloat(maximum, measured)
			sum += measured
		}

		mean := sum / float32(sampleCount)
		spread := maximum - minimum
		t.Logf("    phase e %.2f -> mean %.4f spread %.4f [%.4f, %.4f]", e, mean, spread, minimum, maximum)

		if spread > tolerance || AbsFloat(mean-e) > tolerance {
			failed = true
		}
	}

	testEnsure(t, !failed, "PhaseTest failed")
}

func supportedTest(t *testing.T) {
	restitutions := []float32{0.5, 0.9}

	failed := false

	for propagate := 0; propagate <= 1; propagate++ {
		var floor float32 = 0.5
		if propagate != 0 {
			floor = 0.75
		}

		for _, e := range restitutions {
			for n := 0; n <= 3; n++ {
				measured := measureSupportedBounce(e, n, propagate == 1)
				t.Logf("    supported e %.2f supports %d propagation %d -> %.4f", e, n, propagate, measured)

				if measured > e+0.01 || measured < floor*e {
					failed = true
				}
			}
		}
	}

	testEnsure(t, !failed, "SupportedTest failed")
}

func flatLandingTest(t *testing.T) {
	restitutions := []float32{0.5, 0.9}
	subStepCounts := []int{4, 8}
	const speedTolerance float32 = 0.01
	const spinTolerance float32 = 0.03

	failed := false

	for _, e := range restitutions {
		for _, subSteps := range subStepCounts {
			measured, spin := measureFlatBounce(e, subSteps)
			t.Logf("    flat e %.2f substeps %d -> %.4f spin %.4f", e, subSteps, measured, spin)

			if subSteps != restSubStepCount {
				continue
			}

			if AbsFloat(measured-e) > speedTolerance || spin > spinTolerance {
				failed = true
			}
		}
	}

	testEnsure(t, !failed, "FlatLandingTest failed")
}

func spinTest(t *testing.T) {
	spins := []float32{0.0, 0.5, 1.0, 2.0}

	failed := false

	for _, s := range spins {
		worldId := restMakeWorldIterations(0.0, restRestitutionIterations)
		restMakeGround(worldId, 0.0)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, 0.25 + 0.5*restImpactSpeed*restTimeStep, 0.0}
		bodyDef.LinearVelocity = Vec3{0.0, -restImpactSpeed, 0.0}
		bodyDef.AngularVelocity = Vec3{0.0, 0.0, s}
		boxId := CreateBody(worldId, &bodyDef)

		shapeDef := DefaultShapeDef()
		shapeDef.Density = 1.0
		shapeDef.BaseMaterial.Friction = 0.0
		shapeDef.BaseMaterial.Restitution = 1.0
		box := MakeBoxHull(1.0, 0.25, 1.0)
		CreateHullShape(boxId, &shapeDef, &box.Base)

		for i := 0; i < 60; i++ {
			WorldStep(worldId, restTimeStep, restSubStepCount)
		}

		speed := BodyGetLinearVelocity(boxId).Y
		spin := BodyGetAngularVelocity(boxId).Z
		DestroyWorld(worldId)

		t.Logf("    spin in %+.2f -> vy %+.4f (want %+.4f)  wz %+.4f (want %+.4f)", s, speed, restImpactSpeed, spin, -s)

		if AbsFloat(speed-restImpactSpeed) > 0.05 || AbsFloat(spin+s) > 0.05 {
			failed = true
		}
	}

	testEnsure(t, !failed, "SpinTest failed")
}

func dropTest(t *testing.T) {
	heights := []float32{40.0, 20.0, 10.0}

	failed := false

	for _, h := range heights {
		var apexes [6]float32
		apexCount := measureDrop(h, apexes[:])

		if apexCount < len(apexes) {
			failed = true
			continue
		}

		highest := apexes[0]
		for i := 1; i < apexCount; i++ {
			highest = MaxFloat(highest, apexes[i])
		}

		if highest > 1.001*apexes[0] || apexes[0] > 1.001*h || apexes[apexCount-1] < 0.8*apexes[0] {
			failed = true
		}
	}

	testEnsure(t, !failed, "DropTest failed")
}

func singleBoxTest(t *testing.T) {
	worldId := restMakeWorldIterations(-10.0, restRestitutionIterations)
	restMakeGround(worldId, 0.0)

	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0
	shapeDef.BaseMaterial.Friction = 0.0
	shapeDef.BaseMaterial.Restitution = 1.0
	box := MakeCubeHull(0.5)

	const dropHeight float32 = 10.0

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{0.0, dropHeight, 0.0}
	bodyDef.SafetyFactor = 0.01
	boxId := CreateBody(worldId, &bodyDef)
	CreateHullShape(boxId, &shapeDef, &box.Base)

	var firstSpin float32
	var apexes [4]float32
	var spins [4]float32
	apexCount := 0
	var previousSpeed float32

	for i := 0; i < 1200 && apexCount < len(apexes); i++ {
		WorldStep(worldId, restTimeStep, restSubStepCount)

		speed := BodyGetLinearVelocity(boxId).Y

		if apexCount == 0 && previousSpeed <= 0.0 && speed > 0.0 {
			firstSpin = Length(BodyGetAngularVelocity(boxId))
		}

		if previousSpeed > 0.0 && speed <= 0.0 {
			apexes[apexCount] = BodyGetPosition(boxId).Y
			spins[apexCount] = Length(BodyGetAngularVelocity(boxId))
			apexCount++
		}
		previousSpeed = speed
	}

	DestroyWorld(worldId)

	testEnsure(t, apexCount == len(apexes), "apexCount == 4")

	failed := false
	if firstSpin > 0.01 {
		failed = true
	}

	for i := 0; i < apexCount; i++ {
		if apexes[i] < 0.95*dropHeight || apexes[i] > 1.001*dropHeight {
			failed = true
		}
	}

	testEnsure(t, !failed, "SingleBoxTest failed")
}

func thresholdTest(t *testing.T) {
	worldDef := DefaultWorldDef()
	threshold := worldDef.RestitutionThreshold

	scales := []float32{0.5, 0.9, 1.5, 4.0}

	failed := false

	for _, scale := range scales {
		speed := scale * threshold

		worldId := restMakeWorld(0.0)
		restMakeGround(worldId, 0.0)
		ballId := restMakeBall(worldId, 0.0, 0.5+0.5*speed*restTimeStep, -speed, 1.0)

		for i := 0; i < 60; i++ {
			WorldStep(worldId, restTimeStep, restSubStepCount)
		}

		ratio := BodyGetLinearVelocity(ballId).Y / speed
		DestroyWorld(worldId)

		t.Logf("    threshold %.2fx -> %.4f", scale, ratio)

		if scale < 1.0 && ratio > 0.05 {
			failed = true
		}
		if scale > 1.0 && ratio < 0.9 {
			failed = true
		}
	}

	testEnsure(t, !failed, "ThresholdTest failed")
}

func restingTest(t *testing.T) {
	worldId := restMakeWorld(-10.0)
	restMakeGround(worldId, 0.9)

	const boxCount = 10
	var boxIds [boxCount]BodyId

	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0
	shapeDef.BaseMaterial.Friction = 0.6
	shapeDef.BaseMaterial.Restitution = 0.9
	box := MakeCubeHull(0.5)

	for i := 0; i < boxCount; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, 0.5 + 1.0*float32(i), 0.0}
		boxIds[i] = CreateBody(worldId, &bodyDef)
		CreateHullShape(boxIds[i], &shapeDef, &box.Base)
	}

	for i := 0; i < 240; i++ {
		WorldStep(worldId, restTimeStep, restSubStepCount)
	}

	settled := BodyGetPosition(boxIds[boxCount-1]).Y
	var drift float32
	var peakSpeed float32

	for i := 0; i < 300; i++ {
		WorldStep(worldId, restTimeStep, restSubStepCount)

		y := BodyGetPosition(boxIds[boxCount-1]).Y
		drift = MaxFloat(drift, AbsFloat(y-settled))

		for j := 0; j < boxCount; j++ {
			peakSpeed = MaxFloat(peakSpeed, Length(BodyGetLinearVelocity(boxIds[j])))
		}
	}

	DestroyWorld(worldId)

	t.Logf("    resting drift %.5f peak speed %.5f", drift, peakSpeed)

	testEnsure(t, drift < 0.01, "drift < 0.01")
	testEnsure(t, peakSpeed < 0.05, "peakSpeed < 0.05")
}

func runWorkerScene(workerCount int) uint64 {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3{0.0, -10.0, 0.0}
	worldDef.EnableSleep = false
	worldDef.WorkerCount = uint32(workerCount)
	worldId := CreateWorld(&worldDef)

	restMakeGround(worldId, 0.6)

	for i := 0; i < 20; i++ {
		restMakeBall(worldId, -10.0+1.05*float32(i), 3.0+0.13*float32(i), 0.0, 0.6)
	}

	for i := 0; i < 200; i++ {
		WorldStep(worldId, restTimeStep, restSubStepCount)
	}

	hash := b3HashWorldState(b3GetWorldFromId(worldId))
	DestroyWorld(worldId)
	return hash
}

func measureFirstTouchNormalVelocity(enableHitEvents bool) float32 {
	worldId := restMakeWorld(0.0)
	restMakeGround(worldId, 0.0)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{0.0, 0.6, 0.0}
	ballId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	shapeDef.BaseMaterial.Friction = 0.0
	shapeDef.BaseMaterial.Restitution = 0.0
	shapeDef.EnableHitEvents = enableHitEvents
	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
	CreateSphereShape(ballId, &shapeDef, &sphere)

	normalVelocity := fltMax

	for i := 0; i < 20; i++ {
		BodySetLinearVelocity(ballId, Vec3{0.0, -restImpactSpeed, 0.0})
		WorldStep(worldId, restTimeStep, restSubStepCount)

		var contactData [1]ContactData
		if BodyGetContactData(ballId, contactData[:]) == 1 && len(contactData[0].Manifolds) > 0 &&
			contactData[0].Manifolds[0].PointCount > 0 {
			normalVelocity = contactData[0].Manifolds[0].Points[0].NormalVelocity
			break
		}
	}

	DestroyWorld(worldId)
	return normalVelocity
}

func normalVelocityTest(t *testing.T) {
	quiet := measureFirstTouchNormalVelocity(false)
	published := measureFirstTouchNormalVelocity(true)

	t.Logf("    normal velocity hit events off %.4f on %.4f (closing at %.4f)", quiet, published, -restImpactSpeed)

	testEnsure(t, quiet == 0.0, "quiet == 0.0")
	testEnsure(t, published <= -0.8*restImpactSpeed, "published <= -0.8 * IMPACT_SPEED")
}

func measureEnergy(bodyId BodyId, worldId WorldId) float32 {
	massData := BodyGetMassData(bodyId)
	v := BodyGetLinearVelocity(bodyId)
	gravity := MulSV(BodyGetGravityScale(bodyId), WorldGetGravity(worldId))
	h := restTimeStep / float32(restSubStepCount)

	wLocal := InvRotateVector(BodyGetRotation(bodyId), BodyGetAngularVelocity(bodyId))

	kinetic := 0.5*massData.Mass*Dot(v, v) + 0.5*Dot(wLocal, MulMV(massData.Inertia, wLocal))
	potential := -massData.Mass * Dot(gravity, ToVec3(BodyGetWorldCenter(bodyId)))
	phase := 0.5 * h * massData.Mass * Dot(v, gravity)

	return kinetic + potential + phase
}

type overshootResult struct {
	firstApex        float32
	firstEnergyRatio float32
	peakEnergyRatio  float32
	speedRatio       float32
	bounceCount      int
}

func measureOvershoot(t *testing.T, continuous bool) overshootResult {
	worldId := restMakeWorldIterations(-10.0, restRestitutionIterations)

	floorDef := DefaultBodyDef()
	floorDef.Position = Pos{0.0, -0.25, 0.0}
	floorId := CreateBody(worldId, &floorDef)

	floorShape := DefaultShapeDef()
	floor := MakeBoxHull(0.375, 0.25, 0.375)
	CreateHullShape(floorId, &floorShape, &floor.Base)

	const dropHeight float32 = 10.0

	boxDef := DefaultBodyDef()
	boxDef.Type = DynamicBody
	boxDef.Position = Pos{0.0, dropHeight, 0.0}
	if continuous {
		boxDef.SafetyFactor = 0.1
	}
	boxId := CreateBody(worldId, &boxDef)

	boxShape := DefaultShapeDef()
	boxShape.BaseMaterial.Restitution = 1.0
	box := MakeCubeHull(0.5)
	CreateHullShape(boxId, &boxShape, &box.Base)

	var result overshootResult

	startEnergy := measureEnergy(boxId, worldId)
	var impactSpeed float32
	var reboundSpeed float32
	var bounceHeight float32
	var previousSpeed float32

	for i := 0; i < 600 && result.bounceCount < 2; i++ {
		before := BodyGetLinearVelocity(boxId).Y
		heightBefore := BodyGetPosition(boxId).Y
		WorldStep(worldId, restTimeStep, restSubStepCount)
		speed := BodyGetLinearVelocity(boxId).Y

		if reboundSpeed == 0.0 && before < 0.0 && speed > 0.0 {
			impactSpeed = -before
			reboundSpeed = speed
			bounceHeight = heightBefore
		}

		if reboundSpeed == 0.0 {
			continue
		}

		ratio := measureEnergy(boxId, worldId) / startEnergy
		if ratio > result.peakEnergyRatio {
			result.peakEnergyRatio = ratio
		}

		if previousSpeed > 0.0 && speed <= 0.0 {
			if result.bounceCount == 0 {
				result.firstApex = BodyGetPosition(boxId).Y
				result.firstEnergyRatio = ratio
			}
			result.bounceCount++
		}

		previousSpeed = speed
	}

	DestroyWorld(worldId)

	result.speedRatio = reboundSpeed / impactSpeed

	t.Logf("    overshoot continuous %v apex %.4f of %.4f at y %.4f, speed ratio %.4f, energy %.4f then %.4f",
		continuous, result.firstApex, dropHeight, bounceHeight, result.speedRatio, result.firstEnergyRatio, result.peakEnergyRatio)

	return result
}

func overshootTest(t *testing.T) {
	const dropHeight float32 = 10.0

	discrete := measureOvershoot(t, false)
	continuous := measureOvershoot(t, true)

	const speedTolerance float32 = 1.0e-5

	failed := false

	if discrete.speedRatio > 1.0+speedTolerance || continuous.speedRatio > 1.0+speedTolerance {
		failed = true
	}

	if continuous.firstApex > dropHeight || continuous.peakEnergyRatio > 1.001 {
		failed = true
	}

	if discrete.firstApex > dropHeight+0.15 || discrete.firstEnergyRatio > 1.02 {
		failed = true
	}

	if discrete.bounceCount < 2 || continuous.bounceCount < 1 {
		failed = true
	}

	testEnsure(t, !failed, "OvershootTest failed")
}

type impulseResult struct {
	worstError      float32
	approachSpeed   float32
	firstSeparation float32
	bounceImpulse   float32
	contactSteps    int
	toiSteps        int
	toiImpulseSteps int
}

func measureDropImpulse(restitution, dropHeight float32) impulseResult {
	worldId := restMakeWorld(-10.0)
	restMakeGround(worldId, 0.0)

	ballId := restMakeBall(worldId, 0.0, 0.5+dropHeight, 0.0, restitution)
	world := b3GetWorldFromId(worldId)

	mass := BodyGetMass(ballId)
	gravityY := WorldGetGravity(worldId).Y

	var result impulseResult
	touched := false
	bouncing := false

	for i := 0; i < 240; i++ {
		speedBefore := BodyGetLinearVelocity(ballId).Y
		WorldStep(worldId, restTimeStep, restSubStepCount)
		speedAfter := BodyGetLinearVelocity(ballId).Y

		var measured float32
		var separation float32
		var contactData [4]ContactData
		contactCount := BodyGetContactData(ballId, contactData[:])
		for c := 0; c < contactCount; c++ {
			for m := 0; m < len(contactData[c].Manifolds); m++ {
				manifold := &contactData[c].Manifolds[m]
				for p := 0; p < manifold.PointCount; p++ {
					measured += manifold.Points[p].TotalNormalImpulse
					separation = manifold.Points[p].Separation
				}
			}
		}

		ball := b3GetBodyFullId(world, ballId)
		ballSim := b3GetBodySim(world, ball)
		if (ballSim.flags & b3HadTimeOfImpact) != 0 {
			result.toiSteps++
			if measured != 0.0 {
				result.toiImpulseSteps++
			}
			continue
		}

		expected := mass*(speedAfter-speedBefore) - mass*gravityY*restTimeStep
		result.worstError = MaxFloat(result.worstError, AbsFloat(measured-expected))

		if contactCount > 0 {
			if !touched {
				touched = true
				bouncing = true
				result.approachSpeed = -speedBefore
				result.firstSeparation = separation
			}

			if bouncing {
				result.bounceImpulse += measured
				result.contactSteps++
			}
		} else {
			bouncing = false
		}
	}

	DestroyWorld(worldId)
	return result
}

func impulseTest(t *testing.T) {
	restitutions := []float32{0.0, 0.25, 0.5, 0.75, 1.0}
	heights := []float32{1.0, 5.0, 20.0, 45.0}

	var mass float32
	var fastSpeed float32
	{
		worldId := restMakeWorld(-10.0)
		ballId := restMakeBall(worldId, 0.0, 0.5, 0.0, 0.0)
		mass = BodyGetMass(ballId)
		fastSpeed = BodyGetSafetyFactor(ballId) * BodyGetMinExtent(ballId) / restTimeStep
		DestroyWorld(worldId)
	}

	weightImpulse := mass * 10.0 * restTimeStep

	failed := false

	for _, h := range heights {
		impactSpeed := b3Sqrtf(20.0 * h)
		expectToi := impactSpeed > fastSpeed

		tolerance := 1e-5 * mass * (10.0 + impactSpeed)

		for _, e := range restitutions {
			result := measureDropImpulse(e, h)

			reversal := (1.0 + e) * mass * result.approachSpeed
			lower := reversal - weightImpulse
			upper := reversal + weightImpulse*float32(result.contactSteps)

			t.Logf("    impulse drop %4.1f e %.2f toi %d at %+.4f -> worst step error %.1e, bounce %.1f in [%.1f, %.1f] over %d steps",
				h, e, result.toiSteps, result.firstSeparation, result.worstError, result.bounceImpulse, lower, upper, result.contactSteps)

			if result.worstError > tolerance {
				failed = true
			}

			if result.contactSteps == 0 || result.toiImpulseSteps > 0 {
				failed = true
			}

			slack := float32(result.contactSteps) * tolerance
			if result.bounceImpulse < lower-slack || result.bounceImpulse > upper+slack {
				failed = true
			}

			if (result.toiSteps > 0) != expectToi {
				t.Logf("    continuous collision expect=%v at %.1f m/s (threshold %.1f m/s)", expectToi, impactSpeed, fastSpeed)
				failed = true
			}
		}
	}

	testEnsure(t, !failed, "ImpulseTest failed")
}

type energyScene struct {
	name         string
	safetyFactor float32
	friction     float32
	angle        float32
	spin         float32
	height       float32
	velocityY    float32
	halfWidth    float32
	halfHeight   float32
	bullet       bool
	stack        bool
	stepCount    int
}

func measurePeakEnergy(t *testing.T, scene *energyScene) float32 {
	worldId := restMakeWorld(-10.0)

	groundDef := DefaultBodyDef()
	groundDef.Position = Pos{0.0, -1.0, 0.0}
	groundId := CreateBody(worldId, &groundDef)
	groundShape := DefaultShapeDef()
	groundShape.BaseMaterial.Friction = scene.friction
	ground := MakeBoxHull(40.0, 1.0, 40.0)
	CreateHullShape(groundId, &groundShape, &ground.Base)

	shapeDef := DefaultShapeDef()
	shapeDef.Density = 1.0
	shapeDef.BaseMaterial.Friction = scene.friction
	shapeDef.BaseMaterial.Restitution = 1.0
	box := MakeBoxHull(scene.halfWidth, scene.halfHeight, scene.halfWidth)

	var bodyIds [4]BodyId
	bodyCount := 0

	if scene.stack {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, scene.halfHeight, 0.0}
		bodyDef.SafetyFactor = scene.safetyFactor
		bodyIds[bodyCount] = CreateBody(worldId, &bodyDef)
		CreateHullShape(bodyIds[bodyCount], &shapeDef, &box.Base)
		bodyCount++
	}

	{
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, scene.height, 0.0}
		bodyDef.Rotation = MakeQuatFromAxisAngle(Vec3AxisZ, scene.angle)
		bodyDef.AngularVelocity = Vec3{0.0, 0.0, scene.spin}
		bodyDef.LinearVelocity = Vec3{0.0, scene.velocityY, 0.0}
		bodyDef.SafetyFactor = scene.safetyFactor
		bodyDef.IsBullet = scene.bullet
		bodyIds[bodyCount] = CreateBody(worldId, &bodyDef)
		CreateHullShape(bodyIds[bodyCount], &shapeDef, &box.Base)
		bodyCount++
	}

	var start float32
	for k := 0; k < bodyCount; k++ {
		start += measureEnergy(bodyIds[k], worldId)
	}

	peak := start
	peakStep := -1

	for i := 0; i < scene.stepCount; i++ {
		WorldStep(worldId, restTimeStep, restSubStepCount)

		var energy float32
		for k := 0; k < bodyCount; k++ {
			energy += measureEnergy(bodyIds[k], worldId)
		}

		if energy > peak {
			peak = energy
			peakStep = i
		}
	}

	DestroyWorld(worldId)

	ratio := peak / start
	t.Logf("    energy %-24s peak %.5f at step %d", scene.name, ratio, peakStep)
	return ratio
}

func energyTest(t *testing.T) {
	scenes := []energyScene{
		{"spinning edge", 0.01, 0.6, -1.43, 7.9, 0.7, -1.9, 0.5, 0.5, false, false, 300},
		{"spinning edge fast", 0.01, 0.6, -0.8, 12.0, 3.0, -8.0, 0.5, 0.5, false, false, 300},
		{"tumble", 0.01, 0.6, -0.3, 3.0, 8.0, 0.0, 0.5, 0.5, false, false, 600},
		{"tumble discrete", 0.5, 0.6, -0.3, 3.0, 8.0, 0.0, 0.5, 0.5, false, false, 600},
		{"flat with spin", 0.01, 0.6, 0.0, 2.0, 2.0, -5.0, 0.5, 0.5, false, false, 300},
		{"flat frictionless", 0.01, 0.0, 0.0, 0.0, 10.0, 0.0, 0.5, 0.5, false, false, 1200},
		{"edge", 0.01, 0.6, -0.2, 0.0, 5.0, 0.0, 0.5, 0.5, false, false, 600},
		{"two box", 0.02, 0.6, 0.0, 0.0, 4.0, 0.0, 0.5, 0.5, true, true, 1500},
		{"two box discrete", 0.5, 0.6, 0.0, 0.0, 4.0, 0.0, 0.5, 0.5, false, true, 1500},
		{"tall flat frictionless", 0.01, 0.0, 0.0, 0.0, 10.0, 0.0, 0.5, 1.0, false, false, 1200},
		{"tall flat friction", 0.01, 0.6, 0.0, 0.0, 10.0, 0.0, 0.5, 1.0, false, false, 1200},
		{"narrow flat frictionless", 0.01, 0.0, 0.0, 0.0, 10.0, 0.0, 0.25, 1.0, false, false, 1200},
		{"narrow flat friction", 0.01, 0.6, 0.0, 0.0, 10.0, 0.0, 0.25, 1.0, false, false, 1200},
	}

	const tolerance float32 = 5.0e-3
	const discreteTolerance float32 = 2.0e-2

	failed := false

	for i := range scenes {
		ratio := measurePeakEnergy(t, &scenes[i])
		limit := discreteTolerance
		if scenes[i].safetyFactor < 0.1 {
			limit = tolerance
		}
		if ratio > 1.0+limit {
			failed = true
		}
	}

	testEnsure(t, !failed, "EnergyTest failed")
}

func workerParityTest(t *testing.T) {
	hash1 := runWorkerScene(1)
	hash2 := runWorkerScene(2)
	hash4 := runWorkerScene(4)

	t.Logf("    worker hashes 0x%016x 0x%016x 0x%016x", hash1, hash2, hash4)

	testEnsure(t, hash1 == hash2, "hash1 == hash2")
	testEnsure(t, hash1 == hash4, "hash1 == hash4")
}

func TestRestitution(t *testing.T) {
	t.Run("HeadOnTest", headOnTest)
	t.Run("PhaseTest", phaseTest)
	t.Run("SupportedTest", supportedTest)
	t.Run("FlatLandingTest", flatLandingTest)
	t.Run("SpinTest", spinTest)
	t.Run("DropTest", dropTest)
	t.Run("SingleBoxTest", singleBoxTest)
	t.Run("ThresholdTest", thresholdTest)
	t.Run("RestingTest", restingTest)
	t.Run("NormalVelocityTest", normalVelocityTest)
	t.Run("OvershootTest", overshootTest)
	t.Run("EnergyTest", energyTest)
	t.Run("ImpulseTest", impulseTest)
	t.Run("WorkerParityTest", workerParityTest)
}
