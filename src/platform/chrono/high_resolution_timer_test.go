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
