/******************************************************************************
 * MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)
 ******************************************************************************/

package rendering

import (
	"sync"
	"sync/atomic"

	vk "kaijuengine.com/rendering/vulkan"
)

// The render thread owns the queue and transfers only allocations whose
// last GPU user has passed its fence. The worker owns the detached handles
// exclusively. It never touches the scene, the cache or a command buffer.
type rayRetirement struct {
	worker *rayRetirementWorker
}

// Limit outstanding memory as well as the number of jobs in case the
// driver cannot keep up. Overflow falls back to synchronous release.
const (
	rayRetirementDepth = 32
	rayRetirementLimit = 64 << 20
)

type rayRetirementWorker struct {
	jobs    chan rayStructure
	batches chan int
	staged  int // render thread only
	done    chan struct{}
	pending atomic.Int64
	active  sync.WaitGroup
}

func (w *rayRetirementWorker) run(device vk.Device) {
	defer close(w.done)
	for count := range w.batches {
		for range count {
			item := <-w.jobs
			size := int64(item.backing.allocated)
			item.free(device)
			w.pending.Add(-size)
			w.active.Done()
		}
	}
}

func (q *rayRetirement) structure(device vk.Device, item *rayStructure) {
	size := uint64(item.backing.allocated)
	if q == nil || device == nil || size == 0 || size > rayRetirementLimit || q.bytes() > rayRetirementLimit-size {
		item.free(device)
		return
	}
	if q.worker == nil {
		q.worker = &rayRetirementWorker{
			jobs:    make(chan rayStructure, rayRetirementDepth),
			batches: make(chan int, rayRetirementDepth),
			done:    make(chan struct{}),
		}
		go q.worker.run(device)
	}
	w := q.worker
	w.active.Add(1)
	w.pending.Add(int64(size))
	select {
	case w.jobs <- *item:
		w.staged++
		*item = rayStructure{}
	default:
		w.pending.Add(-int64(size))
		w.active.Done()
		item.free(device)
	}
}

// Let the driver submit this frame before freeing memory. Starting frees
// during command recording can serialize the next allocation on a driver
// lock. Every outstanding batch occupies at least one slot in jobs, so
// the equally sized notification channel always has room.
func (q *rayRetirement) submitted() {
	if w := q.worker; w != nil && w.staged != 0 {
		w.batches <- w.staged
		w.staged = 0
	}
}

func (q *rayRetirement) buffer(device vk.Device, item *rayBuffer) {
	q.structure(device, &rayStructure{backing: *item})
	*item = rayBuffer{}
}

// Count queued allocations until the driver actually releases their memory.
func (q *rayRetirement) bytes() uint64 {
	if q == nil || q.worker == nil {
		return 0
	}
	return uint64(q.worker.pending.Load())
}

// Only required allocations under pressure should wait for pending frees.
func (q *rayRetirement) drain() {
	if q != nil && q.worker != nil {
		q.submitted()
		q.worker.active.Wait()
	}
}

// Stop after all queued releases, before the logical device is destroyed.
func (q *rayRetirement) destroy() {
	if q != nil && q.worker != nil {
		q.submitted()
		close(q.worker.batches)
		<-q.worker.done
		q.worker = nil
	}
}
