package gameplay

import (
	"kaijuengine.com/engine"
	"slices"
	"testing"
)

func TestRegression(t *testing.T) {
	e := engine.NewEntity(nil)
	var a, b []bool
	stop := Watch(e, func(v bool) { a = append(a, v) })
	other := Watch(e, func(v bool) { b = append(b, v) })
	e.Deactivate()
	stop()
	stop()
	e.Activate()
	e.OnDestroy.Execute()
	other()
	e.Deactivate()
	if !slices.Equal(a, []bool{false}) || !slices.Equal(b, []bool{false, true}) {
		t.Fatal(a, b)
	}
}
