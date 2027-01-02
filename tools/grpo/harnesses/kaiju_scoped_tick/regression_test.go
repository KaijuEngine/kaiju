package gameplay

import (
	"kaijuengine.com/engine"
	"testing"
)

func TestRegression(t *testing.T) {
	u := engine.NewUpdater()
	a, b := engine.NewEntity(nil), engine.NewEntity(nil)
	var x, y float64
	seen := false
	a.OnDestroy.Add(func() { seen = true })
	BindTick(&u, a, func(d float64) { x += d })
	BindTick(&u, b, func(d float64) { y += d })
	a.Deactivate()
	u.Update(2)
	a.Activate()
	u.Update(3)
	a.OnDestroy.Execute()
	u.Update(5)
	if x != 3 || y != 10 || !seen {
		t.Fatal(x, y)
	}
}
