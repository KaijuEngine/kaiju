package gameplay

import (
	"kaijuengine.com/engine"
	"testing"
)

func TestContract(t *testing.T) {
	e := engine.NewEntity(nil)
	n := 0
	Watch(e, func(bool) { n++ })
	e.Deactivate()
	e.Activate()
	if n != 2 {
		t.Fatal(n)
	}
}
