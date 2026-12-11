// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

// b3Perimeter returns the surface area (perimeter) of an AABB.
func b3Perimeter(a AABB) float32 {
	wx := a.UpperBound.X - a.LowerBound.X
	wy := a.UpperBound.Y - a.LowerBound.Y
	wz := a.UpperBound.Z - a.LowerBound.Z
	return 2.0 * (float32(wx*wz) + float32(wy*wx) + float32(wz*wy))
}

// b3EnlargeAABB enlarges a to contain b. Returns true if the AABB grew.
func b3EnlargeAABB(a *AABB, b AABB) bool {
	changed := false
	if b.LowerBound.X < a.LowerBound.X {
		a.LowerBound.X = b.LowerBound.X
		changed = true
	}

	if b.LowerBound.Y < a.LowerBound.Y {
		a.LowerBound.Y = b.LowerBound.Y
		changed = true
	}

	if b.LowerBound.Z < a.LowerBound.Z {
		a.LowerBound.Z = b.LowerBound.Z
		changed = true
	}

	if a.UpperBound.X < b.UpperBound.X {
		a.UpperBound.X = b.UpperBound.X
		changed = true
	}

	if a.UpperBound.Y < b.UpperBound.Y {
		a.UpperBound.Y = b.UpperBound.Y
		changed = true
	}

	if a.UpperBound.Z < b.UpperBound.Z {
		a.UpperBound.Z = b.UpperBound.Z
		changed = true
	}

	return changed
}

// b3FarthestPointOnAABB returns the corner of b farthest from p.
func b3FarthestPointOnAABB(b AABB, p Vec3) Vec3 {
	var out Vec3
	if (p.X - b.LowerBound.X) > (b.UpperBound.X - p.X) {
		out.X = b.LowerBound.X
	} else {
		out.X = b.UpperBound.X
	}
	if (p.Y - b.LowerBound.Y) > (b.UpperBound.Y - p.Y) {
		out.Y = b.LowerBound.Y
	} else {
		out.Y = b.UpperBound.Y
	}
	if (p.Z - b.LowerBound.Z) > (b.UpperBound.Z - p.Z) {
		out.Z = b.LowerBound.Z
	} else {
		out.Z = b.UpperBound.Z
	}
	return out
}

// b3RayCastAABB performs a slab ray cast against an AABB.
// Similar to Real-time Collision Detection, p179.
func b3RayCastAABB(a AABB, p1, p2 Vec3, minFraction, maxFraction *float32) bool {
	// Ray direction and length
	d := Sub(p2, p1)
	rayLength := Length(d)

	// Handle degenerate ray
	if rayLength < fltEps {
		// Check if point is inside AABB
		if p1.X >= a.LowerBound.X && p1.X <= a.UpperBound.X &&
			p1.Y >= a.LowerBound.Y && p1.Y <= a.UpperBound.Y &&
			p1.Z >= a.LowerBound.Z && p1.Z <= a.UpperBound.Z {
			*minFraction = 0.0
			*maxFraction = 0.0
			return true
		}

		return false
	}

	rayDir := MulSV(float32(1.0)/rayLength, d)

	// Slab method for ray-AABB intersection
	tMin := float32(0.0)
	tMax := rayLength

	// x-axis
	{
		rayComponent := rayDir.X
		rayStart := p1.X
		boxMin := a.LowerBound.X
		boxMax := a.UpperBound.X

		if AbsFloat(rayComponent) < fltEps {
			// Ray is parallel to slab, check if ray origin is within slab
			if rayStart < boxMin || rayStart > boxMax {
				return false
			}
		} else {
			// Compute intersection distances
			t1 := (boxMin - rayStart) / rayComponent
			t2 := (boxMax - rayStart) / rayComponent

			// Ensure t1 <= t2
			if t1 > t2 {
				t1, t2 = t2, t1
			}

			// Update intersection interval
			tMin = MaxFloat(tMin, t1)
			tMax = MinFloat(tMax, t2)

			// Check for no intersection
			if tMin > tMax {
				return false
			}
		}
	}

	// y-axis
	{
		rayComponent := rayDir.Y
		rayStart := p1.Y
		boxMin := a.LowerBound.Y
		boxMax := a.UpperBound.Y

		if AbsFloat(rayComponent) < fltEps {
			// Ray is parallel to slab, check if ray origin is within slab
			if rayStart < boxMin || rayStart > boxMax {
				return false
			}
		} else {
			// Compute intersection distances
			t1 := (boxMin - rayStart) / rayComponent
			t2 := (boxMax - rayStart) / rayComponent

			// Ensure t1 <= t2
			if t1 > t2 {
				t1, t2 = t2, t1
			}

			// Update intersection interval
			tMin = MaxFloat(tMin, t1)
			tMax = MinFloat(tMax, t2)

			// Check for no intersection
			if tMin > tMax {
				return false
			}
		}
	}

	// z-axis
	{
		rayComponent := rayDir.Z
		rayStart := p1.Z
		boxMin := a.LowerBound.Z
		boxMax := a.UpperBound.Z

		if AbsFloat(rayComponent) < fltEps {
			// Ray is parallel to slab, check if ray origin is within slab
			if rayStart < boxMin || rayStart > boxMax {
				return false
			}
		} else {
			// Compute intersection distances
			t1 := (boxMin - rayStart) / rayComponent
			t2 := (boxMax - rayStart) / rayComponent

			// Ensure t1 <= t2
			if t1 > t2 {
				t1, t2 = t2, t1
			}

			// Update intersection interval
			tMin = MaxFloat(tMin, t1)
			tMax = MinFloat(tMax, t2)

			// Check for no intersection
			if tMin > tMax {
				return false
			}
		}
	}

	// Check if intersection is behind ray start
	if tMax < 0.0 {
		return false
	}

	// Convert distances to fractions
	*minFraction = ClampFloat(tMin/rayLength, 0.0, 1.0)
	*maxFraction = ClampFloat(tMax/rayLength, 0.0, 1.0)

	return true
}
