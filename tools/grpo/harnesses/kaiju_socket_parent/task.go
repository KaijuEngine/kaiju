package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

func Mount(p *engine.Entity, name string, offset matrix.Vec3) *engine.Entity {
	e := engine.NewEntity(nil)
	e.SetName(name)
	e.Transform.SetLocalPosition(offset)
	e.SetParent(p)
	return e
}
