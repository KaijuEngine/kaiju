package concurrent

import (
	"slices"
	"sync"
	"testing"
)

func TestWorkerQueueConcurrentAppend(t *testing.T) {
	var threads Threads
	threads.Initialize()
	// Use a single worker to observe FIFO order while a producer appends
	// to a partially consumed queue.
	threads.count = 1
	threads.queue = make([]func(int), 3)
	go threads.work(0)
	defer threads.Stop()

	var done sync.WaitGroup
	done.Add(5)
	var order []int
	work := make([]func(int), 5)
	for i := range work {
		work[i] = func(int) {
			order = append(order, i)
			if i == 0 {
				threads.AddWork(work[3:])
				// Producers can reuse their input slice as soon as AddWork returns.
				clear(work)
			}
			done.Done()
		}
	}
	threads.AddWork(work[:3])
	done.Wait()
	if !slices.Equal(order, []int{0, 1, 2, 3, 4}) {
		t.Fatalf("unexpected queue order %v", order)
	}
	if threads.queued != 0 || threads.head != 0 {
		t.Fatal("drained queue did not reset")
	}
	for _, action := range threads.queue[:cap(threads.queue)] {
		if action != nil {
			t.Fatal("queue retained a completed job")
		}
	}
}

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
