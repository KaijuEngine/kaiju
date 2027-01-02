package exercise

import (
	"context"
	"testing"
	"time"
)

func TestRegression(t *testing.T) {
	for _, send := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		in := make(chan int)
		out := Forward(ctx, in)
		if send {
			in <- 2
		}
		cancel()
		select {
		case _, ok := <-out:
			if ok {
				select {
				case _, ok = <-out:
					if ok {
						t.Error("extra")
					}
				case <-time.After(time.Second):
					t.Error("still running")
				}
			}
		case <-time.After(time.Second):
			t.Error("blocked")
		}
		close(in)
	}
}
