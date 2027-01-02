package exercise

import (
	"testing"
)

func TestContract(t *testing.T) {
	var b Bus
	v := 0
	b.Notify()
	b.Add(func() { v++ })
	b.Notify()
	if v != 1 {
		t.Fatal(v)
	}
}
