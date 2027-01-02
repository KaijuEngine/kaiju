package gameplay

import (
	"kaijuengine.com/engine"
)

type Slot struct {
	Target  engine.EntityId
	Enabled bool
}
type Squad struct{ Members [3]Slot }

func (s Squad) Linked() []engine.EntityId { return nil }
