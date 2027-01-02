package gameplay

import (
	"kaijuengine.com/engine"
	"testing"
)

func TestContract(t *testing.T) {
	b := engine.NewEntity(nil)
	if TryLink(nil, b) || !TryLink(engine.NewEntity(nil), b) || b.ChildCount() != 1 {
		t.Fatal("link")
	}
}
