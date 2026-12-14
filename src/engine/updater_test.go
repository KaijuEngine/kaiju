package engine

import (
	"strconv"
	"sync/atomic"
	"testing"

	"kaijuengine.com/platform/concurrent"
)

func runningUpdater(t testing.TB) *Updater {
	t.Helper()
	threads := new(concurrent.Threads)
	threads.Initialize()
	threads.Start()
	t.Cleanup(threads.Stop)
	u := NewConcurrentUpdater(threads)
	return &u
}

func BenchmarkUpdaterConcurrent(b *testing.B) {
	for _, count := range []int{1, 100, 1_000, 10_000, 100_000} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			u := runningUpdater(b)
			values := make([]float64, count)
			for i := range count {
				u.AddUpdate(func(dt float64) { values[i] += dt })
			}
			u.Update(1)
			b.ReportAllocs()
			for b.Loop() {
				u.Update(1)
			}
			for i, got := range values {
				if got != float64(b.N+1) {
					b.Fatalf("callback %d called %v times, want %d", i, got, b.N+1)
				}
			}
		})
	}
}

func TestUpdaterConcurrentCallbackChanges(t *testing.T) {
	u := runningUpdater(t)
	var added, removed atomic.Int32
	const count = 256
	for range count {
		var id UpdateId
		id = u.AddUpdate(func(dt float64) {
			u.RemoveUpdate(&id)
			removed.Add(1)
			u.AddUpdate(func(dt float64) {
				if dt != 2 {
					t.Errorf("replacement callback received delta %v, want 2", dt)
				}
				added.Add(1)
			})
		})
	}
	u.Update(1)
	if removed.Load() != count || added.Load() != 0 {
		t.Fatalf("first update removed %d, added %d", removed.Load(), added.Load())
	}
	u.Update(2)
	if removed.Load() != count || added.Load() != count {
		t.Fatalf("second update removed %d, added %d", removed.Load(), added.Load())
	}
}

func TestUpdaterDispatchAllocs(t *testing.T) {
	inline := NewUpdater()
	for _, u := range []*Updater{&inline, runningUpdater(t)} {
		for range 1_000 {
			u.AddUpdate(func(float64) {})
		}
		u.Update(1)
		if allocs := testing.AllocsPerRun(100, func() { u.Update(1) }); allocs != 0 {
			t.Fatalf("concurrent=%t: %v allocations per dispatch", u.IsConcurrent(), allocs)
		}
	}
}

func TestUpdaterSingleCallbackStaysInline(t *testing.T) {
	u := runningUpdater(t)
	var sum atomic.Int64
	u.AddUpdate(func(dt float64) { sum.Add(int64(dt)) })
	u.Update(1)
	if len(u.jobs) != 0 || sum.Load() != 1 {
		t.Fatal("single callback should run inline exactly once")
	}
	if n := testing.AllocsPerRun(100, func() { u.Update(0) }); n != 0 {
		t.Fatalf("single callback allocated %g times", n)
	}
	second := u.AddUpdate(func(dt float64) { sum.Add(10 * int64(dt)) })
	u.Update(2)
	if u.threads.ThreadCount() > 0 && len(u.jobs) == 0 {
		t.Fatal("multiple callbacks should still use the worker pool")
	}
	u.RemoveUpdate(&second)
	u.Update(4)
	if sum.Load() != 27 {
		t.Fatal("callback membership changed across dispatch modes")
	}
}

func TestUpdaterRemovalAndCompaction(t *testing.T) {
	inline := NewUpdater()
	for _, u := range []*Updater{&inline, runningUpdater(t)} {
		var totals [4]float64
		var ids [4]UpdateId
		for i := range totals {
			ids[i] = u.AddUpdate(func(dt float64) { totals[i] += dt })
		}
		// Cancel the first callback before it runs, moving the last one.
		duplicate := ids[0]
		u.RemoveUpdate(&ids[0])
		u.RemoveUpdate(&duplicate)
		u.Update(1)
		u.RemoveUpdate(&ids[3])
		u.Update(2)
		u.RemoveUpdate(&ids[1])
		u.Update(4)
		if totals != [4]float64{0, 3, 7, 1} {
			t.Fatalf("concurrent=%t: incorrect callback totals %v", u.IsConcurrent(), totals)
		}
		for _, update := range u.updates[len(u.updates):cap(u.updates)] {
			if update.update != nil {
				t.Fatal("removed callback still retained")
			}
		}
		u.AddUpdate(func(float64) { t.Error("destroyed callback ran") })
		u.Destroy()
		u.Update(8)
		if totals[2] != 7 {
			t.Fatal("registered callback survived destruction")
		}
	}
}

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
