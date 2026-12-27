package editor_stage_manager

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// RaycastSurface queries the incremental Stage tree and each candidate's
// shared mesh in local space. Both endpoints count. A nil filter accepts
// every active mesh. The filter must not mutate the Stage.
func (m *StageManager) RaycastSurface(ray geometry.Ray, limit matrix.Float, accept func(*StageEntity) bool) (matrix.Vec3, [3]matrix.Vec3, *StageEntity) {
	var point matrix.Vec3
	var face [3]matrix.Vec3
	var target *StageEntity
	dir2 := ray.Direction.LengthSquared()
	if !(dir2 > 0 && limit > 0) {
		return point, face, nil
	}
	test := func(e *StageEntity, end matrix.Float) matrix.Float {
		if e == nil || e.isDeleted || !e.IsActive() || e.IsDestroyed() || e.StageData.Mesh == nil || (accept != nil && !accept(e)) {
			return end
		}
		p, tri, ok := meshSurface(e.StageData.Mesh, &e.Transform, ray, end)
		if !ok {
			return end
		}
		point, target = p, e
		world := e.Transform.WorldMatrix()
		for i := range tri {
			face[i] = world.TransformPoint(tri[i])
		}
		return matrix.Clamp(point.Subtract(ray.Origin).Dot(ray.Direction)/dir2, 0, end)
	}
	m.visitRayCandidates(ray, limit, test)
	return point, face, target
}

// The caller can shorten the remaining ray for nearest-only queries.
func (m *StageManager) visitRayCandidates(ray geometry.Ray, limit matrix.Float, test func(*StageEntity, matrix.Float) matrix.Float) {
	for e := range m.unindexed {
		limit = test(e, limit)
	}
	m.worldBVH.RayCandidates(ray, limit, func(item geometry.BVHItem, end matrix.Float) matrix.Float {
		e, _ := item.Data.(*StageEntity)
		return test(e, end)
	})
}

// Return the world hit point and local triangle. Keep the direction
// unnormalized to preserve the ray parameter under nonuniform scale.
func meshSurface(mesh *rendering.Mesh, transform *matrix.Transform, ray geometry.Ray, end matrix.Float) (matrix.Vec3, [3]matrix.Vec3, bool) {
	inv := transform.InverseWorldMatrix()
	local := geometry.Ray{
		Origin:    inv.TransformPoint(ray.Origin),
		Direction: matrix.Mat4MultiplyVec4(inv, ray.Direction.AsVec4WithW(0)).AsVec3(),
	}
	p, tri, ok := mesh.RaycastSurface(local, end)
	if ok {
		p = transform.WorldMatrix().TransformPoint(p)
	}
	return p, tri, ok
}
