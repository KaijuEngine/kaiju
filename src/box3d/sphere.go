// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

// Dirk Gregorius contributed portions of this code

package box3d

// ComputeSphereMass computes mass properties of a sphere.
func ComputeSphereMass(shape *Sphere, density float32) MassData {
	center := shape.Center
	radius := shape.Radius

	volume := (float32(4.0) / float32(3.0)) * PI * radius * radius * radius
	mass := volume * density
	ixx := float32(0.4) * mass * radius * radius

	var out MassData
	out.Mass = mass
	out.Center = center

	// Inertia about the center of mass
	out.Inertia = b3MakeDiagonalMatrix(ixx, ixx, ixx)
	return out
}

// ComputeSphereAABB computes the bounding box of a transformed sphere.
func ComputeSphereAABB(shape *Sphere, transform Transform) AABB {
	center := TransformPoint(transform, shape.Center)
	radius := shape.Radius
	extent := Vec3{radius, radius, radius}
	return AABB{LowerBound: Sub(center, extent), UpperBound: Add(center, extent)}
}

func b3ComputeSweptSphereAABB(shape *Sphere, xf1, xf2 Transform) AABB {
	r := Vec3{shape.Radius, shape.Radius, shape.Radius}
	center1 := TransformPoint(xf1, shape.Center)
	center2 := TransformPoint(xf2, shape.Center)
	return AABB{LowerBound: Sub(Min(center1, center2), r), UpperBound: Add(Max(center1, center2), r)}
}

// OverlapSphere tests overlap between a sphere and a shape proxy.
func OverlapSphere(shape *Sphere, shapeTransform Transform, proxy *ShapeProxy) bool {
	points := [1]Vec3{shape.Center}
	var input DistanceInput
	input.ProxyA = ShapeProxy{Points: points[:], Radius: shape.Radius}
	input.ProxyB = *proxy
	input.Transform = InvMulTransforms(shapeTransform, TransformIdentity)
	input.UseRadii = true

	var cache SimplexCache
	output := ShapeDistance(&input, &cache, nil)
	return output.Distance < OverlapSlop()
}

// RayCastSphere performs a ray cast versus a sphere in local space.
// Precision Improvements for Ray / Sphere Intersection - Ray Tracing Gems 2019
// http://www.codercorner.com/blog/?p=321
func RayCastSphere(shape *Sphere, input *RayCastInput) CastOutput {
	b3Assert(IsValidRay(input), "IsValidRay(input)")
	var output CastOutput

	p := shape.Center

	// Shift ray so sphere center is the origin
	s := Sub(input.Origin, p)

	r := shape.Radius
	rr := float32(r * r)

	var length float32
	d := GetLengthAndNormalize(&length, input.Translation)
	if length == 0.0 {
		// zero length ray
		if LengthSquared(s) < rr {
			// initial overlap
			output.Point = input.Origin
			output.Hit = true
		}

		return output
	}

	// Find closest point on ray to origin

	// solve: dot(s + t * d, d) = 0
	t := -Dot(s, d)

	// c is the closest point on the line to the origin
	c := MulAdd(s, t, d)

	cc := Dot(c, c)

	if cc > rr {
		// closest point is outside the sphere
		return output
	}

	// Pythagoras
	h := b3Sqrtf(rr - cc)

	fraction := t - h

	if fraction < 0.0 || input.MaxFraction*length < fraction {
		// intersection is point outside the range of the ray segment
		if LengthSquared(s) < rr {
			// initial overlap
			output.Point = input.Origin
			output.Hit = true
		}

		return output
	}

	hitPoint := MulAdd(s, fraction, d)

	output.Fraction = fraction / length

	if output.Fraction > input.MaxFraction {
		b3Log("sphere input fraction = %g, output fraction = %g", input.MaxFraction, output.Fraction)
		output.Fraction = input.MaxFraction
	}

	output.Normal = Normalize(hitPoint)
	output.Point = MulAdd(p, shape.Radius, output.Normal)
	output.Hit = true

	return output
}

// RayCastHollowSphere performs a ray cast versus a hollow sphere shell in local space.
// Precision Improvements for Ray / Sphere Intersection - Ray Tracing Gems 2019
// http://www.codercorner.com/blog/?p=321
// This will do interior hits.
func RayCastHollowSphere(sphere *Sphere, input *RayCastInput) CastOutput {
	p := sphere.Center

	var output CastOutput

	// Shift ray so sphere center is the origin
	s := Sub(input.Origin, p)
	d := Normalize(input.Translation)

	// Find closest point on ray to origin

	// solve: dot(s + t * d, d) = 0
	t := -Dot(s, d)

	// c is the closest point on the line to the origin
	c := MulAdd(s, t, d)

	cc := Dot(c, c)
	r := sphere.Radius
	rr := float32(r * r)

	if cc > rr {
		// closest point is outside the sphere
		return output
	}

	// Pythagoras
	h := b3Sqrtf(rr - cc)

	fraction := t - h

	if fraction < 0.0 {
		fraction = t + h
	}

	if fraction < 0.0 {
		// behind the ray
		return output
	}

	if fraction > input.MaxFraction {
		return output
	}

	hitPoint := MulAdd(s, fraction, d)

	output.Fraction = fraction
	output.Normal = Normalize(hitPoint)
	output.Point = MulAdd(p, sphere.Radius, output.Normal)
	output.Hit = true

	return output
}

// ShapeCastSphere performs a shape cast versus a sphere.
func ShapeCastSphere(sphere *Sphere, input *ShapeCastInput) CastOutput {
	points := [1]Vec3{sphere.Center}
	var pairInput ShapeCastPairInput
	pairInput.ProxyA = ShapeProxy{Points: points[:], Radius: sphere.Radius}
	pairInput.ProxyB = input.Proxy
	pairInput.Transform = TransformIdentity
	pairInput.TranslationB = input.Translation
	pairInput.MaxFraction = input.MaxFraction
	pairInput.CanEncroach = input.CanEncroach

	output := ShapeCast(&pairInput)
	return output
}

func b3CollideMoverAndSphere(result *PlaneResult, shape *Sphere, mover *Capsule) int {
	totalRadius := mover.Radius + shape.Radius
	closest := PointToSegmentDistance(mover.Center1, mover.Center2, shape.Center)

	// The normal points from the sphere toward the mover.
	var distance float32
	normal := GetLengthAndNormalize(&distance, Sub(closest, shape.Center))

	if distance > totalRadius {
		return 0
	}

	linearSlop := LinearSlop()
	if distance < linearSlop {
		// Deep overlap: the mover axis passes through the sphere center, so no
		// direction is preferred. Push perpendicular to the mover axis.
		var length float32
		axis := GetLengthAndNormalize(&length, Sub(mover.Center2, mover.Center1))
		if length > linearSlop {
			normal = Perp(axis)
		} else {
			normal = Vec3AxisY
		}
		distance = 0.0
	}

	plane := Plane{Normal: normal, Offset: totalRadius - distance}
	*result = PlaneResult{Plane: plane, Point: shape.Center, TriangleIndex: 0, ChildIndex: 0, MaterialIndex: 0}
	return 1
}
