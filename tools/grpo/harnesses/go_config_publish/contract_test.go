package exercise

import (
	"testing"
)

func TestContract(t *testing.T) {
	var c Config
	if c.Load() != nil {
		t.Fatal("zero")
	}
	c.Store(map[string]string{"x": "a"})
	if c.Load()["x"] != "a" {
		t.Fatal("missing")
	}
}
