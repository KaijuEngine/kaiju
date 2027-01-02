package gameplay

import (
	"kaijuengine.com/engine"
	"testing"
)

func TestContract(t *testing.T) {
	e := engine.NewEntity(nil)
	l := new(Label)
	Attach(e, l)
	if e.NamedData("hud")[0] != l {
		t.Fatal("pointer")
	}
}
