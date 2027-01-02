package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

type Stop struct {
	Target engine.EntityId
	Wait   matrix.Float
}
type Patrol struct {
	Stops []Stop
	Index int
}

func (p Patrol) Total() matrix.Float {
	var v matrix.Float
	for _, s := range p.Stops {
		v += s.Wait
	}
	return v
}
