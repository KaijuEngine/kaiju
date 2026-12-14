package effects

import (
	"kaijuengine.com/box3d"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// PhysicsQuery casts against the current stage, honoring the Box3D filter.
// Bind once, then call on the simulation thread outside physics updates.
// The returned query is dormant while physics is stopped. It reuses its
// scratch space and follows the stage through restarts.
func PhysicsQuery(physics *engine.StagePhysics, filter box3d.QueryFilter) vfx.CollisionQuery {
	var scratch box3d.RayCastScratch
	return func(from, to matrix.Vec3) (vfx.Hit, bool) {
		if physics == nil || !physics.IsActive() || from == to {
			return vfx.Hit{}, false
		}
		start := engine.PhysicsVector(from)
		delta := engine.PhysicsVector(to.Subtract(from))
		if !box3d.IsValidPosition(start) || !box3d.IsValidVec3(delta) {
			return vfx.Hit{}, false
		}
		result := scratch.CastRayClosest(physics.World(), start, delta, filter)
		if !result.Hit {
			return vfx.Hit{}, false
		}
		p, n := result.Point, result.Normal
		return vfx.Hit{
			Position: matrix.NewVec3(p.X, p.Y, p.Z),
			Normal:   matrix.NewVec3(n.X, n.Y, n.Z),
			Fraction: matrix.Float(result.Fraction),
		}, true
	}
}
