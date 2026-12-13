package engine

import (
	"sync/atomic"
	"testing"

	"kaijuengine.com/platform/concurrent"
)

func TestConcurrentUpdaterReusesTasks(t *testing.T) {
	var threads concurrent.Threads
	threads.Initialize()
	threads.Start()
	defer threads.Stop()
	u := NewConcurrentUpdater(&threads)
	var count atomic.Int64
	for range 8 {
		var id UpdateId
		id = u.AddUpdate(func(dt float64) {
			count.Add(int64(dt))
			u.RemoveUpdate(&id)
			u.AddUpdate(func(dt float64) { count.Add(2 * int64(dt)) })
		})
	}
	u.Update(1)
	u.Update(2)
	if got := count.Load(); got != 8+8*4 {
		t.Fatalf("wrong deferred membership or delta: %d", got)
	}
	if n := testing.AllocsPerRun(100, func() { u.Update(3) }); n != 0 {
		t.Fatalf("warmed update allocated %g times", n)
	}
}
