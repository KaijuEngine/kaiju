package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/shape2d"
	"kaijuengine.com/engine/systems/tilemap"
	shapes "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
)

// Deliver the sun to the keeper. The tile palette decides where the
// traveler can walk. Separate Stage shapes mark trees and other obstacles.
//
//kaiju:component dawn-quest
type DawnQuest struct {
	Meadow              engine.EntityId `field:"meadow" tip:"Tile layer with navigation metadata."`
	Sun                 engine.EntityId `field:"sun" tip:"Pickup to carry across the stream."`
	Keeper              engine.EntityId `field:"keeper" tip:"Visit this character to deliver the sun."`
	Lift                matrix.Float    `field:"lift" default:"1" tip:"Height of the delivered sun above the keeper."`
	start, pickup       matrix.Vec3
	carrying, delivered bool
}

func (q *DawnQuest) Start(ctx engine.Context) {
	q.start = ctx.Entity.Transform.WorldPosition()
	if sun := ctx.Host.EntityById(q.Sun); sun != nil {
		q.pickup = sun.Transform.WorldPosition()
	}
}

func (q *DawnQuest) Update(ctx engine.Context, dt matrix.Float) {
	h := ctx.Host
	meadow, sun, keeper := h.EntityById(q.Meadow), h.EntityById(q.Sun), h.EntityById(q.Keeper)
	if meadow == nil || sun == nil || keeper == nil {
		return
	}
	if h.Input.Pressed("reset") {
		ctx.Entity.Transform.SetWorldPosition(q.start)
		sun.Transform.SetWorldPosition(q.pickup)
		q.carrying, q.delivered = false, false
		return
	}
	if q.delivered {
		return
	}
	var step tilemap.Coord
	switch {
	case h.Input.Pressed("up"):
		step.Y = 1
	case h.Input.Pressed("down"):
		step.Y = -1
	case h.Input.Pressed("left"):
		step.X = -1
	case h.Input.Pressed("right"):
		step.X = 1
	default:
		return
	}
	layer := grid.LayerFor(meadow)
	if layer == nil {
		return
	}
	g := layer.Grid()
	inv := meadow.Transform.InverseWorldMatrix()
	cell := func(e *engine.Entity) tilemap.Coord {
		return g.Cell(inv.TransformPoint(e.Transform.WorldPosition()).AsVec2())
	}
	next := cell(ctx.Entity)
	next.X += step.X
	next.Y += step.Y
	if nav, ok := layer.Navigation(next); !ok || nav.Blocked {
		return
	}
	if next == cell(keeper) {
		if q.carrying {
			sun.Transform.SetWorldPosition(keeper.Transform.WorldPosition().Add(matrix.Vec3{0, q.Lift, 0}))
			q.delivered = true
		}
		return
	}
	pos := g.WorldCenter(meadow.Transform.WorldMatrix(), next)
	if len(shape2d.Point(shapes.Instances(h), pos.AsVec2(), 0)) > 0 {
		return
	}
	ctx.Entity.Transform.SetWorldPosition(pos)
	if q.carrying || next == cell(sun) {
		q.carrying = true
		sun.Transform.SetWorldPosition(pos.Add(matrix.Vec3{0, 1, 0}))
	}
}
