// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "testing"

func ensureSmall(t *testing.T, name string, val, tol float32) {
	t.Helper()
	if val < -tol || tol < val {
		t.Fatalf("condition false: abs(%s) < %g (got %g)", name, tol, val)
	}
}

func TestSegmentDistance(t *testing.T) {
	p1 := Vec3{X: -1.0, Y: -1.0}
	q1 := Vec3{X: -1.0, Y: 1.0}
	p2 := Vec3{X: 2.0, Y: 0.0}
	q2 := Vec3{X: 1.0, Y: 0.0}

	result := SegmentDistance(p1, q1, p2, q2)

	ensureSmall(t, "result.Fraction1 - 0.5", result.Fraction1-0.5, fltEps)
	ensureSmall(t, "result.Fraction2 - 1.0", result.Fraction2-1.0, fltEps)
	ensureSmall(t, "result.Point1.X + 1.0", result.Point1.X+1.0, fltEps)
	ensureSmall(t, "result.Point1.Y", result.Point1.Y, fltEps)
	ensureSmall(t, "result.Point1.Z", result.Point1.Z, fltEps)
	ensureSmall(t, "result.Point2.X - 1.0", result.Point2.X-1.0, fltEps)
	ensureSmall(t, "result.Point2.Y", result.Point2.Y, fltEps)
	ensureSmall(t, "result.Point2.Z", result.Point2.Z, fltEps)
}

func TestShapeDistance(t *testing.T) {
	vas := []Vec3{{X: -1.0, Y: -1.0}, {X: 1.0, Y: -1.0}, {X: 1.0, Y: 1.0}, {X: -1.0, Y: 1.0}}
	vbs := []Vec3{
		{X: 2.0, Y: -1.0},
		{X: 2.0, Y: 1.0},
	}

	var input DistanceInput
	input.ProxyA = ShapeProxy{Points: vas, Radius: 0.0}
	input.ProxyB = ShapeProxy{Points: vbs, Radius: 0.0}
	input.Transform = TransformIdentity
	input.UseRadii = false

	var cache SimplexCache
	output := ShapeDistance(&input, &cache, nil)

	ensureSmall(t, "output.Distance - 1.0", output.Distance-1.0, fltEps)
}

func TestShapeCast(t *testing.T) {
	vas := []Vec3{{X: -1.0, Y: -1.0, Z: 0.0}, {X: 1.0, Y: -1.0, Z: 0.0}, {X: 1.0, Y: 1.0, Z: 0.0}, {X: -1.0, Y: 1.0}}
	vbs := []Vec3{
		{X: 2.0, Y: -1.0, Z: 0.0},
		{X: 2.0, Y: 1.0, Z: 0.0},
	}

	var input ShapeCastPairInput
	input.ProxyA = ShapeProxy{Points: vas, Radius: 0.0}
	input.ProxyB = ShapeProxy{Points: vbs, Radius: 0.0}
	input.Transform = TransformIdentity
	input.TranslationB = Vec3{X: -2.0, Y: 0.0}
	input.MaxFraction = 1.0
	input.CanEncroach = false

	output := ShapeCast(&input)

	if !output.Hit {
		t.Fatalf("expected output.Hit == true")
	}
	ensureSmall(t, "output.Fraction - 0.5", output.Fraction-0.5, 0.005)
}

// unit box with a segment resting 2mm from its +x face: inside the cast
// target distance, not overlapped
func encroachCastInput(translationB Vec3) ShapeCastPairInput {
	vas := []Vec3{{-1.0, -1.0, 0.0}, {1.0, -1.0, 0.0}, {1.0, 1.0, 0.0}, {-1.0, 1.0, 0.0}}
	vbs := []Vec3{
		{1.002, -1.0, 0.0},
		{1.002, 1.0, 0.0},
	}

	var input ShapeCastPairInput
	input.ProxyA = ShapeProxy{Points: vas, Radius: 0.0}
	input.ProxyB = ShapeProxy{Points: vbs, Radius: 0.0}
	input.Transform = TransformIdentity
	input.TranslationB = translationB
	input.MaxFraction = 1.0
	input.CanEncroach = true
	return input
}

func TestShapeCastEncroachRecede(t *testing.T) {
	input := encroachCastInput(Vec3{1.0, 0.0, 0.0})
	output := ShapeCast(&input)
	if output.Hit {
		t.Fatalf("expected output.Hit == false")
	}
}

func TestShapeCastEncroachSlide(t *testing.T) {
	input := encroachCastInput(Vec3{0.0, 2.0, 0.0})
	output := ShapeCast(&input)
	if output.Hit {
		t.Fatalf("expected output.Hit == false")
	}
}

func TestShapeCastEncroachClosing(t *testing.T) {
	input := encroachCastInput(Vec3{-1.0, 0.0, 0.0})
	output := ShapeCast(&input)
	if !output.Hit {
		t.Fatalf("expected output.Hit == true")
	}
	ensureSmall(t, "output.Fraction", output.Fraction, fltEps)
	ensureSmall(t, "output.Normal.X - 1.0", output.Normal.X-1.0, 0.001)
}

func TestShapeCastEncroachGraded(t *testing.T) {
	// 5mm gap: closing consumes the gap down to the retained rest separation
	vbs := []Vec3{
		{1.005, -1.0, 0.0},
		{1.005, 1.0, 0.0},
	}

	input := encroachCastInput(Vec3{-1.0, 0.0, 0.0})
	input.ProxyB = ShapeProxy{Points: vbs, Radius: 0.0}
	output := ShapeCast(&input)
	if !output.Hit {
		t.Fatalf("expected output.Hit == true")
	}
	ensureSmall(t, "output.Fraction - 0.0025", output.Fraction-0.0025, 0.0005)
	ensureSmall(t, "output.Normal.X - 1.0", output.Normal.X-1.0, 0.001)
}

func TestShapeCastEncroachMaxFraction(t *testing.T) {
	// 5mm gap closes at fraction 0.0025
	vbs := []Vec3{
		{1.005, -1.0, 0.0},
		{1.005, 1.0, 0.0},
	}

	input := encroachCastInput(Vec3{-1.0, 0.0, 0.0})
	input.ProxyB = ShapeProxy{Points: vbs, Radius: 0.0}
	input.MaxFraction = 0.002
	output := ShapeCast(&input)
	if output.Hit {
		t.Fatalf("expected output.Hit == false")
	}

	input.MaxFraction = 0.003
	output = ShapeCast(&input)
	if !output.Hit {
		t.Fatalf("expected output.Hit == true")
	}
	ensureSmall(t, "output.Fraction - 0.0025", output.Fraction-0.0025, 0.0005)
}

func TestShapeCastEncroachGraze(t *testing.T) {
	// mostly tangential slide with a slight closing component: free
	vbs := []Vec3{
		{1.005, -1.0, 0.0},
		{1.005, 1.0, 0.0},
	}

	input := encroachCastInput(Vec3{-0.001, 2.0, 0.0})
	input.ProxyB = ShapeProxy{Points: vbs, Radius: 0.0}
	output := ShapeCast(&input)
	if output.Hit {
		t.Fatalf("expected output.Hit == false")
	}
}

func TestShapeCastStartTouchingDefault(t *testing.T) {
	input := encroachCastInput(Vec3{1.0, 0.0, 0.0})
	input.CanEncroach = false
	output := ShapeCast(&input)
	if !output.Hit {
		t.Fatalf("expected output.Hit == true")
	}
}

func TestShapeCastEncroachOverlap(t *testing.T) {
	vcs := []Vec3{
		{0.5, -1.0, 0.0},
		{0.5, 1.0, 0.0},
	}

	input := encroachCastInput(Vec3{1.0, 0.0, 0.0})
	input.ProxyB = ShapeProxy{Points: vcs, Radius: 0.0}
	output := ShapeCast(&input)
	if !output.Hit {
		t.Fatalf("expected output.Hit == true")
	}
}

func TestTimeOfImpact(t *testing.T) {
	vas := []Vec3{{X: -1.0, Y: -1.0}, {X: 1.0, Y: -1.0}, {X: 1.0, Y: 1.0}, {X: -1.0, Y: 1.0}}
	vbs := []Vec3{
		{X: 2.0, Y: -1.0},
		{X: 2.0, Y: 1.0},
	}

	var input TOIInput
	input.ProxyA = ShapeProxy{Points: vas, Radius: 0.0}
	input.ProxyB = ShapeProxy{Points: vbs, Radius: 0.0}
	input.SweepA = Sweep{LocalCenter: Vec3Zero, C1: Vec3Zero, C2: Vec3Zero, Q1: QuatIdentity, Q2: QuatIdentity}
	input.SweepB = Sweep{LocalCenter: Vec3Zero, C1: Vec3Zero, C2: Vec3{-2.0, 0.0, 0.0}, Q1: QuatIdentity, Q2: QuatIdentity}
	input.MaxFraction = 1.0

	output := TimeOfImpact(&input)

	if output.State != TOIStateHit {
		t.Fatalf("expected output.State == TOIStateHit, got %v", output.State)
	}
	ensureSmall(t, "output.Fraction - 0.5", output.Fraction-0.5, 0.005)
}

func TestSphereAndCapsulePrimitives(t *testing.T) {
	// Sphere mass, AABB, ray cast, hollow ray cast, overlap, shape cast, mover collision
	s := Sphere{Center: Vec3{1.0, 2.0, 3.0}, Radius: 0.5}
	md := ComputeSphereMass(&s, 2.0)
	expectedMass := (float32(4.0) / float32(3.0)) * PI * 0.5 * 0.5 * 0.5 * 2.0
	ensureSmall(t, "sphere mass", md.Mass-expectedMass, 1e-5)

	aabb := ComputeSphereAABB(&s, TransformIdentity)
	ensureSmall(t, "sphere aabb lower x", aabb.LowerBound.X-0.5, 1e-6)
	ensureSmall(t, "sphere aabb upper z", aabb.UpperBound.Z-3.5, 1e-6)

	ray := RayCastInput{Origin: Vec3{1.0, 2.0, 0.0}, Translation: Vec3{0.0, 0.0, 10.0}, MaxFraction: 1.0}
	hit := RayCastSphere(&s, &ray)
	if !hit.Hit {
		t.Fatalf("expected sphere ray hit")
	}
	ensureSmall(t, "sphere ray fraction", hit.Fraction-0.25, 1e-5)
	ensureSmall(t, "sphere ray normal z", hit.Normal.Z+1.0, 1e-5)

	// Hollow sphere interior hit
	rayInside := RayCastInput{Origin: Vec3{1.0, 2.0, 3.0}, Translation: Vec3{1.0, 0.0, 0.0}, MaxFraction: 2.0}
	hollowHit := RayCastHollowSphere(&s, &rayInside)
	if !hollowHit.Hit {
		t.Fatalf("expected hollow sphere interior hit")
	}
	ensureSmall(t, "hollow sphere fraction", hollowHit.Fraction-0.5, 1e-5)

	// Capsule mass, AABB, ray cast, overlap, shape cast, mover collision
	cap := Capsule{Center1: Vec3{0.0, -1.0, 0.0}, Center2: Vec3{0.0, 1.0, 0.0}, Radius: 0.5}
	cmd := ComputeCapsuleMass(&cap, 1.0)
	if cmd.Mass <= 0.0 {
		t.Fatalf("expected positive capsule mass")
	}

	caabb := ComputeCapsuleAABB(&cap, TransformIdentity)
	ensureSmall(t, "capsule aabb lower y", caabb.LowerBound.Y+1.5, 1e-6)
	ensureSmall(t, "capsule aabb upper y", caabb.UpperBound.Y-1.5, 1e-6)

	cray := RayCastInput{Origin: Vec3{-2.0, 0.0, 0.0}, Translation: Vec3{4.0, 0.0, 0.0}, MaxFraction: 1.0}
	chit := RayCastCapsule(&cap, &cray)
	if !chit.Hit {
		t.Fatalf("expected capsule ray hit")
	}
	ensureSmall(t, "capsule ray fraction", chit.Fraction-0.375, 1e-5)
	ensureSmall(t, "capsule ray normal x", chit.Normal.X+1.0, 1e-5)

	// OverlapSphere / OverlapCapsule
	p := []Vec3{{0.0, 0.0, 0.0}}
	proxy := ShapeProxy{Points: p, Radius: 0.1}
	if !OverlapCapsule(&cap, TransformIdentity, &proxy) {
		t.Fatalf("expected OverlapCapsule == true")
	}
	if OverlapSphere(&s, TransformIdentity, &proxy) {
		t.Fatalf("expected OverlapSphere == false")
	}

	// Mover collisions
	var pr PlaneResult
	mover := Capsule{Center1: Vec3{1.0, 2.0, 3.4}, Center2: Vec3{1.0, 2.5, 3.4}, Radius: 0.25}
	if b3CollideMoverAndSphere(&pr, &s, &mover) != 1 {
		t.Fatalf("expected mover sphere collision")
	}
	mover2 := Capsule{Center1: Vec3{0.6, 0.0, 0.0}, Center2: Vec3{0.6, 1.0, 0.0}, Radius: 0.25}
	if b3CollideMoverAndCapsule(&pr, &cap, &mover2) != 1 {
		t.Fatalf("expected mover capsule collision")
	}
}
