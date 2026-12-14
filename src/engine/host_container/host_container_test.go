package host_container

import (
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/engine/assets"
)

func TestRunFunctionBatches(t *testing.T) {
	c := New("queue", nil, assets.NewMockDB(nil))
	var calls []int
	c.RunFunction(func() {
		calls = append(calls, 1)
		c.RunFunction(func() { calls = append(calls, 3) })
	})
	c.RunFunction(func() { calls = append(calls, 2) })
	c.Host.Updater.Update(0)
	if !slices.Equal(calls, []int{1, 2}) {
		t.Fatalf("unexpected first batch %v", calls)
	}
	c.Host.Updater.Update(0)
	c.Host.Updater.Update(0)
	if !slices.Equal(calls, []int{1, 2, 3}) || c.runID.IsValid() || c.runFunctions != nil {
		t.Fatalf("expected drained queue, got %v, id %d", calls, c.runID)
	}
}

func TestRunFunctionConcurrentProducers(t *testing.T) {
	c := New("queue", nil, assets.NewMockDB(nil))
	var calls [64]int
	var producers sync.WaitGroup
	for i := range calls {
		producers.Go(func() { c.RunFunction(func() { calls[i]++ }) })
	}
	c.Host.Updater.Update(0)
	producers.Wait()
	c.Host.Updater.Update(0)
	for i, n := range calls {
		if n != 1 {
			t.Fatalf("callback %d ran %d times", i, n)
		}
	}
}
