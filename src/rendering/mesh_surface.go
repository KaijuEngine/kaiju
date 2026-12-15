/******************************************************************************/
/* mesh_surface.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// RaycastSurface returns the nearest hit and triangle in mesh-local space.
// Both faces count. Use the resident visibility geometry (root LOD for streamed
// meshes) so picking doesn't need a GPU readback or another copy of the asset.
func (m *Mesh) RaycastSurface(ray geometry.Ray, length matrix.Float) (matrix.Vec3, [3]matrix.Vec3, bool) {
	var hit matrix.Vec3
	var triangle [3]matrix.Vec3
	surface := m.sky
	if surface == nil || length <= 0 {
		return hit, triangle, false
	}
	// Ray.TriangleHit tests the forward half-line. Clip explicitly to the
	// requested range, including when a world-to-local transform scaled the ray.
	best := ray.Direction.Scale(length).LengthSquared()
	found := false
	for i, bounds := range surface.clusters {
		if _, ok := bounds.RayHit(ray); !ok {
			continue
		}
		start := i * skyClusterIndices
		indices := surface.indices[start:min(start+skyClusterIndices, len(surface.indices))]
		for j := 0; j < len(indices); j += 3 {
			a, b, c := surface.points[indices[j]], surface.points[indices[j+1]], surface.points[indices[j+2]]
			// TriangleHit culls backfaces. Orient the result against the ray.
			if b.Subtract(a).Cross(c.Subtract(a)).Dot(ray.Direction) > 0 {
				b, c = c, b
			}
			if point, ok := ray.TriangleHit(length, a, b, c); ok {
				if d := point.SquareDistance(ray.Origin); d <= best {
					best, hit, triangle = d, point, [3]matrix.Vec3{a, b, c}
					found = true
				}
			}
		}
	}
	return hit, triangle, found
}
