package gameplay

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestContract(t *testing.T) {
	v := matrix.Vec3{2, 0, 5}
	if Slide(v, matrix.Vec3{}) != v || Slide(v, matrix.Vec3Up()) != v {
		t.Fatal(v)
	}
}
