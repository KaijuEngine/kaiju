package agents

import (
	"kaijuengine.com/box3d"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/matrix"
)

// Box3D queries a live physics world outside its simulation step. Supply
// box3d.DefaultQueryFilter() or a mask selecting the collidable geometry.
// Self is ignored along with sensors. Each agent can reuse one Box3D.
type Box3D struct {
	World  box3d.WorldId
	Filter box3d.QueryFilter
	Self   box3d.BodyId
}

func acceptShape(id box3d.ShapeId, ctx any) bool {
	return !box3d.ShapeIsSensor(id) && box3d.ShapeGetBody(id) != ctx.(*Box3D).Self
}

func vector(p nav.Position) box3d.Vec3 { return box3d.Vec3{X: p[0], Y: p[1], Z: p[2]} }

// Start the capsule just clear of contacting geometry. Box3D ignores
// initial overlaps, so leave the same margin at the end of the sweep.
func (c *Box3D) sweep(feet, delta nav.Position, r, h float32) (nav.Position, bool) {
	length := delta.Length()
	if length == 0 {
		return feet, false
	}
	radius := min(r, h*.5)
	margin := min(radius*.1, float32(.005))
	mover := box3d.Capsule{Center1: box3d.Vec3{Y: radius}, Center2: box3d.Vec3{Y: h - radius}, Radius: radius - margin}
	t := box3d.WorldCastMover(c.World, vector(feet), &mover, vector(delta), c.Filter, acceptShape, c)
	if t < 1 {
		return feet.Add(delta.Scale(max(0, t-margin/length))), true
	}
	return feet.Add(delta), false
}

func (c *Box3D) Walk(feet, delta nav.Position, r, h, step float32) (nav.Position, bool) {
	// Resolve the two axes independently so a wall blocks only the normal
	// component of motion. Limit the size of each stair-step and corner.
	span := max(matrix.Abs(delta[0]), matrix.Abs(delta[2]))
	count := max(1, int(matrix.Ceil(span/max(r*.5, .03))))
	delta = delta.Scale(1 / float32(count))
	blocked := false
	for range count {
		for _, axis := range [...]int{0, 2} {
			if delta[axis] == 0 {
				continue
			}
			var d nav.Position
			d[axis] = delta[axis]
			pos, hit := c.advance(feet, d, r, h, step)
			feet, blocked = pos, blocked || hit
		}
	}
	return feet, blocked
}

func (c *Box3D) advance(feet, delta nav.Position, r, h, step float32) (nav.Position, bool) {
	pos, blocked := c.sweep(feet, delta, r, h)
	if !blocked || step <= 0 {
		return pos, blocked
	}
	up, blockedAbove := c.Vertical(feet, step, r, h)
	if blockedAbove {
		return pos, true
	}
	ahead, blockedAhead := c.sweep(up, delta, r, h)
	if blockedAhead {
		return pos, true
	}
	down, _ := c.Vertical(ahead, -step, r, h)
	return down, false
}
func (c *Box3D) Vertical(feet nav.Position, dy, r, h float32) (nav.Position, bool) {
	return c.sweep(feet, nav.Position{0, dy, 0}, r, h)
}

// Floor tests for a support close enough to step out of water.
func (c *Box3D) Floor(feet nav.Position, r, limit float32) float32 {
	feet[1] = limit
	p, hit := c.Vertical(feet, -max(1, r*2), r, r*2)
	if !hit {
		return -1e30
	}
	return p[1]
}
