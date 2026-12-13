/******************************************************************************/
/* updater.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine

import (
	"sync"
	"sync/atomic"

	"kaijuengine.com/klib"
	"kaijuengine.com/platform/concurrent"
	"kaijuengine.com/platform/profiler/tracing"
)

type UpdateId int

type engineUpdate struct {
	id     UpdateId
	update func(float64)
}

// Updater runs registered callbacks in unspecified order. The owner calls
// Update and Destroy serially. Callbacks may queue additions and removals,
// including from worker threads, which take effect on the next Update.
type Updater struct {
	updates []engineUpdate
	indices map[UpdateId]int

	pending    sync.Mutex
	backAdd    []engineUpdate
	backRemove []UpdateId
	nextId     UpdateId

	threads *concurrent.Threads
	jobs    []func(int)
	done    sync.WaitGroup
	cursor  atomic.Int64
	delta   float64
}

// IsConcurrent will return if this updater is a concurrent updater
func (u *Updater) IsConcurrent() bool {
	return u.threads != nil
}

// NewUpdater creates a new [Updater] struct and returns it
func NewUpdater() Updater {
	return Updater{}
}

// NewConcurrentUpdater creates a new concurrent #Updater struct and returns it
func NewConcurrentUpdater(threads *concurrent.Threads) Updater {
	return Updater{threads: threads}
}

// AddUpdate adds an update function to the list of updates to be called when
// the [Updater.Update] function is called. It returns the id of the update
// function that was added so that it can be removed later.
//
// The update function is added to a back-buffer so it will not begin updating
// until the next call to [Updater.Update].
func (u *Updater) AddUpdate(update func(float64)) UpdateId {
	u.pending.Lock()
	defer u.pending.Unlock()
	u.nextId++
	u.backAdd = append(u.backAdd, engineUpdate{
		id:     u.nextId,
		update: update,
	})
	return u.nextId
}

// RemoveUpdate removes an update function from the list of updates to be called
// when the [Updater.Update] function is called. It takes the id of the update
// function that was returned when the update function was added.
//
// The update function is removed from a back-buffer so it will not be removed
// until the next call to [Updater.Update].
func (u *Updater) RemoveUpdate(id *UpdateId) {
	u.pending.Lock()
	defer u.pending.Unlock()
	if *id > 0 {
		u.backRemove = append(u.backRemove, *id)
	}
	id.reset()
}

// Update calls all of the update functions that have been added to the updater.
// It takes a deltaTime parameter that is the approximate amount of time since
// the last call to [Updater.Update].
func (u *Updater) Update(deltaTime float64) {
	defer tracing.NewRegion("Updater.Update").End()
	u.applyPending()
	if len(u.updates) == 0 {
		return
	}
	// A lone callback has no work to overlap. Dispatching it to a worker
	// only parks the caller and can allocate a waiter in WaitGroup.Wait.
	if len(u.updates) > 1 && u.IsConcurrent() {
		if n := min(len(u.updates), u.threads.ThreadCount()); n > 0 {
			u.concurrentUpdate(deltaTime, n)
			return
		}
	}
	u.inlineUpdate(deltaTime)
}

// Destroy releases all callbacks and cached dispatch storage.
func (u *Updater) Destroy() {
	u.pending.Lock()
	defer u.pending.Unlock()
	u.updates = nil
	u.indices = nil
	u.jobs = nil
	u.backAdd = nil
	u.backRemove = nil
}

func (u *UpdateId) IsValid() bool { return *u != 0 }

func (u *Updater) inlineUpdate(deltaTime float64) {
	for i := range u.updates {
		u.updates[i].update(deltaTime)
	}
}

func (u *Updater) concurrentUpdate(deltaTime float64, n int) {
	// Only queue one job per available worker. Each job competes for the
	// next callback so a slow callback cannot hold up its entire partition.
	if len(u.jobs) < n {
		run := u.runUpdates
		for len(u.jobs) < n {
			u.jobs = append(u.jobs, run)
		}
	}
	u.delta = deltaTime
	u.cursor.Store(0)
	u.done.Add(n)
	u.threads.AddWork(u.jobs[:n])
	u.done.Wait()
}

func (u *Updater) runUpdates(_ int) {
	for {
		i := u.cursor.Add(1) - 1
		if i >= int64(len(u.updates)) {
			break
		}
		u.updates[i].update(u.delta)
	}
	u.done.Done()
}

func (u *Updater) applyPending() {
	u.pending.Lock()
	defer u.pending.Unlock()
	if len(u.backAdd) > 0 && u.indices == nil {
		u.indices = make(map[UpdateId]int, len(u.backAdd))
		u.updates = make([]engineUpdate, 0, len(u.backAdd))
	}
	for _, update := range u.backAdd {
		u.indices[update.id] = len(u.updates)
		u.updates = append(u.updates, update)
	}
	u.backAdd = klib.WipeSlice(u.backAdd)
	for _, id := range u.backRemove {
		i, ok := u.indices[id]
		if !ok {
			continue
		}
		last := len(u.updates) - 1
		u.updates[i] = u.updates[last]
		u.indices[u.updates[i].id] = i
		delete(u.indices, id)
		u.updates[last] = engineUpdate{}
		u.updates = u.updates[:last]
	}
	u.backRemove = klib.WipeSlice(u.backRemove)
}

func (u *UpdateId) reset() { *u = 0 }
