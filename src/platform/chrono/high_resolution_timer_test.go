package chrono

import (
	"testing"
	"time"
)

func TestTimer(t *testing.T) {
	var timer HighResolutionTimer
	timer.Start()
	time.Sleep(time.Millisecond)
	first := timer.Stop()
	if first <= 0 || timer.Stop() < first {
		t.Fatalf("non-monotonic elapsed time %g", first)
	}
}

func TestTimerAllocs(t *testing.T) {
	var timer HighResolutionTimer
	if n := testing.AllocsPerRun(100, func() {
		timer.Start()
		timer.Stop()
	}); n != 0 {
		t.Fatalf("timer allocations per frame: %g", n)
	}
}
