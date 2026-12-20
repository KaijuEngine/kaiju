package engine

import (
	"kaijuengine.com/box3d"
	"kaijuengine.com/engine/visibility"
	"kaijuengine.com/matrix"
)

// TestVisibility3D tests a point against the view and the live Stage colliders.
// Mask selects occluder categories (0 selects all). Exclude the observer and
// target with collision categories. Box3D's usual ray rules apply, including
// backface and initial-overlap rules. A hit exactly at the target is visible.
//
// Call outside physics updates on the simulation thread. Reuse one scratch
// per caller. Inactive physics or a nil scratch fails closed.
func (p *StagePhysics) TestVisibility3D(scratch *box3d.RayCastScratch, view visibility.View3D, target matrix.Vec3) bool {
	if scratch == nil || !p.IsActive() || !visibility.Test3D(nil, view, target) {
		return false
	}
	if view.Origin == target {
		return true
	}
	hit := scratch.CastRayClosest(p.world, PhysicsVector(view.Origin), PhysicsVector(target.Subtract(view.Origin)), visibilityFilter(view.Mask))
	return !hit.Hit || hit.Fraction >= 1
}

// QueryVisibility3D clips a sampled grid directly against the live Stage.
// The grid layout and return value match visibility.Query3D. Use the same
// scratch and threading rules as TestVisibility3D. For parallel queries or
// many observers, use a read-only visibility.Scene3D snapshot instead.
func (p *StagePhysics) QueryVisibility3D(scratch *box3d.RayCastScratch, view visibility.View3D, columns, rows int, dst []matrix.Vec3) int {
	if scratch == nil || !p.IsActive() {
		return -1
	}
	n := visibility.Directions3D(view, columns, rows, dst)
	if n < 0 {
		return -1
	}
	filter := visibilityFilter(view.Mask)
	start := PhysicsVector(view.Origin)
	for i, dir := range dst[:n] {
		delta := dir.Scale(view.Range)
		hit := scratch.CastRayClosest(p.world, start, PhysicsVector(delta), filter)
		if hit.Hit {
			delta = delta.Scale(matrix.Float(hit.Fraction))
		}
		dst[i] = view.Origin.Add(delta)
	}
	return n
}

func visibilityFilter(mask uint64) box3d.QueryFilter {
	filter := box3d.DefaultQueryFilter()
	if mask != 0 {
		filter.MaskBits = mask
	}
	return filter
}
