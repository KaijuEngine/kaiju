package exercise

import (
	"slices"
	"testing"
)

func TestContract(t *testing.T) {
	var b Batch
	b.Push(3)
	b.Push(1)
	if !slices.Equal(b.Drain(), []int{3, 1}) || len(b.Drain()) != 0 {
		t.Fatal("order or reset")
	}
}
