package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
)

func WorldBox(e *engine.Entity, b geometry.AABB) geometry.AABB {
	b.Center = b.Center.Add(e.Transform.Position())
	return b
}
