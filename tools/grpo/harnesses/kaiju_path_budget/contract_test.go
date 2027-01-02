package gameplay

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestContract(t *testing.T) {
	p := matrix.Vec3{3}
	if v, i := Advance(p, nil, 8); v != p || i != 0 {
		t.Fatal(v, i)
	}
}
