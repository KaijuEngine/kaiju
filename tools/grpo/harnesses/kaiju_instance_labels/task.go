package gameplay

import (
	"kaijuengine.com/engine"
)

type Label struct{ Text string }

func Attach(e *engine.Entity, l *Label) func() {
	e.AddNamedData("hud", l)
	return func() { e.RemoveNamedDataByName("hud") }
}
