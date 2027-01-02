package gameplay

import (
	"kaijuengine.com/engine"
)

func TryLink(child, parent *engine.Entity) bool {
	if child == nil {
		return false
	}
	child.SetParent(parent)
	return true
}
