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
	nextId     atomic.Int32
	lastDelta  float64
	run        *concurrentRun
	tasksStale bool
}

// concurrentRun is the reusable state for running updates on threads. One
// task function per update is built when the set of updates changes, so a
// steady-state frame queues the same functions again without allocating.
type concurrentRun struct {
	tasks []func(threadId int)
	delta float64
	done  sync.WaitGroup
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
	u := NewUpdater()
	u.threads = threads
	return u
}

// AddUpdate adds an update function to the list of updates to be called when
// the [Updater.Update] function is called. It returns the id of the update
// function that was added so that it can be removed later.
//
// The update function is added to a back-buffer so it will not begin updating
// until the next call to [Updater.Update].
func (u *Updater) AddUpdate(update func(float64)) UpdateId {
	id := UpdateId(u.nextId.Add(1))
	u.backAdd = append(u.backAdd, engineUpdate{
		id:     id,
		update: update,
	})
	return id
}

// RemoveUpdate removes an update function from the list of updates to be called
// when the [Updater.Update] function is called. It takes the id of the update
// function that was returned when the update function was added.
//
// The update function is removed from a back-buffer so it will not be removed
// until the next call to [Updater.Update].
func (u *Updater) RemoveUpdate(id *UpdateId) {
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
	u.addInternal()
	u.removeInternal()
	if u.IsConcurrent() {
		u.concurrentUpdate(deltaTime)
	} else {
		u.inlineUpdate(deltaTime)
	}
}

// Destroy cleans up the updater and should be called when the updater is no
// longer needed. It will close the pending and complete channels and clear the
// updates map.
func (u *Updater) Destroy() {
	clear(u.updates)
	u.backAdd = make([]engineUpdate, 0)
	u.backRemove = make([]UpdateId, 0)
	u.tasksStale = true
}

func (u *UpdateId) IsValid() bool { return *u != 0 }

func (u *Updater) inlineUpdate(deltaTime float64) {
	for i := range u.updates {
		u.updates[i].update(deltaTime)
	}
}

func (u *Updater) concurrentUpdate(deltaTime float64) {
	if u.run == nil {
		u.run = &concurrentRun{}
		u.tasksStale = true
	}
	r := u.run
	if u.tasksStale {
		u.rebuildTasks(r)
	}
	if len(r.tasks) == 0 {
		return
	}
	r.delta = deltaTime
	r.done.Add(len(r.tasks))
	u.threads.AddWork(r.tasks)
	r.done.Wait()
}

// rebuildTasks makes one queueable function per update. Each update stays a
// separate task so the pool balances uneven update costs across workers.
func (u *Updater) rebuildTasks(r *concurrentRun) {
	clear(r.tasks)
	r.tasks = r.tasks[:0]
	for _, v := range u.updates {
		update := v.update
		r.tasks = append(r.tasks, func(int) {
			update(r.delta)
			r.done.Done()
		})
	}
	u.tasksStale = false
}

func (u *Updater) addInternal() {
	if len(u.backAdd) == 0 {
		return
	}
	for _, update := range u.backAdd {
		u.updates[update.id] = update
	}
	u.backAdd = klib.WipeSlice(u.backAdd)
	u.tasksStale = true
}

func (u *Updater) removeInternal() {
	if len(u.backRemove) == 0 {
		return
	}
	for _, id := range u.backRemove {
		delete(u.updates, id)
	}
	u.backRemove = klib.WipeSlice(u.backRemove)
	u.tasksStale = true
}

func (u *UpdateId) reset() { *u = 0 }
