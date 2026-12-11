// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

// SolvePlanes solves the position delta of a mover that satisfies the given collision planes.
func SolvePlanes(targetDelta Vec3, planes []CollisionPlane) PlaneSolverResult {
	count := len(planes)
	for i := 0; i < count; i++ {
		planes[i].Push = 0.0
	}

	delta := targetDelta
	slop := LinearSlop()
	tolerance := slop

	var iteration int
	for iteration = 0; iteration < 20; iteration++ {
		totalPush := float32(0.0)
		for planeIndex := 0; planeIndex < count; planeIndex++ {
			plane := &planes[planeIndex]

			// Add slop to prevent jitter
			separation := b3PlaneSeparation(plane.Plane, delta) + slop

			push := -separation

			// Clamp accumulated push
			accumulatedPush := plane.Push
			plane.Push = ClampFloat(plane.Push+push, 0.0, plane.PushLimit)
			push = plane.Push - accumulatedPush
			delta = MulAdd(delta, push, plane.Plane.Normal)

			// Track maximum push for convergence
			totalPush += AbsFloat(push)
		}

		if totalPush < tolerance {
			break
		}
	}

	return PlaneSolverResult{
		Delta:          delta,
		IterationCount: iteration,
	}
}

// ClipVector clips the velocity against the given collision planes. Planes with zero push
// or ClipVelocity set to false are skipped.
func ClipVector(vector Vec3, planes []CollisionPlane) Vec3 {
	v := vector

	for planeIndex := 0; planeIndex < len(planes); planeIndex++ {
		plane := &planes[planeIndex]
		if plane.Push == 0.0 || !plane.ClipVelocity {
			continue
		}

		v = MulSub(v, MinFloat(0.0, Dot(v, plane.Plane.Normal)), plane.Plane.Normal)
	}

	return v
}
