package exercise

import (
	"sync"
	"testing"
)

func TestRegression(t *testing.T) {
	var c Config
	m := map[string]string{"k": "v"}
	c.Store(m)
	m["k"] = "z"
	if c.Load()["k"] != "v" {
		t.Error("input alias")
	}
	delete(c.Load(), "k")
	if c.Load()["k"] != "v" {
		t.Error("output alias")
	}
	c.Store(map[string]string{"a": "x", "b": "x"})
	var g sync.WaitGroup
	for range 20 {
		g.Go(func() { c.Store(map[string]string{"a": "y", "b": "y"}) })
		g.Go(func() {
			x := c.Load()
			if len(x) != 2 || x["a"] != x["b"] {
				t.Error(x)
			}
		})
	}
	g.Wait()
}
