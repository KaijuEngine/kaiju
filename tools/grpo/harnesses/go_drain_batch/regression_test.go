package exercise

import (
	"slices"
	"sync"
	"testing"
)

func TestRegression(t *testing.T) {
	var b Batch
	b.Push(7)
	q := b.Drain()
	var g sync.WaitGroup
	g.Go(func() { b.Push(8) })
	if q[0] != 7 {
		t.Error("overwritten")
	}
	g.Wait()
	if q[0] != 7 || !slices.Equal(b.Drain(), []int{8}) {
		t.Fatal(q)
	}
}
