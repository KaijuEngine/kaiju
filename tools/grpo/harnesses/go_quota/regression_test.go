package exercise

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestRegression(t *testing.T) {
	q := NewQuota(40)
	if q.Reserve(-1) || q.Reserve(0) {
		t.Error("invalid request")
	}
	var g sync.WaitGroup
	var n atomic.Int64
	for range 150 {
		g.Go(func() {
			if q.Reserve(3) {
				n.Add(1)
			}
		})
	}
	g.Wait()
	if n.Load() != 13 || q.Left() != 1 || q.Reserve(1<<63-1) {
		t.Fatal(q.Left())
	}
}
