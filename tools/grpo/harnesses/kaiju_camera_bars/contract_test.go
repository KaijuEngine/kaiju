package gameplay

import (
	"kaijuengine.com/engine/display"
	"kaijuengine.com/matrix"
	"testing"
)

func TestContract(t *testing.T) {
	v, ok := Cursor(display.Config{}, display.Size{Width: 80, Height: 40}, 40, 20)
	if !ok || v != (matrix.Vec2{.5, .5}) {
		t.Fatal(v)
	}
}
