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
	worker func(int)
}

// Updater is a struct that stores update functions to be called when the
// [Updater.Update] function is called. This simply goes through the list
// from top to bottom and calls each function.
//
// *Note that update functions are unordered, so don't rely on the order*
type Updater struct {
	updates    map[UpdateId]engineUpdate
	threads    *concurrent.Threads
	backAdd    []engineUpdate
	backRemove []UpdateId
	pending    sync.Mutex
	work       []func(int)
	wait       sync.WaitGroup
	nextId     atomic.Int32
	lastDelta  float64
}

// IsConcurrent will return if this updater is a concurrent updater
func (u *Updater) IsConcurrent() bool {
	return u.threads != nil
}

// NewUpdater creates a new [Updater] struct and returns it
func NewUpdater() Updater {
	return Updater{updates: make(map[UpdateId]engineUpdate)}
}

// NewConcurrentUpdater creates a new concurrent #Updater struct and returns it
func NewConcurrentUpdater(threads *concurrent.Threads) Updater {
	return Updater{updates: make(map[UpdateId]engineUpdate), threads: threads}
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
	id := UpdateId(u.nextId.Add(1))
	entry := engineUpdate{id: id, update: update}
	if u.IsConcurrent() {
		// Create the task once per registration. Update waits for every
		// worker before writing the next delta or rebuilding the batch.
		entry.worker = func(int) {
			update(u.lastDelta)
			u.wait.Done()
		}
	}
	u.backAdd = append(u.backAdd, entry)
	return id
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
	u.lastDelta = deltaTime
	u.applyPending()
	// A single callback cannot overlap any other work in this batch.
	// Avoid a worker wakeup and an immediate wait on the host thread.
	if u.IsConcurrent() && len(u.work) > 1 {
		u.concurrentUpdate()
	} else {
		u.inlineUpdate(deltaTime)
	}
}

// Destroy cleans up the updater and should be called when the updater is no
// longer needed.
func (u *Updater) Destroy() {
	u.pending.Lock()
	defer u.pending.Unlock()
	clear(u.updates)
	u.work = nil
	u.backAdd = make([]engineUpdate, 0)
	u.backRemove = make([]UpdateId, 0)
}

func (u *UpdateId) IsValid() bool { return *u != 0 }

func (u *Updater) inlineUpdate(deltaTime float64) {
	for i := range u.updates {
		u.updates[i].update(deltaTime)
	}
}

func (u *Updater) concurrentUpdate() {
	u.wait.Add(len(u.work))
	u.threads.AddWork(u.work)
	u.wait.Wait()
}

func (u *Updater) applyPending() {
	u.pending.Lock()
	defer u.pending.Unlock()
	if len(u.backAdd)+len(u.backRemove) == 0 {
		return
	}
	for _, update := range u.backAdd {
		u.updates[update.id] = update
	}
	u.backAdd = klib.WipeSlice(u.backAdd)
	for _, id := range u.backRemove {
		delete(u.updates, id)
	}
	u.backRemove = klib.WipeSlice(u.backRemove)
	if u.IsConcurrent() {
		u.work = klib.WipeSlice(u.work)
		for _, v := range u.updates {
			u.work = append(u.work, v.worker)
		}
	}
}

func (u *UpdateId) reset() { *u = 0 }
