package exercise

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestRegression(t *testing.T) {
	var r Result
	var n atomic.Int32
	e := errors.New("bad")
	var g sync.WaitGroup
	for range 12 {
		g.Go(func() {
			v, err := r.Resolve(func() (int, error) { n.Add(1); return 0, e })
			if v != 0 || err != e {
				t.Error(v, err)
			}
		})
	}
	g.Wait()
	if n.Load() != 1 {
		t.Fatal(n.Load())
	}
}
