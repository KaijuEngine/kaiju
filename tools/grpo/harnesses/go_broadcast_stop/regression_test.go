package exercise

import (
	"sync"
	"testing"
)

func TestRegression(t *testing.T) {
	s := NewSignal()
	d := s.Done()
	var g sync.WaitGroup
	for range 25 {
		g.Go(s.Stop)
	}
	g.Wait()
	for _, c := range []<-chan struct{}{d, s.Done()} {
		select {
		case _, ok := <-c:
			if ok {
				t.Fatal("sent")
			}
		default:
			t.Fatal("open")
		}
	}
}
