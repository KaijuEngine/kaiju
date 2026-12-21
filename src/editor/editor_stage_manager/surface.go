package editor_stage_manager

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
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
		// Transform directions as vectors and preserve t under nonuniform
		// scale. Normalizing here would compare hits in different units.
		inv := e.Transform.InverseWorldMatrix()
		local := geometry.Ray{
			Origin:    inv.TransformPoint(ray.Origin),
			Direction: matrix.Mat4MultiplyVec4(inv, ray.Direction.AsVec4WithW(0)).AsVec3(),
		}
		p, tri, ok := e.StageData.Mesh.RaycastSurface(local, end)
		if !ok {
			return end
		}
		world := e.Transform.WorldMatrix()
		point, target = world.TransformPoint(p), e
		for i := range tri {
			face[i] = world.TransformPoint(tri[i])
		}
		return matrix.Clamp(point.Subtract(ray.Origin).Dot(ray.Direction)/dir2, 0, end)
	}
	for e := range m.unindexed {
		limit = test(e, limit)
	}
	m.worldBVH.RayCandidates(ray, limit, func(item geometry.BVHItem, end matrix.Float) matrix.Float {
		e, _ := item.Data.(*StageEntity)
		return test(e, end)
	})
	return point, face, target
}
