// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"sync"
	"testing"
)

func TestPainterCleanupConcurrentDrain(t *testing.T) {
	var painter GPUPainter
	const producers, jobs = 8, 100
	var group sync.WaitGroup
	var seen [producers][jobs]int
	start := make(chan struct{})
	for i := range producers {
		group.Go(func() {
			<-start
			for j := range jobs {
				painter.scheduleCleanup(func() { seen[i][j]++ })
			}
		})
	}
	close(start)
	for range jobs {
		painter.drainCleanups(false)
	}
	group.Wait()
	painter.drainCleanups(true)
	for i, row := range seen {
		for j, count := range row {
			if count != 1 {
				t.Fatalf("job %d/%d ran %d times", i, j, count)
			}
		}
	}
	painter.scheduleCleanup(func() { t.Error("accepted cleanup after shutdown") })
	painter.drainCleanups(true)
}

func TestPainterCleanupDuringDrain(t *testing.T) {
	var painter GPUPainter
	var called bool
	painter.scheduleCleanup(func() {
		painter.scheduleCleanup(func() { called = true })
	})
	painter.drainCleanups(false)
	if called {
		t.Fatal("mid-drain cleanup must wait for the next render boundary")
	}
	painter.drainCleanups(true)
	if !called {
		t.Fatal("mid-drain cleanup dropped")
	}
}
