package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

type Lift struct {
	Speed   matrix.Float
	Running bool
}

func (l *Lift) SetRunning(ctx engine.Context, v bool)      { l.Running = v }
func (l *Lift) Update(ctx engine.Context, dt matrix.Float) {}
