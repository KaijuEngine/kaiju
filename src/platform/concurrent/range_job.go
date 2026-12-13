/******************************************************************************/
/* range_job.go                                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package concurrent

import "sync"

// RangeJob runs a function over the index range [0, n) on a [Threads] pool,
// one contiguous chunk per worker, and blocks until every chunk is done.
//
// Keep one RangeJob per caller and reuse it: the per-chunk functions are
// created on first use, so later runs do not allocate as long as fn is a
// function value the caller also reuses (for example a method value cached in
// a struct field). A RangeJob must not be copied after first use, and must
// not be run concurrently with itself.
type RangeJob struct {
	fn     func(start, end, chunk int)
	n      int
	size   int
	chunks []func(threadId int)
	done   sync.WaitGroup
}

// Run calls fn(start, end, chunk) for consecutive chunks that together cover
// [0, n). Each chunk holds at least minPerChunk items, so small ranges run
// inline on the calling goroutine. chunk is unique among the concurrently
// running calls and is always less than max(1, threads.ThreadCount()), which
// makes it a safe index into per-worker scratch space.
func (r *RangeJob) Run(threads *Threads, n, minPerChunk int, fn func(start, end, chunk int)) {
	if n <= 0 {
		return
	}
	minPerChunk = max(1, minPerChunk)
	workers := min(threads.ThreadCount(), (n+minPerChunk-1)/minPerChunk)
	if workers <= 1 {
		fn(0, n, 0)
		return
	}
	r.fn, r.n, r.size = fn, n, (n+workers-1)/workers
	workers = (n + r.size - 1) / r.size // rounding can leave the last chunk empty
	for len(r.chunks) < workers {
		chunk := len(r.chunks)
		r.chunks = append(r.chunks, func(int) { r.runChunk(chunk) })
	}
	r.done.Add(workers)
	threads.AddWork(r.chunks[:workers])
	r.done.Wait()
	r.fn = nil
}

func (r *RangeJob) runChunk(chunk int) {
	start := chunk * r.size
	r.fn(start, min(start+r.size, r.n), chunk)
	r.done.Done()
}
