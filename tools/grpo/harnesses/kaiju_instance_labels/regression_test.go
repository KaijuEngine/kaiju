package gameplay

import (
	"kaijuengine.com/engine"
	"testing"
)

func TestRegression(t *testing.T) {
	e := engine.NewEntity(nil)
	e.AddNamedData("keep", 42)
	a, b := &Label{"a"}, &Label{"b"}
	undo := Attach(e, a)
	Attach(e, b)
	undo()
	undo()
	if s := e.NamedData("hud"); len(s) != 1 || s[0] != b {
		t.Error(s)
	}
	e.OnDestroy.Execute()
	if len(e.NamedData("hud")) != 0 || len(e.NamedData("keep")) != 1 {
		t.Fatal("destroy")
	}
}
