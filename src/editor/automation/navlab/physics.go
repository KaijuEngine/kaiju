package navlab

import (
	"context"
	"fmt"

	"kaijuengine.com/box3d"
	"kaijuengine.com/engine"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/agents"
)

// Build a temporary physics world only for this command. The transaction
// and its checkpoints must never retain world handles or live editor bodies.
func stepWithBoxes(ctx context.Context, w *agents.World, o options) error {
	if len(o.Colliders) > 4096 {
		return fmt.Errorf("navigation.step supports at most 4096 colliders")
	}
	def := box3d.DefaultWorldDef()
	world := box3d.CreateWorld(&def)
	if !box3d.WorldIsValid(world) {
		return fmt.Errorf("could not allocate navigation physics world")
	}
	defer box3d.DestroyWorld(world)
	for i, b := range o.Colliders {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !b.Valid() || min(b.Half[0], b.Half[1], b.Half[2]) < box3d.LinearSlop() {
			return fmt.Errorf("invalid collider %d: expected a box with half extents >= %g", i, box3d.LinearSlop())
		}
		body := box3d.DefaultBodyDef()
		body.Position = engine.PhysicsVector(nav.ToVec3(b.Center))
		body.Rotation = engine.PhysicsRotation(nav.ToVec3(b.Rotation))
		id := box3d.CreateBody(world, &body)
		shape := box3d.DefaultShapeDef()
		h := box3d.MakeBoxHull(b.Half[0], b.Half[1], b.Half[2])
		if box3d.CreateHullShape(id, &shape, &h.Base) == box3d.NullShapeId {
			return fmt.Errorf("could not create collider %d", i)
		}
	}
	c := agents.Box3D{World: world, Filter: box3d.DefaultQueryFilter()}
	query := func(string, nav.Position, float32) agents.Collision { return &c }
	for range o.Ticks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := w.StepWithCollision(o.DT, o.Budget, query); err != nil {
			return err
		}
	}
	return nil
}
