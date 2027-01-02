package exercise

import (
	"slices"
	"sync"
	"testing"
	"time"
)

func TestRegression(t *testing.T) {
	var b Bus
	var got []int
	b.Add(func() { got = append(got, 1); b.Add(func() { got = append(got, 3) }) })
	b.Add(func() { got = append(got, 2) })
	done := make(chan struct{})
	go func() { b.Notify(); b.Notify(); close(done) }()
	select {
	case <-done:
		if !slices.Equal(got, []int{1, 2, 1, 2, 3}) {
			t.Fatal(got)
		}
	case <-time.After(time.Second):
		t.Fatal("reentrant dispatch blocked")
	}
	var c Bus
	var g sync.WaitGroup
	for range 20 {
		g.Go(func() { c.Add(func() {}) })
		g.Go(c.Notify)
	}
	g.Wait()
}
