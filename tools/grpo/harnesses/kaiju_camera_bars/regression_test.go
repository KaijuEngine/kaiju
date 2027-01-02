package gameplay

import (
	"kaijuengine.com/engine/display"
	"kaijuengine.com/matrix"
	"testing"
)

func TestRegression(t *testing.T) {
	c := display.Config{Locked: true, Aspect: display.Size{Width: 1, Height: 1}}
	for _, a := range [][4]int{{200, 100, 49, 0}, {200, 100, 150, 0}, {100, 200, 5, 150}, {100, 200, 5, 49}, {0, 0, 0, 0}} {
		if v, ok := Cursor(c, display.Size{Width: a[0], Height: a[1]}, a[2], a[3]); ok || v != (matrix.Vec2{}) {
			t.Error(a)
		}
	}
	if v, ok := Cursor(c, display.Size{Width: 200, Height: 100}, 75, 50); !ok || v != (matrix.Vec2{.25, .5}) {
		t.Fatal(v)
	}
}
