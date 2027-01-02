package gameplay

import (
	"kaijuengine.com/engine"
)

func BindTick(u *engine.Updater, e *engine.Entity, fn func(float64)) { u.AddUpdate(fn) }
