/******************************************************************************/
/* updater_test.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine

import (
	"sync/atomic"
	"testing"

	"kaijuengine.com/platform/concurrent"
)

func startedUpdaterThreads(t *testing.T) *concurrent.Threads {
	t.Helper()
	threads := &concurrent.Threads{}
	threads.Initialize()
	threads.Start()
	t.Cleanup(threads.Stop)
	return threads
}

func TestConcurrentUpdaterTracksAddAndRemove(t *testing.T) {
	u := NewConcurrentUpdater(startedUpdaterThreads(t))
	var a, b atomic.Int32
	var lastDelta atomic.Uint64
	idA := u.AddUpdate(func(dt float64) { a.Add(1); lastDelta.Store(uint64(dt * 1000)) })
	u.AddUpdate(func(float64) { b.Add(1) })
	u.Update(0.5)
	u.Update(0.25)
	if a.Load() != 2 || b.Load() != 2 {
		t.Fatalf("runs a=%d b=%d after 2 frames, want 2 each", a.Load(), b.Load())
	}
	if lastDelta.Load() != 250 {
		t.Fatalf("update saw delta %vms, want the latest frame's 250ms", lastDelta.Load())
	}
	u.RemoveUpdate(&idA)
	u.Update(0.1)
	if a.Load() != 2 || b.Load() != 3 {
		t.Fatalf("after removal a=%d b=%d, want 2 and 3", a.Load(), b.Load())
	}
}

func TestConcurrentUpdaterSteadyStateDoesNotAllocate(t *testing.T) {
	u := NewConcurrentUpdater(startedUpdaterThreads(t))
	var runs atomic.Int32
	for range 32 {
		u.AddUpdate(func(float64) { runs.Add(1) })
	}
	u.Update(1.0 / 60.0) // build the task list once
	if allocs := testing.AllocsPerRun(50, func() { u.Update(1.0 / 60.0) }); allocs != 0 {
		t.Fatalf("a steady-state concurrent update allocated %v times, want 0", allocs)
	}
}
