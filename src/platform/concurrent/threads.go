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
	queue    []func(int)
	head     int
	mutex    sync.Mutex
	cond     *sync.Cond
	shutdown bool
	count    int
}

func (t *Threads) Initialize() {
	defer tracing.NewRegion("Threads.Initialize").End()
	t.queue = nil
	t.head = 0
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
	t.head = 0
	t.mutex.Unlock()
}

func (t *Threads) AddWork(work []func(threadId int)) {
	defer tracing.NewRegion("Threads.AddWork").End()
	if len(work) == 0 {
		return
	}
	t.mutex.Lock()
	// Reuse the queue between batches. Concurrent producers append behind
	// any remaining jobs, preserving FIFO order without one allocation per job.
	if t.head > 0 && len(t.queue)+len(work) > cap(t.queue) {
		n := copy(t.queue, t.queue[t.head:])
		clear(t.queue[n:])
		t.queue = t.queue[:n]
		t.head = 0
	}
	t.queue = append(t.queue, work...)
	t.mutex.Unlock()
	if len(work) == 1 {
		t.cond.Signal()
	} else {
		t.cond.Broadcast()
	}
}

func (t *Threads) work(id int) {
	defer func() {
		t.mutex.Lock()
		t.count--
		t.cond.Broadcast()
		t.mutex.Unlock()
	}()
	for {
		t.mutex.Lock()
		for !t.shutdown && len(t.queue) == 0 {
			t.cond.Wait()
		}
		if t.shutdown {
			t.mutex.Unlock()
			return
		}
		action := t.queue[t.head]
		t.queue[t.head] = nil
		t.head++
		if t.head == len(t.queue) {
			t.queue = t.queue[:0]
			t.head = 0
		}
		t.mutex.Unlock()
		if action != nil {
			action(id)
		}
	}
}
