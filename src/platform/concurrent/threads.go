/******************************************************************************/
/* threads.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package concurrent

import (
	"runtime"
	"sync"

	"kaijuengine.com/platform/profiler/tracing"
)

type Threads struct {
	queue    workQueue
	mutex    sync.Mutex
	cond     *sync.Cond
	shutdown bool
	count    int
}

// workQueue is a FIFO of pending work backed by a single reusable slice, so
// queueing work does not allocate once the slice reaches its working size.
// It is guarded by Threads.mutex.
type workQueue struct {
	items []func(threadId int)
	head  int
}

// compactThreshold is how many consumed slots may pile up at the front of the
// queue before live items are slid down. Producers that never let the queue
// drain would otherwise grow the backing array forever.
const compactThreshold = 1024

func (q *workQueue) len() int { return len(q.items) - q.head }

func (q *workQueue) push(work []func(threadId int)) {
	q.items = append(q.items, work...)
}

func (q *workQueue) pop() func(threadId int) {
	w := q.items[q.head]
	q.items[q.head] = nil // drop the reference so finished work can be collected
	q.head++
	if q.head == len(q.items) {
		q.items, q.head = q.items[:0], 0
	} else if q.head >= compactThreshold && q.head*2 >= len(q.items) {
		n := copy(q.items, q.items[q.head:])
		clear(q.items[n:])
		q.items, q.head = q.items[:n], 0
	}
	return w
}

func (t *Threads) Initialize() {
	defer tracing.NewRegion("Threads.Initialize").End()
	t.cond = sync.NewCond(&t.mutex)
}

func (t *Threads) ThreadCount() int { return t.count }

func (t *Threads) Start() {
	defer tracing.NewRegion("Threads.Start").End()
	t.count = runtime.NumCPU()
	for i := 0; i < t.count; i++ {
		go t.work(i)
	}
}

func (t *Threads) Stop() {
	defer tracing.NewRegion("Threads.Stop").End()
	t.mutex.Lock()
	t.shutdown = true
	t.cond.Broadcast()
	for t.count > 0 {
		t.cond.Wait()
	}
	t.mutex.Unlock()
}

// AddWork queues each function to run once on a worker. The slice is copied,
// so callers may reuse it (and the function values in it) on the next call.
func (t *Threads) AddWork(work []func(threadId int)) {
	defer tracing.NewRegion("Threads.AddWork").End()
	if len(work) == 0 {
		return
	}
	t.mutex.Lock()
	t.queue.push(work)
	t.mutex.Unlock()
	t.cond.Broadcast()
}

func (t *Threads) work(id int) {
	defer t.workerExited()
	if t.cond == nil {
		return // Start was called without Initialize
	}
	for {
		t.mutex.Lock()
		for !t.shutdown && t.queue.len() == 0 {
			t.cond.Wait()
		}
		if t.shutdown {
			t.mutex.Unlock()
			return
		}
		action := t.queue.pop()
		t.mutex.Unlock()
		if action != nil {
			action(id)
		}
	}
}

func (t *Threads) workerExited() {
	t.mutex.Lock()
	t.count--
	if t.cond != nil {
		t.cond.Broadcast()
	}
	t.mutex.Unlock()
}
