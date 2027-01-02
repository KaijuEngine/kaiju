package gameplay

import (
	"kaijuengine.com/engine"
	"testing"
)

func TestContract(t *testing.T) {
	u := engine.NewUpdater()
	var d float64
	BindTick(&u, engine.NewEntity(nil), func(v float64) { d = v })
	u.Update(.5)
	if d != .5 {
		t.Fatal(d)
	}
}
