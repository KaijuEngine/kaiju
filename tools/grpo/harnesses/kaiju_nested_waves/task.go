package gameplay

import (
	"kaijuengine.com/engine"
)

type Group struct {
	Anchor engine.EntityId
	Units  int
}
type Wave struct {
	Copies int
	Groups []Group
}
type Encounter struct{ Waves []Wave }

func (e Encounter) Count(id engine.EntityId) int { return 0 }
