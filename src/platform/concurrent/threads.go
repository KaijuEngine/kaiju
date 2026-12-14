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
	queue        []func(int)
	head, queued int
	mutex        sync.Mutex
	cond         *sync.Cond
	shutdown     bool
	count        int
}

func (t *Threads) Initialize() {
	defer tracing.NewRegion("Threads.Initialize").End()
	t.queue = nil
	t.head, t.queued = 0, 0
	t.shutdown = false
	t.cond = sync.NewCond(&t.mutex)
}

func (t *Threads) ThreadCount() int {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	return t.count
}

func (t *Threads) Start() {
	defer tracing.NewRegion("Threads.Start").End()
	t.mutex.Lock()
	defer t.mutex.Unlock()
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
	t.queue = nil
	t.head, t.queued = 0, 0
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
	t.push(work)
	workers := t.count
	t.mutex.Unlock()
	if len(work) >= workers {
		t.cond.Broadcast()
	} else {
		for range work {
			t.cond.Signal()
		}
	}
}

// push copies the task references into a growable FIFO. Callers can reuse
// their source slices immediately. Both push and pop require the queue lock.
func (t *Threads) push(work []func(int)) {
	if needed := t.queued + len(work); needed > len(t.queue) {
		next := make([]func(int), max(needed, 2*len(t.queue)))
		n := copy(next, t.queue[t.head:])
		if n < t.queued {
			copy(next[n:], t.queue[:t.queued-n])
		}
		t.queue = next
		t.head = 0
	}
	tail := (t.head + t.queued) % len(t.queue)
	n := copy(t.queue[tail:], work)
	copy(t.queue, work[n:])
	t.queued += len(work)
}

func (t *Threads) pop() func(int) {
	action := t.queue[t.head]
	t.queue[t.head] = nil
	t.head = (t.head + 1) % len(t.queue)
	t.queued--
	if t.queued == 0 {
		t.head = 0
	}
	return action
}

func (t *Threads) work(id int) {
	defer t.workerExited()
	if t.cond == nil {
		return // Start was called without Initialize
	}
	for {
		t.mutex.Lock()
		for !t.shutdown && t.queued == 0 {
			t.cond.Wait()
		}
		if t.shutdown {
			t.mutex.Unlock()
			return
		}
		action := t.pop()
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
