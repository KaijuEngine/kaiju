package gameplay

import (
	"kaijuengine.com/engine"
)

func Watch(e *engine.Entity, fn func(bool)) func() {
	e.OnActivate.Add(func() { fn(true) })
	e.OnDeactivate.Add(func() { fn(false) })
	return func() {}
}
