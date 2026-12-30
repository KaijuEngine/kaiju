/******************************************************************************/
/* named_work.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package concurrent

import (
	"sync"

	"kaijuengine.com/platform/profiler/tracing"
)

// Task is a unit of work that can be queued without allocating: queue a
// pointer to a type whose Run method does the work, instead of a closure.
type Task interface{ Run() }

// TaskFunc adapts a plain function to a [Task].
type TaskFunc func()

func (f TaskFunc) Run() { f() }

// tasksPerChunk keeps each worker's share large enough that scheduling cost
// stays small next to the work itself.
const tasksPerChunk = 64

type WorkGroup struct {
	// Owner is an optional creation context, set once before sharing the group.
	Owner    any
	work     map[string][]Task
	mutex    sync.Mutex
	job      RangeJob
	running  []Task
	runRange func(start, end, chunk int)
}

func (w *WorkGroup) Init() {
	w.work = map[string][]Task{}
}

// Add queues a function under name. Prefer [WorkGroup.AddTask] on hot paths:
// a function that captures variables is a heap allocation per call.
func (w *WorkGroup) Add(name string, work func()) {
	w.AddTask(name, TaskFunc(work))
}

// AddTask queues task under name to run on the next [WorkGroup.Execute].
func (w *WorkGroup) AddTask(name string, task Task) {
	w.mutex.Lock()
	w.work[name] = append(w.work[name], task)
	w.mutex.Unlock()
}

// AddTaskPair queues two tasks under one lock. Use it when scheduling
// both phases of the same work, such as a transform update and reset.
func (w *WorkGroup) AddTaskPair(name string, task Task, nextName string, next Task) {
	w.mutex.Lock()
	w.work[name] = append(w.work[name], task)
	w.work[nextName] = append(w.work[nextName], next)
	w.mutex.Unlock()
}

// Execute runs every task queued under name across threads, waits for them,
// and then clears the queue. It must not run concurrently with itself.
func (w *WorkGroup) Execute(name string, threads *Threads) {
	w.mutex.Lock()
	work := w.work[name]
	w.mutex.Unlock()
	if len(work) == 0 {
		return
	}
	defer tracing.NewRegion(name).End()
	if w.runRange == nil {
		w.runRange = w.runTasks
	}
	w.running = work
	w.job.Run(threads, len(work), tasksPerChunk, w.runRange)
	w.running = nil
	clear(work) // release the tasks while keeping the backing array
	w.mutex.Lock()
	w.work[name] = work[:0]
	w.mutex.Unlock()
}

func (w *WorkGroup) runTasks(start, end, _ int) {
	for _, task := range w.running[start:end] {
		task.Run()
	}
}
