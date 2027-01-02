package exercise

import (
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func TestRegression(t *testing.T) {
	started := make(chan int, 6)
	release := make(chan struct{})
	done := make(chan []int)
	go func() { done <- Map([]int{3, 1, 4, 2}, 2, func(i int) int { started <- i; <-release; return i * i }) }()
	for range 2 {
		select {
		case <-started:
		case <-time.After(time.Second):
			close(release)
			<-done
			t.Fatal("no parallelism")
		}
	}
	close(release)
	if got := <-done; !slices.Equal(got, []int{9, 1, 16, 4}) || len(started) != 2 {
		t.Fatal(got)
	}
	var active atomic.Int32
	Map(make([]int, 99), 0, func(i int) int {
		if active.Add(1) != 1 {
			t.Error("limit")
		}
		active.Add(-1)
		return i
	})
}
