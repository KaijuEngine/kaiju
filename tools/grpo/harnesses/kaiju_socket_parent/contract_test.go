package gameplay

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestContract(t *testing.T) {
	e := Mount(nil, "root", matrix.Vec3{2})
	if !e.IsRoot() || e.Name() != "root" || e.Transform.WorldPosition()[0] != 2 {
		t.Fatal("root")
	}
}
