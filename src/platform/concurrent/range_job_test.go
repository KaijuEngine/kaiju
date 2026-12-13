/******************************************************************************/
/* range_job_test.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package concurrent

import (
	"sync/atomic"
	"testing"
)

func startedThreads(t *testing.T) *Threads {
	t.Helper()
	threads := &Threads{}
	threads.Initialize()
	threads.Start()
	t.Cleanup(threads.Stop)
	return threads
}

func TestRangeJobVisitsEachIndexOnce(t *testing.T) {
	threads := startedThreads(t)
	var job RangeJob
	for _, n := range []int{0, 1, 5, 63, 64, 65, 1000, 4097} {
		for _, minPerChunk := range []int{0, 1, 64} {
			visits := make([]atomic.Int32, n)
			var badChunk atomic.Bool
			job.Run(threads, n, minPerChunk, func(start, end, chunk int) {
				if chunk >= max(1, threads.ThreadCount()) {
					badChunk.Store(true)
				}
				for i := start; i < end; i++ {
					visits[i].Add(1)
				}
			})
			if badChunk.Load() {
				t.Fatalf("n=%d min=%d: chunk index out of range", n, minPerChunk)
			}
			for i := range visits {
				if got := visits[i].Load(); got != 1 {
					t.Fatalf("n=%d min=%d: index %d visited %d times", n, minPerChunk, i, got)
				}
			}
		}
	}
}

func TestRangeJobRunsInlineWithoutWorkers(t *testing.T) {
	threads := &Threads{}
	threads.Initialize()
	var job RangeJob
	calls := 0
	job.Run(threads, 10000, 1, func(start, end, chunk int) {
		calls++
		if start != 0 || end != 10000 || chunk != 0 {
			t.Fatalf("inline run got [%d, %d) chunk %d", start, end, chunk)
		}
	})
	if calls != 1 {
		t.Fatalf("inline run made %d calls, want 1", calls)
	}
}

type rangeSum struct {
	job   RangeJob
	sums  []int64
	visit func(start, end, chunk int)
}

func (s *rangeSum) add(start, end, chunk int) {
	for i := start; i < end; i++ {
		s.sums[chunk] += int64(i)
	}
}

func TestRangeJobDoesNotAllocateWhenReused(t *testing.T) {
	threads := startedThreads(t)
	s := &rangeSum{sums: make([]int64, max(1, threads.ThreadCount()))}
	s.visit = s.add
	run := func() { s.job.Run(threads, 100000, 64, s.visit) }
	run() // first run creates the chunk functions
	if allocs := testing.AllocsPerRun(50, run); allocs != 0 {
		t.Fatalf("RangeJob.Run allocated %v times per run, want 0", allocs)
	}
}

func TestWorkQueueIsFIFOAndCompacts(t *testing.T) {
	var q workQueue
	order := make([]int, 0, 4*compactThreshold)
	work := make([]func(int), 1)
	push := func(v int) {
		work[0] = func(int) { order = append(order, v) }
		q.push(work)
	}
	compacted := false
	for i := range 4 * compactThreshold {
		push(i)
		if i%2 == 1 { // consume half as fast as we produce, so it never drains
			head := q.head
			q.pop()(0)
			compacted = compacted || q.head < head
			if q.head >= compactThreshold && q.head*2 >= len(q.items) {
				t.Fatalf("head %d of %d was left uncompacted", q.head, len(q.items))
			}
		}
	}
	if !compacted {
		t.Fatal("a queue that never drained was never compacted")
	}
	for q.len() > 0 {
		q.pop()(0)
	}
	for i, v := range order {
		if v != i {
			t.Fatalf("item %d ran as %d; queue is not FIFO", i, v)
		}
	}
	if len(order) != 4*compactThreshold {
		t.Fatalf("ran %d items, want %d", len(order), 4*compactThreshold)
	}
}

type countTask struct{ runs atomic.Int32 }

func (c *countTask) Run() { c.runs.Add(1) }

func TestWorkGroupRunsEachTaskOnceThenClears(t *testing.T) {
	threads := startedThreads(t)
	var group WorkGroup
	group.Init()
	tasks := make([]countTask, 500)
	for i := range tasks {
		group.AddTask("test", &tasks[i])
	}
	funcRuns := atomic.Int32{}
	group.Add("test", func() { funcRuns.Add(1) })
	group.Execute("test", threads)
	group.Execute("test", threads) // the queue must be empty now
	for i := range tasks {
		if got := tasks[i].runs.Load(); got != 1 {
			t.Fatalf("task %d ran %d times, want 1", i, got)
		}
	}
	if funcRuns.Load() != 1 {
		t.Fatalf("function task ran %d times, want 1", funcRuns.Load())
	}
}

func TestWorkGroupAddTaskDoesNotAllocate(t *testing.T) {
	threads := startedThreads(t)
	var group WorkGroup
	group.Init()
	tasks := make([]countTask, 256)
	frame := func() {
		for i := range tasks {
			group.AddTask("test", &tasks[i])
		}
		group.Execute("test", threads)
	}
	frame() // grow the queue and create the chunk functions once
	if allocs := testing.AllocsPerRun(50, frame); allocs != 0 {
		t.Fatalf("a steady-state work group frame allocated %v times, want 0", allocs)
	}
}
