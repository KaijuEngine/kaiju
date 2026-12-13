package concurrent

import (
	"slices"
	"testing"
)

func TestWorkerQueueWrapAndGrow(t *testing.T) {
	var threads Threads
	threads.Initialize()
	var got []int
	work := make([]func(int), 9)
	for i := range work {
		work[i] = func(int) { got = append(got, i) }
	}
	threads.AddWork(work[:4])
	for range 3 {
		threads.pop()(0)
	}
	threads.AddWork(work[4:7])
	threads.AddWork(work[7:])
	clear(work)
	for threads.queued > 0 {
		threads.pop()(0)
	}
	if !slices.Equal(got, []int{0, 1, 2, 3, 4, 5, 6, 7, 8}) {
		t.Fatalf("FIFO lost or reordered work: %v", got)
	}
	for _, w := range threads.queue {
		if w != nil {
			t.Fatal("queue retained a task")
		}
	}
}
